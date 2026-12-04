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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/rest"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const (
	wrongPath                  = "root:orgs:" + otherOrgName
	logicalClusterWriteRefusal = "may write LogicalClusters"
)

func TestAnAccountAdminPatchesKcpPathOnTheAccountsLogicalCluster(t *testing.T) {
	session := steps.Start(t, stubOptions(1))
	tree := buildTree(t, session, fixtures.Spec{})
	grantAccountAdminToBinder(t, session.Admin, tree.account)
	bob := wacBinder(t, session, tree.accountID)
	before := logicalClusterPath(t, session.Admin, tree.accountID)

	t.Run("bob's patch is refused, only system:kcp:admin or system identities may write LogicalClusters", func(t *testing.T) {
		t.Cleanup(func() { restoreLogicalClusterPath(t, session.Admin, tree.accountID, before) })

		err := patchLogicalClusterPathUntil(t, bob, tree.accountID, wrongPath)

		rightAfter := logicalClusterPath(t, session.Admin, tree.accountID)
		time.Sleep(refusalHold)
		afterHold := logicalClusterPath(t, session.Admin, tree.accountID)
		require.True(t, apierrors.IsForbidden(err), "bob, cluster-admin of his account %s, patching %s on its LogicalCluster to %s must be refused with 403, since APIBinding admission builds the path groups from that value, got %v", tree.account, fixtures.PathAnnotationKey, wrongPath, err)
		require.Contains(t, statusMessage(err), logicalClusterWriteRefusal, "the refusal must come from the LogicalCluster admission plugin, which lets only system:kcp:admin and system identities write LogicalClusters")
		require.Equal(t, before, rightAfter, "the LogicalCluster must keep its kcp.io/path right after the refused patch")
		require.Equal(t, before, afterHold, "the LogicalCluster must still keep its kcp.io/path after %s", refusalHold)
	})
}

func patchLogicalClusterPathUntil(t *testing.T, cfg *rest.Config, clusterID, value string) error {
	t.Helper()
	deadline := time.Now().Add(rbacLagTimeout)
	for {
		err := fixtures.SetLogicalClusterPath(t.Context(), cfg, clusterID, value)
		if !refusedByRBACLag(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(poll)
	}
}

func refusedByRBACLag(err error) bool {
	return apierrors.IsForbidden(err) && !strings.Contains(statusMessage(err), logicalClusterWriteRefusal)
}

func logicalClusterPath(t *testing.T, cfg *rest.Config, clusterID string) string {
	t.Helper()
	path, err := fixtures.LogicalClusterPath(t.Context(), cfg, clusterID)
	require.NoError(t, err, "reading kcp.io/path off the LogicalCluster of %s", clusterID)
	return path
}

func restoreLogicalClusterPath(t *testing.T, cfg *rest.Config, clusterID, value string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if err := fixtures.SetLogicalClusterPath(ctx, cfg, clusterID, value); err != nil {
		t.Errorf("restoring kcp.io/path on the LogicalCluster of %s to %q: %v", clusterID, value, err)
	}
}

func grantAccountAdminToBinder(t *testing.T, cfg *rest.Config, path string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := fixtures.RevokeAccountAdminFromBinder(ctx, cfg, path); err != nil {
			t.Errorf("revoking the binder's account admin in %s: %v", path, err)
		}
	})
	require.NoError(t, fixtures.GrantAccountAdminToBinder(t.Context(), cfg, path, fixtures.BinderUser), "making %s admin of %s", fixtures.BinderUser, path)
}
