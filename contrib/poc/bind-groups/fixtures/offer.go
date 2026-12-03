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
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"
)

const (
	// OfferExportName is the APIExport in the provider workspace the binder binds by hand.
	OfferExportName = "offer"
	// BinderEmail and BinderGroupClaim are the claims of the binder's token; the WAC maps them
	// under OIDCPrefix to BinderUser and BinderGroup.
	BinderEmail      = "bob@example.com"
	BinderGroupClaim = "devs"
	BinderUser       = OIDCPrefix + BinderEmail
	BinderGroup      = OIDCPrefix + BinderGroupClaim

	bindOfferRoleManifest         = "rbac/bind-offer-role.yaml"
	bindOfferBindingManifest      = "rbac/bind-offer-binding.yaml"
	binderWorkspaceAccessManifest = "rbac/workspace-access-bob.yaml"
	apiBindingsRoleManifest       = "rbac/apibindings-role.yaml"
	apiBindingsBindingManifest    = "rbac/apibindings-binding.yaml"
	accountAdminManifest          = "rbac/account-admin-bob.yaml"

	bindNamePrefix = "bind-"
)

// OfferGrant is the RBAC of the bind check, decoded from the manifests in rbac/: two objects
// for the provider workspace and four for the binder's own workspaces.
type OfferGrant struct {
	// BindRole grants bind on apiexports, resourceNames OfferExportName, in the provider
	// workspace. kcp's APIBinding admission sends exactly that SubjectAccessReview there.
	BindRole *rbacv1.ClusterRole
	// BindRoleBinding binds BindRole to no one; CreateBindOfferRoleBinding sets the subjects.
	BindRoleBinding *rbacv1.ClusterRoleBinding
	// BinderWorkspaceAccess binds kcp's bootstrap role system:kcp:workspace:access, the entry
	// check every request into a workspace passes before RBAC; ForUser names the binder.
	BinderWorkspaceAccess *rbacv1.ClusterRoleBinding
	// APIBindingsRole grants create, get, list, watch and delete on apibindings, the
	// consumer-side half of kcp's APIBinding admission.
	APIBindingsRole *rbacv1.ClusterRole
	// APIBindingsRoleBinding binds APIBindingsRole to the binder ForUser names.
	APIBindingsRoleBinding *rbacv1.ClusterRoleBinding
	// AccountAdmin binds the bootstrap ClusterRole cluster-admin to the binder ForUser names.
	AccountAdmin *rbacv1.ClusterRoleBinding
}

// ForUser is a copy of g whose binder-side bindings name user, the binder as kcp sees him in
// his own workspace.
func (g OfferGrant) ForUser(user string) OfferGrant {
	subject := []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: user}}
	access := g.BinderWorkspaceAccess.DeepCopy()
	access.Subjects = subject
	binding := g.APIBindingsRoleBinding.DeepCopy()
	binding.Subjects = subject
	admin := g.AccountAdmin.DeepCopy()
	admin.Subjects = subject
	return OfferGrant{
		BindRole:               g.BindRole,
		BindRoleBinding:        g.BindRoleBinding,
		BinderWorkspaceAccess:  access,
		APIBindingsRole:        g.APIBindingsRole,
		APIBindingsRoleBinding: binding,
		AccountAdmin:           admin,
	}
}

// ExportGrant is an APIExport of its own in the provider workspace with the RBAC that allows
// bind on that APIExport only, so the grant of one row never allows the bind of another.
type ExportGrant struct {
	// Export is like OfferExport: no resource schema, no permission claim.
	Export *apisv1alpha2.APIExport
	// BindRole grants bind on apiexports, resourceNames Export.
	BindRole *rbacv1.ClusterRole
	// BindRoleBinding binds BindRole to the row's subjects.
	BindRoleBinding *rbacv1.ClusterRoleBinding
}

