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

func TestOfferGrantManifestsNameTheBindVerbOnTheOfferExportAndTheBinderSideGrants(t *testing.T) {
	grant, err := fixtures.LoadOfferGrant()

	require.NoError(t, err, "decoding the manifests in rbac/")
	require.Equal(t, "bind-offer", grant.BindRole.Name)
	require.Len(t, grant.BindRole.Rules, 1, "one rule carries the bind verb")
	bind := grant.BindRole.Rules[0]
	require.Equal(t, []string{"apis.kcp.io"}, bind.APIGroups)
	require.Equal(t, []string{"apiexports"}, bind.Resources)
	require.Equal(t, []string{fixtures.OfferExportName}, bind.ResourceNames, "the rule must name the export the binder asks for")
	require.Equal(t, []string{"bind"}, bind.Verbs, "the verb kcp's APIBinding admission asks for in the provider workspace, and the one kcp replicates bind grants to the cache server for")
	require.Equal(t, "bind-offer", grant.BindRoleBinding.Name)
	require.Empty(t, grant.BindRoleBinding.Subjects, "the subject is the parameter of every row and is set in Go")
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: grant.BindRole.Name}, grant.BindRoleBinding.RoleRef)
	require.Equal(t, "workspace-access-bob", grant.BinderWorkspaceAccess.Name)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "system:kcp:workspace:access"}, grant.BinderWorkspaceAccess.RoleRef, "kcp's bootstrap access role, verb access on /")
	require.Equal(t, "apibindings-bob", grant.APIBindingsRole.Name)
	require.Equal(t, []string{"create", "get", "list", "watch", "delete"}, grant.APIBindingsRole.Rules[0].Verbs)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: grant.APIBindingsRole.Name}, grant.APIBindingsRoleBinding.RoleRef)
	require.Equal(t, "account-admin-bob", grant.AccountAdmin.Name)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "cluster-admin"}, grant.AccountAdmin.RoleRef, "bob as admin of his account holds the bootstrap cluster-admin there")
	require.Empty(t, grant.AccountAdmin.Subjects)
}

func TestForUserNamesTheBinderInEveryBinderSideBindingAndNowhereElse(t *testing.T) {
	grant, err := fixtures.LoadOfferGrant()
	require.NoError(t, err)

	bob := grant.ForUser("oidc:bob@example.com")

	want := []rbacv1.Subject{{Kind: "User", APIGroup: "rbac.authorization.k8s.io", Name: "oidc:bob@example.com"}}
	require.Equal(t, want, bob.BinderWorkspaceAccess.Subjects)
	require.Equal(t, want, bob.APIBindingsRoleBinding.Subjects)
	require.Equal(t, want, bob.AccountAdmin.Subjects)
	require.Empty(t, bob.BindRoleBinding.Subjects, "the provider-side binding is a row's parameter, not the binder's")
	require.Empty(t, grant.AccountAdmin.Subjects, "the decoded grant is left as the manifests say")
}

func TestForExportGivesAnAPIExportItsOwnBindClusterRoleAndClusterRoleBindingThatAllowBindOnThatAPIExportOnly(t *testing.T) {
	grant, err := fixtures.LoadOfferGrant()
	require.NoError(t, err)
	subjects := []rbacv1.Subject{{Kind: "Group", APIGroup: "rbac.authorization.k8s.io", Name: "system:kcp:binding:path:root:orgs"}}

	own := grant.ForExport("offer-root-orgs", subjects)

	require.Equal(t, "offer-root-orgs", own.Export.Name)
	require.Empty(t, own.Export.Spec.Resources, "like offer, no resource schema")
	require.Empty(t, own.Export.Spec.PermissionClaims, "like offer, no permission claim")
	require.Nil(t, own.Export.Spec.MaximalPermissionPolicy, "like offer, only the bind check in the provider workspace decides a row")
	require.Equal(t, "bind-offer-root-orgs", own.BindRole.Name)
	require.Len(t, own.BindRole.Rules, 1, "one rule carries the bind verb")
	bind := own.BindRole.Rules[0]
	require.Equal(t, []string{"apis.kcp.io"}, bind.APIGroups)
	require.Equal(t, []string{"apiexports"}, bind.Resources)
	require.Equal(t, []string{"offer-root-orgs"}, bind.ResourceNames, "the rule must name this APIExport only, so the grant of one row never allows the bind of another")
	require.Equal(t, []string{"bind"}, bind.Verbs)
	require.Equal(t, "bind-offer-root-orgs", own.BindRoleBinding.Name)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "bind-offer-root-orgs"}, own.BindRoleBinding.RoleRef)
	require.Equal(t, subjects, own.BindRoleBinding.Subjects)
	require.Equal(t, []string{fixtures.OfferExportName}, grant.BindRole.Rules[0].ResourceNames, "the decoded grant is left as the manifests say")
	require.Equal(t, "bind-offer", grant.BindRoleBinding.RoleRef.Name, "the decoded grant is left as the manifests say")
	require.Empty(t, grant.BindRoleBinding.Subjects, "the decoded grant is left as the manifests say")
}

func TestExportReferenceNamesTheAPIExportInTheProviderWorkspace(t *testing.T) {
	ref := fixtures.ExportReference("root:poc-provider", "offer-root-orgs")

	require.Equal(t, "root:poc-provider", ref.Path)
	require.Equal(t, "offer-root-orgs", ref.Export)
}

func TestBinderUserIsTheEmailClaimUnderTheOIDCPrefix(t *testing.T) {
	require.Equal(t, "oidc:bob@example.com", fixtures.BinderUser)
	require.Equal(t, "oidc:devs", fixtures.BinderGroup)
}

func TestOfferExportServesNoResourceSchemaAndIsStillBindable(t *testing.T) {
	export := fixtures.OfferExport()

	require.Equal(t, fixtures.OfferExportName, export.Name)
	require.Empty(t, export.Spec.Resources, "an APIExport needs no schema to be the target of a bind")
	require.Empty(t, export.Spec.PermissionClaims)
	require.Nil(t, export.Spec.MaximalPermissionPolicy, "no maximal permission policy, so only the bind check in the provider workspace decides a row")
}
