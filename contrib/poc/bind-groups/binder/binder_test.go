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

package binder_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
)

const exampleExtra = "example.io/extra"

func TestClusterGroupIsTheGroupKcpAddsForAScopedCluster(t *testing.T) {
	got := binder.ClusterGroup("acc")

	require.Equal(t, "system:cluster:acc", got)
}

func TestWarrantValueIsTheJSONTheEffectiveUserRewriteDecodes(t *testing.T) {
	tests := []struct {
		name    string
		warrant binder.Warrant
		want    string
	}{
		{
			name:    "a warrant without a user carries only its groups",
			warrant: binder.Warrant{Groups: []string{"system:cluster:org"}},
			want:    `{"groups":["system:cluster:org"]}`,
		},
		{
			name:    "a warrant with a user names it first",
			warrant: binder.Warrant{User: "someone", Groups: []string{"g"}},
			want:    `{"user":"someone","groups":["g"]}`,
		},
		{
			name:    "a warrant with an extra carries it under extra, as kcp's Warrant type spells it",
			warrant: binder.Warrant{Extra: map[string][]string{exampleExtra: {"a", "b"}}},
			want:    `{"extra":{"example.io/extra":["a","b"]}}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.warrant.Value()

			require.NoError(t, err)
			require.JSONEq(t, tc.want, got)
			var decoded map[string]any
			require.NoError(t, json.Unmarshal([]byte(got), &decoded), "the value must be one JSON object")
		})
	}
}

func TestImpersonationCarriesNameGroupsAndEveryExtraExactlyAsGiven(t *testing.T) {
	forged := binder.Forged{
		User:        "oidc:bob@example.com",
		Groups:      []string{"oidc:devs"},
		Scopes:      []string{"cluster:acc"},
		ClusterName: "acc",
		Extra:       map[string][]string{exampleExtra: {"a", "b"}},
		Warrants:    []binder.Warrant{{Groups: []string{"system:cluster:org"}}},
	}

	got, err := forged.Impersonation()

	require.NoError(t, err)
	require.Equal(t, "oidc:bob@example.com", got.UserName)
	require.Equal(t, []string{"oidc:devs"}, got.Groups, "system:authenticated is added by the shard, not by the binder")
	require.Equal(t, []string{"cluster:acc"}, got.Extra[binder.ScopesExtra])
	require.Equal(t, []string{"acc"}, got.Extra[binder.ClusterNameExtra])
	require.Equal(t, []string{"a", "b"}, got.Extra[exampleExtra], "a further extra keeps its values and their order")
	require.Len(t, got.Extra[binder.WarrantExtra], 1)
	require.JSONEq(t, `{"groups":["system:cluster:org"]}`, got.Extra[binder.WarrantExtra][0])
	require.Len(t, got.Extra, 4, "no other extra")
}

func TestImpersonationLeavesOutTheExtrasThatAreNotSet(t *testing.T) {
	forged := binder.Forged{User: "oidc:bob@example.com", Scopes: []string{"cluster:acc"}}

	got, err := forged.Impersonation()

	require.NoError(t, err)
	require.Equal(t, map[string][]string{binder.ScopesExtra: {"cluster:acc"}}, got.Extra)
}