// ForExport is the provider side of g for the APIExport export instead of OfferExportName:
// the APIExport, a copy of BindRole that names export alone, and a copy of BindRoleBinding
// that binds it to subjects, both named bind-<export> as bind-offer is named after offer.
func (g OfferGrant) ForExport(export string, subjects []rbacv1.Subject) ExportGrant {
	name := bindNamePrefix + export
	apiExport := OfferExport()
	apiExport.Name = export
	role := g.BindRole.DeepCopy()
	role.Name = name
	for i := range role.Rules {
		role.Rules[i].ResourceNames = []string{export}
	}
	binding := g.BindRoleBinding.DeepCopy()
	binding.Name = name
	binding.RoleRef.Name = name
	binding.Subjects = slices.Clone(subjects)
	return ExportGrant{Export: apiExport, BindRole: role, BindRoleBinding: binding}
}

// ExportReference is the APIExport export in providerPath as an APIBinding refers to it.
func ExportReference(providerPath, export string) tenancyv1alpha1.APIExportReference {
	return tenancyv1alpha1.APIExportReference{Path: providerPath, Export: export}
}

// LoadOfferGrant decodes the bind check's manifests in rbac/.
func LoadOfferGrant() (OfferGrant, error) {
	bindRole, err := decodeManifest[*rbacv1.ClusterRole](bindOfferRoleManifest)
	if err != nil {
		return OfferGrant{}, err
	}
	bindRoleBinding, err := decodeManifest[*rbacv1.ClusterRoleBinding](bindOfferBindingManifest)
	if err != nil {
		return OfferGrant{}, err
	}
	access, err := decodeManifest[*rbacv1.ClusterRoleBinding](binderWorkspaceAccessManifest)
	if err != nil {
		return OfferGrant{}, err
	}
	apiBindingsRole, err := decodeManifest[*rbacv1.ClusterRole](apiBindingsRoleManifest)
	if err != nil {
		return OfferGrant{}, err
	}
	apiBindingsBinding, err := decodeManifest[*rbacv1.ClusterRoleBinding](apiBindingsBindingManifest)
	if err != nil {
		return OfferGrant{}, err
	}
	admin, err := decodeManifest[*rbacv1.ClusterRoleBinding](accountAdminManifest)
	if err != nil {
		return OfferGrant{}, err
	}
	return OfferGrant{
		BindRole:               bindRole,
		BindRoleBinding:        bindRoleBinding,
		BinderWorkspaceAccess:  access,
		APIBindingsRole:        apiBindingsRole,
		APIBindingsRoleBinding: apiBindingsBinding,
		AccountAdmin:           admin,
	}, nil
}

// OfferExport is an APIExport with no resource schema and no permission claim: enough to be
// the target of an APIBinding, and nothing a binder could read or write through it.
func OfferExport() *apisv1alpha2.APIExport {
	return &apisv1alpha2.APIExport{ObjectMeta: metav1.ObjectMeta{Name: OfferExportName}}
}

// OfferReference is OfferExport in providerPath as an APIBinding refers to it.
func OfferReference(providerPath string) tenancyv1alpha1.APIExportReference {
	return tenancyv1alpha1.APIExportReference{Path: providerPath, Export: OfferExportName}
}

// EnsureOfferExport creates OfferExport in providerPath unless it exists. Like Apply it
// never updates.
func EnsureOfferExport(ctx context.Context, cfg *rest.Config, providerPath string) error {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	return applier{client: client}.ensureExport(ctx, logicalcluster.NewPath(providerPath), OfferExport())
}

// CreateBindOfferRole creates BindRole in providerPath unless it exists.
func CreateBindOfferRole(ctx context.Context, cfg *rest.Config, providerPath string) error {
	grant, client, err := offerGrantClient(cfg, providerPath)
	if err != nil {
		return err
	}
	if _, err := client.RbacV1().ClusterRoles().Create(ctx, grant.BindRole, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating ClusterRole %s in %s: %w", grant.BindRole.Name, providerPath, err)
	}
	return nil
}

