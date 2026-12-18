package controllers

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	factoryv1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
)

// ProjectReconciler owns the project namespace, copies platform secrets into it,
// and gives the project its place at the gateway: a credential the directory
// issues to the project alone, and a route the gateway serves it on. Two projects
// are two callers, so the gateway can refuse one and leave the other alone.
type ProjectReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Platform *clients.Platform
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
	// the gateway: the project's own credential and its own route. A failure here
	// leaves the project working — agents reach the gateway with the platform key
	// — but not separately counted, so it is reported, not fatal.
	gatewayErr := r.ensureGatewayRoute(ctx, &project)
	if gatewayErr != nil {
		project.Status.Message = gatewayErr.Error()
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
	if gatewayErr == nil {
		project.Status.Message = ""
	}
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

// ensureGatewayRoute gives the project its caller identity at the gateway: a
// client the directory issues a token to, and a route the gateway serves it on.
//
// The credential lives in the project's own namespace, so an agent reads it
// there and nowhere else carries it. The route is owned by the project: deleting
// the project deletes its caller, which is the whole point of per-project
// identity.
func (r *ProjectReconciler) ensureGatewayRoute(ctx context.Context, p *factoryv1.Project) error {
	id, err := r.Platform.Identity(ctx)
	if err != nil {
		return err
	}
	client, err := id.EnsureProjectClient(p.Name)
	if err != nil {
		return err
	}
	if err := r.ensureProjectSecret(ctx, p.Namespace, client); err != nil {
		return err
	}
	route := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "chainee-" + p.Name,
			Namespace: p.Namespace,
			Labels:    map[string]string{"factory/managed": "true", "factory/project": p.Name},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: factoryv1.GroupVersion.String(), Kind: "Project",
				Name: p.Name, UID: p.UID,
			}},
		},
		Spec: gatewayv1.HTTPRouteSpec{
			CommonRouteSpec: gatewayv1.CommonRouteSpec{
				ParentRefs: []gatewayv1.ParentReference{{
					Group:       ptr(gatewayv1.Group("gateway.networking.k8s.io")),
					Kind:        ptr(gatewayv1.Kind("Gateway")),
					Namespace:   ptr(gatewayv1.Namespace(gatewayNamespace())),
					Name:        gatewayv1.ObjectName(gatewayName()),
					SectionName: ptr(gatewayv1.SectionName("http")),
				}},
			},
			// no rules and no backend: the gateway serves the models itself, and
			// the route's job is to make this project a route the gateway can
			// attach a policy to — one project, one bucket
			Rules: []gatewayv1.HTTPRouteRule{{}},
		},
	}
	if err := r.ensureObject(ctx, route); err != nil {
		return err
	}
	return r.ensureCallerPolicy(ctx)
}

// ensureProjectSecret writes the project's gateway credential into its own
// namespace, replacing any previous copy. It also carries the provider's own
// discovery: the issuer the gateway validates, the JWKS it fetches, and the
// token endpoint the agent exchanges the credential at.
func (r *ProjectReconciler) ensureProjectSecret(ctx context.Context, project string, client *clients.ProjectClient) error {
	name := types.NamespacedName{Namespace: project, Name: gatewayCredentialSecret}
	want := map[string][]byte{
		"client_id":     []byte(client.ClientID),
		"client_secret": []byte(client.ClientSecret),
		"issuer":        []byte(client.Issuer),
		"jwks_url":      []byte(client.JWKSURL),
		"token_url":     []byte(client.TokenURL),
	}
	var existing corev1.Secret
	err := r.Get(ctx, name, &existing)
	if err == nil {
		same := len(existing.Data) == len(want)
		for k, v := range want {
			if string(existing.Data[k]) != string(v) {
				same = false
				break
			}
		}
		if same && existing.Labels["factory/gateway-credentials"] == "true" {
			return nil
		}
		existing.Data = want
		if existing.Labels == nil {
			existing.Labels = map[string]string{}
		}
		existing.Labels["factory/managed"] = "true"
		existing.Labels["factory/gateway-credentials"] = "true"
		return r.Update(ctx, &existing)
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	return r.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name.Name, Namespace: name.Namespace,
			Labels: map[string]string{"factory/managed": "true", "factory/gateway-credentials": "true"}},
		Type: corev1.SecretTypeOpaque,
		Data: want,
	})
}

