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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

const caPEM = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"

func TestWorkspaceAuthenticationIsOneJWTAuthenticatorMappingEmailAndGroupsWithTheOIDCPrefix(t *testing.T) {
	got := fixtures.WorkspaceAuthentication("poc-oidc", "https://issuer.example:8443", "poc-audience", []byte(caPEM))

	require.Equal(t, "poc-oidc", got.Name)
	require.Len(t, got.Spec.JWT, 1, "exactly one authenticator")
	jwt := got.Spec.JWT[0]
	require.Equal(t, "https://issuer.example:8443", jwt.Issuer.URL)
	require.Equal(t, []string{"poc-audience"}, jwt.Issuer.Audiences, "the audience must be exactly the one the issuer mints")
	require.Equal(t, caPEM, jwt.Issuer.CertificateAuthority, "the CA must be the PEM as given")
	require.Equal(t, "email", jwt.ClaimMappings.Username.Claim)
	require.NotNil(t, jwt.ClaimMappings.Username.Prefix, "username prefix must be set explicitly")
	require.Equal(t, "oidc:", *jwt.ClaimMappings.Username.Prefix)
	require.Equal(t, "groups", jwt.ClaimMappings.Groups.Claim)
	require.NotNil(t, jwt.ClaimMappings.Groups.Prefix, "groups prefix must be set explicitly")
	require.Equal(t, "oidc:", *jwt.ClaimMappings.Groups.Prefix)
}

func TestWithAuthenticationMakesTheNamedConfigurationTheOnlyReferenceOfTheType(t *testing.T) {
	tests := []struct {
		name        string
		existing    []tenancyv1alpha1.AuthenticationConfigurationReference
		wantChanged bool
	}{
		{
			name:        "a type without references gets the one reference",
			existing:    nil,
			wantChanged: true,
		},
		{
			name:        "a type already referencing it is unchanged",
			existing:    []tenancyv1alpha1.AuthenticationConfigurationReference{{Name: "poc-oidc"}},
			wantChanged: false,
		},
		{
			name:        "a different list is replaced",
			existing:    []tenancyv1alpha1.AuthenticationConfigurationReference{{Name: "other"}, {Name: "poc-oidc"}},
			wantChanged: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := workspaceType("org", tc.existing)
			before := in.DeepCopy()

			got, changed := fixtures.WithAuthentication(in, "poc-oidc")

			require.Equal(t, tc.wantChanged, changed)
			require.Equal(t, []tenancyv1alpha1.AuthenticationConfigurationReference{{Name: "poc-oidc"}}, got.Spec.AuthenticationConfigurations)
			require.Equal(t, "org", got.Name, "everything but the references is carried over")
			require.Equal(t, before, in, "the input must not be mutated")
		})
	}
}

func TestWithoutAuthenticationClearsTheReferencesOfTheType(t *testing.T) {
	tests := []struct {
		name        string
		existing    []tenancyv1alpha1.AuthenticationConfigurationReference
		wantChanged bool
	}{
		{
			name:        "a type with references loses them",
			existing:    []tenancyv1alpha1.AuthenticationConfigurationReference{{Name: "poc-oidc"}},
			wantChanged: true,
		},
		{
			name:        "a type without references is unchanged",
			existing:    nil,
			wantChanged: false,
		},
		{
			name:        "an empty but non-nil list counts as already clear",
			existing:    []tenancyv1alpha1.AuthenticationConfigurationReference{},
			wantChanged: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := workspaceType("account", tc.existing)
			before := in.DeepCopy()

			got, changed := fixtures.WithoutAuthentication(in)

			require.Equal(t, tc.wantChanged, changed)
			require.Empty(t, got.Spec.AuthenticationConfigurations)
			require.Equal(t, "account", got.Name, "everything but the references is carried over")
			require.Equal(t, before, in, "the input must not be mutated")
		})
	}
}

func workspaceType(name string, refs []tenancyv1alpha1.AuthenticationConfigurationReference) *tenancyv1alpha1.WorkspaceType {
	return &tenancyv1alpha1.WorkspaceType{
		ObjectMeta: metav1.ObjectMeta{Name: name, ResourceVersion: "7"},
		Spec: tenancyv1alpha1.WorkspaceTypeSpec{
			AuthenticationConfigurations: refs,
			LimitAllowedParents:          &tenancyv1alpha1.WorkspaceTypeSelector{Types: []tenancyv1alpha1.WorkspaceTypeReference{{Name: "org", Path: "root"}}},
		},
	}
}