// DeleteBindOfferRole deletes BindRole from providerPath; absent is fine.
func DeleteBindOfferRole(ctx context.Context, cfg *rest.Config, providerPath string) error {
	grant, client, err := offerGrantClient(cfg, providerPath)
	if err != nil {
		return err
	}
	if err := client.RbacV1().ClusterRoles().Delete(ctx, grant.BindRole.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRole %s in %s: %w", grant.BindRole.Name, providerPath, err)
	}
	return nil
}

// CreateBindOfferRoleBinding creates BindRoleBinding in providerPath with subjects. A binding
// left behind by another row would carry other subjects and falsify this one, so unlike the
// ensure helpers an existing binding is an error.
func CreateBindOfferRoleBinding(ctx context.Context, cfg *rest.Config, providerPath string, subjects []rbacv1.Subject) error {
	grant, client, err := offerGrantClient(cfg, providerPath)
	if err != nil {
		return err
	}
	binding := grant.BindRoleBinding.DeepCopy()
	binding.Subjects = subjects
	if _, err := client.RbacV1().ClusterRoleBindings().Create(ctx, binding, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("creating ClusterRoleBinding %s in %s for %v: %w", binding.Name, providerPath, subjects, err)
	}
	return nil
}

// DeleteBindOfferRoleBinding deletes BindRoleBinding from providerPath; absent is fine.
func DeleteBindOfferRoleBinding(ctx context.Context, cfg *rest.Config, providerPath string) error {
	grant, client, err := offerGrantClient(cfg, providerPath)
	if err != nil {
		return err
	}
	if err := client.RbacV1().ClusterRoleBindings().Delete(ctx, grant.BindRoleBinding.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRoleBinding %s in %s: %w", grant.BindRoleBinding.Name, providerPath, err)
	}
	return nil
}

// CreateExportGrant creates ForExport(export, subjects) in providerPath: the APIExport and the
// ClusterRole unless they exist, then the ClusterRoleBinding. As in CreateBindOfferRoleBinding,
// an existing ClusterRoleBinding is an error, since its subjects could falsify the row.
func CreateExportGrant(ctx context.Context, cfg *rest.Config, providerPath, export string, subjects []rbacv1.Subject) error {
	grant, client, err := offerGrantClient(cfg, providerPath)
	if err != nil {
		return err
	}
	own := grant.ForExport(export, subjects)
	kcpClient, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	if err := (applier{client: kcpClient}).ensureExport(ctx, logicalcluster.NewPath(providerPath), own.Export); err != nil {
		return err
	}
	if _, err := client.RbacV1().ClusterRoles().Create(ctx, own.BindRole, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating ClusterRole %s in %s: %w", own.BindRole.Name, providerPath, err)
	}
	if _, err := client.RbacV1().ClusterRoleBindings().Create(ctx, own.BindRoleBinding, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("creating ClusterRoleBinding %s in %s for %v: %w", own.BindRoleBinding.Name, providerPath, subjects, err)
	}
	return nil
}

// DeleteExportBindRoleBinding deletes only the ClusterRoleBinding bind-<export> from providerPath; absent is fine.
func DeleteExportBindRoleBinding(ctx context.Context, cfg *rest.Config, providerPath, export string) error {
	grant, client, err := offerGrantClient(cfg, providerPath)
	if err != nil {
		return err
	}
	return deleteBinding(ctx, client, providerPath, grant.ForExport(export, nil).BindRoleBinding.Name)
}

// DeleteExportGrant deletes everything CreateExportGrant created for export from
// providerPath, the ClusterRoleBinding first and the APIExport last; absent objects are fine.
func DeleteExportGrant(ctx context.Context, cfg *rest.Config, providerPath, export string) error {
	grant, client, err := offerGrantClient(cfg, providerPath)
	if err != nil {
		return err
	}
	own := grant.ForExport(export, nil)
	if err := deleteBinding(ctx, client, providerPath, own.BindRoleBinding.Name); err != nil {
		return err
	}
	if err := client.RbacV1().ClusterRoles().Delete(ctx, own.BindRole.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRole %s in %s: %w", own.BindRole.Name, providerPath, err)
	}
	kcpClient, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	if err := kcpClient.Cluster(logicalcluster.NewPath(providerPath)).ApisV1alpha2().APIExports().Delete(ctx, own.Export.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting APIExport %s in %s: %w", own.Export.Name, providerPath, err)
	}
	return nil
}

