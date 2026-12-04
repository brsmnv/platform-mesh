//go:build poc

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

package steps_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	"github.com/kcp-dev/sdk/apis/core"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func TestBobThroughTheWACAsksForHisSelfSubjectReviewAndBindsWhileAClusterRoleBindingNamesAClusterSubtreeGroup(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	spec := fixtures.Spec{}
	tree := buildTree(t, session, spec)
	otherOrgID := ensureOtherOrg(t, session.Admin, spec)
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	orgsID := workspaceClusterID(t, session.Admin, fixtures.OrgsPath)
	root := core.RootCluster.String()
	ancestors := []string{tree.orgID, orgsID, root}

	t.Run("bob's SelfSubjectReview in his account carries the cluster-ancestors extra with the IDs of his org, root:orgs and root, parent first, the front proxy adding the ancestors of his account", func(t *testing.T) {
		seen, err := selfSubjectReviewUntil(t, bob, tree.accountID)

		require.NoError(t, err, "bob's SelfSubjectReview in the account, which needs his workspace access")
		require.Equal(t, ancestors, extraValues(seen.Extra[binder.ClusterAncestorsExtra]), "the front proxy must put the IDs of the ancestors of bob's account %s into %s, parent first and root last: his org %s, %s and %s", tree.account, binder.ClusterAncestorsExtra, tree.org, fixtures.OrgsPath, root)
	})

	tests := []struct {
		name     string
		export   string
		cluster  string
		admitted bool
	}{
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the cluster-subtree group of his org, kcp's RBAC giving him in the provider workspace one cluster-subtree group for his account and for every ancestor of it",
			export:   "offer-cluster-subtree-org",
			cluster:  tree.orgID,
			admitted: true,
		},
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the cluster-subtree group of his own account, kcp's RBAC giving him in the provider workspace the cluster-subtree group of the logical cluster his scope names",
			export:   "offer-cluster-subtree-own-account",
			cluster:  tree.accountID,
			admitted: true,
		},
		{
			name:    "bob is refused by a ClusterRoleBinding naming the cluster-subtree group of the other org, the other org being no ancestor of his account, so kcp's RBAC gives him no group for it",
			export:  "offer-cluster-subtree-other-org",
			cluster: otherOrgID,
		},
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the cluster-subtree group of root, root being the last ancestor of his account, so such a ClusterRoleBinding admits every user below root who logs in through a WorkspaceAuthenticationConfiguration",
			export:   "offer-cluster-subtree-root",
			cluster:  root,
			admitted: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subjects := []rbacv1.Subject{groupSubject(binder.ClusterSubtreeGroup(tc.cluster))}
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, tree.accountID, export, tc.admitted)

			requireBobsClusterSubtreeBindOutcomeTo(t, outcome, tree, export, subjects, tc.admitted)
		})
	}
}

func TestBobThroughTheWACInAnAccountNestedInAnAccountAsksForHisSelfSubjectReviewAndBindsWhileAClusterRoleBindingNamesTheClusterSubtreeGroupOfAnAncestor(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{TreePath: logicalcluster.NewPath(fixtures.DefaultTreePath).Join(belowAccountName).String()})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	parent, _ := logicalcluster.NewPath(tree.account).Parent()
	parentAccount := parent.String()
	parentAccountID := workspaceClusterID(t, session.Admin, parentAccount)
	orgsID := workspaceClusterID(t, session.Admin, fixtures.OrgsPath)
	root := core.RootCluster.String()
	ancestors := []string{parentAccountID, tree.orgID, orgsID, root}

	t.Run("bob's SelfSubjectReview in his nested account carries the cluster-ancestors extra with the IDs of the account his account is nested in, his org, root:orgs and root, parent first, the front proxy adding the ancestors of his account", func(t *testing.T) {
		seen, err := selfSubjectReviewUntil(t, bob, tree.accountID)

		require.NoError(t, err, "bob's SelfSubjectReview in the nested account, which needs his workspace access")
		require.Equal(t, ancestors, extraValues(seen.Extra[binder.ClusterAncestorsExtra]), "the front proxy must put the IDs of the ancestors of bob's nested account %s into %s, parent first and root last: the account %s, his org %s, %s and %s", tree.account, binder.ClusterAncestorsExtra, parentAccount, tree.org, fixtures.OrgsPath, root)
	})

	tests := []struct {
		name    string
		export  string
		cluster string
	}{
		{
			name:    "bob, with no grant in the account his account is nested in, is admitted by a ClusterRoleBinding naming the cluster-subtree group of that account, kcp's RBAC giving him in the provider workspace one cluster-subtree group for every ancestor of his account",
			export:  "offer-cluster-subtree-parent-account",
			cluster: parentAccountID,
		},
		{
			name:    "bob, with no grant in his org, is admitted by a ClusterRoleBinding naming the cluster-subtree group of his org, two levels above his account, kcp's RBAC giving him in the provider workspace one cluster-subtree group for every ancestor of his account",
			export:  "offer-cluster-subtree-org-of-nested-account",
			cluster: tree.orgID,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subjects := []rbacv1.Subject{groupSubject(binder.ClusterSubtreeGroup(tc.cluster))}
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

			requireBobsClusterSubtreeBindOutcomeTo(t, outcome, tree, export, subjects, true)
		})
	}
}

func requireBobsClusterSubtreeBindOutcomeTo(t *testing.T, outcome bindOutcome, tree bindTree, export tenancyv1alpha1.APIExportReference, subjects []rbacv1.Subject, admitted bool) {
	t.Helper()
	if !admitted {
		requireRefusedBindTo(t, outcome, export)
		return
	}
	require.NoError(t, outcome.err, "bob in %s must be admitted to bind %s by a ClusterRoleBinding naming %s, a group kcp's RBAC gives him in the provider workspace for his account or one of its ancestors, got status %d: %s", tree.account, exportPathOf(export), subjectsCell(subjects), outcome.status, outcome.message)
	require.Equal(t, http.StatusCreated, outcome.status, "the admitted bind answers 201")
	require.Equal(t, string(apisv1alpha2.APIBindingPhaseBound), outcome.phase, "the admitted APIBinding must reach Bound")
}

func workspaceClusterID(t *testing.T, cfg *rest.Config, path string) string {
	t.Helper()
	parent, name := logicalcluster.NewPath(path).Split()
	ws, err := clusterClient(t, cfg).Cluster(parent).TenancyV1alpha1().Workspaces().Get(t.Context(), name, metav1.GetOptions{})
	require.NoError(t, err, "reading the Workspace %s in %s as admin", name, parent)
	return ws.Spec.Cluster
}
