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
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const (
	stockSection = "Stock kcp"
	forkSection  = "kcp with the change"
	admittedCell = "201, Bound"
)

func TestBobBindsWhatAMarketplacePolicyNamingHisOrgAndEverythingBelowItAllows(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	service := startMarketplace(t, session, tree)
	export := ensureExport(t, session.Admin, tree.provider, "offer")
	policy := bindPolicy("engineering", tree, export, marketplace.Subject{Cluster: tree.orgID + marketplace.SubtreeSuffix})
	grant := grantNameOf(policy)
	deletePolicyOnCleanup(t, session.Admin, tree.org, policy.Name)
	createPolicy(t, session.Admin, tree.org, policy)
	subjects := waitForGrant(t, session.Admin, service, tree.provider, grant, binder.ClusterSubtreeGroup(tree.orgID))
	page := recordScenario(t, tree, policy, export, grant, subjects)

	t.Run("bob's bind from his account is admitted, the ClusterRoleBinding naming the cluster-subtree group of his org", func(t *testing.T) {
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

		outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

		page.add(fmt.Sprintf("his account `%s`", tree.account), outcome)
		requireBindOutcomeTo(t, outcome, export, subjects, true)
	})

	t.Run("bob's bind from an account created after the policy is admitted, the org admin changing nothing", func(t *testing.T) {
		later, laterID := createAccount(t, session.Admin, tree.org, "later")
		bobArrivesIn(t, t, session, bob, later, laterID)
		deleteAPIBindingOnCleanup(t, session.Admin, laterID, export.Export)

		outcome := createAPIBindingUntil(t, bob, laterID, export, true)

		page.add(fmt.Sprintf("`%s`, an account created after the policy", later), outcome)
		requireBindOutcomeTo(t, outcome, export, subjects, true)
	})
}

type scenarioPage struct {
	binds [][]string
}

func (p *scenarioPage) add(from string, outcome bindOutcome) {
	p.binds = append(p.binds, []string{from, admittedCell, answerCell(outcome)})
}

func recordScenario(t *testing.T, tree bindTree, policy marketplace.Policy, export tenancyv1alpha1.APIExportReference, grant string, subjects []rbacv1.Subject) *scenarioPage {
	t.Helper()
	page := &scenarioPage{}
	title := stockSection
	if steps.ForkBuild() {
		title = forkSection
	}
	t.Cleanup(func() {
		body := strings.Join([]string{
			"Build: " + steps.KcpSource(),
			"",
			fmt.Sprintf("- The org admin created the MarketplacePolicy `%s` in `%s`: subjects %s, `bind: allow` for the APIExport `%s` in `%s`.", policy.Name, tree.org, subjectsOfPolicyCell(policy.Spec.Subjects), export.Export, tree.provider),
			fmt.Sprintf("- The marketplace wrote into `%s`: %s.", tree.provider, grantCell(grant, subjects)),
			"",
			steps.MarkdownTable([]string{"bob creates an APIBinding in", "expected", "kcp answered"}, page.binds),
		}, "\n")
		path, err := steps.RecordScenario(title, body)
		if err != nil {
			t.Errorf("recording %q: %v", title, err)
			return
		}
		t.Logf("recorded %q in %s", title, path)
	})
	return page
}

func answerCell(outcome bindOutcome) string {
	if outcome.err != nil {
		return fmt.Sprintf("%d, %s", outcome.status, outcome.message)
	}
	return fmt.Sprintf("%d, %s", outcome.status, outcome.phase)
}

func subjectsOfPolicyCell(subjects []marketplace.Subject) string {
	parts := make([]string, 0, len(subjects))
	for _, subject := range subjects {
		if subject.Path != "" {
			parts = append(parts, fmt.Sprintf("`path: %q`", subject.Path))
			continue
		}
		parts = append(parts, fmt.Sprintf("`cluster: %q`", subject.Cluster))
	}
	return strings.Join(parts, ", ")
}
