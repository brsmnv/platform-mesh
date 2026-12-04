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
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const reservedExtraRefusal = "impersonating the extra key %q is not allowed for the requestor"

func TestBobThroughTheWACImpersonatesHimselfAndSendsTheClusterAncestorsExtraOrAClusterSubtreeGroup(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	spec := fixtures.Spec{}
	tree := buildTree(t, session, spec)
	otherOrgID := ensureOtherOrg(t, session.Admin, spec)
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	grantSelfImpersonationToBinder(t, session.Admin, tree.account, binder.ClusterAncestorsExtra)
	bob := wacBinder(t, session, tree.accountID)
	_, err := selfSubjectReviewUntil(t, selfImpersonating(t, bob), tree.accountID)
	require.NoError(t, err, "bob's SelfSubjectReview impersonating himself in the account, which needs his impersonation grant to have reached the shard's RBAC")
	reservedRefusal := fmt.Sprintf(reservedExtraRefusal, binder.ClusterAncestorsExtra)

	t.Run("bob impersonating himself and sending the cluster-ancestors extra with the ID of the other org is refused by kcp before Kubernetes authorizes the impersonation, the extra key being reserved to kcp although his RBAC lets him impersonate it", func(t *testing.T) {
		subjects := []rbacv1.Subject{groupSubject(binder.ClusterSubtreeGroup(otherOrgID))}
		export := createExportGrant(t, session.Admin, tree.provider, "offer-impersonated-cluster-ancestors", subjects)
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)
		sending := impersonating(t, bob, binder.Forged{User: fixtures.BinderUser, Groups: []string{fixtures.BinderGroup}, Extra: map[string][]string{binder.ClusterAncestorsExtra: {otherOrgID}}})
		_, reviewErr := selfSubjectReview(t, sending, tree.accountID)

		outcome := createAPIBindingUntil(t, sending, tree.accountID, export, false)

		require.Error(t, reviewErr, "bob's SelfSubjectReview with the cluster-ancestors extra among his impersonation headers must be refused, kcp checking the impersonation headers of every request")
		require.Contains(t, strings.ToLower(statusMessage(reviewErr)), strings.ToLower(reservedRefusal), "the SelfSubjectReview must be refused by kcp's check of reserved extra keys; kcp names the key as the request header spells it, so the letter case may differ")
		require.Equal(t, http.StatusForbidden, outcome.status, "the bind with the cluster-ancestors extra among bob's impersonation headers must answer 403, got: %s", outcome.message)
		require.Contains(t, strings.ToLower(outcome.message), strings.ToLower(reservedRefusal), "the refusal must be kcp's check of reserved extra keys, which runs before Kubernetes authorizes the impersonation, not a missing impersonation right")
		require.GreaterOrEqual(t, outcome.held, refusalHold, "the refusal must hold with the ClusterRoleBinding and bob's impersonation grant in place")
	})

	tests := []struct {
		name     string
		export   string
		cluster  string
		warrants []binder.Warrant
	}{
		{
			name:     "a warrant bob sends impersonating himself, carrying the cluster-name extra of his account and the cluster-ancestors extra with the ID of the other org, is refused by a ClusterRoleBinding naming the cluster-subtree group of the other org, kcp's RBAC reading the cluster-ancestors extra from the top-level user only, never from a warrant",
			export:   "offer-warrant-cluster-ancestors",
			cluster:  otherOrgID,
			warrants: []binder.Warrant{{Extra: map[string][]string{binder.ClusterNameExtra: {tree.accountID}, binder.ClusterAncestorsExtra: {otherOrgID}}}},
		},
		{
			name:     "a warrant bob sends impersonating himself, carrying the cluster-subtree group of the other org, is refused by a ClusterRoleBinding naming that group, kcp scoping the warrant to his account",
			export:   "offer-warrant-cluster-subtree-group",
			cluster:  otherOrgID,
			warrants: []binder.Warrant{{Groups: []string{binder.ClusterSubtreeGroup(otherOrgID)}}},
		},
		{
			name:    "bob impersonating himself with no other header is refused by a ClusterRoleBinding naming the cluster-subtree group of his org, the impersonated user being built from the impersonation headers and carrying neither the cluster-name nor the cluster-ancestors extra, so he loses the ancestors of his account",
			export:  "offer-impersonated-cluster-subtree-own-org",
			cluster: tree.orgID,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subjects := []rbacv1.Subject{groupSubject(binder.ClusterSubtreeGroup(tc.cluster))}
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)
			deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)
			sending := selfImpersonating(t, bob, tc.warrants...)
			seen, reviewErr := selfSubjectReviewUntil(t, sending, tree.accountID)
			require.NoError(t, reviewErr, "bob's SelfSubjectReview impersonating himself in the account, which needs his impersonation grant there")

			outcome := createAPIBindingUntil(t, sending, tree.accountID, export, false)

			require.NotContains(t, seen.Extra, binder.ClusterAncestorsExtra, "the user bob impersonates is built from the impersonation headers alone, which carry no %s, got %v", binder.ClusterAncestorsExtra, seen.Extra[binder.ClusterAncestorsExtra])
			requireRefusedBindTo(t, outcome, export)
		})
	}
}

func TestABinderWithoutAScopeExtraAssertsAClusterSubtreeGroupInItsOwnClientCertificate(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAPIBindingsToUser(t, session.Admin, tree.account, certificateBinder)
	group := binder.ClusterSubtreeGroup(tree.orgID)

	t.Run("a certificate asserting the cluster-subtree group of the org is admitted by a ClusterRoleBinding naming that group, a binder without a scope extra being matched by his groups and the front proxy passing the group on, as with a cluster group", func(t *testing.T) {
		bob, err := harness.UserConfig(session.Admin, session.WorkDir, certificateBinder, group)
		require.NoError(t, err, "minting bob's client certificate with organization %s", group)
		seen, err := selfSubjectReviewUntil(t, bob, tree.accountID)
		require.NoError(t, err, "bob's SelfSubjectReview in the account, which needs his workspace access")
		subjects := []rbacv1.Subject{groupSubject(group)}
		export := createExportGrant(t, session.Admin, tree.provider, "offer-certificate-cluster-subtree-org", subjects)
		deleteAPIBindingOnCleanup(t, session.Admin, tree.accountID, export.Export)

		outcome := createAPIBindingUntil(t, bob, tree.accountID, export, true)

		require.Contains(t, seen.Groups, group, "the front proxy must pass %s on to the shard, no group it drops having that prefix", group)
		require.NoError(t, outcome.err, "bob asserting %s in his certificate must be admitted by a ClusterRoleBinding naming it, got status %d: %s", group, outcome.status, outcome.message)
		require.Equal(t, http.StatusCreated, outcome.status, "the admitted bind answers 201")
		require.Equal(t, string(apisv1alpha2.APIBindingPhaseBound), outcome.phase, "the admitted APIBinding must reach Bound")
	})
}
