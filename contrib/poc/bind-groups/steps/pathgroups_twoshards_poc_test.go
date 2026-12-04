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

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func TestOnTwoShardsBobThroughTheWACBindsWhileAClusterRoleBindingNamesThePathGroupOfHisOrg(t *testing.T) {
	session := steps.Start(t, stubOptions(2))
	tree := buildTree(t, session, twoShardSpec())
	providerShard := shardOf(t, session.Admin, tree.provider)
	accountShard := shardOf(t, session.Admin, tree.account)
	require.NotEqual(t, providerShard.Name, accountShard.Name, "the provider workspace %s must sit on a different shard than the account %s for this measurement, so that the bind SubjectAccessReview sent on the account's shard is decided with the RBAC of a workspace on another shard", tree.provider, tree.account)
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	subjects := []rbacv1.Subject{groupSubject(binder.PathGroup(tree.org))}

	t.Run("bob is admitted by a ClusterRoleBinding naming the path group of his org in a provider workspace on another shard, APIBinding admission on the account's shard checking the bind permission a second time for a user holding the path groups of his account", func(t *testing.T) {
		export := createExportGrant(t, session.Admin, tree.provider, "offer-org-across-shards", subjects)
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

		outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

		requireBindOutcomeTo(t, outcome, export, subjects, true)
	})
}
