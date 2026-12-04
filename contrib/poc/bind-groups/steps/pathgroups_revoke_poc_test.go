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
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const (
	revokeProbeWindow   = 15 * time.Second
	revokeProbeInterval = 100 * time.Millisecond
	revokeFinalWindow   = 2 * time.Second
	longLivedGrant      = 10 * time.Second
)

type bindAttempt struct {
	since   time.Duration
	outcome bindOutcome
}

func TestBobsBindAfterTheClusterRoleBindingNamingThePathGroupOfHisOrgIsDeleted(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	spec := fixtures.Spec{}
	tree := buildTree(t, session, spec)
	ensureOtherOrg(t, session.Admin, spec)
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	subjects := []rbacv1.Subject{groupSubject(binder.PathGroup(tree.org))}
	otherOrg := logicalcluster.NewPath(fixtures.OrgsPath).Join(otherOrgName).String()
	otherOrgSubjects := []rbacv1.Subject{groupSubject(binder.PathGroup(otherOrg))}

	tests := []struct {
		name        string
		export      string
		lifetime    time.Duration
		replacement []rbacv1.Subject
	}{
		{
			name:   "short-lived: a ClusterRoleBinding naming the path group of bob's org deleted at once after his bind was admitted refuses his bind over the final 2s of the 15s after the delete",
			export: "offer-short-lived",
		},
		{
			name:     "long-lived: a ClusterRoleBinding naming the path group of bob's org deleted 10s after his bind was admitted refuses his bind over the final 2s of the 15s after the delete",
			export:   "offer-long-lived",
			lifetime: longLivedGrant,
		},
		{
			name:        "replaced: a ClusterRoleBinding naming the path group of bob's org deleted at once after his bind was admitted and recreated naming the path group of another org refuses his bind over the final 2s of the 15s after the delete",
			export:      "offer-replaced",
			replacement: otherOrgSubjects,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			export := createExportGrant(t, session.Admin, tree.provider, tc.export, subjects)

			attempts := bindThenDeleteOwnBindingAndProbe(t, bob, session.Admin, tree, export, subjects, tc.lifetime, tc.replacement)

			requireFinalAttemptsRefused(t, export, attempts)
		})
	}
}

func bindThenDeleteOwnBindingAndProbe(t *testing.T, bob, admin *rest.Config, tree bindTree, export tenancyv1alpha1.APIExportReference, subjects []rbacv1.Subject, lifetime time.Duration, replacement []rbacv1.Subject) []bindAttempt {
	t.Helper()
	deleteAPIBindingOnCleanup(t, admin, tree.accountID, export.Export)
	bound := createAPIBindingUntil(t, bob, tree.accountID, export, true)
	require.NoError(t, bound.err, "bob's bind of %s must be admitted while the ClusterRoleBinding bind-%s names %s, APIBinding admission checking the bind permission a second time for a user holding the path groups of his account, got status %d: %s", exportPathOf(export), export.Export, subjectsCell(subjects), bound.status, bound.message)
	admitted := time.Now()
	deleteAPIBindingAndWait(t, admin, tree.accountID, export.Export)
	time.Sleep(time.Until(admitted.Add(lifetime)))
	require.NoError(t, fixtures.DeleteExportBindRoleBinding(t.Context(), admin, tree.provider, export.Export), "deleting the ClusterRoleBinding bind-%s in %s", export.Export, tree.provider)
	deleted := time.Now()
	createReplacementBindRoleBinding(t, admin, tree.provider, export.Export, replacement)
	return bindAfterDelete(t, bob, admin, tree, export, deleted)
}

func createReplacementBindRoleBinding(t *testing.T, cfg *rest.Config, provider, export string, subjects []rbacv1.Subject) {
	t.Helper()
	if len(subjects) == 0 {
		return
	}
	require.NoError(t, fixtures.CreateExportGrant(t.Context(), cfg, provider, export, subjects), "creating the ClusterRoleBinding bind-%s in %s for %s, the APIExport and the ClusterRole still in place", export, provider, subjectsCell(subjects))
}

func bindAfterDelete(t *testing.T, bob, admin *rest.Config, tree bindTree, export tenancyv1alpha1.APIExportReference, deleted time.Time) []bindAttempt {
	t.Helper()
	var attempts []bindAttempt
	for time.Since(deleted) < revokeProbeWindow {
		outcome := createAPIBinding(t, bob, tree.accountID, export)
		attempts = append(attempts, bindAttempt{since: time.Since(deleted), outcome: outcome})
		if outcome.err == nil {
			deleteAPIBindingAndWait(t, admin, tree.accountID, export.Export)
		}
		time.Sleep(revokeProbeInterval)
	}
	return attempts
}

func requireFinalAttemptsRefused(t *testing.T, export tenancyv1alpha1.APIExportReference, attempts []bindAttempt) {
	t.Helper()
	var final []bindAttempt
	for _, attempt := range attempts {
		if attempt.since >= revokeProbeWindow-revokeFinalWindow {
			final = append(final, attempt)
		}
	}
	require.NotEmpty(t, final, "bob must have attempted the bind in the final %s of the %s after the delete", revokeFinalWindow, revokeProbeWindow)
	for _, attempt := range final {
		since := attempt.since.Round(100 * time.Millisecond)
		require.True(t, apierrors.IsForbidden(attempt.outcome.err), "every attempt in the final %s after the delete must be refused, the one at %s answered status %d: %s", revokeFinalWindow, since, attempt.outcome.status, attempt.outcome.message)
		require.Contains(t, attempt.outcome.message, bindRefusal+exportPathOf(export), "the refusal at %s must be kcp's bind refusal", since)
	}
}
