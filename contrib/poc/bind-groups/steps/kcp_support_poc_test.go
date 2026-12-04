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
	"time"

	"github.com/stretchr/testify/require"

	authnv1 "k8s.io/api/authentication/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

const (
	otherOrgName      = "other-corp"
	belowAccountName  = "team"
	certificateBinder = "bob"
)

func ensureOtherOrg(t *testing.T, cfg *rest.Config, spec fixtures.Spec) string {
	t.Helper()
	parent := logicalcluster.NewPath(fixtures.OrgsPath)
	client := clusterClient(t, cfg)
	workspaces := client.Cluster(parent).TenancyV1alpha1().Workspaces()
	ws := &tenancyv1alpha1.Workspace{
		ObjectMeta: metav1.ObjectMeta{Name: otherOrgName},
		Spec:       tenancyv1alpha1.WorkspaceSpec{Type: typeRef(fixtures.TypeOrg), Location: fixtures.OnShardOrAny(spec.DefaultShard)},
	}
	_, err := workspaces.Create(t.Context(), ws, metav1.CreateOptions{})
	if !apierrors.IsAlreadyExists(err) {
		require.NoError(t, err, "creating the second org %s", otherOrgName)
	}
	var cluster string
	require.Eventually(t, func() bool {
		current, err := workspaces.Get(t.Context(), otherOrgName, metav1.GetOptions{})
		if err != nil {
			return false
		}
		cluster = current.Spec.Cluster
		return current.Status.Phase == "Ready"
	}, readyTimeout, poll, "the second org %s never became Ready", otherOrgName)
	return cluster
}

func shardOf(t *testing.T, cfg *rest.Config, path string) fixtures.Shard {
	t.Helper()
	shard, err := fixtures.ShardOf(t.Context(), cfg, path)
	require.NoError(t, err, "reading the shard of %s", path)
	return shard
}

func twoShardSpec() fixtures.Spec {
	return fixtures.Spec{
		Shards:       map[string]string{fixtures.DefaultProviderPath: fixtures.SecondShard, "root:orgs:acme-corp": fixtures.SecondShard},
		DefaultShard: fixtures.RootShard,
	}
}

func createExportGrant(t *testing.T, cfg *rest.Config, provider, export string, subjects []rbacv1.Subject) tenancyv1alpha1.APIExportReference {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := fixtures.DeleteExportGrant(ctx, cfg, provider, export); err != nil {
			t.Errorf("deleting the APIExport %s and its bind ClusterRole and ClusterRoleBinding in %s: %v", export, provider, err)
		}
	})
	require.NoError(t, fixtures.CreateExportGrant(t.Context(), cfg, provider, export, subjects), "creating the APIExport %s, ClusterRole and ClusterRoleBinding bind-%s in %s for %s", export, export, provider, subjectsCell(subjects))
	return fixtures.ExportReference(provider, export)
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

func extraValues(v authnv1.ExtraValue) []string { return []string(v) }
