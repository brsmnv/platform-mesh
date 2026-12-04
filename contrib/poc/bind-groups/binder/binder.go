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

// Package binder holds what the tests know about the binder's identity as kcp sees it,
// kcp-free: the scope extra and the group stock kcp gives a user outside its scope.
package binder

// ScopesExtra is the user extra kcp reads a requester's scopes from (kcp-dev/kubernetes,
// pkg/registry/rbac/validation/kcp.go).
const ScopesExtra = "authentication.kcp.io/scopes"

const clusterGroupPrefix = "system:cluster:"

// ClusterGroup is the group kcp adds to an out-of-scope user for every cluster of its
// effective scope.
func ClusterGroup(id string) string {
	return clusterGroupPrefix + id
}
