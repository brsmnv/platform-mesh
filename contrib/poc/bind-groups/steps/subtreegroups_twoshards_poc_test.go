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

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"

	"github.com/kcp-dev/sdk/apis/core"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func TestOnTwoShardsBobThroughTheWACAsksForHisSelfSubjectReviewAndBindsWhileAClusterRoleBindingNamesAClusterSubtreeGroup(t *testing.T) {
	session := steps.Start(t, stubOptions(2))
	spec := twoShardSpec()
	tree := buildTree(t, session, spec)
	otherOrgID := ensureOtherOrg(t, session.Admin, spec)
	accountShard := shardOf(t, session.Admin, tree.account).Name
	orgShard := shardOf(t, session.Admin, tree.org).Name
	orgsShard := shardOf(t, session.Admin, fixtures.OrgsPath).Name
	providerShard := shardOf(t, session.Admin, tree.provider).Name
	require.NotEqual(t, orgShard, accountShard, "the account %s and its parent, the org %s, must sit on different shards for this test", tree.account, tree.org)
	require.NotEqual(t, orgsShard, orgShard, "the org %s and its parent, %s, must sit on different shards for this test", tree.org, fixtures.OrgsPath)
	require.NotEqual(t, providerShard, accountShard, "the provider workspace %s and the account %s must sit on different shards for this test, so that the bind SubjectAccessReview travels from the account's shard to the provider's shard", tree.provider, tree.account)
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	orgsID := workspaceClusterID(t, session.Admin, fixtures.OrgsPath)
	root := core.RootCluster.String()
	ancestors := []string{tree.orgID, orgsID, root}

	t.Run("bob's SelfSubjectReview in his account carries the cluster-ancestors extra with the IDs of his org, root:orgs and root, parent first, the front proxy finding in its index of all shards the parent of his account and the parent of his org, each on another shard than the workspace below it", func(t *testing.T) {
		seen, err := selfSubjectReviewUntil(t, bob, tree.accountID)

		require.NoError(t, err, "bob's SelfSubjectReview in the account, which needs his workspace access")
		require.Equal(t, ancestors, extraValues(seen.Extra[binder.ClusterAncestorsExtra]), "the front proxy must put the IDs of the ancestors of bob's account %s into %s, parent first and root last: his org %s, %s and %s, although the account sits on shard %s, the org on shard %s and %s on shard %s", tree.account, binder.ClusterAncestorsExtra, tree.org, fixtures.OrgsPath, root, accountShard, orgShard, fixtures.OrgsPath, orgsShard)
	})

	tests := []struct {
		name     string
		export   string
		cluster  string
		admitted bool
	}{
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the cluster-subtree group of his org, the bind SubjectAccessReview carrying his extras from the account's shard to the provider's shard, whose RBAC gives him one cluster-subtree group for his account and for every ancestor of it",
			export:   "offer-two-shards-cluster-subtree-org",
			cluster:  tree.orgID,
			admitted: true,
		},
		{
			name:    "bob is refused by a ClusterRoleBinding naming the cluster-subtree group of the other org, the other org being no ancestor of his account, so the RBAC of the provider's shard gives him no group for it",
			export:  "offer-two-shards-cluster-subtree-other-org",
			cluster: otherOrgID,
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
