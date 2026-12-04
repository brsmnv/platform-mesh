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

package marketplace_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
)

func TestGroupForIsTheGroupKcpGivesARequesterFromTheSubject(t *testing.T) {
	tests := []struct {
		name      string
		subject   marketplace.Subject
		wantGroup string
		wantOK    bool
	}{
		{
			name:      "one workspace by logical cluster ID is the cluster group of stock kcp",
			subject:   marketplace.Subject{Cluster: "7fcba"},
			wantGroup: "system:cluster:7fcba",
			wantOK:    true,
		},
		{
			name:    "a workspace and everything below it by logical cluster ID has no group in stock kcp",
			subject: marketplace.Subject{Cluster: "9k2mx:*"},
		},
		{
			name:      "a workspace and everything below it by path is the path group of that workspace",
			subject:   marketplace.Subject{Path: "root:orgs:acme:team:*"},
			wantGroup: "system:kcp:binding:path:root:orgs:acme:team",
			wantOK:    true,
		},
		{
			name:    "one workspace by path has no group, a path group always covering everything below",
			subject: marketplace.Subject{Path: "root:orgs:acme:team"},
		},
		{
			name:    "a subject with both notations has no group",
			subject: marketplace.Subject{Cluster: "7fcba", Path: "root:orgs:acme:team:*"},
		},
		{
			name:    "an empty subject has no group",
			subject: marketplace.Subject{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			group, ok := marketplace.GroupFor(tc.subject)

			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantGroup, group)
		})
	}
}