// GrantAPIBindingsToBinder creates the binder side of the grant for user in path unless it
// exists: workspace access first, then the apibindings role and its binding.
func GrantAPIBindingsToBinder(ctx context.Context, cfg *rest.Config, path, user string) error {
	grant, client, err := offerGrantClient(cfg, path)
	if err != nil {
		return err
	}
	grant = grant.ForUser(user)
	if err := createBinding(ctx, client, path, grant.BinderWorkspaceAccess); err != nil {
		return err
	}
	if _, err := client.RbacV1().ClusterRoles().Create(ctx, grant.APIBindingsRole, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating ClusterRole %s in %s: %w", grant.APIBindingsRole.Name, path, err)
	}
	return createBinding(ctx, client, path, grant.APIBindingsRoleBinding)
}

// RevokeAPIBindingsFromBinder deletes everything GrantAPIBindingsToBinder created; absent
// objects are fine.
func RevokeAPIBindingsFromBinder(ctx context.Context, cfg *rest.Config, path string) error {
	grant, client, err := offerGrantClient(cfg, path)
	if err != nil {
		return err
	}
	if err := deleteBinding(ctx, client, path, grant.APIBindingsRoleBinding.Name); err != nil {
		return err
	}
	if err := client.RbacV1().ClusterRoles().Delete(ctx, grant.APIBindingsRole.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRole %s in %s: %w", grant.APIBindingsRole.Name, path, err)
	}
	return deleteBinding(ctx, client, path, grant.BinderWorkspaceAccess.Name)
}

// GrantAccountAdminToBinder makes user admin of the workspace at path unless he is:
// workspace access and cluster-admin.
func GrantAccountAdminToBinder(ctx context.Context, cfg *rest.Config, path, user string) error {
	grant, client, err := offerGrantClient(cfg, path)
	if err != nil {
		return err
	}
	grant = grant.ForUser(user)
	if err := createBinding(ctx, client, path, grant.BinderWorkspaceAccess); err != nil {
		return err
	}
	return createBinding(ctx, client, path, grant.AccountAdmin)
}

// RevokeAccountAdminFromBinder deletes everything GrantAccountAdminToBinder created; absent
// objects are fine.
func RevokeAccountAdminFromBinder(ctx context.Context, cfg *rest.Config, path string) error {
	grant, client, err := offerGrantClient(cfg, path)
	if err != nil {
		return err
	}
	if err := deleteBinding(ctx, client, path, grant.AccountAdmin.Name); err != nil {
		return err
	}
	return deleteBinding(ctx, client, path, grant.BinderWorkspaceAccess.Name)
}

func createBinding(ctx context.Context, client kubernetes.Interface, path string, binding *rbacv1.ClusterRoleBinding) error {
	if _, err := client.RbacV1().ClusterRoleBindings().Create(ctx, binding, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating ClusterRoleBinding %s in %s: %w", binding.Name, path, err)
	}
	return nil
}

func deleteBinding(ctx context.Context, client kubernetes.Interface, path, name string) error {
	if err := client.RbacV1().ClusterRoleBindings().Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRoleBinding %s in %s: %w", name, path, err)
	}
	return nil
}

func offerGrantClient(cfg *rest.Config, path string) (OfferGrant, kubernetes.Interface, error) {
	grant, err := LoadOfferGrant()
	if err != nil {
		return OfferGrant{}, nil, err
	}
	client, err := KubeClient(cfg, path)
	if err != nil {
		return OfferGrant{}, nil, err
	}
	return grant, client, nil
}
