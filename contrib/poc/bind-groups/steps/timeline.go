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

package steps

import (
	"strings"
	"time"
)

// The outcomes a bind attempt is recorded as; any other answer is recorded by its status.
const (
	OutcomeAdmitted = "admitted"
	OutcomeRefused  = "refused"

	noAttempt = "(none)"
)

// Attempt is one bind attempt: how long after a reference moment it was answered, the
// outcome and kcp's message.
type Attempt struct {
	Since   time.Duration
	Outcome string
	Message string
}

// Change is the first attempt of a run of attempts with the same outcome.
type Change struct {
	Since   time.Duration
	Outcome string
}

// Timeline is a sequence of attempts in the order they were answered.
type Timeline []Attempt

// Changes collapses the timeline into the attempts where the outcome differs from the one
// before; the first attempt is always a change.
func (tl Timeline) Changes() []Change {
	var changes []Change
	for i, attempt := range tl {
		if i > 0 && attempt.Outcome == tl[i-1].Outcome {
			continue
		}
		changes = append(changes, Change{Since: attempt.Since, Outcome: attempt.Outcome})
	}
	return changes
}

// Within is the part of the timeline answered at or after since.
func (tl Timeline) Within(since time.Duration) Timeline {
	var out Timeline
	for _, attempt := range tl {
		if attempt.Since >= since {
			out = append(out, attempt)
		}
	}
	return out
}

// Last is when the last attempt with outcome was answered, and whether there was one.
func (tl Timeline) Last(outcome string) (time.Duration, bool) {
	for i := len(tl) - 1; i >= 0; i-- {
		if tl[i].Outcome == outcome {
			return tl[i].Since, true
		}
	}
	return 0, false
}

// Outcomes lists the distinct outcomes in the order they first appear, or (none) for an
// empty timeline.
func (tl Timeline) Outcomes() string {
	var seen []string
	for _, attempt := range tl {
		if !contains(seen, attempt.Outcome) {
			seen = append(seen, attempt.Outcome)
		}
	}
	if len(seen) == 0 {
		return noAttempt
	}
	return strings.Join(seen, ", ")
}

// FormatChanges renders changes as one compact list, for example
// "refused 4ms, admitted 310ms, refused 1.2s", or (none) when there is no change.
func FormatChanges(changes []Change) string {
	if len(changes) == 0 {
		return noAttempt
	}
	parts := make([]string, 0, len(changes))
	for _, change := range changes {
		parts = append(parts, change.Outcome+" "+FormatSince(change.Since))
	}
	return strings.Join(parts, ", ")
}

// FormatSince rounds to milliseconds below a second and to a tenth of a second above, which
// is the precision a 100ms probe interval supports.
func FormatSince(d time.Duration) string {
	if d < time.Second {
		return d.Round(time.Millisecond).String()
	}
	return d.Round(100 * time.Millisecond).String()
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
