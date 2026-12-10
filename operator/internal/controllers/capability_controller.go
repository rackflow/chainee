package controllers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1 "chainee.org/chainee/api/v1"
)

// CapabilityReconciler resolves a capability's skill into a ConfigMap and
// publishes its hash, so an agent's revision changes when its instructions do.
//
// It does not grant anything: grants are applied to the agents that name the
// capability, because a Role belongs to an identity and the capability is not
// one.
type CapabilityReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Platform *AgentReconciler
}

// Reconcile resolves the skill content.
func (r *CapabilityReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var cap factoryv1.AgentCapability
	if err := r.Get(ctx, req.NamespacedName, &cap); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	hash, err := r.resolve(ctx, &cap)
	if err != nil {
		cap.Status.Phase = factoryv1.PhaseError
		cap.Status.Message = err.Error()
		_ = r.Status().Update(ctx, &cap)
		return ctrl.Result{}, nil
	}
	cap.Status.Phase = factoryv1.PhaseReady
	cap.Status.Hash = hash
	cap.Status.Message = ""
	return ctrl.Result{}, r.Status().Update(ctx, &cap)
}

// resolve clones the skill source and stores every file it finds as a ConfigMap
// named after the capability and its content, returning the hash.
func (r *CapabilityReconciler) resolve(ctx context.Context, cap *factoryv1.AgentCapability) (string, error) {
	if cap.Spec.Skill.URL == "" {
		return "", fmt.Errorf("spec.skill.url is required")
	}
	if cap.Spec.Skill.Path == "" {
		return "", fmt.Errorf("spec.skill.path is required: the directory holding SKILL.md")
	}
	dir, err := os.MkdirTemp("", "skill-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	if err := r.Platform.cloneSource(ctx, cap.Spec.Skill, dir); err != nil {
		return "", err
	}

	root := filepath.Join(dir, cap.Spec.Skill.Path)
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", fmt.Errorf("path %q not found in %s", cap.Spec.Skill.Path, cap.Spec.Skill.URL)
	}
	if _, err := os.Stat(filepath.Join(root, "SKILL.md")); err != nil {
		// the portable form, and what every harness can be told to read
		return "", fmt.Errorf("path %q has no SKILL.md", cap.Spec.Skill.Path)
	}

	data := map[string]string{}
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// a ConfigMap key cannot contain a slash
		data[strings.ReplaceAll(rel, "/", "_")] = string(content)
		return nil
	})
	if err != nil {
		return "", err
	}

	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(h, "%s=%s\n", k, data[k])
	}
	hash := hex.EncodeToString(h.Sum(nil))[:12]

	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "factory-skill-" + cap.Name + "-" + hash, Namespace: cap.Namespace,
		Labels: map[string]string{"factory/capability": cap.Name, "factory/skill-hash": hash},
	}, Data: data}
	if err := r.Create(ctx, cm); err != nil && !apierrors.IsAlreadyExists(err) {
		return "", err
	}
	return hash, nil
}

// SetupWithManager registers the reconciler.
func (r *CapabilityReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&factoryv1.AgentCapability{}).Complete(r)
}

var _ = types.NamespacedName{}