// ensureCallerPolicy keeps the gateway's caller policy in step with the
// projects that exist: one JWT provider entry per issuer, each with the JWKS
// that issuer publishes. The gateway validates the project's token and the
// bucket is the client the token was issued to (`client_id`, or `azp` for a
// directory that does not emit it). Nothing here assumes a particular broker:
// the issuer and JWKS come from each project's discovery document.
func (r *ProjectReconciler) ensureCallerPolicy(ctx context.Context) error {
	var secrets corev1.SecretList
	if err := r.List(ctx, &secrets, client.MatchingLabels{"factory/gateway-credentials": "true"}); err != nil {
		return err
	}
	// one entry per issuer; a project secret without discovery adds nothing
	type provider struct {
		Issuer string
		JWKS   string
	}
	seen := map[string]bool{}
	var providers []provider
	for i := range secrets.Items {
		issuer := string(secrets.Items[i].Data["issuer"])
		jwks := string(secrets.Items[i].Data["jwks_url"])
		if issuer == "" || jwks == "" || seen[issuer] {
			continue
		}
		seen[issuer] = true
		providers = append(providers, provider{Issuer: issuer, JWKS: jwks})
	}
	if len(providers) == 0 {
		return nil
	}
	list := make([]any, 0, len(providers))
	for _, p := range providers {
		list = append(list, map[string]any{
			"issuer": p.Issuer,
			"jwks": map[string]any{
				"remote": map[string]any{
					"url":           p.JWKS,
					"cacheDuration": "5m",
				},
			},
		})
	}
	// the same caller expression labels the gateway's token metrics, so what is
	// counted is what the budget reconciler reads
	policy := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "agentgateway.dev/v1alpha1",
		"kind":       "AgentgatewayPolicy",
		"metadata": map[string]any{
			"name":      "chainee-caller",
			"namespace": gatewayNamespace(),
			"labels":    map[string]any{"factory/managed": "true"},
		},
		"spec": map[string]any{
			"targetRefs": []any{map[string]any{
				"group": "gateway.networking.k8s.io",
				"kind":  "Gateway",
				"name":  gatewayName(),
			}},
			"frontend": map[string]any{
				"metrics": map[string]any{
					"attributes": map[string]any{
						"add": []any{map[string]any{
							"name":       "chainee_project",
							"expression": `has(jwt.client_id) ? jwt.client_id : jwt.azp`,
						}},
					},
				},
			},
			"traffic": map[string]any{
				"phase": "PreRouting",
				"jwtAuthentication": map[string]any{
					"mode":      "Strict",
					"providers": list,
				},
				// the caller is the client the token was issued to: the standard
				// client_id claim, or azp for a broker that omits it
				"transformation": map[string]any{
					"request": map[string]any{
						"set": []any{map[string]any{
							"name":  "x-chainee-project",
							"value": `has(jwt.client_id) ? jwt.client_id : jwt.azp`,
						}},
					},
				},
			},
		},
	}}
	policy.SetGroupVersionKind(schema.GroupVersionKind{
		Group: "agentgateway.dev", Version: "v1alpha1", Kind: "AgentgatewayPolicy",
	})
	err := r.Create(ctx, policy)
	if err == nil {
		return nil
	}
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	var existing unstructured.Unstructured
	existing.SetGroupVersionKind(policy.GroupVersionKind())
	if err := r.Get(ctx, types.NamespacedName{Namespace: gatewayNamespace(), Name: "chainee-caller"}, &existing); err != nil {
		return err
	}
	existing.Object["spec"] = policy.Object["spec"]
	return r.Update(ctx, &existing)
}

// ensureObject creates the object, or updates the fields the platform owns when
// it already exists.
func (r *ProjectReconciler) ensureObject(ctx context.Context, obj client.Object) error {
	err := r.Create(ctx, obj)
	if err == nil {
		return nil
	}
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	existing, ok := obj.DeepCopyObject().(client.Object)
	if !ok {
		return fmt.Errorf("cannot copy %T", obj)
	}
	if err := r.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, existing); err != nil {
		return err
	}
	if route, ok := existing.(*gatewayv1.HTTPRoute); ok {
		want := obj.(*gatewayv1.HTTPRoute)
		route.Spec = want.Spec
	}
	existing.SetOwnerReferences(obj.GetOwnerReferences())
	existing.SetLabels(obj.GetLabels())
	return r.Update(ctx, existing)
}
