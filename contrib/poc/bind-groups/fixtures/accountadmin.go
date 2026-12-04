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

package fixtures

import (
	"context"

	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/client-go/rest"
)

const accountAdminManifest = "rbac/account-admin-bob.yaml"

// LoadAccountAdmin decodes the ClusterRoleBinding in rbac/ that binds the bootstrap
// ClusterRole cluster-admin. It names no one.
func LoadAccountAdmin() (*rbacv1.ClusterRoleBinding, error) {
	return decodeManifest[*rbacv1.ClusterRoleBinding](accountAdminManifest)
}

// GrantAccountAdminToBinder makes user admin of the workspace at path unless he is:
// workspace access and cluster-admin.
func GrantAccountAdminToBinder(ctx context.Context, cfg *rest.Config, path, user string) error {
	grant, client, err := binderGrantClient(cfg, path)
	if err != nil {
		return err
	}
	admin, err := LoadAccountAdmin()
	if err != nil {
		return err
	}
	if err := createBinding(ctx, client, path, grant.ForUser(user).WorkspaceAccess); err != nil {
		return err
	}
	admin.Subjects = []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: user}}
	return createBinding(ctx, client, path, admin)
}

// RevokeAccountAdminFromBinder deletes everything GrantAccountAdminToBinder created; absent
// objects are fine.
func RevokeAccountAdminFromBinder(ctx context.Context, cfg *rest.Config, path string) error {
	grant, client, err := binderGrantClient(cfg, path)
	if err != nil {
		return err
	}
	admin, err := LoadAccountAdmin()
	if err != nil {
		return err
	}
	if err := deleteBinding(ctx, client, path, admin.Name); err != nil {
		return err
	}
	return deleteBinding(ctx, client, path, grant.WorkspaceAccess.Name)
}
