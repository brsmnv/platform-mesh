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

	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func attempt(since time.Duration, outcome string) steps.Attempt {
	return steps.Attempt{Since: since, Outcome: outcome}
}

func TestChangesKeepOnlyTheAttemptsWhereTheOutcomeFlips(t *testing.T) {
	tests := []struct {
		name     string
		timeline steps.Timeline
		want     []steps.Change
	}{
		{
			name: "an empty timeline has no change",
		},
		{
			name:     "a run of one outcome is one change at its first attempt",
			timeline: steps.Timeline{attempt(4*time.Millisecond, steps.OutcomeRefused), attempt(105*time.Millisecond, steps.OutcomeRefused)},
			want:     []steps.Change{{Since: 4 * time.Millisecond, Outcome: steps.OutcomeRefused}},
		},
		{
			name: "refused, admitted, refused again are three changes at the first attempt of each run",
			timeline: steps.Timeline{
				attempt(4*time.Millisecond, steps.OutcomeRefused),
				attempt(105*time.Millisecond, steps.OutcomeRefused),
				attempt(310*time.Millisecond, steps.OutcomeAdmitted),
				attempt(700*time.Millisecond, steps.OutcomeAdmitted),
				attempt(1200*time.Millisecond, steps.OutcomeRefused),
			},
			want: []steps.Change{
				{Since: 4 * time.Millisecond, Outcome: steps.OutcomeRefused},
				{Since: 310 * time.Millisecond, Outcome: steps.OutcomeAdmitted},
				{Since: 1200 * time.Millisecond, Outcome: steps.OutcomeRefused},
			},
		},
		{
			name:     "an outcome other than admitted or refused is a change of its own",
			timeline: steps.Timeline{attempt(4*time.Millisecond, steps.OutcomeRefused), attempt(105*time.Millisecond, "status 500"), attempt(210*time.Millisecond, steps.OutcomeRefused)},
			want: []steps.Change{
				{Since: 4 * time.Millisecond, Outcome: steps.OutcomeRefused},
				{Since: 105 * time.Millisecond, Outcome: "status 500"},
				{Since: 210 * time.Millisecond, Outcome: steps.OutcomeRefused},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.timeline.Changes()

			require.Equal(t, tc.want, got)
		})
	}
}

func TestFormatChangesIsOneCompactListOfOutcomeAndTime(t *testing.T) {
	tests := []struct {
		name    string
		changes []steps.Change
		want    string
	}{
		{
			name: "no change is (none)",
			want: "(none)",
		},
		{
			name: "milliseconds below a second and tenths of a second above",
			changes: []steps.Change{
				{Since: 4*time.Millisecond + 300*time.Microsecond, Outcome: steps.OutcomeRefused},
				{Since: 310 * time.Millisecond, Outcome: steps.OutcomeAdmitted},
				{Since: 1234 * time.Millisecond, Outcome: steps.OutcomeRefused},
			},
			want: "refused 4ms, admitted 310ms, refused 1.2s",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := steps.FormatChanges(tc.changes)

			require.Equal(t, tc.want, got)
		})
	}
}

func TestWithinKeepsTheAttemptsAnsweredAtOrAfterTheGivenTime(t *testing.T) {
	timeline := steps.Timeline{attempt(12900*time.Millisecond, steps.OutcomeAdmitted), attempt(13*time.Second, steps.OutcomeRefused), attempt(14*time.Second, steps.OutcomeRefused)}

	got := timeline.Within(13 * time.Second)

	require.Equal(t, steps.Timeline{attempt(13*time.Second, steps.OutcomeRefused), attempt(14*time.Second, steps.OutcomeRefused)}, got)
}

func TestLastFindsTheLatestAttemptWithTheOutcome(t *testing.T) {
	tests := []struct {
		name      string
		timeline  steps.Timeline
		want      time.Duration
		wantFound bool
	}{
		{
			name:      "the latest admitted attempt among several",
			timeline:  steps.Timeline{attempt(310*time.Millisecond, steps.OutcomeAdmitted), attempt(700*time.Millisecond, steps.OutcomeAdmitted), attempt(1200*time.Millisecond, steps.OutcomeRefused)},
			want:      700 * time.Millisecond,
			wantFound: true,
		},
		{
			name:     "no admitted attempt at all",
			timeline: steps.Timeline{attempt(4*time.Millisecond, steps.OutcomeRefused)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, found := tc.timeline.Last(steps.OutcomeAdmitted)

			require.Equal(t, tc.wantFound, found)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestOutcomesListsTheDistinctOutcomesInOrderOfFirstAppearance(t *testing.T) {
	tests := []struct {
		name     string
		timeline steps.Timeline
		want     string
	}{
		{name: "an empty timeline is (none)", want: "(none)"},
		{name: "one outcome throughout", timeline: steps.Timeline{attempt(0, steps.OutcomeRefused), attempt(time.Second, steps.OutcomeRefused)}, want: "refused"},
		{name: "two outcomes in the order they first appear", timeline: steps.Timeline{attempt(0, steps.OutcomeAdmitted), attempt(time.Second, steps.OutcomeRefused), attempt(2*time.Second, steps.OutcomeAdmitted)}, want: "admitted, refused"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.timeline.Outcomes()

			require.Equal(t, tc.want, got)
		})
	}
}
