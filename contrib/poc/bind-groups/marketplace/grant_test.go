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

	rbacv1 "k8s.io/api/rbac/v1"

	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
)

func engineeringPolicy() marketplace.Policy {
	return marketplace.Policy{
		Cluster: "org1",
		Name:    "engineering",
		Spec: marketplace.PolicySpec{
			Subjects: []marketplace.Subject{{Cluster: "acc2"}, {Cluster: "acc1"}, {Cluster: "acc1"}, {Path: "root:orgs:acme"}},
			Exports: []marketplace.ExportRule{
				{Export: marketplace.ExportReference{Path: "prov1", Name: "datablaps"}, See: marketplace.Allow, Bind: marketplace.Allow},
				{Export: marketplace.ExportReference{Path: "prov2", Name: "potato"}, See: marketplace.Allow},
			},
		},
	}
}

func TestGrantsAreOnePerExportThePolicyAllowsTheBindOf(t *testing.T) {
	grants := marketplace.Grants(engineeringPolicy())

	require.Equal(t, []marketplace.Grant{{
		ProviderCluster: "prov1",
		Export:          "datablaps",
		PolicyCluster:   "org1",
		Policy:          "engineering",
		Groups:          []string{"system:cluster:acc1", "system:cluster:acc2"},
	}}, grants, "the export with see only gets no grant, a subject without a group is left out, and the groups are sorted without repeats")
}

func TestGrantsOfAPolicyWhoseSubjectsHaveNoGroupNameNoGroup(t *testing.T) {
	policy := engineeringPolicy()
	policy.Spec.Subjects = []marketplace.Subject{{Path: "root:orgs:acme"}}

	grants := marketplace.Grants(policy)

	require.Len(t, grants, 1)
	require.Empty(t, grants[0].Groups)
}

func TestAGrantIsAClusterRoleForTheBindOfOneExportAndAClusterRoleBindingToTheGroups(t *testing.T) {
	grant := marketplace.Grants(engineeringPolicy())[0]
	labels := map[string]string{
		marketplace.PolicyClusterLabel: "org1",
		marketplace.PolicyLabel:        "engineering",
		marketplace.ExportLabel:        "datablaps",
	}

	role := grant.ClusterRole()
	binding := grant.ClusterRoleBinding()

	require.Equal(t, "marketplace:org1:engineering:datablaps", role.Name)
	require.Equal(t, labels, role.Labels)
	require.Equal(t, []rbacv1.PolicyRule{{APIGroups: []string{"apis.kcp.io"}, Resources: []string{"apiexports"}, ResourceNames: []string{"datablaps"}, Verbs: []string{"bind"}}}, role.Rules)
	require.Equal(t, role.Name, binding.Name)
	require.Equal(t, labels, binding.Labels)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: role.Name}, binding.RoleRef)
	require.Equal(t, []rbacv1.Subject{
		{Kind: "Group", APIGroup: "rbac.authorization.k8s.io", Name: "system:cluster:acc1"},
		{Kind: "Group", APIGroup: "rbac.authorization.k8s.io", Name: "system:cluster:acc2"},
	}, binding.Subjects)
}

func TestGrantFromReadsBackTheGrantAClusterRoleBindingWasWrittenFor(t *testing.T) {
	grant := marketplace.Grants(engineeringPolicy())[0]

	got := marketplace.GrantFrom("prov1", grant.ClusterRoleBinding())

	require.Equal(t, grant, got)
}
