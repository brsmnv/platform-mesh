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

package marketplace_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
)

func TestPolicyFromReadsAPolicyAndTheLogicalClusterItLivesIn(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "marketplace.platform-mesh.io/v1alpha1",
		"kind":       "MarketplacePolicy",
		"metadata": map[string]any{
			"name":        "engineering",
			"annotations": map[string]any{"kcp.io/cluster": "org1"},
		},
		"spec": map[string]any{
			"subjects": []any{
				map[string]any{"cluster": "7fcba"},
				map[string]any{"cluster": "9k2mx:*"},
				map[string]any{"path": "root:orgs:acme:team:*"},
			},
			"exports": []any{
				map[string]any{"export": map[string]any{"path": "prov1", "name": "datablaps"}, "see": "allow", "bind": "allow"},
				map[string]any{"export": map[string]any{"path": "prov2", "name": "potato"}, "see": "allow"},
			},
		},
	}}

	policy, err := marketplace.PolicyFrom(obj)

	require.NoError(t, err)
	require.Equal(t, marketplace.Policy{
		Cluster: "org1",
		Name:    "engineering",
		Spec: marketplace.PolicySpec{
			Subjects: []marketplace.Subject{{Cluster: "7fcba"}, {Cluster: "9k2mx:*"}, {Path: "root:orgs:acme:team:*"}},
			Exports: []marketplace.ExportRule{
				{Export: marketplace.ExportReference{Path: "prov1", Name: "datablaps"}, See: "allow", Bind: "allow"},
				{Export: marketplace.ExportReference{Path: "prov2", Name: "potato"}, See: "allow"},
			},
		},
	}, policy)
}

func TestPolicyFromReadsAPolicyWithoutASpecAsOneThatAllowsNothing(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"name": "empty"}}}

	policy, err := marketplace.PolicyFrom(obj)

	require.NoError(t, err)
	require.Equal(t, marketplace.Policy{Name: "empty"}, policy)
}

func TestObjectIsThePolicyAsItIsCreatedAndReadsBackTheSame(t *testing.T) {
	policy := engineeringPolicy()

	obj, err := policy.Object()
	require.NoError(t, err)
	back, err := marketplace.PolicyFrom(obj)

	require.NoError(t, err)
	require.Equal(t, "marketplace.platform-mesh.io/v1alpha1", obj.GetAPIVersion())
	require.Equal(t, "MarketplacePolicy", obj.GetKind())
	require.Equal(t, policy.Name, back.Name)
	require.Equal(t, policy.Spec, back.Spec)
}
