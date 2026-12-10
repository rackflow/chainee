package platform

import (
	"context"

	appsv1 "k8s.io/api/apps/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"strings"
)

// ServerVersion returns the cluster version.
func (c *Client) ServerVersion() (string, error) {
	v, err := c.discovery.ServerVersion()
	if err != nil {
		return "", err
	}
	return v.GitVersion, nil
}

// CRDs counts the installed factory kinds and reports their group version.
func (c *Client) CRDs(ctx context.Context) (int, string, error) {
	var list apiextensions.CustomResourceDefinitionList
	if err := c.List(ctx, &list); err != nil {
		return 0, "", err
	}
	n := 0
	version := ""
	// count only this platform's kinds: the cluster has many others
	for _, crd := range list.Items {
		if !strings.HasPrefix(crd.Spec.Group, "factory.chainee.org") {
			continue
		}
		for _, v := range crd.Spec.Versions {
			if v.Served {
				n++
				version = crd.Spec.Group + "/" + v.Name
			}
		}
	}
	return n, version, nil
}

// Operator reports whether the operator deployment is ready, and its image.
func (c *Client) Operator(ctx context.Context) (bool, string, error) {
	var d appsv1.Deployment
	if err := c.Get(ctx, types.NamespacedName{Namespace: PlatformNamespace, Name: "operator"}, &d); err != nil {
		// keep the error: "forbidden" and "absent" are different answers, and a
		// caller cannot tell them apart if both read as "not found"
		return false, "", err
	}
	image := ""
	if len(d.Spec.Template.Spec.Containers) > 0 {
		image = d.Spec.Template.Spec.Containers[0].Image
	}
	ready := d.Status.ReadyReplicas > 0
	return ready, image, nil
}

var _ = metav1.NamespaceAll
