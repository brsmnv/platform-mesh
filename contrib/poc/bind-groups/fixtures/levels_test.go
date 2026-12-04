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

package fixtures_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

var (
	universal = tenancyv1alpha1.WorkspaceTypeReference{Name: "universal", Path: "root"}
	org       = tenancyv1alpha1.WorkspaceTypeReference{Name: "org", Path: "root"}
	account   = tenancyv1alpha1.WorkspaceTypeReference{Name: "account", Path: "root"}
)

func TestLevelsTypesTheFirstSegmentUnderOrgsAsOrgAndEveryDeeperOneAsAccount(t *testing.T) {
	tests := []struct {
		name     string
		treePath string
		want     []fixtures.Level
		wantErr  string
	}{
		{
			name:     "the orgs workspace alone is one universal level",
			treePath: "root:orgs",
			want: []fixtures.Level{
				{Parent: "root", Name: "orgs", Type: universal},
			},
		},
		{
			name:     "an org is the first segment under orgs",
			treePath: "root:orgs:acme-corp",
			want: []fixtures.Level{
				{Parent: "root", Name: "orgs", Type: universal},
				{Parent: "root:orgs", Name: "acme-corp", Type: org},
			},
		},
		{
			name:     "every segment below the org is an account",
			treePath: "root:orgs:acme-corp:department:team:user:test-env-1",
			want: []fixtures.Level{
				{Parent: "root", Name: "orgs", Type: universal},
				{Parent: "root:orgs", Name: "acme-corp", Type: org},
				{Parent: "root:orgs:acme-corp", Name: "department", Type: account},
				{Parent: "root:orgs:acme-corp:department", Name: "team", Type: account},
				{Parent: "root:orgs:acme-corp:department:team", Name: "user", Type: account},
				{Parent: "root:orgs:acme-corp:department:team:user", Name: "test-env-1", Type: account},
			},
		},
		{
			name:     "a path outside orgs is refused",
			treePath: "root:elsewhere:acme-corp",
			wantErr:  "root:orgs",
		},
		{
			name:     "a sibling of orgs sharing its name prefix is refused",
			treePath: "root:orgs2:acme-corp",
			wantErr:  "root:orgs",
		},
		{
			name:     "an empty path is refused",
			treePath: "",
			wantErr:  "root:orgs",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fixtures.Levels(tc.treePath)

			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr, "Levels(%q)", tc.treePath)
				return
			}
			require.NoError(t, err, "Levels(%q)", tc.treePath)
			require.Equal(t, tc.want, got, "Levels(%q)", tc.treePath)
			for _, level := range got {
				require.Equal(t, level.Parent+":"+level.Name, level.Path(), "path of level %+v", level)
			}
		})
	}
}

func TestUniversalLevelsTypesEverySegmentBelowRootAsUniversal(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		want    []fixtures.Level
		wantErr string
	}{
		{
			name: "one segment below root",
			path: "root:poc-provider",
			want: []fixtures.Level{
				{Parent: "root", Name: "poc-provider", Type: universal},
			},
		},
		{
			name: "a nested provider path",
			path: "root:sys:marketplace",
			want: []fixtures.Level{
				{Parent: "root", Name: "sys", Type: universal},
				{Parent: "root:sys", Name: "marketplace", Type: universal},
			},
		},
		{
			name:    "root itself has no level to create",
			path:    "root",
			wantErr: "below root",
		},
		{
			name:    "a path not under root is refused",
			path:    "orgs:acme-corp",
			wantErr: "below root",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fixtures.UniversalLevels(tc.path)

			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr, "UniversalLevels(%q)", tc.path)
				return
			}
			require.NoError(t, err, "UniversalLevels(%q)", tc.path)
			require.Equal(t, tc.want, got, "UniversalLevels(%q)", tc.path)
		})
	}
}
