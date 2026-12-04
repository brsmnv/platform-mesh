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

package binder

// ClusterAncestorsExtra holds the logical cluster IDs of the ancestors of the workspace a
// user logs in to through a WorkspaceAuthenticationConfiguration, parent first. The front
// proxy sets it with the subtree groups change.
const ClusterAncestorsExtra = "authentication.kcp.io/cluster-ancestors"

// ClusterSubtreeGroupPrefix is the spelling of the subtree group, system:cluster-subtree:<ID>.
const ClusterSubtreeGroupPrefix = "system:cluster-subtree:"

// ClusterSubtreeGroup is the group kcp gives an out-of-scope user for the logical cluster
// id with the subtree groups change, when id is the user's own cluster or one of its
// ancestors.
func ClusterSubtreeGroup(id string) string {
	return ClusterSubtreeGroupPrefix + id
}
