package doctor

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	chaineev1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/cli/internal/platform"
)

// Runner runs checks against a platform.
type Runner struct {
	Client *platform.Client
}

// Run executes every check in dependency order.
func (r Runner) Run(ctx context.Context) []Check {
	var checks []Check
	checks = append(checks, r.cluster(ctx))
	checks = append(checks, r.crds(ctx))
	checks = append(checks, r.operator(ctx))
	if r.Client == nil {
		return checks
	}
	provs, provChecks := r.providers(ctx)
	checks = append(checks, provChecks...)
	checks = append(checks, r.templates(ctx))
	checks = append(checks, r.projects(ctx, provs))

	// A scoped identity — a person, an agent — cannot see the platform, only its
	// own project. Those checks came back skipped, which is true but useless: the
	// answer they need is whether their project is healthy, so it is asked here.
	if ns := inClusterNamespace(); ns != "" {
		checks = append(checks, r.scoped(ctx, ns)...)
	}
	return checks
}

// scoped checks one project from the point of view of something allowed to see
// only that project.
func (r Runner) scoped(ctx context.Context, ns string) []Check {
	var p chaineev1.Project
	if err := r.Client.Get(ctx, types.NamespacedName{Namespace: ns, Name: ns}, &p); err != nil {
		if forbidden(err) {
			return nil
		}
		return []Check{{Name: "project", Status: Fail, Detail: err.Error(),
			Fix: "chainee status " + ns}}
	}
	check := Check{Name: "project", Status: OK, Detail: detailf("%s ready", ns)}
	if p.Status.Phase != chaineev1.PhaseReady {
		check = Check{Name: "project", Status: Warn,
			Detail: detailf("%s is %s: %s", ns, p.Status.Phase, p.Status.Message),
			Fix:    "chainee status " + ns}
	}
	return []Check{check}
}

func (r Runner) cluster(ctx context.Context) Check {
	if r.Client == nil {
		return Check{Name: "cluster", Status: Fail, Detail: "no cluster access",
			Fix: "set KUBECONFIG, or pass --kubeconfig"}
	}
	v, err := r.Client.ServerVersion()
	if err != nil {
		return fail("cluster", err, "check that the kubeconfig points at a running cluster")
	}
	return Check{Name: "cluster", Status: OK, Detail: "kubernetes " + v}
}

func (r Runner) crds(ctx context.Context) Check {
	if r.Client == nil {
		return Check{Name: "api", Status: Skipped, Detail: "no cluster"}
	}
	n, version, err := r.Client.CRDs(ctx)
	if err != nil {
		return fail("api", err, "kubectl apply -f operator/config/crd/")
	}
	if n == 0 {
		return Check{Name: "api", Status: Fail, Detail: "factory kinds absent",
			Fix: "kubectl apply -f operator/config/crd/"}
	}
	if n < 8 {
		return Check{Name: "api", Status: Warn,
			Detail: detailf("%d of 8 kinds installed (%s)", n, version),
			Fix:    "kubectl apply -f operator/config/crd/"}
	}
	return Check{Name: "api", Status: OK, Detail: detailf("%d kinds (%s)", n, version)}
}

func (r Runner) operator(ctx context.Context) Check {
	if r.Client == nil {
		return Check{Name: "operator", Status: Skipped, Detail: "no cluster"}
	}
	ready, image, err := r.Client.Operator(ctx)
	if err != nil {
		return fail("operator", err,
			"envsubst < operator/config/deploy/operator.yaml | kubectl apply -f -")
	}
	if !ready {
		return Check{Name: "operator", Status: Fail, Detail: "deployment not ready",
			Fix: "kubectl -n " + platform.PlatformNamespace + " logs deploy/operator"}
	}
	return Check{Name: "operator", Status: OK, Detail: image}
}

