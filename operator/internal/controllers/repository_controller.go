package controllers

import (
	"context"
	"fmt"
	"net/url"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
)

// RepositoryReconciler binds a forge repository to the project.
type RepositoryReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Platform *clients.Platform
}

// Reconcile ensures the repository exists and the project team has access.
func (r *RepositoryReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var repo factoryv1.Repository
	if err := r.Get(ctx, req.NamespacedName, &repo); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	project := req.Namespace
	forge, err := r.Platform.Forge(ctx)
	if err != nil {
		return r.failRepo(ctx, &repo, err)
	}
	if err := forge.EnsureOrg(project); err != nil {
		return r.failRepo(ctx, &repo, err)
	}
	teamID, err := forge.EnsureTeam(project, project+"-devs", "write")
	if err != nil {
		return r.failRepo(ctx, &repo, err)
	}
	cloneURL := repo.Spec.URL
	if cloneURL != "" && repo.Spec.CredentialsRef != "" {
		creds := readSecretData(ctx, r.Client, repo.Namespace, repo.Spec.CredentialsRef)
		user, pass, err := repoCredentials(creds)
		if err != nil {
			return r.failRepo(ctx, &repo, fmt.Errorf("credentials secret %q: %w", repo.Spec.CredentialsRef, err))
		}
		cloneURL = withCredentials(cloneURL, user, pass)
	}
	if err := forge.EnsureRepo(project, repo.Name, cloneURL); err != nil {
		return r.failRepo(ctx, &repo, err)
	}
	fullName, branch, err := forge.Repo(project, repo.Name)
	if err != nil {
		return r.failRepo(ctx, &repo, err)
	}
	permission := "write"
	if repo.Spec.Mode == "reference" {
		permission = "read"
	}
	if err := forge.GrantTeamRepo(teamID, project, repo.Name, permission); err != nil {
		return r.failRepo(ctx, &repo, err)
	}
	repo.Status.FullName = fullName
	repo.Status.DefaultBranch = branch
	// where the code came from, so a workspace can keep fetching from it: an
	// imported repository is a copy, and a copy that cannot be refreshed is a
	// dead end for whoever works in it
	repo.Status.Upstream = repo.Spec.URL
	repo.Status.Phase = factoryv1.PhaseReady
	// a repository that recovered must not keep the reason it once failed: the two
	// fields are read together, and Ready beside an error explains nothing
	repo.Status.Message = ""
	return ctrl.Result{}, r.Status().Update(ctx, &repo)
}

func (r *RepositoryReconciler) failRepo(ctx context.Context, repo *factoryv1.Repository, err error) (ctrl.Result, error) {
	repo.Status.Phase = factoryv1.PhaseError
	// without the message, a failed repository reads as "Error" with nothing in
	// the action column: the reason existed only in the operator's log
	repo.Status.Message = err.Error()
	_ = r.Status().Update(ctx, repo)
	return ctrl.Result{}, err
}

// SetupWithManager registers the reconciler.
func (r *RepositoryReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&factoryv1.Repository{}).Complete(r)
}

// withCredentials embeds a token in a clone URL so a forge can read a private
// remote once. The value is only ever passed to the forge's migration API.
func withCredentials(rawURL, user, pass string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	u.User = url.UserPassword(user, pass)
	return u.String()
}
