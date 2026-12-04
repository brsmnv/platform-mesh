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

package fixtures_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"

	apisv1alpha1 "github.com/kcp-dev/sdk/apis/apis/v1alpha1"
	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

type marketplaceObjects struct {
	schemas      []apisv1alpha1.APIResourceSchema
	exports      map[string]apisv1alpha2.APIExport
	bindings     []apisv1alpha2.APIBinding
	roles        []rbacv1.ClusterRole
	roleBindings []rbacv1.ClusterRoleBinding
}

func decodeMarketplaceManifest(t *testing.T, name string) marketplaceObjects {
	t.Helper()
	manifests, err := fixtures.MarketplaceManifests()
	require.NoError(t, err)
	require.Contains(t, manifests, name)
	objects := marketplaceObjects{exports: map[string]apisv1alpha2.APIExport{}}
	reader := yaml.NewYAMLReader(bufio.NewReader(bytes.NewReader([]byte(manifests[name]))))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return objects
		}
		require.NoError(t, err)
		raw, err := yaml.ToJSON(doc)
		require.NoError(t, err)
		var kind metav1.TypeMeta
		require.NoError(t, json.Unmarshal(raw, &kind))
		switch kind.Kind {
		case "":
		case "APIResourceSchema":
			objects.schemas = append(objects.schemas, strictly[apisv1alpha1.APIResourceSchema](t, raw))
		case "APIExport":
			export := strictly[apisv1alpha2.APIExport](t, raw)
			objects.exports[export.Name] = export
		case "APIBinding":
			objects.bindings = append(objects.bindings, strictly[apisv1alpha2.APIBinding](t, raw))
		case "ClusterRole":
			objects.roles = append(objects.roles, strictly[rbacv1.ClusterRole](t, raw))
		case "ClusterRoleBinding":
			objects.roleBindings = append(objects.roleBindings, strictly[rbacv1.ClusterRoleBinding](t, raw))
		default:
			require.FailNow(t, "a kind ApplyMarketplace does not create", "%s in %s", kind.Kind, name)
		}
	}
}

func strictly[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var obj T
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	require.NoError(t, decoder.Decode(&obj), "every field of the manifest must be a field of the kcp type: %s", raw)
	return obj
}

func TestTheMarketplaceWorkspaceManifestExportsThePolicyKindAndClaimsRBACInProviderWorkspaces(t *testing.T) {
	objects := decodeMarketplaceManifest(t, "marketplace/marketplace-workspace.yaml")

	require.Len(t, objects.schemas, 1)
	schema := objects.schemas[0]
	require.Equal(t, "MarketplacePolicy", schema.Spec.Names.Kind)
	require.Equal(t, "v261203."+schema.Spec.Names.Plural+"."+schema.Spec.Group, schema.Name, "kcp wants an APIResourceSchema named <prefix>.<plural>.<group>")
	policies := objects.exports[fixtures.PolicyExportName]
	require.Equal(t, []apisv1alpha2.ResourceSchema{{
		Group:   schema.Spec.Group,
		Name:    schema.Spec.Names.Plural,
		Schema:  schema.Name,
		Storage: apisv1alpha2.ResourceSchemaStorage{CRD: &apisv1alpha2.ResourceSchemaStorageCRD{}},
	}}, policies.Spec.Resources)
	require.Empty(t, policies.Spec.PermissionClaims, "the policy export claims nothing in an org")
	providers := objects.exports[fixtures.ProvidersExportName]
	require.Empty(t, providers.Spec.Resources, "the providers export serves no kind of its own")
	verbs := []string{"create", "get", "list", "watch", "update", "delete"}
	require.Equal(t, []apisv1alpha2.PermissionClaim{
		{GroupResource: apisv1alpha2.GroupResource{Group: "rbac.authorization.k8s.io", Resource: "clusterroles"}, Verbs: verbs},
		{GroupResource: apisv1alpha2.GroupResource{Group: "rbac.authorization.k8s.io", Resource: "clusterrolebindings"}, Verbs: verbs},
	}, providers.Spec.PermissionClaims)
}

func TestTheMarketplaceWorkspaceManifestGrantsTheServiceTheContentOfItsTwoExportsAndNothingElse(t *testing.T) {
	objects := decodeMarketplaceManifest(t, "marketplace/marketplace-workspace.yaml")
	service := []rbacv1.Subject{{Kind: "User", APIGroup: "rbac.authorization.k8s.io", Name: fixtures.MarketplaceUser}}

	require.Len(t, objects.roles, 1)
	require.Equal(t, []rbacv1.PolicyRule{
		{APIGroups: []string{"apis.kcp.io"}, Resources: []string{"apiexports/content"}, ResourceNames: []string{fixtures.PolicyExportName}, Verbs: []string{"get", "list", "watch"}},
		{APIGroups: []string{"apis.kcp.io"}, Resources: []string{"apiexports/content"}, ResourceNames: []string{fixtures.ProvidersExportName}, Verbs: []string{"create", "get", "list", "watch", "update", "delete"}},
	}, objects.roles[0].Rules, "the service reads policies and writes the claimed RBAC objects, each through one export")
	require.Len(t, objects.roleBindings, 2)
	roles := map[string]bool{}
	for _, binding := range objects.roleBindings {
		require.Equal(t, service, binding.Subjects)
		roles[binding.RoleRef.Name] = true
	}
	require.Equal(t, map[string]bool{"system:kcp:workspace:access": true, objects.roles[0].Name: true}, roles)
}

func TestTheOrgWorkspaceManifestBindsThePolicyExport(t *testing.T) {
	objects := decodeMarketplaceManifest(t, "marketplace/org-workspace.yaml")

	require.Len(t, objects.bindings, 1)
	binding := objects.bindings[0]
	require.Equal(t, fixtures.PolicyExportName, binding.Name, "ApplyMarketplace waits for the binding named after its export")
	require.Equal(t, &apisv1alpha2.ExportBindingReference{Path: fixtures.MarketplacePath, Name: fixtures.PolicyExportName}, binding.Spec.Reference.Export)
	require.Empty(t, binding.Spec.PermissionClaims)
}

func TestTheProviderWorkspaceManifestBindsTheProvidersExportAndAcceptsExactlyItsClaims(t *testing.T) {
	export := decodeMarketplaceManifest(t, "marketplace/marketplace-workspace.yaml").exports[fixtures.ProvidersExportName]
	objects := decodeMarketplaceManifest(t, "marketplace/provider-workspace.yaml")

	require.Len(t, objects.bindings, 1)
	binding := objects.bindings[0]
	require.Equal(t, fixtures.ProvidersExportName, binding.Name, "ApplyMarketplace waits for the binding named after its export")
	require.Equal(t, &apisv1alpha2.ExportBindingReference{Path: fixtures.MarketplacePath, Name: fixtures.ProvidersExportName}, binding.Spec.Reference.Export)
	require.Len(t, binding.Spec.PermissionClaims, len(export.Spec.PermissionClaims))
	for i, accepted := range binding.Spec.PermissionClaims {
		require.Equal(t, export.Spec.PermissionClaims[i], accepted.PermissionClaim, "an accepted claim must repeat the export's claim, verbs included")
		require.Equal(t, apisv1alpha2.ClaimAccepted, accepted.State)
		require.True(t, accepted.Selector.MatchAll, "the marketplace writes objects of its own naming, so the provider accepts the claim for every object")
	}
}
