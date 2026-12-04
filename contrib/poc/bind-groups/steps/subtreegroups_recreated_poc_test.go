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
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	"github.com/kcp-dev/sdk/apis/core"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const workspaceDeletionTimeout = 3 * time.Minute

func TestBobThroughTheWACBindsWhileAClusterRoleBindingNamesTheClusterSubtreeGroupOfHisOrgBeforeAndAfterTheOrgIsDeletedAndCreatedAgainAtTheSamePath(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	require.NoError(t, fixtures.GrantAPIBindingsToBinder(t.Context(), session.Admin, tree.account, fixtures.BinderUser), "granting apibindings and workspace access to %s in the old account %s, grants that go with the account when its org is deleted", fixtures.BinderUser, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	orgsID := workspaceClusterID(t, session.Admin, fixtures.OrgsPath)
	root := core.RootCluster.String()

	t.Run("before the org is deleted, bob in the old account is admitted by a ClusterRoleBinding naming the cluster-subtree group of the old org, kcp's RBAC giving him in the provider workspace one cluster-subtree group for his account and for every ancestor of it", func(t *testing.T) {
		subjects := []rbacv1.Subject{groupSubject(binder.ClusterSubtreeGroup(tree.orgID))}
		export := createExportGrant(t, session.Admin, tree.provider, "offer-cluster-subtree-org-before-deletion", subjects)
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

		outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

		requireBobsClusterSubtreeBindOutcomeTo(t, outcome, tree, export, subjects, true)
	})

	deleteWorkspaceUntilGone(t, session.Admin, tree.org)
	recreated := buildTree(t, session, fixtures.Spec{})
	require.NotEqual(t, tree.orgID, recreated.orgID, "the org created again at %s must be another logical cluster than the deleted one, %s, for the binds after the deletion to test a ClusterRoleBinding naming the old ID", tree.org, tree.orgID)
	require.NotEqual(t, tree.accountID, recreated.accountID, "the account created again at %s must be another logical cluster than the deleted one, %s, for the binds after the deletion to test bob in the new account", tree.account, tree.accountID)
	grantAPIBindingsToBinder(t, session.Admin, recreated.account)
	waitForScopedBinder(t, bob, recreated.accountID)
	ancestors := []string{recreated.orgID, orgsID, root}

	t.Run("bob's SelfSubjectReview in the new account carries the cluster-ancestors extra with the IDs of the new org, root:orgs and root, parent first, and not the ID of the old org", func(t *testing.T) {
		seen, err := selfSubjectReviewUntil(t, bob, recreated.accountID)

		require.NoError(t, err, "bob's SelfSubjectReview in the new account, which needs his workspace access there")
		require.NotContains(t, extraValues(seen.Extra[binder.ClusterAncestorsExtra]), tree.orgID, "the ID %s of the old org must not be among the ancestors of the new account %s: the front proxy's index drops the old org when its Workspace and LogicalCluster are deleted", tree.orgID, recreated.account)
		require.Equal(t, ancestors, extraValues(seen.Extra[binder.ClusterAncestorsExtra]), "the front proxy must put the IDs of the ancestors of the new account %s into %s, parent first and root last: the new org %s, %s and %s", recreated.account, binder.ClusterAncestorsExtra, recreated.org, fixtures.OrgsPath, root)
	})

	tests := []struct {
		name     string
		export   string
		cluster  string
		admitted bool
	}{
		{
			name:    "bob in the new account is refused by a ClusterRoleBinding naming the cluster-subtree group of the old org, the new org at the same path being another logical cluster and the old org no ancestor of the new account, so kcp's RBAC gives him no group for it",
			export:  "offer-cluster-subtree-old-org",
			cluster: tree.orgID,
		},
		{
			name:     "bob in the new account is admitted by a ClusterRoleBinding naming the cluster-subtree group of the new org, kcp's RBAC giving him in the provider workspace one cluster-subtree group for every ancestor of the new account",
			export:   "offer-cluster-subtree-new-org",
			cluster:  recreated.orgID,
			admitted: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subjects := []rbacv1.Subject{groupSubject(binder.ClusterSubtreeGroup(tc.cluster))}
			export := createExportGrant(t, session.Admin, recreated.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, recreated.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, recreated.accountID, export, tc.admitted)

			requireBobsClusterSubtreeBindOutcomeTo(t, outcome, recreated, export, subjects, tc.admitted)
		})
	}
}

func deleteWorkspaceUntilGone(t *testing.T, cfg *rest.Config, path string) {
	t.Helper()
	parent, name := logicalcluster.NewPath(path).Split()
	workspaces := clusterClient(t, cfg).Cluster(parent).TenancyV1alpha1().Workspaces()

	err := workspaces.Delete(t.Context(), name, metav1.DeleteOptions{})

	require.NoError(t, err, "deleting the Workspace %s in %s as admin", name, parent)
	require.Eventually(t, func() bool {
		_, err := workspaces.Get(t.Context(), name, metav1.GetOptions{})
		return apierrors.IsNotFound(err)
	}, workspaceDeletionTimeout, poll, "the Workspace %s in %s still exists %s after its deletion; kcp removes it only once its LogicalCluster and everything in it, the workspaces below included, are gone, and until then a Workspace of the same name cannot be created", name, parent, workspaceDeletionTimeout)
}
