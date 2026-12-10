package controllers

import (
	"context"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1 "chainee.org/chainee/api/v1"
)

// ProviderReconciler checks that a capability is reachable and configured.
type ProviderReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// Reconcile marks the provider Ready when its credentials exist and the endpoint
// answers for HTTP capabilities.
func (r *ProviderReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var prov factoryv1.Provider
	if err := r.Get(ctx, req.NamespacedName, &prov); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	prov.Status.Phase = factoryv1.PhaseReady
	prov.Status.Message = ""

	if prov.Spec.CredentialsRef != "" {
		var s corev1.Secret
		if err := r.Get(ctx, types.NamespacedName{Namespace: prov.Namespace, Name: prov.Spec.CredentialsRef}, &s); err != nil {
			prov.Status.Phase = factoryv1.PhaseError
			prov.Status.Message = "credentials secret missing: " + prov.Spec.CredentialsRef
			return ctrl.Result{}, r.Status().Update(ctx, &prov)
		}
	}
	// runtime is an image reference and docs is a git URL: neither answers a GET
	if prov.Spec.Capability != "runtime" && prov.Spec.Capability != "docs" && prov.Spec.Endpoint != "" {
		c := &http.Client{Timeout: 5 * time.Second}
		req, _ := http.NewRequest("GET", prov.Spec.Endpoint, nil)
		resp, err := c.Do(req)
		if err != nil {
			prov.Status.Phase = factoryv1.PhaseError
			prov.Status.Message = "endpoint unreachable: " + err.Error()
			return ctrl.Result{}, r.Status().Update(ctx, &prov)
		}
		resp.Body.Close()
		prov.Status.Message = "endpoint answered " + resp.Status
	}
	return ctrl.Result{}, r.Status().Update(ctx, &prov)
}

// SetupWithManager registers the reconciler.
func (r *ProviderReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&factoryv1.Provider{}).Complete(r)
}
