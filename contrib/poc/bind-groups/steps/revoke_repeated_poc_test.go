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

	rbacv1 "k8s.io/api/rbac/v1"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const (
	repeatedProbe = 5 * time.Second
	repetitions   = 5
)

func TestBobsBindAfterTheDeletedClusterRoleBindingRepeatedFiveTimes(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAPIBindingsToBinder(t, session.Admin, tree.account)
	bob, identity := wacBinder(t, session, tree)
	subjects := []rbacv1.Subject{groupSubject(binder.ClusterGroup(tree.accountID))}

	sink := &rowSink{}
	recordSection(t, "A deleted bind grant, repeated: the spread over five repetitions of each row",
		fmt.Sprintf("The three rows of the deleted bind grant (short-lived, long-lived, replaced), each repeated %d times in sequence in one kcp, so the rows show how the outcomes spread between repetitions and the worst case seen. In every repetition bob, the real JWT through the WAC, binds `%s` in his account while ClusterRoleBinding `bind-offer` in the provider workspace names %s; his APIBinding is then deleted and the ClusterRoleBinding deleted, at once (short-lived, replaced) or %s after the bind was admitted (long-lived), and in the replaced row a ClusterRoleBinding of the same name naming another org's cluster group is created right after the delete. From the delete on, bob repeats the create every %s for %s, and every admitted APIBinding is deleted again before the next attempt. Every repetition is one row that records every change of outcome with its time since the delete; only the final %s of each repetition, refused with kcp's bind refusal, are asserted.", repetitions, tree.export.Export, subjectsCell(subjects), longLivedGrant, revokeProbeInterval, repeatedProbe, revokeFinalWindow),
		wacPreconditions(tree, identity),
		[]string{"row", "repetition", "grant lifetime before the delete", "ClusterRoleBinding after the delete", "first outcome after the delete", "outcome changes", "last admitted at", fmt.Sprintf("outcome over the final %s", revokeFinalWindow)}, sink)

	tests := []struct {
		name        string
		row         string
		lifetime    time.Duration
		replacement []rbacv1.Subject
	}{
		{
			name: "short-lived: a ClusterRoleBinding deleted at once after bob's bind was admitted refuses his bind over the final 2s of the 5s after the delete",
			row:  "short-lived",
		},
		{
			name:     "long-lived: a ClusterRoleBinding deleted 10s after bob's bind was admitted refuses his bind over the final 2s of the 5s after the delete",
			row:      "long-lived",
			lifetime: longLivedGrant,
		},
		{
			name:        "replaced: a ClusterRoleBinding deleted at once after bob's bind was admitted and recreated naming another org's cluster group refuses his bind over the final 2s of the 5s after the delete",
			row:         "replaced",
			replacement: []rbacv1.Subject{groupSubject(binder.ClusterGroup(tree.otherOrgID))},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for repetition := 1; repetition <= repetitions; repetition++ {
				of := fmt.Sprintf("%d of %d", repetition, repetitions)
				t.Run("repetition "+of, func(t *testing.T) {
					timeline, lived := bindThenDeleteGrantAndProbe(t, bob, session.Admin, tree, subjects, tc.lifetime, tc.replacement, repeatedProbe)

					final := timeline.Within(repeatedProbe - revokeFinalWindow)
					sink.add(tc.row, of, steps.FormatSince(lived), subjectsAfterDelete(tree.export, tc.replacement), firstOutcomeCell(timeline), steps.FormatChanges(timeline.Changes()), lastAdmittedCell(timeline), final.Outcomes())
					requireFinalAttemptsRefused(t, tree.export, final)
				})
			}
		})
	}
}
