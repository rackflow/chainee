package controllers

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
)

// ProjectReconciler owns the project namespace, copies platform secrets into it
// and reports readiness.
type ProjectReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// Reconcile ensures namespace and derived prerequisites.
func (r *ProjectReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var project factoryv1.Project
	if err := r.Get(ctx, req.NamespacedName, &project); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	project.Status.Phase = factoryv1.PhasePending

	if err := r.ensureNamespace(ctx, &project); err != nil {
		project.Status.Message = err.Error()
		project.Status.Phase = factoryv1.PhaseError
		return ctrl.Result{}, r.Status().Update(ctx, &project)
	}
	if err := r.copySecret(ctx, "factory-pi-auth", req.Namespace); err != nil {
		project.Status.Message = err.Error()
		project.Status.Phase = factoryv1.PhaseError
		return ctrl.Result{}, r.Status().Update(ctx, &project)
	}

	var members factoryv1.MemberList
	if err := r.List(ctx, &members, client.InNamespace(req.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	if len(members.Items) == 0 {
		project.Status.Message = "no members yet"
		return ctrl.Result{}, r.Status().Update(ctx, &project)
	}
	project.Status.Phase = factoryv1.PhaseReady
	project.Status.Message = ""
	return ctrl.Result{}, r.Status().Update(ctx, &project)
}

func (r *ProjectReconciler) ensureNamespace(ctx context.Context, p *factoryv1.Project) error {
	var ns corev1.Namespace
	err := r.Get(ctx, types.NamespacedName{Name: p.Namespace}, &ns)
	if err == nil {
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	ns = corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name:   p.Namespace,
		Labels: map[string]string{"factory/team": p.Spec.Team, "factory/managed": "true"},
	}}
	return r.Create(ctx, &ns)
}

func (r *ProjectReconciler) copySecret(ctx context.Context, name, dstNamespace string) error {
	var src corev1.Secret
	if err := r.Get(ctx, types.NamespacedName{Namespace: clients.PlatformNamespace, Name: name}, &src); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	var dst corev1.Secret
	err := r.Get(ctx, types.NamespacedName{Namespace: dstNamespace, Name: name}, &dst)
	if err == nil {
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	cp := corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: dstNamespace,
			Labels: map[string]string{"factory/managed": "true"}},
		Type: corev1.SecretTypeOpaque,
		Data: src.Data,
	}
	return r.Create(ctx, &cp)
}

// SetupWithManager registers the reconciler.
func (r *ProjectReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&factoryv1.Project{}).Complete(r)
}
