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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/sdk/apis/core"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"
)

const (
	// OIDCPrefix is what the WAC puts in front of every username and group it maps, so an
	// identity it produced is told apart from a client-certificate one in the forwarded
	// headers.
	OIDCPrefix = "oidc:"

	usernameClaim = "email"
	groupsClaim   = "groups"
)

// WorkspaceAuthentication is a WorkspaceAuthenticationConfiguration with one JWT
// authenticator trusting issuerURL through caPEM, accepting only audience, and mapping the
// email claim to the username and the groups claim to the groups, both under OIDCPrefix. It
// takes plain values so this package stays independent of the issuer package. The shape is
// the one kcp's own e2e uses.
func WorkspaceAuthentication(name, issuerURL, audience string, caPEM []byte) *tenancyv1alpha1.WorkspaceAuthenticationConfiguration {
	return &tenancyv1alpha1.WorkspaceAuthenticationConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: tenancyv1alpha1.WorkspaceAuthenticationConfigurationSpec{
			JWT: []tenancyv1alpha1.JWTAuthenticator{{
				Issuer: tenancyv1alpha1.Issuer{
					URL:                  issuerURL,
					Audiences:            []string{audience},
					CertificateAuthority: string(caPEM),
				},
				ClaimMappings: tenancyv1alpha1.ClaimMappings{
					Username: tenancyv1alpha1.PrefixedClaimOrExpression{Claim: usernameClaim, Prefix: prefix(OIDCPrefix)},
					Groups:   tenancyv1alpha1.PrefixedClaimOrExpression{Claim: groupsClaim, Prefix: prefix(OIDCPrefix)},
				},
			}},
		},
	}
}

func prefix(s string) *string {
	return &s
}

// WithAuthentication returns a copy of wt whose spec.authenticationConfigurations is exactly
// the one reference to name, and whether that differs from wt.
func WithAuthentication(wt *tenancyv1alpha1.WorkspaceType, name string) (*tenancyv1alpha1.WorkspaceType, bool) {
	want := []tenancyv1alpha1.AuthenticationConfigurationReference{{Name: name}}
	out := wt.DeepCopy()
	if slices.Equal(out.Spec.AuthenticationConfigurations, want) {
		return out, false
	}
	out.Spec.AuthenticationConfigurations = want
	return out, true
}

// WithoutAuthentication returns a copy of wt with no spec.authenticationConfigurations, and
// whether wt had any.
func WithoutAuthentication(wt *tenancyv1alpha1.WorkspaceType) (*tenancyv1alpha1.WorkspaceType, bool) {
	out := wt.DeepCopy()
	if len(out.Spec.AuthenticationConfigurations) == 0 {
		return out, false
	}
	out.Spec.AuthenticationConfigurations = nil
	return out, true
}

// EnsureWorkspaceAuthentication creates wac in root unless it exists. Like Apply it never
// updates.
func EnsureWorkspaceAuthentication(ctx context.Context, cfg *rest.Config, wac *tenancyv1alpha1.WorkspaceAuthenticationConfiguration) error {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	_, err = client.Cluster(core.RootCluster.Path()).TenancyV1alpha1().WorkspaceAuthenticationConfigurations().Create(ctx, wac, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating WorkspaceAuthenticationConfiguration %s in root: %w", wac.Name, err)
	}
	return nil
}

// DeleteWorkspaceAuthentication removes the named configuration from root; an absent one is
// fine, so cleanup after a failed setup succeeds.
func DeleteWorkspaceAuthentication(ctx context.Context, cfg *rest.Config, name string) error {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	err = client.Cluster(core.RootCluster.Path()).TenancyV1alpha1().WorkspaceAuthenticationConfigurations().Delete(ctx, name, metav1.DeleteOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting WorkspaceAuthenticationConfiguration %s in root: %w", name, err)
	}
	return nil
}

// AttachAuthentication makes name the only authentication configuration of the named
// WorkspaceTypes in root. Types already set that way are left untouched, so the proxy's
// index sees no spurious update.
func AttachAuthentication(ctx context.Context, cfg *rest.Config, name string, types ...tenancyv1alpha1.WorkspaceTypeName) error {
	return updateTypes(ctx, cfg, types, func(wt *tenancyv1alpha1.WorkspaceType) (*tenancyv1alpha1.WorkspaceType, bool) {
		return WithAuthentication(wt, name)
	})
}

// DetachAuthentication clears the authentication configurations of the named WorkspaceTypes
// in root. Types with none are left untouched.
func DetachAuthentication(ctx context.Context, cfg *rest.Config, types ...tenancyv1alpha1.WorkspaceTypeName) error {
	return updateTypes(ctx, cfg, types, WithoutAuthentication)
}

// updateTypes reads each named type from root and writes back what change makes of it, when
// it reports a difference. One read-modify-write per type, no retry: the fixture types have
// no other writer during a run.
func updateTypes(ctx context.Context, cfg *rest.Config, types []tenancyv1alpha1.WorkspaceTypeName, change func(*tenancyv1alpha1.WorkspaceType) (*tenancyv1alpha1.WorkspaceType, bool)) error {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	workspaceTypes := client.Cluster(core.RootCluster.Path()).TenancyV1alpha1().WorkspaceTypes()
	for _, name := range types {
		current, err := workspaceTypes.Get(ctx, tenancyv1alpha1.ObjectName(name), metav1.GetOptions{})
		if err != nil {
			return fmt.Errorf("reading WorkspaceType %s in root: %w", name, err)
		}
		updated, changed := change(current)
		if !changed {
			continue
		}
		if _, err := workspaceTypes.Update(ctx, updated, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("updating the authentication configurations of WorkspaceType %s in root: %w", name, err)
		}
	}
	return nil
}
