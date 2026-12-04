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
	"testing"

	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
)

func TestTheSubtreeGroupsChangeSpellsTheClusterAncestorsExtraAndTheClusterSubtreeGroup(t *testing.T) {
	group := binder.ClusterSubtreeGroup("2ya03h62qa7rvf1s")

	require.Equal(t, "system:cluster-subtree:2ya03h62qa7rvf1s", group, "kcp's RBAC gives an out-of-scope user system:cluster-subtree:<ID> for its own logical cluster and every ancestor")
	require.Equal(t, "authentication.kcp.io/cluster-ancestors", binder.ClusterAncestorsExtra, "the front proxy puts the ancestor IDs of the workspace a WAC user logs in to under this extra, next to the scopes and the cluster name")
}
