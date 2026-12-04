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

	"github.com/kcp-dev/logicalcluster/v3"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const initializerGroup = "system:kcp:initializer:poc"

func TestABinderWithoutAScopeExtraAssertsAPathGroupInItsOwnClientCertificate(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	spec := fixtures.Spec{}
	tree := buildTree(t, session, spec)
	ensureOtherOrg(t, session.Admin, spec)
	grantAPIBindingsToUser(t, session.Admin, tree.account, certificateBinder)
	otherOrg := logicalcluster.NewPath(fixtures.OrgsPath).Join(otherOrgName).String()

	tests := []struct {
		name   string
		export string
		group  string
	}{
		{
			name:   "a certificate asserting system:kcp:initializer:poc is refused by a ClusterRoleBinding naming that group, the front proxy dropping the group",
			export: "offer-initializer-group",
			group:  initializerGroup,
		},
		{
			name:   "a certificate asserting the path group of the other org is refused by a ClusterRoleBinding naming that group, the front proxy dropping the group",
			export: "offer-path-group-in-certificate",
			group:  binder.PathGroup(otherOrg),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bob, err := harness.UserConfig(session.Admin, session.WorkDir, certificateBinder, tc.group)
			require.NoError(t, err, "minting bob's client certificate with organization %s", tc.group)
			seen, err := selfSubjectReviewUntil(t, bob, tree.accountID)
			require.NoError(t, err, "bob's SelfSubjectReview in the account, which needs his workspace access")
			require.NotContains(t, seen.Groups, tc.group, "the front proxy must drop the group %s of bob's client certificate before the request reaches the shard, a group under a reserved prefix", tc.group)
			subjects := []rbacv1.Subject{groupSubject(tc.group)}
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

			outcome := createAPIBindingUntil(t, bob, tree.accountID, export, false)

			requireRefusedBindTo(t, outcome, export)
		})
	}
}

func TestBobThroughTheWACSendsAWarrantCarryingAPathGroupByImpersonatingHimself(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	spec := fixtures.Spec{}
	tree := buildTree(t, session, spec)
	ensureOtherOrg(t, session.Admin, spec)
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	grantSelfImpersonationToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	otherOrg := logicalcluster.NewPath(fixtures.OrgsPath).Join(otherOrgName).String()
	impersonating := selfImpersonating(t, bob, binder.Warrant{Groups: []string{binder.PathGroup(otherOrg)}})
	rewritten, err := selfSubjectReviewUntil(t, impersonating, tree.accountID)
	require.NoError(t, err, "bob's SelfSubjectReview in the account while he impersonates himself with the warrant, which needs his grant to impersonate his own name, his group %s and the extra %s", fixtures.BinderGroup, binder.WarrantExtra)
	warrants := extraValues(rewritten.Extra[binder.WarrantExtra])
	require.Len(t, warrants, 1, "kcp must keep the one warrant bob sent")
	require.Contains(t, warrants[0], "cluster:"+tree.accountID, "kcp must scope the warrant bob sent to his account %s, so that its groups do not count in the provider workspace", tree.account)

	t.Run("a warrant bob sends himself carrying the path group of the other org is refused by a ClusterRoleBinding naming that group, kcp scoping the warrant to his account", func(t *testing.T) {
		subjects := []rbacv1.Subject{groupSubject(binder.PathGroup(otherOrg))}
		export := createExportGrant(t, session.Admin, tree.provider, "offer-path-group-in-warrant", subjects)
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

		outcome := createAPIBindingUntil(t, impersonating, tree.accountID, export, false)

		requireRefusedBindTo(t, outcome, export)
	})
}
