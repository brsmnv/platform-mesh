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
	"fmt"
	"testing"
	"time"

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

const (
	wacName           = "poc-oidc"
	certificateBinder = "bob"
)

func wacBinder(t *testing.T, session steps.Session, tree bindTree) (*rest.Config, authnv1.UserInfo) {
	t.Helper()
	iss := issuer.Start(t)
	ensureWorkspaceAuthentication(t, session.Admin, iss)
	attachAuthentication(t, session.Admin, fixtures.TypeAccount)
	bob := steps.BearerConfig(session.Admin, mintBinderToken(t, iss))
	return bob, waitForScopedBinder(t, bob, tree)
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

func waitForScopedBinder(t *testing.T, bob *rest.Config, tree bindTree) authnv1.UserInfo {
	t.Helper()
	kube, err := fixtures.KubeClient(bob, tree.accountID)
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

func wacPreconditions(tree bindTree, identity authnv1.UserInfo) [][]string {
	return [][]string{
		{"APIExport bob binds", fmt.Sprintf("`%s` in `%s`, no resource schema, no permission claim", tree.export.Export, tree.provider)},
		{"ClusterRole in the provider workspace", "`bind-offer`: verb `bind` on `apis.kcp.io` `apiexports`, resourceNames `offer`; bound per row to the row's subjects"},
		{"provider workspace, where the bind SubjectAccessReview is decided", fmt.Sprintf("`%s`, cluster `%s`", tree.provider, tree.providerID)},
		{"org", fmt.Sprintf("`%s`, cluster `%s`", tree.org, tree.orgID)},
		{"account, where bob creates the APIBinding", fmt.Sprintf("`%s`, cluster `%s`", tree.account, tree.accountID)},
		{"bob's credential", fmt.Sprintf("JWT from the mock issuer, email `%s`, groups `%s`; the WAC `%s` on `%s` maps them under `%s`", fixtures.BinderEmail, fixtures.BinderGroupClaim, wacName, fixtures.TypeAccount, fixtures.OIDCPrefix)},
		{"bob, as his SelfSubjectReview in the account echoes him", identityCell(identity)},
		{"bob's grants in the account", fmt.Sprintf("workspace access and create on `apibindings`, bound by name to User `%s`", fixtures.BinderUser)},
	}
}

func wacBobRows(identity authnv1.UserInfo) [][]string {
	return [][]string{
		{"bob's credential", fmt.Sprintf("JWT from the mock issuer, email `%s`, groups `%s`; the WAC `%s` on `%s` maps them under `%s`", fixtures.BinderEmail, fixtures.BinderGroupClaim, wacName, fixtures.TypeAccount, fixtures.OIDCPrefix)},
		{"bob, as his SelfSubjectReview in the account echoes him", identityCell(identity)},
		{"bob's grants in the account", fmt.Sprintf("workspace access and create on `apibindings`, bound by name to User `%s`", fixtures.BinderUser)},
	}
}

func grantAPIBindingsToUser(t *testing.T, cfg *rest.Config, path, user string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := fixtures.RevokeAPIBindingsFromBinder(ctx, cfg, path); err != nil {
			t.Errorf("revoking %s's grants in %s: %v", user, path, err)
		}
	})
	require.NoError(t, fixtures.GrantAPIBindingsToBinder(t.Context(), cfg, path, user), "granting apibindings and workspace access to %s in %s", user, path)
}

func grantSelfImpersonationToBinder(t *testing.T, cfg *rest.Config, path string, extras ...string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := fixtures.RevokeSelfImpersonationFromBinder(ctx, cfg, path); err != nil {
			t.Errorf("revoking the binder's self-impersonation in %s: %v", path, err)
		}
	})
	require.NoError(t, fixtures.GrantSelfImpersonationToBinder(t.Context(), cfg, path, fixtures.BinderUser, extras...), "granting %s self-impersonation in %s, with the extras %v", fixtures.BinderUser, path, extras)
}

func selfImpersonating(t *testing.T, bob *rest.Config, warrants ...binder.Warrant) *rest.Config {
	t.Helper()
	return impersonating(t, bob, binder.Forged{User: fixtures.BinderUser, Groups: []string{fixtures.BinderGroup}, Warrants: warrants})
}

func impersonating(t *testing.T, cfg *rest.Config, as binder.Forged) *rest.Config {
	t.Helper()
	impersonate, err := as.Impersonation()
	require.NoError(t, err)
	out := rest.CopyConfig(cfg)
	out.Impersonate = impersonate
	return out
}

func selfSubjectReviewUntil(t *testing.T, cfg *rest.Config, clusterID string) (authnv1.UserInfo, error) {
	t.Helper()
	deadline := time.Now().Add(rbacLagTimeout)
	for {
		seen, err := selfSubjectReview(t, cfg, clusterID)
		if err == nil || time.Now().After(deadline) {
			return seen, err
		}
		time.Sleep(poll)
	}
}

func selfSubjectReview(t *testing.T, cfg *rest.Config, clusterID string) (authnv1.UserInfo, error) {
	t.Helper()
	kube, err := fixtures.KubeClient(cfg, clusterID)
	require.NoError(t, err)
	review, err := kube.AuthenticationV1().SelfSubjectReviews().Create(t.Context(), &authnv1.SelfSubjectReview{}, metav1.CreateOptions{})
	if err != nil {
		return authnv1.UserInfo{}, err
	}
	return review.Status.UserInfo, nil
}

func reviewCell(info authnv1.UserInfo, err error) string {
	if err != nil {
		return "SelfSubjectReview refused: " + cell(statusMessage(err))
	}
	return identityCell(info)
}
