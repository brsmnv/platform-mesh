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
	"testing"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

func TestBinderGrantManifestsGiveWorkspaceAccessAndTheAPIBindingsVerbs(t *testing.T) {
	grant, err := fixtures.LoadBinderGrant()

	require.NoError(t, err, "decoding the manifests in rbac/")
	require.Equal(t, "workspace-access-bob", grant.WorkspaceAccess.Name)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "system:kcp:workspace:access"}, grant.WorkspaceAccess.RoleRef, "kcp's bootstrap access role, verb access on /")
	require.Empty(t, grant.WorkspaceAccess.Subjects, "the binder is named in Go")
	require.Equal(t, "apibindings-bob", grant.APIBindingsRole.Name)
	require.Len(t, grant.APIBindingsRole.Rules, 1)
	require.Equal(t, []string{"apis.kcp.io"}, grant.APIBindingsRole.Rules[0].APIGroups)
	require.Equal(t, []string{"apibindings"}, grant.APIBindingsRole.Rules[0].Resources)
	require.Equal(t, []string{"create", "get", "list", "watch", "delete"}, grant.APIBindingsRole.Rules[0].Verbs)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: grant.APIBindingsRole.Name}, grant.APIBindingsRoleBinding.RoleRef)
	require.Empty(t, grant.APIBindingsRoleBinding.Subjects, "the binder is named in Go")
}

func TestForUserNamesTheBinderInBothBindingsAndLeavesTheDecodedGrantAsTheManifestsSay(t *testing.T) {
	grant, err := fixtures.LoadBinderGrant()
	require.NoError(t, err)

	bob := grant.ForUser("oidc:bob@example.com")

	want := []rbacv1.Subject{{Kind: "User", APIGroup: "rbac.authorization.k8s.io", Name: "oidc:bob@example.com"}}
	require.Equal(t, want, bob.WorkspaceAccess.Subjects)
	require.Equal(t, want, bob.APIBindingsRoleBinding.Subjects)
	require.Empty(t, grant.WorkspaceAccess.Subjects, "the decoded grant is left as the manifests say")
	require.Empty(t, grant.APIBindingsRoleBinding.Subjects, "the decoded grant is left as the manifests say")
}

func TestBinderUserIsTheEmailClaimUnderTheOIDCPrefix(t *testing.T) {
	require.Equal(t, "oidc:bob@example.com", fixtures.BinderUser)
}
