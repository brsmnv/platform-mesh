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
	"slices"
	"testing"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func TestBobBindsWhatAMarketplacePolicyNamingAccountsByClusterIDAllows(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	service := startMarketplace(t, session, tree)
	export := ensureExport(t, session.Admin, tree.provider, "offer-by-cluster-id")
	policy := bindPolicy("engineering", tree, export, marketplace.Subject{Cluster: tree.accountID})
	grant := grantNameOf(policy)
	var later, laterID string
	flow := t
	deletePolicyOnCleanup(flow, session.Admin, tree.org, policy.Name)

	ok := t.Run("a MarketplacePolicy naming bob's account by cluster ID becomes a ClusterRoleBinding naming the cluster group of that account, and bob's bind from the account is admitted", func(t *testing.T) {
		createPolicy(t, session.Admin, tree.org, policy)
		subjects := waitForGrant(t, session.Admin, service, tree.provider, grant, binder.ClusterGroup(tree.accountID))
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

		outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

		requireBindOutcomeTo(t, outcome, export, subjects, true)
	})
	if !ok {
		return
	}

	ok = t.Run("from an account created after the policy bob's bind is refused, the policy naming the first account only", func(t *testing.T) {
		later, laterID = createAccount(t, session.Admin, tree.org, "later")
		bobArrivesIn(t, flow, session, bob, later, laterID)
		subjects := waitForGrant(t, session.Admin, service, tree.provider, grant, binder.ClusterGroup(tree.accountID))

		outcome := createAPIBindingUntil(t, bob, laterID, export, false)

		requireBindOutcomeTo(t, outcome, export, subjects, false)
	})
	if !ok {
		return
	}

	ok = t.Run("after the org admin adds the later account's cluster ID to the policy the ClusterRoleBinding names both cluster groups, and bob's bind from the later account is admitted", func(t *testing.T) {
		policy.Spec.Subjects = append(policy.Spec.Subjects, marketplace.Subject{Cluster: laterID})
		updatePolicy(t, session.Admin, tree.org, policy)
		groups := []string{binder.ClusterGroup(tree.accountID), binder.ClusterGroup(laterID)}
		slices.Sort(groups)
		subjects := waitForGrant(t, session.Admin, service, tree.provider, grant, groups...)
		deleteAPIBindingOnCleanup(t, session.Admin, laterID, export.Export)

		outcome := createAPIBindingUntil(t, bob, laterID, export, true)

		requireBindOutcomeTo(t, outcome, export, subjects, true)
	})
	if !ok {
		return
	}

	t.Run("after the org admin deletes the policy the ClusterRole and the ClusterRoleBinding are gone, and bob's bind from his account is refused", func(t *testing.T) {
		deleteAPIBindingAndWait(t, session.Admin, tree.accountID, export.Export)
		deletePolicy(t, session.Admin, tree.org, policy.Name)
		waitForNoGrant(t, session.Admin, service, tree.provider, grant)

		outcome := createAPIBindingUntil(t, bob, tree.accountID, export, false)

		requireBindOutcomeTo(t, outcome, export, nil, false)
	})
}
