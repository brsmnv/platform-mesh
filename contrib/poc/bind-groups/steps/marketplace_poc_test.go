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
	"fmt"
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
	bob, identity := wacBinder(t, session, tree)
	service := startMarketplace(t, session, tree)
	export := ensureExport(t, session.Admin, tree.provider, "offer-by-cluster-id")
	policy := bindPolicy("engineering", tree, export, marketplace.Subject{Cluster: tree.accountID})
	grant := grantNameOf(policy)
	var later, laterID string
	flow := t
	deletePolicyOnCleanup(flow, session.Admin, tree.org, policy.Name)

	sink := &rowSink{}
	recordSection(t, "The marketplace flow on what stock kcp offers: a MarketplacePolicy names accounts by cluster ID",
		fmt.Sprintf("An org admin writes a MarketplacePolicy in the org: its subjects may bind the APIExports it lists. The marketplace service reads the policy through the virtual workspace of its own APIExport and writes a ClusterRole and a ClusterRoleBinding into the provider workspace, through a second APIExport of its own that the provider workspace binds with permission claims on those two kinds. kcp then decides bob's bind as always: APIBinding admission asks the provider workspace whether he may `bind` the APIExport, and RBAC there answers. The marketplace decides no bind and runs no webhook. A subject `cluster: <ID>` names one workspace, and the marketplace turns it into the group `%s`, which stock kcp gives a requester that logs in to that workspace. bob is the real JWT through the WAC `%s` on the `%s` type. The rows are one flow and run in order: the policy names bob's account; an account is created afterwards and bob binds from it; the org admin adds that account to the policy; the org admin deletes the policy. These rows are expected to answer the same on every build. What they show is the cost on stock kcp: a policy has to name every account, so every new account needs the policy changed.", binder.ClusterGroup("<ID>"), wacName, fixtures.TypeAccount),
		marketplacePreconditions(tree, service, identity), marketplaceHeader, sink)

	ok := t.Run("a MarketplacePolicy naming bob's account by cluster ID becomes a ClusterRoleBinding naming the cluster group of that account, and bob's bind from the account is admitted", func(t *testing.T) {
		createPolicy(t, session.Admin, tree.org, policy)
		subjects := waitForGrant(t, session.Admin, service, tree.provider, grant, binder.ClusterGroup(tree.accountID))
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

		outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

		sink.add(t.Name(), subjectsOfPolicyCell(policy.Spec.Subjects), grantCell(grant, subjects), cell(tree.account), expectedCell(true), fmt.Sprint(outcome.status), cell(outcome.message), cell(outcome.phase), afterCell(outcome.after, outcome.held))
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

		sink.add(t.Name(), subjectsOfPolicyCell(policy.Spec.Subjects), grantCell(grant, subjects), cell(later), expectedCell(false), fmt.Sprint(outcome.status), cell(outcome.message), cell(outcome.phase), afterCell(outcome.after, outcome.held))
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

		sink.add(t.Name(), subjectsOfPolicyCell(policy.Spec.Subjects), grantCell(grant, subjects), cell(later), expectedCell(true), fmt.Sprint(outcome.status), cell(outcome.message), cell(outcome.phase), afterCell(outcome.after, outcome.held))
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

		sink.add(t.Name(), "(policy deleted)", noGrant, cell(tree.account), expectedCell(false), fmt.Sprint(outcome.status), cell(outcome.message), cell(outcome.phase), afterCell(outcome.after, outcome.held))
		requireBindOutcomeTo(t, outcome, export, nil, false)
	})
}

func TestBobBindsWhatAMarketplacePolicyNamingHisOrgAndEverythingBelowItAllows(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob, identity := wacBinder(t, session, tree)
	service := startMarketplace(t, session, tree)

	sink := &rowSink{}
	recordSection(t, "The marketplace flow for an org and everything below it: one subject in the MarketplacePolicy, and an account created afterwards",
		fmt.Sprintf("The flow is the one of the section above: the org admin writes a MarketplacePolicy, the marketplace service writes a ClusterRole and a ClusterRoleBinding into the provider workspace, kcp's APIBinding admission and RBAC decide bob's bind. Here the policy names bob's org and everything below it in one subject, in the two notations a MarketplacePolicy has for that: `cluster: \"<org ID>%s\"` and `path: \"<org path>%s\"`. The marketplace can only grant to a group kcp gives the requester. Stock kcp has no group that stands for a workspace and everything below it, so on this branch the marketplace has nothing to name for either notation: it writes the ClusterRoleBinding with no subject, and bob is refused. To allow an org on stock kcp, something has to follow the workspace tree and name every account, as in the section above. Each row has its own APIExport and its own policy. In each row bob binds from his account, then an account is created in the org and bob binds from that one, with the policy untouched. bob is the real JWT through the WAC `%s` on the `%s` type.", marketplace.SubtreeSuffix, marketplace.SubtreeSuffix, wacName, fixtures.TypeAccount),
		marketplacePreconditions(tree, service, identity), marketplaceHeader, sink)

	tests := []struct {
		name     string
		export   string
		later    string
		subject  marketplace.Subject
		groups   []string
		admitted bool
	}{
		{
			name:    "a subject naming bob's org and everything below it by cluster ID gives bob nothing, stock kcp having no group for it",
			export:  "offer-org-by-cluster-id",
			later:   "later-by-cluster-id",
			subject: marketplace.Subject{Cluster: tree.orgID + marketplace.SubtreeSuffix},
		},
		{
			name:    "a subject naming bob's org and everything below it by path gives bob nothing, stock kcp having no group for it",
			export:  "offer-org-by-path",
			later:   "later-by-path",
			subject: marketplace.Subject{Path: tree.org + marketplace.SubtreeSuffix},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			export := ensureExport(t, session.Admin, tree.provider, tc.export)
			policy := bindPolicy(tc.export, tree, export, tc.subject)
			grant := grantNameOf(policy)
			deletePolicyOnCleanup(t, session.Admin, tree.org, policy.Name)
			createPolicy(t, session.Admin, tree.org, policy)
			subjects := waitForGrant(t, session.Admin, service, tree.provider, grant, tc.groups...)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, tree.accountID, export, tc.admitted)

			sink.add(t.Name(), subjectsOfPolicyCell(policy.Spec.Subjects), grantCell(grant, subjects), cell(tree.account), expectedCell(tc.admitted), fmt.Sprint(outcome.status), cell(outcome.message), cell(outcome.phase), afterCell(outcome.after, outcome.held))
			requireBindOutcomeTo(t, outcome, export, subjects, tc.admitted)

			later, laterID := createAccount(t, session.Admin, tree.org, tc.later)
			bobArrivesIn(t, t, session, bob, later, laterID)
			deleteAPIBindingOnCleanup(t, session.Admin, laterID, export.Export)

			fromLater := createAPIBindingUntil(t, bob, laterID, export, tc.admitted)

			sink.add(t.Name()+", from an account created after the policy", subjectsOfPolicyCell(policy.Spec.Subjects), grantCell(grant, subjects), cell(later), expectedCell(tc.admitted), fmt.Sprint(fromLater.status), cell(fromLater.message), cell(fromLater.phase), afterCell(fromLater.after, fromLater.held))
			requireBindOutcomeTo(t, fromLater, export, subjects, tc.admitted)
		})
	}
}
