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
	"time"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/rest"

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

func TestBobsBindAfterTheClusterRoleBindingThatAdmittedItIsDeleted(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob, identity := wacBinder(t, session, tree)
	subjects := []rbacv1.Subject{groupSubject(binder.ClusterGroup(tree.accountID))}

	sink := &rowSink{}
	recordSection(t, "A deleted bind grant: what bob's bind is answered after the ClusterRoleBinding is gone",
		fmt.Sprintf("bob, the real JWT through the WAC, binds `%s` in his account while ClusterRoleBinding `bind-offer` in the provider workspace names %s; his APIBinding is then deleted and the ClusterRoleBinding deleted, at once or %s after the bind was admitted, and in the replaced row a ClusterRoleBinding of the same name naming another org's cluster group is created right after the delete. From the delete on, bob repeats the create every %s for %s, and every admitted APIBinding is deleted again before the next attempt. The rows record every change of outcome with its time since the delete; only the final %s, refused with kcp's bind refusal, are asserted.", tree.export.Export, subjectsCell(subjects), longLivedGrant, revokeProbeInterval, revokeProbeWindow, revokeFinalWindow),
		wacPreconditions(tree, identity),
		[]string{"row", "grant lifetime before the delete", "ClusterRoleBinding after the delete", "first outcome after the delete", "outcome changes", "last admitted at", fmt.Sprintf("outcome over the final %s", revokeFinalWindow)}, sink)

	tests := []struct {
		name        string
		lifetime    time.Duration
		replacement []rbacv1.Subject
	}{
		{
			name: "short-lived: a ClusterRoleBinding deleted at once after bob's bind was admitted refuses his bind over the final 2s of the 15s after the delete",
		},
		{
			name:     "long-lived: a ClusterRoleBinding deleted 10s after bob's bind was admitted refuses his bind over the final 2s of the 15s after the delete",
			lifetime: longLivedGrant,
		},
		{
			name:        "replaced: a ClusterRoleBinding deleted at once after bob's bind was admitted and recreated naming another org's cluster group refuses his bind over the final 2s of the 15s after the delete",
			replacement: []rbacv1.Subject{groupSubject(binder.ClusterGroup(tree.otherOrgID))},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			timeline, lived := bindThenDeleteGrantAndProbe(t, bob, session.Admin, tree, subjects, tc.lifetime, tc.replacement, revokeProbeWindow)

			final := timeline.Within(revokeProbeWindow - revokeFinalWindow)
			sink.add(t.Name(), steps.FormatSince(lived), subjectsAfterDelete(tree.export, tc.replacement), firstOutcomeCell(timeline), steps.FormatChanges(timeline.Changes()), lastAdmittedCell(timeline), final.Outcomes())
			requireFinalAttemptsRefused(t, tree.export, final)
		})
	}
}

func bindThenDeleteGrantAndProbe(t *testing.T, bob, admin *rest.Config, tree bindTree, subjects []rbacv1.Subject, lifetime time.Duration, replacement []rbacv1.Subject, probe time.Duration) (timeline steps.Timeline, lived time.Duration) {
	t.Helper()
	createBindOfferRoleBinding(t, admin, tree.provider, subjects)
	deleteAPIBindingOnCleanup(t, admin, tree.accountID, tree.export.Export)
	bound := createAPIBindingUntil(t, bob, tree.accountID, tree.export, true)
	require.NoError(t, bound.err, "bob's bind must be admitted while the ClusterRoleBinding names %s, got status %d: %s", subjectsCell(subjects), bound.status, bound.message)
	admitted := time.Now()
	deleteAPIBindingAndWait(t, admin, tree.accountID, tree.export.Export)
	time.Sleep(time.Until(admitted.Add(lifetime)))
	deleteBindOfferRoleBinding(t, admin, tree.provider)
	deleted := time.Now()
	createBindOfferRoleBinding(t, admin, tree.provider, replacement)
	timeline = bindAfterDelete(t, bob, admin, tree, tree.export, deleted, probe)
	return timeline, deleted.Sub(admitted)
}

func requireFinalAttemptsRefused(t *testing.T, export tenancyv1alpha1.APIExportReference, final steps.Timeline) {
	t.Helper()
	require.NotEmpty(t, final, "bob must have attempted the bind in the final %s", revokeFinalWindow)
	for _, answered := range final {
		require.Equal(t, steps.OutcomeRefused, answered.Outcome, "every attempt in the final %s after the delete must be refused, the one at %s was %s", revokeFinalWindow, steps.FormatSince(answered.Since), answered.Outcome)
		require.Contains(t, answered.Message, bindRefusal+exportPathOf(export), "the refusal at %s must be kcp's bind refusal", steps.FormatSince(answered.Since))
	}
}

func bindAfterDelete(t *testing.T, bob, admin *rest.Config, tree bindTree, export tenancyv1alpha1.APIExportReference, deleted time.Time, probe time.Duration) steps.Timeline {
	t.Helper()
	var timeline steps.Timeline
	for time.Since(deleted) < probe {
		outcome := createNamedAPIBinding(t, bob, tree.accountID, export, export.Export, nil)
		timeline = append(timeline, steps.Attempt{Since: time.Since(deleted), Outcome: attemptOutcome(outcome), Message: outcome.message})
		if outcome.err == nil {
			deleteAPIBindingAndWait(t, admin, tree.accountID, export.Export)
		}
		time.Sleep(revokeProbeInterval)
	}
	return timeline
}

func attemptOutcome(outcome bindOutcome) string {
	if outcome.err == nil {
		return steps.OutcomeAdmitted
	}
	if apierrors.IsForbidden(outcome.err) {
		return steps.OutcomeRefused
	}
	return fmt.Sprintf("status %d", outcome.status)
}

func firstOutcomeCell(timeline steps.Timeline) string {
	changes := timeline.Changes()
	if len(changes) == 0 {
		return "(none)"
	}
	return changes[0].Outcome + " " + steps.FormatSince(changes[0].Since)
}

func subjectsAfterDelete(export tenancyv1alpha1.APIExportReference, replacement []rbacv1.Subject) string {
	if len(replacement) == 0 {
		return "(none)"
	}
	return cell("bind-"+export.Export) + ": " + subjectsCell(replacement)
}

func lastAdmittedCell(timeline steps.Timeline) string {
	since, found := timeline.Last(steps.OutcomeAdmitted)
	if !found {
		return "(never)"
	}
	return steps.FormatSince(since)
}
