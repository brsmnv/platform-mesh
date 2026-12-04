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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

func TestForkBuildIsTrueOnlyWhenTheVariableIsExactlyTrue(t *testing.T) {
	tests := []struct {
		name  string
		set   bool
		value string
		want  bool
	}{
		{
			name: "an unset variable is stock kcp",
		},
		{
			name:  "true is the build that carries the change under test",
			set:   true,
			value: "true",
			want:  true,
		},
		{
			name:  "false is stock kcp",
			set:   true,
			value: "false",
		},
		{
			name:  "any other value is stock kcp",
			set:   true,
			value: "1",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(steps.EnvFork, tc.value)
			if !tc.set {
				require.NoError(t, os.Unsetenv(steps.EnvFork))
			}

			got := steps.ForkBuild()

			require.Equal(t, tc.want, got, "%s set %t, value %q", steps.EnvFork, tc.set, tc.value)
		})
	}
}

func TestKcpSourceIsTheVariableAndSaysSoWhenTheRunDoesNotSetIt(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  "a set variable is repeated as it is",
			value: "https://github.com/kcp-dev/kcp.git at main, commit 30160d9e9",
			want:  "https://github.com/kcp-dev/kcp.git at main, commit 30160d9e9",
		},
		{
			name: "an empty variable is not stated by the run",
			want: steps.UnknownSource,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(steps.EnvSource, tc.value)

			got := steps.KcpSource()

			require.Equal(t, tc.want, got, "%s %q", steps.EnvSource, tc.value)
		})
	}
}

func TestUpsertSectionReplacesASectionWithTheSameTitleAndAppendsANewOne(t *testing.T) {
	const existing = "## Stock kcp\n\nold table\n\n## kcp with the change\n\nold answers\n"
	tests := []struct {
		name  string
		title string
		body  string
		want  string
	}{
		{
			name:  "a known title replaces its section in place",
			title: "Stock kcp",
			body:  "new table",
			want:  "## Stock kcp\n\nnew table\n\n## kcp with the change\n\nold answers\n",
		},
		{
			name:  "the last section is replaced without touching the ones before it",
			title: "kcp with the change",
			body:  "new answers",
			want:  "## Stock kcp\n\nold table\n\n## kcp with the change\n\nnew answers\n",
		},
		{
			name:  "an unknown title is appended",
			title: "All tests",
			body:  "plain",
			want:  "## Stock kcp\n\nold table\n\n## kcp with the change\n\nold answers\n\n## All tests\n\nplain\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := steps.UpsertSection(existing, tc.title, tc.body)

			require.Equal(t, tc.want, got)
		})
	}
}

func TestMarkdownTableAlignsNothingAndQuotesNothing(t *testing.T) {
	got := steps.MarkdownTable([]string{"path", "cluster"}, [][]string{{"root:orgs:acme-corp", "10ip7hltw4ts7eaa"}, {"root:orgs", "absent"}})

	require.Equal(t, "| path | cluster |\n|---|---|\n| root:orgs:acme-corp | 10ip7hltw4ts7eaa |\n| root:orgs | absent |\n", got)
}

func TestRecordScenarioWritesTheScenarioPageKeepsTheOtherBuildsSectionAndCreatesTheResultsDirectory(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module scratch\n"), 0o644))
	t.Chdir(root)
	_, err := steps.RecordScenario("Stock kcp", "refused")
	require.NoError(t, err)

	path, err := steps.RecordScenario("kcp with the change", "admitted")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "results", "scenario.md"), path)
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "## Stock kcp\n\nrefused\n\n## kcp with the change\n\nadmitted\n", string(content))
}
