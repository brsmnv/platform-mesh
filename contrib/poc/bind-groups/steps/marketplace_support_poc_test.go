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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	authnv1 "k8s.io/api/authentication/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const (
	reconcileInterval = 250 * time.Millisecond
	noGrant           = "(no ClusterRoleBinding)"
	noSubjects        = "ClusterRoleBinding `%s` with no subject"
)

var marketplaceHeader = []string{"row", "MarketplacePolicy subjects in the org", "what the marketplace wrote in the provider workspace", "bob binds from", "expected", "status", "kcp's message", "phase", "after"}

type marketplaceService struct {
	urls fixtures.Marketplace
	mu   sync.Mutex
	last error
}

func (s *marketplaceService) report(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = err
}

func (s *marketplaceService) lastFailure() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		return "the marketplace reported no failure"
	}
	return "the marketplace's last failure: " + s.last.Error()
}

func startMarketplace(t *testing.T, session steps.Session, tree bindTree) *marketplaceService {
	t.Helper()
	urls, err := fixtures.ApplyMarketplace(t.Context(), session.Admin, tree.org, tree.provider)
	require.NoError(t, err, "creating the marketplace workspace %s, binding its policy export in %s and its providers export in %s", fixtures.MarketplacePath, tree.org, tree.provider)
	identity, err := harness.UserConfig(session.Admin, session.WorkDir, fixtures.MarketplaceUser)
	require.NoError(t, err, "signing a client certificate for the marketplace service")
	policies, err := marketplace.PoliciesThrough(identity, urls.PoliciesURL)
	require.NoError(t, err)
	providers, err := marketplace.ProvidersThrough(identity, urls.ProvidersURL)
	require.NoError(t, err)
	service := &marketplaceService{urls: urls}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		marketplace.Reconciler{Policies: policies, Providers: providers}.Run(ctx, reconcileInterval, service.report)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
	return service
}

func ensureExport(t *testing.T, cfg *rest.Config, provider, name string) tenancyv1alpha1.APIExportReference {
	t.Helper()
	require.NoError(t, fixtures.EnsureExport(t.Context(), cfg, provider, name), "creating the APIExport %s in %s", name, provider)
	return fixtures.ExportReference(provider, name)
}

func bindPolicy(name string, tree bindTree, export tenancyv1alpha1.APIExportReference, subjects ...marketplace.Subject) marketplace.Policy {
	return marketplace.Policy{
		Cluster: tree.orgID,
		Name:    name,
		Spec: marketplace.PolicySpec{
			Subjects: subjects,
			Exports: []marketplace.ExportRule{{
				Export: marketplace.ExportReference{Path: tree.providerID, Name: export.Export},
				Bind:   marketplace.Allow,
			}},
		},
	}
}

func grantNameOf(policy marketplace.Policy) string {
	return marketplace.Grants(policy)[0].Name()
}

func createPolicy(t *testing.T, cfg *rest.Config, org string, policy marketplace.Policy) {
	t.Helper()
	require.NoError(t, fixtures.CreatePolicy(t.Context(), cfg, org, policy), "creating the MarketplacePolicy %s in %s", policy.Name, org)
}

func updatePolicy(t *testing.T, cfg *rest.Config, org string, policy marketplace.Policy) {
	t.Helper()
	require.NoError(t, fixtures.UpdatePolicy(t.Context(), cfg, org, policy), "updating the MarketplacePolicy %s in %s", policy.Name, org)
}

func deletePolicyOnCleanup(t *testing.T, cfg *rest.Config, org, name string) {
	t.Helper()
	t.Cleanup(func() { deletePolicy(t, cfg, org, name) })
}

func deletePolicy(t *testing.T, cfg *rest.Config, org, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if err := fixtures.DeletePolicy(ctx, cfg, org, name); err != nil {
		t.Errorf("deleting the MarketplacePolicy %s in %s: %v", name, org, err)
	}
}

