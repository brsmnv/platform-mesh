/*
Copyright The Platform Mesh Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package marketplace

import (
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/kcp-dev/logicalcluster/v3"
)

const (
	APIGroup = "marketplace.platform-mesh.io"
	Version  = "v1alpha1"
	Kind     = "MarketplacePolicy"
	Resource = "marketplacepolicies"

	// Allow is the only value of see and bind. A policy adds and never takes away.
	Allow = "allow"
)

// PolicyGVR addresses MarketplacePolicy through the dynamic client.
var PolicyGVR = schema.GroupVersionResource{Group: APIGroup, Version: Version, Resource: Resource}

// Policy is a MarketplacePolicy: who (Subjects) may do what with which APIExports (Exports).
type Policy struct {
	// Cluster is the logical cluster of the workspace that holds the policy, an org.
	Cluster string
	Name    string
	Spec    PolicySpec
}

type PolicySpec struct {
	Subjects []Subject    `json:"subjects"`
	Exports  []ExportRule `json:"exports"`
}

// Subject names workspaces in one of three notations:
//
//	cluster: "7fcba"                one workspace, by logical cluster ID
//	cluster: "9k2mx:*"              a workspace and everything below it, by logical cluster ID
//	path: "root:orgs:acme:team:*"   a workspace and everything below it, by path
type Subject struct {
	Cluster string `json:"cluster,omitempty"`
	Path    string `json:"path,omitempty"`
}

// ExportRule is what the policy allows its subjects for one APIExport.
type ExportRule struct {
	Export ExportReference `json:"export"`
	See    string          `json:"see,omitempty"`
	Bind   string          `json:"bind,omitempty"`
}

// ExportReference names an APIExport by the logical cluster ID of the provider workspace and
// its name.
type ExportReference struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// PolicyFrom reads a MarketplacePolicy as an export virtual workspace returns it, with the
// logical cluster it lives in on the kcp.io/cluster annotation.
func PolicyFrom(obj *unstructured.Unstructured) (Policy, error) {
	policy := Policy{Cluster: obj.GetAnnotations()[logicalcluster.AnnotationKey], Name: obj.GetName()}
	spec, found, err := unstructured.NestedMap(obj.Object, "spec")
	if err != nil {
		return Policy{}, fmt.Errorf("reading spec of MarketplacePolicy %s: %w", obj.GetName(), err)
	}
	if !found {
		return policy, nil
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &policy.Spec); err != nil {
		return Policy{}, fmt.Errorf("decoding spec of MarketplacePolicy %s: %w", obj.GetName(), err)
	}
	return policy, nil
}

// Object is the policy as an org admin creates it.
func (p Policy) Object() (*unstructured.Unstructured, error) {
	spec, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&p.Spec)
	if err != nil {
		return nil, fmt.Errorf("encoding spec of MarketplacePolicy %s: %w", p.Name, err)
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": APIGroup + "/" + Version,
		"kind":       Kind,
		"metadata":   map[string]any{"name": p.Name},
		"spec":       spec,
	}}, nil
}