// providers checks each declared capability: one reachable, ready provider.
func (r Runner) providers(ctx context.Context) (map[string]chaineev1.Provider, []Check) {
	var list chaineev1.ProviderList
	if err := r.Client.List(ctx, &list, client.InNamespace(platform.PlatformNamespace)); err != nil {
		return nil, []Check{fail("providers", err, "check permissions on providers")}
	}
	byCapability := map[string]chaineev1.Provider{}
	enabled := map[string]int{}
	var checks []Check
	for _, p := range list.Items {
		p := p
		byCapability[p.Spec.Capability] = p
		enabled[p.Spec.Capability]++
		name := "provider " + p.Name
		if p.Status.Phase != chaineev1.PhaseReady {
			checks = append(checks, Check{Name: name, Status: Warn,
				Detail: detailf("%s is %s: %s", p.Spec.Capability, or(p.Status.Phase), p.Status.Message),
				Fix:    "kubectl -n " + platform.PlatformNamespace + " describe provider " + p.Name})
			continue
		}
		detail := p.Spec.Capability + " " + p.Spec.Endpoint
		// runtime is an image reference, and the gateway is an in-cluster Service:
		// neither answers a probe from this host. Both are verified from inside —
		// the image by the session, the gateway by the operator's own check —
		// so the probe does not run for them. A provider that is not Ready is
		// already reported above, by its status.
		if p.Spec.Capability != "runtime" && p.Spec.Capability != "gateway" {
			if code, err := probe(p.Spec.Endpoint); err != nil {
				checks = append(checks, Check{Name: name, Status: Fail,
					Detail: detailf("%s unreachable: %v", p.Spec.Endpoint, err),
					Fix:    "check the endpoint and that it answers from this host"})
			} else {
				detail += detailf(" (http %d)", code)
			}
		}
		checks = append(checks, Check{Name: name, Status: OK, Detail: detail})
	}
	for _, capability := range []string{"identity", "forge", "gateway"} {
		if enabled[capability] == 0 {
			checks = append(checks, Check{Name: "provider " + capability, Status: Fail,
				Detail: "no provider of capability " + capability,
				Fix:    "apply a Provider object in " + platform.PlatformNamespace})
		}
	}
	return byCapability, checks
}

func (r Runner) templates(ctx context.Context) Check {
	var list chaineev1.TemplateList
	if err := r.Client.List(ctx, &list, client.InNamespace(platform.PlatformNamespace)); err != nil {
		return fail("templates", err, "check permissions on templates")
	}
	if len(list.Items) == 0 {
		return Check{Name: "templates", Status: Fail, Detail: "no templates",
			Fix: "apply at least one Template, or agents cannot be scheduled"}
	}
	names := make([]string, 0, len(list.Items))
	for _, t := range list.Items {
		names = append(names, t.Name)
	}
	return Check{Name: "templates", Status: OK, Detail: strings.Join(names, ", ")}
}

// projects checks that every project is Ready and every agent has a workload.
func (r Runner) projects(ctx context.Context, _ map[string]chaineev1.Provider) Check {
	var list chaineev1.ProjectList
	if err := r.Client.List(ctx, &list); err != nil {
		return fail("projects", err, "check permissions on projects")
	}
	if len(list.Items) == 0 {
		return Check{Name: "projects", Status: Skipped, Detail: "none"}
	}
	var pending []string
	for _, p := range list.Items {
		if p.Status.Phase != chaineev1.PhaseReady {
			pending = append(pending, p.Name)
		}
	}
	if len(pending) > 0 {
		return Check{Name: "projects", Status: Warn,
			Detail: detailf("%d project(s) not ready: %s", len(pending), strings.Join(pending, ", ")),
			Fix:    "chainee status"}
	}
	return Check{Name: "projects", Status: OK, Detail: detailf("%d ready", len(list.Items))}
}

func probe(url string) (int, error) {
	c := &http.Client{Timeout: 4 * time.Second}
	resp, err := c.Get(strings.TrimRight(url, "/"))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func or(p chaineev1.Phase) chaineev1.Phase {
	if p == "" {
		return chaineev1.PhasePending
	}
	return p
}

// inClusterNamespace names the namespace this process runs in, or "" outside a
// cluster.
func inClusterNamespace() string {
	b, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
