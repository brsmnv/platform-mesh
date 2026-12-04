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

package marketplace

import (
	"strings"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
)

// SubtreeSuffix ends a subject that stands for a workspace and everything below it.
const SubtreeSuffix = ":*"

// GroupFor is the group kcp gives a requester from the workspaces subject names, and false
// when kcp has no such group. The marketplace can only grant to a group kcp knows, so a
// subject without one grants nothing.
func GroupFor(subject Subject) (string, bool) {
	if (subject.Cluster == "") == (subject.Path == "") {
		return "", false
	}
	if subject.Path != "" {
		// A path group stands for a workspace and everything below it, so only the notation
		// with the suffix has one.
		path, ok := strings.CutSuffix(subject.Path, SubtreeSuffix)
		if !ok {
			return "", false
		}
		return binder.PathGroup(path), true
	}
	if strings.HasSuffix(subject.Cluster, SubtreeSuffix) {
		// Stock kcp has no group for a workspace and everything below it.
		return "", false
	}
	return binder.ClusterGroup(subject.Cluster), true
}
