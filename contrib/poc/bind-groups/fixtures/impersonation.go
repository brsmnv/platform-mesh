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

	authenticationv1 "k8s.io/api/authentication/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
)

const (
	// BinderGroup is the binder's groups claim as the WAC maps it.
	BinderGroup = OIDCPrefix + BinderGroupClaim

	selfImpersonationRoleManifest    = "rbac/impersonate-self-bob-role.yaml"
	selfImpersonationBindingManifest = "rbac/impersonate-self-bob-binding.yaml"

	userExtrasResourcePrefix = "userextras/"
	impersonateVerb          = "impersonate"
)

// SelfImpersonationGrant lets the WAC binder impersonate his own name and group with a
// warrant extra, decoded from the manifests in rbac/.
type SelfImpersonationGrant struct {
	Role    *rbacv1.ClusterRole
	Binding *rbacv1.ClusterRoleBinding
}

// LoadSelfImpersonationGrant decodes the self-impersonation manifests in rbac/.
func LoadSelfImpersonationGrant() (SelfImpersonationGrant, error) {
	role, err := decodeManifest[*rbacv1.ClusterRole](selfImpersonationRoleManifest)
	if err != nil {
		return SelfImpersonationGrant{}, err
	}
	binding, err := decodeManifest[*rbacv1.ClusterRoleBinding](selfImpersonationBindingManifest)
	if err != nil {
		return SelfImpersonationGrant{}, err
	}
	return SelfImpersonationGrant{Role: role, Binding: binding}, nil
}

// WithExtras is a copy of g whose role also lets the binder impersonate the user extras keys.
func (g SelfImpersonationGrant) WithExtras(keys ...string) SelfImpersonationGrant {
	role := g.Role.DeepCopy()
	for _, key := range keys {
		role.Rules = append(role.Rules, rbacv1.PolicyRule{APIGroups: []string{authenticationv1.GroupName}, Resources: []string{userExtrasResourcePrefix + key}, Verbs: []string{impersonateVerb}})
	}
	return SelfImpersonationGrant{Role: role, Binding: g.Binding}
}

// GrantSelfImpersonationToBinder creates the self-impersonation role in path, letting user also
// impersonate the user extras keys, and binds it to user, unless they exist.
func GrantSelfImpersonationToBinder(ctx context.Context, cfg *rest.Config, path, user string, extras ...string) error {
	loaded, err := LoadSelfImpersonationGrant()
	if err != nil {
		return err
	}
	grant := loaded.WithExtras(extras...)
	client, err := KubeClient(cfg, path)
	if err != nil {
		return err
	}
	if _, err := client.RbacV1().ClusterRoles().Create(ctx, grant.Role, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating ClusterRole %s in %s: %w", grant.Role.Name, path, err)
	}
	binding := grant.Binding.DeepCopy()
	binding.Subjects = []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: user}}
	return createBinding(ctx, client, path, binding)
}

// RevokeSelfImpersonationFromBinder deletes what GrantSelfImpersonationToBinder created;
// absent objects are fine.
func RevokeSelfImpersonationFromBinder(ctx context.Context, cfg *rest.Config, path string) error {
	grant, err := LoadSelfImpersonationGrant()
	if err != nil {
		return err
	}
	client, err := KubeClient(cfg, path)
	if err != nil {
		return err
	}
	if err := deleteBinding(ctx, client, path, grant.Binding.Name); err != nil {
		return err
	}
	if err := client.RbacV1().ClusterRoles().Delete(ctx, grant.Role.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ClusterRole %s in %s: %w", grant.Role.Name, path, err)
	}
	return nil
}
