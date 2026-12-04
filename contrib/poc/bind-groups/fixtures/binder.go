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

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const (
	// BinderEmail and BinderGroupClaim are the claims of the binder's token; the WAC maps the
	// email under OIDCPrefix to BinderUser.
	BinderEmail      = "bob@example.com"
	BinderGroupClaim = "devs"
	BinderUser       = OIDCPrefix + BinderEmail

	binderWorkspaceAccessManifest = "rbac/workspace-access-bob.yaml"
	apiBindingsRoleManifest       = "rbac/apibindings-role.yaml"
	apiBindingsBindingManifest    = "rbac/apibindings-binding.yaml"
)

// BinderGrant is what the binder needs in a workspace of his own to create an APIBinding
// there, decoded from the manifests in rbac/.
type BinderGrant struct {
	// WorkspaceAccess binds kcp's bootstrap role system:kcp:workspace:access, the entry check
	// every request into a workspace passes before RBAC.
	WorkspaceAccess *rbacv1.ClusterRoleBinding
	// APIBindingsRole grants create, get, list, watch and delete on apibindings, the
	// consumer-side half of kcp's APIBinding admission.
	APIBindingsRole *rbacv1.ClusterRole
	// APIBindingsRoleBinding binds APIBindingsRole.
	APIBindingsRoleBinding *rbacv1.ClusterRoleBinding
}

// LoadBinderGrant decodes the binder's manifests in rbac/. Their bindings name no one.
func LoadBinderGrant() (BinderGrant, error) {
	access, err := decodeManifest[*rbacv1.ClusterRoleBinding](binderWorkspaceAccessManifest)
	if err != nil {
		return BinderGrant{}, err
	}
	role, err := decodeManifest[*rbacv1.ClusterRole](apiBindingsRoleManifest)
	if err != nil {
		return BinderGrant{}, err
	}
	binding, err := decodeManifest[*rbacv1.ClusterRoleBinding](apiBindingsBindingManifest)
	if err != nil {
		return BinderGrant{}, err
	}
	return BinderGrant{WorkspaceAccess: access, APIBindingsRole: role, APIBindingsRoleBinding: binding}, nil
}

// ForUser is a copy of g whose bindings name user, the binder as kcp sees him in his own
// workspace.
func (g BinderGrant) ForUser(user string) BinderGrant {
	subject := []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: user}}
	access := g.WorkspaceAccess.DeepCopy()
	access.Subjects = subject
	binding := g.APIBindingsRoleBinding.DeepCopy()
	binding.Subjects = subject
	return BinderGrant{WorkspaceAccess: access, APIBindingsRole: g.APIBindingsRole, APIBindingsRoleBinding: binding}
}

// GrantAPIBindingsToBinder creates the grant for user in path unless it exists: workspace
// access first, then the apibindings role and its binding.
func GrantAPIBindingsToBinder(ctx context.Context, cfg *rest.Config, path, user string) error {
	grant, client, err := binderGrantClient(cfg, path)
	if err != nil {
		return err
	}
	grant = grant.ForUser(user)
	if err := createBinding(ctx, client, path, grant.WorkspaceAccess); err != nil {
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
	grant, client, err := binderGrantClient(cfg, path)
	if err != nil {
		return err
	}
	if err := deleteBinding(ctx, client, path, grant.APIBindingsRoleBinding.Name); err != nil {
		return err
	}
	if err := client.RbacV1().ClusterRoles().Delete(ctx, grant.APIBindingsRole.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRole %s in %s: %w", grant.APIBindingsRole.Name, path, err)
	}
	return deleteBinding(ctx, client, path, grant.WorkspaceAccess.Name)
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

func binderGrantClient(cfg *rest.Config, path string) (BinderGrant, kubernetes.Interface, error) {
	grant, err := LoadBinderGrant()
	if err != nil {
		return BinderGrant{}, nil, err
	}
	client, err := KubeClient(cfg, path)
	if err != nil {
		return BinderGrant{}, nil, err
	}
	return grant, client, nil
}