func waitForGrant(t *testing.T, cfg *rest.Config, service *marketplaceService, provider, name string, groups ...string) []rbacv1.Subject {
	t.Helper()
	kube, err := fixtures.KubeClient(cfg, provider)
	require.NoError(t, err)
	want := make([]rbacv1.Subject, 0, len(groups))
	for _, group := range groups {
		want = append(want, groupSubject(group))
	}
	var got []rbacv1.Subject
	var lastErr error
	written := func() bool {
		binding, err := kube.RbacV1().ClusterRoleBindings().Get(t.Context(), name, metav1.GetOptions{})
		if err != nil {
			lastErr = err
			return false
		}
		lastErr = nil
		got = binding.Subjects
		if len(got) != len(want) {
			return false
		}
		for i := range want {
			if got[i] != want[i] {
				return false
			}
		}
		_, err = kube.RbacV1().ClusterRoles().Get(t.Context(), name, metav1.GetOptions{})
		lastErr = err
		return err == nil
	}
	if !waitUntil(written) {
		require.FailNow(t, "the marketplace did not write the grant", "ClusterRole and ClusterRoleBinding %s in %s naming %s: last read subjects %s, last error %v; %s", name, provider, grantCell(name, want), subjectsCell(got), lastErr, service.lastFailure())
	}
	return got
}

func waitForNoGrant(t *testing.T, cfg *rest.Config, service *marketplaceService, provider, name string) {
	t.Helper()
	kube, err := fixtures.KubeClient(cfg, provider)
	require.NoError(t, err)
	gone := func() bool {
		_, bindingErr := kube.RbacV1().ClusterRoleBindings().Get(t.Context(), name, metav1.GetOptions{})
		_, roleErr := kube.RbacV1().ClusterRoles().Get(t.Context(), name, metav1.GetOptions{})
		return apierrors.IsNotFound(bindingErr) && apierrors.IsNotFound(roleErr)
	}
	if !waitUntil(gone) {
		require.FailNow(t, "the marketplace did not remove the grant", "ClusterRole and ClusterRoleBinding %s in %s; %s", name, provider, service.lastFailure())
	}
}

func waitUntil(condition func() bool) bool {
	deadline := time.Now().Add(rbacLagTimeout)
	for {
		if condition() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(poll)
	}
}

func createAccount(t *testing.T, cfg *rest.Config, parent, name string) (string, string) {
	t.Helper()
	workspaces := clusterClient(t, cfg).Cluster(logicalcluster.NewPath(parent)).TenancyV1alpha1().Workspaces()
	ws := &tenancyv1alpha1.Workspace{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       tenancyv1alpha1.WorkspaceSpec{Type: typeRef(fixtures.TypeAccount)},
	}
	_, err := workspaces.Create(t.Context(), ws, metav1.CreateOptions{})
	if !apierrors.IsAlreadyExists(err) {
		require.NoError(t, err, "creating the account %s in %s", name, parent)
	}
	var cluster string
	require.Eventually(t, func() bool {
		current, err := workspaces.Get(t.Context(), name, metav1.GetOptions{})
		if err != nil {
			return false
		}
		cluster = current.Spec.Cluster
		return current.Status.Phase == "Ready"
	}, readyTimeout, poll, "the account %s in %s never became Ready", name, parent)
	return logicalcluster.NewPath(parent).Join(name).String(), cluster
}

func bobArrivesIn(t, owner *testing.T, session steps.Session, bob *rest.Config, account, accountID string) {
	t.Helper()
	owner.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := fixtures.RevokeAPIBindingsFromBinder(ctx, session.Admin, account); err != nil {
			owner.Errorf("revoking the binder's grants in %s: %v", account, err)
		}
	})
	require.NoError(t, fixtures.GrantAPIBindingsToBinder(t.Context(), session.Admin, account, fixtures.BinderUser), "granting apibindings and workspace access to %s in %s", fixtures.BinderUser, account)
	waitForScopedBinder(t, bob, bindTree{accountID: accountID})
	bindings := clusterClient(t, bob).Cluster(logicalcluster.NewPath(accountID)).ApisV1alpha2().APIBindings()
	require.Eventually(t, func() bool {
		_, err := bindings.List(t.Context(), metav1.ListOptions{})
		return err == nil
	}, rbacLagTimeout, poll, "bob never got to list APIBindings in %s; a refusal of his bind there must come from the bind check and not from his own grants", account)
}

