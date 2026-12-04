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

// Package marketplace is a stand-in for the Platform Mesh marketplace service, cut down to
// the one job this PoC needs: it reads the MarketplacePolicy objects of the orgs and writes,
// into the workspace of every provider a policy names, the ClusterRole and ClusterRoleBinding
// that kcp's APIBinding admission reads when someone binds the provider's APIExport. It
// decides no bind itself.
package marketplace
