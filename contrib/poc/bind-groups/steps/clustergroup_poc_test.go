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
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"

	"github.com/kcp-dev/logicalcluster/v3"

	"github.com/kcp-dev/sdk/apis/core"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func TestBobThroughTheWACBindsWhileAClusterRoleBindingNamesAClusterGroup(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob, identity := wacBinder(t, session, tree)
	otherOrg := logicalcluster.NewPath(fixtures.OrgsPath).Join(otherOrgName).String()
	root := core.RootCluster.String()

	sink := &rowSink{}
	recordSection(t, "What kcp offers without a change: a cluster group admits bob for his own workspace only",
		fmt.Sprintf("kcp gives a user outside its scope one group `%s` for each logical cluster its scope names. bob is the real JWT through the WAC `%s` on the `%s` type, so the front proxy forwards him scoped to his account, and in the provider workspace he holds that group for his account and for no workspace above it. A provider that wants to allow an org and everything below it therefore needs one subject per workspace. %s These rows are expected to answer the same on every build.", binder.ClusterGroup("<ID>"), wacName, fixtures.TypeAccount, ownExportSentence("bob", "one cluster group")),
		append(ownExportPreconditions(tree, identity), []string{"another org", fmt.Sprintf("`%s`, cluster `%s`", otherOrg, tree.otherOrgID)}),
		[]string{"row", "APIExport", "ClusterRoleBinding subjects in the provider workspace", "expected", "status", "kcp's message", "phase", "after"}, sink)

	tests := []struct {
		name     string
		export   string
		cluster  string
		admitted bool
	}{
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the cluster group of his own account, the workspace his scope names",
			export:   "offer-own-account",
			cluster:  tree.accountID,
			admitted: true,
		},
		{
			name:    "bob is refused by a ClusterRoleBinding naming the cluster group of his org, his scope naming his account only",
			export:  "offer-org",
			cluster: tree.orgID,
		},
		{
			name:    "bob is refused by a ClusterRoleBinding naming the cluster group of the other org",
			export:  "offer-other-org",
			cluster: tree.otherOrgID,
		},
		{
			name:    "bob is refused by a ClusterRoleBinding naming the cluster group of root, his scope naming his account only",
			export:  "offer-root",
			cluster: root,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subjects := []rbacv1.Subject{groupSubject(binder.ClusterGroup(tc.cluster))}
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, tree.accountID, export, tc.admitted)

			sink.add(t.Name(), cell(export.Export), subjectsCell(subjects), expectedCell(tc.admitted), fmt.Sprint(outcome.status), cell(outcome.message), cell(outcome.phase), afterCell(outcome.after, outcome.held))
			requireBindOutcomeTo(t, outcome, export, subjects, tc.admitted)
		})
	}
}
