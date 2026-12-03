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

func TestVersionLabelIsDerivedFromTheKcpVersionOutput(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
		wantOK bool
	}{
		{
			name:   "an image build between tags is the minor plus the short commit",
			output: "kcp version v1.36.0+kcp-v0.33.0-29-g4ac7658dd9ffef\n",
			want:   "0.33-4ac7658dd",
			wantOK: true,
		},
		{
			name:   "a tagged release is its full version",
			output: "kcp version v1.36.1+kcp-v0.33.6",
			want:   "0.33.6",
			wantOK: true,
		},
		{
			name:   "anything else is not a version",
			output: "kcp: command not found",
			wantOK: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := steps.VersionLabel(tc.output)

			require.Equal(t, tc.wantOK, ok, "VersionLabel(%q)", tc.output)
			require.Equal(t, tc.want, got, "VersionLabel(%q)", tc.output)
		})
	}
}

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
	const existing = "## Scope value\n\nold table\n\n## Warrant\n\nold rows\n"
	tests := []struct {
		name  string
		title string
		body  string
		want  string
	}{
		{
			name:  "a known title replaces its section in place",
			title: "Scope value",
			body:  "new table",
			want:  "## Scope value\n\nnew table\n\n## Warrant\n\nold rows\n",
		},
		{
			name:  "the last section is replaced without touching the ones before it",
			title: "Warrant",
			body:  "new rows",
			want:  "## Scope value\n\nold table\n\n## Warrant\n\nnew rows\n",
		},
		{
			name:  "an unknown title is appended",
			title: "Two shards",
			body:  "plain",
			want:  "## Scope value\n\nold table\n\n## Warrant\n\nold rows\n\n## Two shards\n\nplain\n",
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

func TestRecordBindGroupsWritesTheBindGroupsPageOfTheVersionAndCreatesTheResultsDirectory(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module scratch\n"), 0o644))
	t.Chdir(root)

	path, err := steps.RecordBindGroups("0.33.6", "Rows", "| row |\n|---|\n")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "results", "bind-groups-0.33.6.md"), path, "the page carries the stem and the kcp version, so a fork run lands next to it")
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "## Rows\n\n| row |\n|---|\n", string(content))
}
