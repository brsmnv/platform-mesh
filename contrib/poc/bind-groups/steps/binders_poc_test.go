//go:build poc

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

package steps_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	authnv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/issuer"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const wacName = "poc-oidc"

func wacBinder(t *testing.T, session steps.Session, accountID string) *rest.Config {
	t.Helper()
	iss := issuer.Start(t)
	ensureWorkspaceAuthentication(t, session.Admin, iss)
	attachAuthentication(t, session.Admin, fixtures.TypeAccount)
	bob := steps.BearerConfig(session.Admin, mintBinderToken(t, iss))
	waitForScopedBinder(t, bob, accountID)
	return bob
}

func ensureWorkspaceAuthentication(t *testing.T, cfg *rest.Config, iss *issuer.Issuer) {
	t.Helper()
	wac := fixtures.WorkspaceAuthentication(wacName, iss.URL, iss.Audience, iss.CAPEM)
	require.NoError(t, fixtures.EnsureWorkspaceAuthentication(t.Context(), cfg, wac), "creating the WorkspaceAuthenticationConfiguration %s in root", wacName)
	t.Cleanup(func() {
		if err := fixtures.DeleteWorkspaceAuthentication(context.Background(), cfg, wacName); err != nil {
			t.Errorf("deleting the WorkspaceAuthenticationConfiguration %s: %v", wacName, err)
		}
	})
}

func attachAuthentication(t *testing.T, cfg *rest.Config, types ...tenancyv1alpha1.WorkspaceTypeName) {
	t.Helper()
	require.NoError(t, fixtures.AttachAuthentication(t.Context(), cfg, wacName, types...), "attaching %s to %v", wacName, types)
	t.Cleanup(func() {
		if err := fixtures.DetachAuthentication(context.Background(), cfg, fixtures.TypeOrg, fixtures.TypeAccount); err != nil {
			t.Errorf("detaching %s: %v", wacName, err)
		}
	})
}

func mintBinderToken(t *testing.T, iss *issuer.Issuer) string {
	t.Helper()
	token, err := iss.Token("bob", fixtures.BinderEmail, []string{fixtures.BinderGroupClaim})
	require.NoError(t, err, "minting a token for the binder")
	return token
}

func waitForScopedBinder(t *testing.T, bob *rest.Config, accountID string) authnv1.UserInfo {
	t.Helper()
	kube, err := fixtures.KubeClient(bob, accountID)
	require.NoError(t, err)
	var info authnv1.UserInfo
	require.Eventually(t, func() bool {
		review, err := kube.AuthenticationV1().SelfSubjectReviews().Create(t.Context(), &authnv1.SelfSubjectReview{}, metav1.CreateOptions{})
		if err != nil {
			return false
		}
		info = review.Status.UserInfo
		return info.Username == fixtures.BinderUser && len(info.Extra[binder.ScopesExtra]) > 0
	}, rbacLagTimeout, poll, "bob never arrived in the account scoped by the WAC; the proxy builds a type's authenticator lazily on first use")
	return info
}
