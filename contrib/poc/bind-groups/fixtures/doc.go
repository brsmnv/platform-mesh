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

// Package fixtures creates the kcp objects the bind-groups rows assume: a provider
// workspace with the APIExport offer, the WorkspaceTypes org and account, a tree under
// root:orgs, optionally placed on chosen shards, the WAC for the mock issuer, and the RBAC
// of the bind check as plain manifests, from which ForExport derives an APIExport of a row's
// own with its bind ClusterRole and ClusterRoleBinding. Apply is idempotent and never
// updates, and uses the admin config on purpose because this is bootstrap.
package fixtures
