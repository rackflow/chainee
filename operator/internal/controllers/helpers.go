package controllers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"strings"

	"chainee.org/chainee/api/v1"
	corev1 "k8s.io/api/core/v1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"golang.org/x/crypto/ssh"
)

func pemEncoded(b *pem.Block) []byte { return pem.EncodeToMemory(b) }

func resourceQuantity(s string) resource.Quantity { return resource.MustParse(s) }

func provider() string {
	if v := os.Getenv("FACTORY_PROVIDER"); v != "" {
		return v
	}
	return "nanogpt"
}

func model() string {
	if v := os.Getenv("FACTORY_MODEL"); v != "" {
		return v
	}
	return "minimax/minimax-latest"
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = randRead(b)
	return hexEncode(b)
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

var _ = ssh.MarshalAuthorizedKey

// revisionHash identifies a resolved agent: behaviour, execution, specs, image.
func revisionHash(tpl v1.TemplateSpec, harness v1.HarnessSpec, specHash, image string, extra ...string) string {
	h := sha256.New()
	fmt.Fprintf(h, "model=%s\nprompt=%s\n", tpl.Model, tpl.Prompt)
	for _, s := range tpl.Specs {
		fmt.Fprintf(h, "spec=%s=%s@%s\n", s.Layer, s.URL, s.Ref)
	}
	fmt.Fprintf(h, "runtime=%s\nimage=%s\nspecs=%s\n", harness.Runtime, image, specHash)
	if harness.Resources != nil {
		fmt.Fprintf(h, "limits=%+v\n", *harness.Resources)
	}
	// anything else that shapes the workload: skill content, and the identity of
	// the entrypoint script itself, so a change to the script replaces the pod
	for _, e := range extra {
		fmt.Fprintf(h, "extra=%s\n", e)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// harnessResources converts the harness limits into a container spec.
func harnessResources(harness v1.HarnessSpec) corev1.ResourceRequirements {
	r := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resourceQuantity("250m"),
			corev1.ResourceMemory: resourceQuantity("512Mi"),
		},
		Limits: corev1.ResourceList{corev1.ResourceMemory: resourceQuantity("4Gi")},
	}
	if l := harness.Resources; l != nil {
		if l.CPURequest != "" {
			r.Requests[corev1.ResourceCPU] = resourceQuantity(l.CPURequest)
		}
		if l.MemoryRequest != "" {
			r.Requests[corev1.ResourceMemory] = resourceQuantity(l.MemoryRequest)
		}
		if l.MemoryLimit != "" {
			r.Limits[corev1.ResourceMemory] = resourceQuantity(l.MemoryLimit)
		}
	}
	return r
}

// harnessStorage is the workspace size. A shell needs room for repositories; a
// chat agent stores a conversation and a crypto store, which is kilobytes.
func harnessStorage(harness v1.HarnessSpec) string {
	if harness.Resources != nil && harness.Resources.Storage != "" {
		return harness.Resources.Storage
	}
	if harness.Session == "chat" {
		return "1Gi"
	}
	return "5Gi"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// readSecretData returns the decoded values of a secret, or nil.
func readSecretData(ctx context.Context, c client.Client, ns, name string) map[string]string {
	var s corev1.Secret
	if err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, &s); err != nil {
		return nil
	}
	out := make(map[string]string, len(s.Data))
	for k, v := range s.Data {
		out[k] = string(v)
	}
	return out
}

// mergeSecret adds keys to an existing secret, creating it when absent.
func mergeSecret(ctx context.Context, c client.Client, ns, name string, values map[string]string) error {
	var s corev1.Secret
	err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, &s)
	if apierrors.IsNotFound(err) {
		s = corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Type: corev1.SecretTypeOpaque, Data: map[string][]byte{}}
	} else if err != nil {
		return err
	}
	if s.Data == nil {
		s.Data = map[string][]byte{}
	}
	for k, v := range values {
		s.Data[k] = []byte(v)
	}
	if s.ResourceVersion == "" {
		return c.Create(ctx, &s)
	}
	return c.Update(ctx, &s)
}

// repoCredentials reads the username and password a Repository uses for its
// source, from a Secret that may hold a token instead of a password.
//
// A token is the common case for a forge: one opaque string that identifies the
// account. Git accepts it as the password with any username, and as the username
// with no password; the password form is the one every host understands, so a
// token lands there and the username defaults to a placeholder when the Secret
// does not name one.
func repoCredentials(creds map[string]string) (user, pass string, err error) {
	token := creds["token"]
	if token != "" {
		user = creds["username"]
		if user == "" {
			user = "x" // any non-empty name; the token identifies the account
		}
		return user, token, nil
	}
	user, pass = creds["username"], creds["password"]
	if user == "" || pass == "" {
		return "", "", fmt.Errorf("needs a token, or a username and password")
	}
	return user, pass, nil
}

// gatewayBase is the address the agent's model provider points at: the
// gateway's in-cluster Service. An agent reaches the provider through the
// gateway and never directly — that is the whole point of the gateway.
func gatewayBase() string {
	if v := os.Getenv("FACTORY_GATEWAY_BASE"); v != "" {
		return v
	}
	return "http://chainee-gateway.agentgateway-system.svc.cluster.local"
}

// gatewayModel is the model name the agent asks the gateway for: the prefixed
// name the gateway's catalogue serves. The gateway strips the prefix and
// forwards the rest to the provider, so the agent never needs to know the
// provider's own model id.
func gatewayModel(m string) string {
	if strings.HasPrefix(m, "nanogpt/") {
		return m
	}
	return "nanogpt/" + m
}

// gatewayName is the Gateway the platform routes through. It is one object, in
// agentgateway-system, installed by the chart and committed by the platform: the
// per-project routes point their parentRefs at it.
func gatewayName() string {
	if v := os.Getenv("FACTORY_GATEWAY_NAME"); v != "" {
		return v
	}
	return "chainee-gateway"
}

// gatewayNamespace is the namespace the Gateway lives in.
func gatewayNamespace() string {
	if v := os.Getenv("FACTORY_GATEWAY_NAMESPACE"); v != "" {
		return v
	}
	return "agentgateway-system"
}

// gatewayCredentialSecret is the secret a project's gateway credential lives in,
// in the project's own namespace.
const gatewayCredentialSecret = "chainee-gateway-credentials"

// gatewayTokenURL is where an agent exchanges its project credential for the
// token the gateway validates. It is the token endpoint the directory announces
// in its discovery document, copied into the project secret by the project
// reconciler; no host is named here.
func gatewayTokenURL(secret map[string]string) string {
	if v := os.Getenv("FACTORY_GATEWAY_TOKEN_URL"); v != "" {
		return v
	}
	return secret["token_url"]
}
