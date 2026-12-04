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
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

func TestSelfImpersonationGrantLetsTheBinderImpersonateOnlyHisNameHisGroupAndTheWarrantExtra(t *testing.T) {
	grant, err := fixtures.LoadSelfImpersonationGrant()

	require.NoError(t, err, "decoding the self-impersonation manifests in rbac/")
	want := []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"users"}, ResourceNames: []string{fixtures.BinderUser}, Verbs: []string{"impersonate"}},
		{APIGroups: []string{""}, Resources: []string{"groups"}, ResourceNames: []string{fixtures.BinderGroup}, Verbs: []string{"impersonate"}},
		{APIGroups: []string{"authentication.k8s.io"}, Resources: []string{"userextras/" + binder.WarrantExtra}, Verbs: []string{"impersonate"}},
	}
	require.Equal(t, want, grant.Role.Rules, "legacy impersonation checks core users and groups by name and authentication.k8s.io userextras/<key>")
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: grant.Role.Name}, grant.Binding.RoleRef)
	require.Empty(t, grant.Binding.Subjects, "the subject is set in Go")
}

const exampleExtra = "example.io/extra"

func TestSelfImpersonationGrantWithAnExtraAlsoLetsTheBinderImpersonateThatExtra(t *testing.T) {
	grant, err := fixtures.LoadSelfImpersonationGrant()
	require.NoError(t, err, "decoding the self-impersonation manifests in rbac/")
	loaded := grant.Role.DeepCopy()

	got := grant.WithExtras(exampleExtra)

	want := append(slices.Clone(loaded.Rules), rbacv1.PolicyRule{APIGroups: []string{"authentication.k8s.io"}, Resources: []string{"userextras/" + exampleExtra}, Verbs: []string{"impersonate"}})
	require.Equal(t, want, got.Role.Rules, "legacy impersonation checks authentication.k8s.io userextras/<key> for every extra the binder sends")
	require.Equal(t, loaded.Name, got.Role.Name, "the same ClusterRole, so RevokeSelfImpersonationFromBinder removes it")
	require.Equal(t, grant.Binding, got.Binding)
	require.Equal(t, loaded, grant.Role, "the loaded grant must stay as decoded")
}
