package controllers

import (
	"context"
	"strings"
	"time"

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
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
	if subjectPK != "" {
		// the directory knows them, so they may read their project. This is a
		// separate grant from the forge: waiting for a first sign-in there would
		// leave a project invisible to the person who just created it.
		if err := r.ensureNamespaceGrant(ctx, &m); err != nil {
			return r.state(ctx, &m, factoryv1.PhaseError, err.Error(), 0)
		}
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

// ensureNamespaceGrant lets this person use their project, and only their project.
//
// A project is a namespace, so membership is namespace access. The subject is the
// person's directory identity, bound directly: a directory group would be a second
// place to keep the same fact, and the two would drift.
//
// The role decides how much: a developer may read the namespace, a maintainer may
// change what is in it. One binding either way, so changing a role replaces the
// binding rather than adding a second one.
func (r *MemberReconciler) ensureNamespaceGrant(ctx context.Context, m *factoryv1.Member) error {
	role := "chainee-project-reader"
	if m.Spec.Role == "maintainer" {
		role = "chainee-project-maintainer"
	}
	binding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      grantName(role, m.Name),
			Namespace: m.Namespace,
			Labels:    map[string]string{"factory/member": m.Name},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: factoryv1.GroupVersion.String(), Kind: "Member",
				Name: m.Name, UID: m.UID}}},
		RoleRef: rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role},
		Subjects: []rbacv1.Subject{{
			APIGroup: rbacv1.GroupName, Kind: "User", Name: "oidc:" + m.Spec.Principal.Handle}},
	}
	// the binding the role no longer calls for is removed, or a demotion would keep
	// its powers
	for _, stale := range []string{grantName("chainee-project-reader", m.Name), grantName("chainee-project-maintainer", m.Name)} {
		if stale == binding.Name {
			continue
		}
		_ = r.Delete(ctx, &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{
			Name: stale, Namespace: m.Namespace}})
	}

	err := r.Create(ctx, binding)
	if err == nil || !apierrors.IsAlreadyExists(err) {
		return err
	}
	// already there: read it and replace the parts we own, or a changed subject
	// never lands
	var existing rbacv1.RoleBinding
	if err := r.Get(ctx, types.NamespacedName{Namespace: m.Namespace, Name: binding.Name}, &existing); err != nil {
		return err
	}
	existing.RoleRef = binding.RoleRef
	existing.Subjects = binding.Subjects
	return r.Update(ctx, &existing)
}

// grantName is one binding per member per role, so a role change replaces the
// binding instead of leaving the old one behind.
func grantName(role, member string) string {
	return "chainee-" + strings.TrimPrefix(role, "chainee-project-") + "-" + member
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
