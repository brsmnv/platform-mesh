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

	rbacv1 "k8s.io/api/rbac/v1"

	"github.com/kcp-dev/logicalcluster/v3"

	"github.com/kcp-dev/sdk/apis/core"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func TestBobThroughTheWACBindsWhileAClusterRoleBindingNamesAPathGroup(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	spec := fixtures.Spec{}
	tree := buildTree(t, session, spec)
	ensureOtherOrg(t, session.Admin, spec)
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	otherOrg := logicalcluster.NewPath(fixtures.OrgsPath).Join(otherOrgName).String()
	orgWithoutLastCharacter := tree.org[:len(tree.org)-1]
	belowAccount := logicalcluster.NewPath(tree.account).Join(belowAccountName).String()
	root := core.RootCluster.Path().String()

	tests := []struct {
		name     string
		export   string
		path     string
		admitted bool
	}{
		{
			name:   "bob is refused by a ClusterRoleBinding naming the path group of the other org, a path that is not a prefix of his account's path",
			export: "offer-other-org",
			path:   otherOrg,
		},
		{
			name:   "bob is refused by a ClusterRoleBinding naming the path group of his org's path without its last character, a string prefix of his account's path but not one of its path prefixes",
			export: "offer-org-string-prefix",
			path:   orgWithoutLastCharacter,
		},
		{
			name:   "bob is refused by a ClusterRoleBinding naming the path group of a workspace below his account that does not exist, a path longer than his own",
			export: "offer-below-account",
			path:   belowAccount,
		},
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the path group of his org, APIBinding admission checking the bind permission a second time for a user holding the path groups of his account",
			export:   "offer-org",
			path:     tree.org,
			admitted: true,
		},
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the path group of root:orgs, APIBinding admission checking the bind permission a second time for a user holding the path groups of his account",
			export:   "offer-root-orgs",
			path:     fixtures.OrgsPath,
			admitted: true,
		},
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the path group of his own account, APIBinding admission checking the bind permission a second time for a user holding the path groups of his account",
			export:   "offer-own-account",
			path:     tree.account,
			admitted: true,
		},
		{
			name:     "bob is admitted by a ClusterRoleBinding naming the path group of root, APIBinding admission checking the bind permission a second time for a user holding the path groups of his account",
			export:   "offer-root",
			path:     root,
			admitted: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subjects := []rbacv1.Subject{groupSubject(binder.PathGroup(tc.path))}
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, tree.accountID, export, tc.admitted)

			requireBindOutcomeTo(t, outcome, export, subjects, tc.admitted)
		})
	}
}

func TestBobThroughTheWACInAnAccountNestedInAnAccountBindsWhileAClusterRoleBindingNamesAPathGroup(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{TreePath: logicalcluster.NewPath(fixtures.DefaultTreePath).Join(belowAccountName).String()})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	parent, _ := logicalcluster.NewPath(tree.account).Parent()
	parentAccount := parent.String()

	tests := []struct {
		name   string
		export string
		path   string
	}{
		{
			name:   "bob is admitted by a ClusterRoleBinding naming the path group of the account his account is nested in, APIBinding admission checking the bind permission a second time for a user holding the path groups of his account",
			export: "offer-parent-account",
			path:   parentAccount,
		},
		{
			name:   "bob is admitted by a ClusterRoleBinding naming the path group of his org, two levels above his account, APIBinding admission checking the bind permission a second time for a user holding the path groups of his account",
			export: "offer-org",
			path:   tree.org,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subjects := []rbacv1.Subject{groupSubject(binder.PathGroup(tc.path))}
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

			requireBindOutcomeTo(t, outcome, export, subjects, true)
		})
	}
}
