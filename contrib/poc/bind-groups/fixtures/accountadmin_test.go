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

	rbacv1 "k8s.io/api/rbac/v1"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

func TestAccountAdminManifestBindsTheBootstrapClusterAdminToNoOne(t *testing.T) {
	admin, err := fixtures.LoadAccountAdmin()

	require.NoError(t, err, "decoding the manifest in rbac/")
	require.Equal(t, "account-admin-bob", admin.Name)
	require.Equal(t, rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "cluster-admin"}, admin.RoleRef, "bob as admin of his account holds the bootstrap cluster-admin there")
	require.Empty(t, admin.Subjects, "the binder is named in Go")
}
