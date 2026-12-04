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
	"fmt"
	"slices"

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"
)

const (
	bindRoleManifest    = "rbac/bind-offer-role.yaml"
	bindBindingManifest = "rbac/bind-offer-binding.yaml"

	bindNamePrefix = "bind-"
)

// ExportGrant is an APIExport of its own in the provider workspace with the RBAC that allows
// bind on that APIExport only, so the grant of one case never allows the bind of another.
type ExportGrant struct {
	// Export has no resource schema and no permission claim.
	Export *apisv1alpha2.APIExport
	// BindRole grants bind on apiexports, resourceNames Export. kcp's APIBinding admission
	// sends exactly that SubjectAccessReview to the provider workspace.
	BindRole *rbacv1.ClusterRole
	// BindRoleBinding binds BindRole to the subjects of the case.
	BindRoleBinding *rbacv1.ClusterRoleBinding
}

// LoadExportGrant derives the grant for export from the manifests in rbac/: the APIExport, the
// ClusterRole naming export alone and the ClusterRoleBinding to subjects, both named
// bind-<export>.
func LoadExportGrant(export string, subjects []rbacv1.Subject) (ExportGrant, error) {
	role, err := decodeManifest[*rbacv1.ClusterRole](bindRoleManifest)
	if err != nil {
		return ExportGrant{}, err
	}
	binding, err := decodeManifest[*rbacv1.ClusterRoleBinding](bindBindingManifest)
	if err != nil {
		return ExportGrant{}, err
	}
	name := bindNamePrefix + export
	role.Name = name
	for i := range role.Rules {
		role.Rules[i].ResourceNames = []string{export}
	}
	binding.Name = name
	binding.RoleRef.Name = name
	binding.Subjects = slices.Clone(subjects)
	return ExportGrant{Export: Export(export), BindRole: role, BindRoleBinding: binding}, nil
}

// CreateExportGrant creates the grant for export in providerPath: the APIExport and the
// ClusterRole unless they exist, then the ClusterRoleBinding. A ClusterRoleBinding left
// behind by another case would carry other subjects and falsify this one, so an existing one
// is an error.
func CreateExportGrant(ctx context.Context, cfg *rest.Config, providerPath, export string, subjects []rbacv1.Subject) error {
	grant, err := LoadExportGrant(export, subjects)
	if err != nil {
		return err
	}
	client, err := KubeClient(cfg, providerPath)
	if err != nil {
		return err
	}
	if err := EnsureExport(ctx, cfg, providerPath, export); err != nil {
		return err
	}
	if _, err := client.RbacV1().ClusterRoles().Create(ctx, grant.BindRole, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating ClusterRole %s in %s: %w", grant.BindRole.Name, providerPath, err)
	}
	if _, err := client.RbacV1().ClusterRoleBindings().Create(ctx, grant.BindRoleBinding, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("creating ClusterRoleBinding %s in %s for %v: %w", grant.BindRoleBinding.Name, providerPath, subjects, err)
	}
	return nil
}

// DeleteExportBindRoleBinding deletes only the ClusterRoleBinding bind-<export> from
// providerPath; absent is fine.
func DeleteExportBindRoleBinding(ctx context.Context, cfg *rest.Config, providerPath, export string) error {
	client, err := KubeClient(cfg, providerPath)
	if err != nil {
		return err
	}
	return deleteBinding(ctx, client, providerPath, bindNamePrefix+export)
}

// DeleteExportGrant deletes everything CreateExportGrant created for export from
// providerPath, the ClusterRoleBinding first and the APIExport last; absent objects are fine.
func DeleteExportGrant(ctx context.Context, cfg *rest.Config, providerPath, export string) error {
	if err := DeleteExportBindRoleBinding(ctx, cfg, providerPath, export); err != nil {
		return err
	}
	client, err := KubeClient(cfg, providerPath)
	if err != nil {
		return err
	}
	name := bindNamePrefix + export
	if err := client.RbacV1().ClusterRoles().Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRole %s in %s: %w", name, providerPath, err)
	}
	kcpClient, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	if err := kcpClient.Cluster(logicalcluster.NewPath(providerPath)).ApisV1alpha2().APIExports().Delete(ctx, export, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting APIExport %s in %s: %w", export, providerPath, err)
	}
	return nil
}
