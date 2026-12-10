package clients

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1 "chainee.org/chainee/api/v1"
)

// PlatformNamespace holds provider admin credentials and the org-level objects.
const PlatformNamespace = "factory-system"

// Platform resolves a capability into a live client, via Provider objects.
type Platform struct {
	Kube client.Client
}

// provider returns the Provider for a capability.
func (p *Platform) provider(ctx context.Context, capability string) (*factoryv1.Provider, error) {
	var list factoryv1.ProviderList
	if err := p.Kube.List(ctx, &list, client.InNamespace(PlatformNamespace)); err != nil {
		return nil, err
	}
	for i := range list.Items {
		if list.Items[i].Spec.Capability == capability {
			return &list.Items[i], nil
		}
	}
	return nil, fmt.Errorf("no provider for capability %q in %s", capability, PlatformNamespace)
}

func (p *Platform) secret(ctx context.Context, name string) (map[string]string, error) {
	var s corev1.Secret
	if err := p.Kube.Get(ctx, types.NamespacedName{Namespace: PlatformNamespace, Name: name}, &s); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(s.Data))
	for k, v := range s.Data {
		out[k] = string(v)
	}
	return out, nil
}

// Identity returns the directory client.
func (p *Platform) Identity(ctx context.Context) (*Identity, error) {
	prov, err := p.provider(ctx, "identity")
	if err != nil {
		return nil, err
	}
	creds, err := p.secret(ctx, prov.Spec.CredentialsRef)
	if err != nil {
		return nil, err
	}
	return NewIdentity(prov.Spec.Endpoint, creds["token"]), nil
}

// Forge returns the forge client.
func (p *Platform) Forge(ctx context.Context) (*Forge, error) {
	prov, err := p.provider(ctx, "forge")
	if err != nil {
		return nil, err
	}
	creds, err := p.secret(ctx, prov.Spec.CredentialsRef)
	if err != nil {
		return nil, err
	}
	return NewForge(prov.Spec.Endpoint, creds["user"], creds["password"]), nil
}

// Messaging returns the chat client. The server name is derived from the
// provider endpoint's host unless a credential supplies one.
func (p *Platform) Messaging(ctx context.Context) (*Messaging, error) {
	prov, err := p.provider(ctx, "messaging")
	if err != nil {
		return nil, err
	}
	creds, err := p.secret(ctx, prov.Spec.CredentialsRef)
	if err != nil {
		return nil, err
	}
	server := creds["server"]
	if server == "" {
		return nil, fmt.Errorf("messaging provider %q: credentials need a server name", prov.Name)
	}
	return NewMessaging(prov.Spec.Endpoint, creds["token"], server), nil
}

// RuntimeImage returns the image and command for a runtime provider.
func (p *Platform) RuntimeImage(ctx context.Context, name string) (string, error) {
	var prov factoryv1.Provider
	if err := p.Kube.Get(ctx, types.NamespacedName{Namespace: PlatformNamespace, Name: name}, &prov); err != nil {
		return "", err
	}
	return prov.Spec.Endpoint, nil
}

// ForgeAdmin returns the forge admin username and password, so the operator
// never resets its own credentials while reconciling a member.
func (p *Platform) ForgeAdmin(ctx context.Context) (string, string, error) {
	prov, err := p.provider(ctx, "forge")
	if err != nil {
		return "", "", err
	}
	creds, err := p.secret(ctx, prov.Spec.CredentialsRef)
	if err != nil {
		return "", "", err
	}
	return creds["user"], creds["password"], nil
}

// Docs returns the documentation source: where the platform's own explanation
// lives, and the credentials to read it. A platform that can answer questions
// about itself must ship the answers, not rely on a model's guesses.
func (p *Platform) Docs(ctx context.Context) (string, string, string, error) {
	prov, err := p.provider(ctx, "docs")
	if err != nil {
		return "", "", "", err
	}
	if prov.Spec.CredentialsRef == "" {
		return prov.Spec.Endpoint, "", "", nil
	}
	creds, err := p.secret(ctx, prov.Spec.CredentialsRef)
	if err != nil {
		return "", "", "", err
	}
	return prov.Spec.Endpoint, creds["user"], creds["password"], nil
}

// ForgeCreds returns the forge base URL and admin credentials, used to fetch
// spec repositories over HTTP when SSH is not available.
func (p *Platform) ForgeCreds(ctx context.Context) (string, string, string, error) {
	prov, err := p.provider(ctx, "forge")
	if err != nil {
		return "", "", "", err
	}
	creds, err := p.secret(ctx, prov.Spec.CredentialsRef)
	if err != nil {
		return "", "", "", err
	}
	return prov.Spec.Endpoint, creds["user"], creds["password"], nil
}