func subjectsOfPolicyCell(subjects []marketplace.Subject) string {
	parts := make([]string, 0, len(subjects))
	for _, subject := range subjects {
		if subject.Path != "" {
			parts = append(parts, fmt.Sprintf("`path: %q`", subject.Path))
			continue
		}
		parts = append(parts, fmt.Sprintf("`cluster: %q`", subject.Cluster))
	}
	return strings.Join(parts, ", ")
}

func grantCell(name string, subjects []rbacv1.Subject) string {
	if len(subjects) == 0 {
		return fmt.Sprintf(noSubjects, name)
	}
	return fmt.Sprintf("ClusterRoleBinding `%s` naming %s", name, subjectsCell(subjects))
}

func marketplacePreconditions(tree bindTree, service *marketplaceService, identity authnv1.UserInfo) [][]string {
	rows := [][]string{
		{"marketplace workspace", fmt.Sprintf("`%s`, holding the APIExports `%s` and `%s`; the objects are in `fixtures/marketplace/marketplace-workspace.yaml`", fixtures.MarketplacePath, fixtures.PolicyExportName, fixtures.ProvidersExportName)},
		{"the marketplace service", fmt.Sprintf("the reconciler of the package `marketplace`, running in the test process as User `%s`: a client certificate with no group and no admin credential. Its only grants are in `%s`: workspace access and `apiexports/content` on its two APIExports", fixtures.MarketplaceUser, fixtures.MarketplacePath)},
		{"where the marketplace reads MarketplacePolicies", fmt.Sprintf("`%s/clusters/*`, the virtual workspace of `%s`", service.urls.PoliciesURL, fixtures.PolicyExportName)},
		{"where the marketplace writes ClusterRoles and ClusterRoleBindings", fmt.Sprintf("`%s/clusters/%s`, the virtual workspace of `%s`", service.urls.ProvidersURL, tree.providerID, fixtures.ProvidersExportName)},
		{"org, where the org admin writes the MarketplacePolicy", fmt.Sprintf("`%s`, cluster `%s`; it binds `%s` (`fixtures/marketplace/org-workspace.yaml`). The org admin is the admin credential of the test", tree.org, tree.orgID, fixtures.PolicyExportName)},
		{"provider workspace, where the bind SubjectAccessReview is decided", fmt.Sprintf("`%s`, cluster `%s`; it binds `%s` and accepts its claims on `clusterroles` and `clusterrolebindings` (`fixtures/marketplace/provider-workspace.yaml`)", tree.provider, tree.providerID, fixtures.ProvidersExportName)},
		{"APIExport bob binds", fmt.Sprintf("a row's own, in `%s`; no resource schema, no permission claim. The test creates only the APIExport: the ClusterRole and the ClusterRoleBinding that allow its bind come from the marketplace", tree.provider)},
		{"what the marketplace writes for a policy", "one ClusterRole and one ClusterRoleBinding per APIExport the policy allows the bind of, both named `marketplace:<org cluster>:<policy>:<export>`: the ClusterRole allows verb `bind` on `apis.kcp.io` `apiexports`, resourceNames that APIExport only, and the ClusterRoleBinding gives it to one group per subject kcp has a group for"},
		{"account, where bob creates the APIBinding", fmt.Sprintf("`%s`, cluster `%s`", tree.account, tree.accountID)},
	}
	return append(rows, wacBobRows(identity)...)
}
