package controllers

import (
	"context"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	factoryv1 "chainee.org/chainee/api/v1"
)

// BudgetReconciler says whether a budget is a declaration the platform understands.
//
// It does not enforce anything. Enforcement belongs to the gateway: it is the only
// place that sees the tokens being spent, and there is no gateway in the cluster
// yet. A budget that reports Ready while nothing counts its consumption is honest
// only if it says so, which is why every Ready budget does.
type BudgetReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// Reconcile validates the spec and records the period it applies to.
func (r *BudgetReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var budget factoryv1.Budget
	if err := r.Get(ctx, req.NamespacedName, &budget); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// the owner is the namespace: a project is a namespace, so there is nothing to
	// look up and nothing to keep in step
	budget.Spec.Owner = budget.Namespace
	budget.Status.PeriodStart = weekStart(time.Now()).Format(time.RFC3339)

	switch {
	case budget.Spec.Amount != nil && *budget.Spec.Amount < 0:
		budget.Status.Phase = factoryv1.PhaseError
		budget.Status.Message = "amount cannot be negative"
	case budget.Spec.Amount != nil && *budget.Spec.Amount == 0:
		budget.Status.Phase = factoryv1.PhaseReady
		budget.Status.Message = "zero tokens a week: this project may not use models"
	default:
		budget.Status.Phase = factoryv1.PhaseReady
		budget.Status.Message = "declared only: nothing measures or enforces this until the gateway is installed"
	}

	// written only when it differs, or the update wakes this reconciler and it writes
	// again, forever
	return ctrl.Result{}, r.Status().Update(ctx, &budget)
}

// weekStart is the most recent Monday at midnight, UTC. Weeks start on Monday
// because the people using this do; the boundary is a choice and it is made once,
// here.
func weekStart(t time.Time) time.Time {
	t = t.UTC()
	day := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -day)
}

// SetupWithManager registers the reconciler.
//
// Only spec changes matter: this reconciler writes status, and a status write that
// woke it would make it write again, forever.
func (r *BudgetReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1.Budget{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Complete(r)
}
