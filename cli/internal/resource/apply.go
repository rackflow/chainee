// Package resource applies and deletes platform objects from declarative
// documents.
//
// It is the only place that writes: commands parse, this package talks to the
// API, and nothing here knows about presentation.
package resource

import (
	"context"
	"fmt"
	"io"
	"reflect"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"chainee.org/chainee/cli/internal/platform"
)

// Result reports one object and what happened to it.
type Result struct {
	Kind      string `json:"kind" yaml:"kind"`
	Name      string `json:"name" yaml:"name"`
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Action    string `json:"action" yaml:"action"` // created | configured | unchanged | deleted
	Message   string `json:"message,omitempty" yaml:"message,omitempty"`
}

// Applier writes objects from a stream of YAML documents.
type Applier struct {
	Client    *platform.Client
	Namespace string // applied when a document has none
}

// Apply reads documents and creates or updates each one.
func (a Applier) Apply(ctx context.Context, r io.Reader) ([]Result, error) {
	docs, err := decode(r)
	if err != nil {
		return nil, err
	}
	var out []Result
	for _, obj := range docs {
		if err := a.resolveNamespace(ctx, obj); err != nil {
			return out, err
		}
		action, err := a.applyOne(ctx, obj)
		if err != nil {
			return out, fmt.Errorf("%s %s: %w", obj.GetKind(), obj.GetName(), err)
		}
		out = append(out, Result{Kind: obj.GetKind(), Name: obj.GetName(),
			Namespace: obj.GetNamespace(), Action: action})
	}
	return out, nil
}

// resolveNamespace fills in the namespace for namespaced kinds and refuses an
// empty one with an actionable message.
func (a Applier) resolveNamespace(ctx context.Context, obj *unstructured.Unstructured) error {
	if obj.GetNamespace() == "" && a.Namespace != "" {
		obj.SetNamespace(a.Namespace)
	}
	namespaced, err := a.Client.IsNamespaced(obj.GroupVersionKind())
	if err != nil {
		return fmt.Errorf("%s %s: unknown kind: %w", obj.GetKind(), obj.GetName(), err)
	}
	if namespaced && obj.GetNamespace() == "" {
		return fmt.Errorf("%s %s has no namespace: set metadata.namespace or pass --namespace",
			obj.GetKind(), obj.GetName())
	}
	return nil
}

func (a Applier) applyOne(ctx context.Context, obj *unstructured.Unstructured) (string, error) {
	existing := &unstructured.Unstructured{}
	existing.SetGroupVersionKind(obj.GroupVersionKind())
	err := a.Client.Get(ctx, client.ObjectKeyFromObject(obj), existing)
	switch {
	case apierrors.IsNotFound(err):
		if err := a.Client.Create(ctx, obj); err != nil {
			return "", err
		}
		return "created", nil
	case err != nil:
		return "", err
	}
	obj.SetResourceVersion(existing.GetResourceVersion())
	if err := a.Client.Update(ctx, obj); err != nil {
		return "", err
	}
	return "configured", nil
}

// ApplyObjects creates or updates typed platform objects.
func (a Applier) ApplyObjects(ctx context.Context, objs ...client.Object) ([]Result, error) {
	var out []Result
	for _, o := range objs {
		u, err := toUnstructured(o)
		if err != nil {
			return out, err
		}
		action, err := a.applyOne(ctx, u)
		if err != nil {
			return out, fmt.Errorf("%s %s: %w", o.GetObjectKind().GroupVersionKind().Kind, o.GetName(), err)
		}
		out = append(out, Result{Kind: kindOf(o), Name: o.GetName(),
			Namespace: o.GetNamespace(), Action: action})
	}
	return out, nil
}

func toUnstructured(o client.Object) (*unstructured.Unstructured, error) {
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(o)
	if err != nil {
		return nil, err
	}
	u := &unstructured.Unstructured{Object: m}
	return u, nil
}

func kindOf(o client.Object) string {
	if k := o.GetObjectKind().GroupVersionKind().Kind; k != "" {
		return k
	}
	return reflect.TypeOf(o).Elem().Name()
}

// Deleter removes objects from a stream of YAML documents.
type Deleter struct {
	Client    *platform.Client
	Namespace string
}

// Delete reads documents and deletes each one, ignoring objects that are gone.
func (d Deleter) Delete(ctx context.Context, r io.Reader) ([]Result, error) {
	docs, err := decode(r)
	if err != nil {
		return nil, err
	}
	var out []Result
	for _, obj := range docs {
		if obj.GetNamespace() == "" && d.Namespace != "" {
			obj.SetNamespace(d.Namespace)
		}
		namespaced, err := d.Client.IsNamespaced(obj.GroupVersionKind())
		if err != nil {
			return out, fmt.Errorf("%s %s: unknown kind: %w", obj.GetKind(), obj.GetName(), err)
		}
		if namespaced && obj.GetNamespace() == "" {
			return out, fmt.Errorf("%s %s has no namespace: set metadata.namespace or pass --namespace",
				obj.GetKind(), obj.GetName())
		}
		err = d.Client.Delete(ctx, obj)
		action := "deleted"
		if apierrors.IsNotFound(err) {
			action = "absent"
		} else if err != nil {
			return out, fmt.Errorf("%s %s: %w", obj.GetKind(), obj.GetName(), err)
		}
		out = append(out, Result{Kind: obj.GetKind(), Name: obj.GetName(),
			Namespace: obj.GetNamespace(), Action: action})
	}
	return out, nil
}

func decode(r io.Reader) ([]*unstructured.Unstructured, error) {
	dec := k8syaml.NewYAMLOrJSONDecoder(r, 4096)
	var out []*unstructured.Unstructured
	for {
		obj := &unstructured.Unstructured{}
		if err := dec.Decode(&obj.Object); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("decode document: %w", err)
		}
		if len(obj.Object) == 0 {
			continue
		}
		if obj.GetAPIVersion() == "" || obj.GetKind() == "" {
			return nil, fmt.Errorf("document without apiVersion or kind")
		}
		out = append(out, obj)
	}
	return out, nil
}

// DeleteObjects removes typed platform objects, reporting absent ones instead of
// failing.
func (d Deleter) DeleteObjects(ctx context.Context, objs ...client.Object) ([]Result, error) {
	var out []Result
	for _, o := range objs {
		err := d.Client.Delete(ctx, o)
		action := "deleted"
		if apierrors.IsNotFound(err) {
			action = "absent"
		} else if err != nil {
			return out, err
		}
		out = append(out, Result{Kind: kindOf(o), Name: o.GetName(),
			Namespace: o.GetNamespace(), Action: action})
	}
	return out, nil
}
