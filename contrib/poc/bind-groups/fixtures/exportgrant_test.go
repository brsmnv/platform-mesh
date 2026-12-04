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

func TestAnExportGrantGivesAnAPIExportItsOwnBindClusterRoleAndClusterRoleBindingThatAllowBindOnThatAPIExportOnly(t *testing.T) {
	subjects := []rbacv1.Subject{{Kind: "Group", APIGroup: "rbac.authorization.k8s.io", Name: "system:cluster:acc"}}

	own, err := fixtures.LoadExportGrant("offer-own-account", subjects)

	require.NoError(t, err, "decoding the manifests in rbac/")
	require.Equal(t, "offer-own-account", own.Export.Name)
	require.Empty(t, own.Export.Spec.Resources, "no resource schema")
	require.Empty(t, own.Export.Spec.PermissionClaims, "no permission claim")
	require.Nil(t, own.Export.Spec.MaximalPermissionPolicy, "only the bind check in the provider workspace decides a bind")
	require.Equal(t, "bind-offer-own-account", own.BindRole.Name)
	require.Len(t, own.BindRole.Rules, 1, "one rule carries the bind verb")
	bind := own.BindRole.Rules[0]
	require.Equal(t, []string{"apis.kcp.io"}, bind.APIGroups)
	require.Equal(t, []string{"apiexports"}, bind.Resources)
	require.Equal(t, []string{"offer-own-account"}, bind.ResourceNames, "the rule must name this APIExport only, so the grant of one case never allows the bind of another")
	require.Equal(t, []string{"bind"}, bind.Verbs, "the verb kcp's APIBinding admission asks for in the provider workspace")
	require.Equal(t, "bind-offer-own-account", own.BindRoleBinding.Name)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "bind-offer-own-account"}, own.BindRoleBinding.RoleRef)
	require.Equal(t, subjects, own.BindRoleBinding.Subjects)
}
