package controllers

import (
	"context"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
)

// MemberReconciler binds a principal to a project.
//
// The directory is used for authentication only: it answers "does this human
// exist". Membership is decided here, by the Member object, and materialised as
// forge team membership. Nothing has to be created or maintained by hand in the
// identity provider.
type MemberReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Platform *clients.Platform
}

// Reconcile validates the principal in the directory, then grants forge access.
func (r *MemberReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var m factoryv1.Member
	if err := r.Get(ctx, req.NamespacedName, &m); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	project := req.Namespace
	handle := m.Spec.Principal.Handle
	id, err := r.Platform.Identity(ctx)
	if err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}
	subjectPK, err := id.User(handle)
	if err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}
	if subjectPK == "" {
		// the directory is authoritative: a human is created there, not here
		return r.state(ctx, &m, factoryv1.PhasePending,
			"unknown principal in the directory: create "+handle+" in the identity provider", time.Minute)
	}

	forge, err := r.Platform.Forge(ctx)
	if err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}
	if err := forge.EnsureOrg(project); err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}
	teamID, err := forge.EnsureTeam(project, project+"-devs", "write")
	if err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}
	// the forge login may differ from the local part: two people can share a
	// local part across domains, and a forge has one namespace
	forgeUsers, err := forge.Users(ctx)
	if err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}
	username := clients.UsernameFor(handle, func(name string) (string, bool) {
		email, ok := forgeUsers[name]
		return email, ok
	})

	exists, err := forge.UserExists(username)
	if err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}
	if !exists {
		// the account is created by the forge on the first SSO login
		return r.state(ctx, &m, factoryv1.PhasePending,
			"awaiting first single-sign-on login by "+username, 30*time.Second)
	}
	if err := forge.AddTeamMember(teamID, username); err != nil {
		return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
	}

	m.Status.SubjectIDs = map[string]string{"identity": subjectPK, "forge": username}
	return r.state(ctx, &m, factoryv1.PhaseReady, "", 0)
}

func (r *MemberReconciler) state(ctx context.Context, m *factoryv1.Member, phase factoryv1.Phase,
	message string, requeue time.Duration) (ctrl.Result, error) {
	m.Status.Phase = phase
	m.Status.Message = message
	if err := r.Status().Update(ctx, m); err != nil {
		return ctrl.Result{}, err
	}
	if phase == factoryv1.PhaseError {
		return ctrl.Result{}, nil
	}
	return ctrl.Result{RequeueAfter: requeue}, nil
}

// SetupWithManager registers the reconciler.
func (r *MemberReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&factoryv1.Member{}).Complete(r)
}
