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
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const (
	workspaceAuthenticationGate = "WorkspaceAuthentication"
	bindRefusal                 = "no permission to bind to export "
	apiBindingsResource         = "apibindings"

	rbacLagTimeout = 90 * time.Second
	readyTimeout   = 90 * time.Second
	cleanupTimeout = time.Minute
	poll           = 250 * time.Millisecond
	refusalHold    = 2 * time.Second
)

var gateOn = map[string]bool{workspaceAuthenticationGate: true}

func stubOptions(shards int) harness.Options {
	return harness.Options{
		NumberOfShards:    shards,
		ProxyFeatureGates: gateOn,
		ShardFeatureGates: gateOn,
	}
}

type bindTree struct {
	provider   string
	providerID string
	org        string
	orgID      string
	account    string
	accountID  string
}

func buildTree(t *testing.T, session steps.Session, spec fixtures.Spec) bindTree {
	t.Helper()
	spec = spec.WithDefaults()
	applied := applyFixtures(t, session.Admin, spec)
	org := orgPath(t, spec)
	account := spec.TreePath
	return bindTree{
		provider:   spec.ProviderPath,
		providerID: applied.Clusters[spec.ProviderPath],
		org:        org,
		orgID:      applied.Clusters[org],
		account:    account,
		accountID:  applied.Clusters[account],
	}
}

func applyFixtures(t *testing.T, cfg *rest.Config, spec fixtures.Spec) fixtures.Applied {
	t.Helper()
	applied, err := fixtures.Apply(t.Context(), cfg, spec)
	require.NoError(t, err, "applying the fixtures")
	return applied
}

func orgPath(t *testing.T, spec fixtures.Spec) string {
	t.Helper()
	levels, err := fixtures.Levels(spec.TreePath)
	require.NoError(t, err)
	for _, level := range levels {
		if level.Type.Name == fixtures.TypeOrg {
			return level.Path()
		}
	}
	require.FailNow(t, "the tree has no org level", spec.TreePath)
	return ""
}

func typeRef(name tenancyv1alpha1.WorkspaceTypeName) *tenancyv1alpha1.WorkspaceTypeReference {
	ref := fixtures.TypeRef(name)
	return &ref
}

func clusterClient(t *testing.T, cfg *rest.Config) kcpclientset.ClusterInterface {
	t.Helper()
	client, err := kcpclientset.NewForConfig(cfg)
	require.NoError(t, err)
	return client
}

func grantAPIBindingsToBinder(t *testing.T, cfg *rest.Config, path string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := fixtures.RevokeAPIBindingsFromBinder(ctx, cfg, path); err != nil {
			t.Errorf("revoking the binder's grants in %s: %v", path, err)
		}
	})
	require.NoError(t, fixtures.GrantAPIBindingsToBinder(t.Context(), cfg, path, fixtures.BinderUser), "granting apibindings and workspace access to %s in %s", fixtures.BinderUser, path)
}

type bindOutcome struct {
	status  int
	err     error
	message string
	phase   string
	held    time.Duration
}

func createAPIBindingUntil(t *testing.T, cfg *rest.Config, clusterID string, export tenancyv1alpha1.APIExportReference, admitted bool) bindOutcome {
	t.Helper()
	deadline := time.Now().Add(rbacLagTimeout)
	var last bindOutcome
	for {
		last = createAPIBinding(t, cfg, clusterID, export)
		converged := last.err == nil
		if !admitted {
			converged = last.err != nil
		}
		if converged || time.Now().After(deadline) || (last.err != nil && !apierrors.IsForbidden(last.err)) {
			break
		}
		if last.err == nil {
			deleteAPIBindingAndWait(t, cfg, clusterID, export.Export)
		}
		time.Sleep(poll)
	}
	if !admitted && apierrors.IsForbidden(last.err) {
		last = holdRefusal(t, cfg, clusterID, export, last)
	}
	if last.err == nil {
		last.phase = waitAPIBindingBound(t, cfg, clusterID, export.Export)
	}
	return last
}

func holdRefusal(t *testing.T, cfg *rest.Config, clusterID string, export tenancyv1alpha1.APIExportReference, refused bindOutcome) bindOutcome {
	t.Helper()
	start := time.Now()
	for time.Since(start) < refusalHold {
		time.Sleep(poll)
		attempt := createAPIBinding(t, cfg, clusterID, export)
		if !apierrors.IsForbidden(attempt.err) {
			attempt.held = time.Since(start)
			return attempt
		}
	}
	refused.held = time.Since(start)
	return refused
}

func createAPIBinding(t *testing.T, cfg *rest.Config, clusterID string, export tenancyv1alpha1.APIExportReference) bindOutcome {
	t.Helper()
	binding := &apisv1alpha2.APIBinding{
		ObjectMeta: metav1.ObjectMeta{Name: export.Export},
		Spec: apisv1alpha2.APIBindingSpec{
			Reference: apisv1alpha2.BindingReference{
				Export: &apisv1alpha2.ExportBindingReference{Path: export.Path, Name: export.Export},
			},
		},
	}
	result := clusterClient(t, cfg).Cluster(logicalcluster.NewPath(clusterID)).ApisV1alpha2().RESTClient().Post().Resource(apiBindingsResource).Body(binding).Do(t.Context())
	outcome := bindOutcome{err: result.Error()}
	result.StatusCode(&outcome.status)
	if outcome.err != nil {
		outcome.message = statusMessage(outcome.err)
	}
	return outcome
}

func waitAPIBindingBound(t *testing.T, cfg *rest.Config, clusterID, name string) string {
	t.Helper()
	bindings := clusterClient(t, cfg).Cluster(logicalcluster.NewPath(clusterID)).ApisV1alpha2().APIBindings()
	var phase string
	require.Eventually(t, func() bool {
		current, err := bindings.Get(t.Context(), name, metav1.GetOptions{})
		if err != nil {
			return false
		}
		phase = string(current.Status.Phase)
		return current.Status.Phase == apisv1alpha2.APIBindingPhaseBound
	}, readyTimeout, poll, "the admitted APIBinding %s in %s never reached Bound", name, clusterID)
	return phase
}

func deleteAPIBindingAndWait(t *testing.T, cfg *rest.Config, clusterID, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	bindings := clusterClient(t, cfg).Cluster(logicalcluster.NewPath(clusterID)).ApisV1alpha2().APIBindings()
	if err := bindings.Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		t.Errorf("deleting APIBinding %s in %s: %v", name, clusterID, err)
		return
	}
	require.Eventually(t, func() bool {
		_, err := bindings.Get(ctx, name, metav1.GetOptions{})
		return apierrors.IsNotFound(err)
	}, cleanupTimeout, poll, "APIBinding %s in %s never went away", name, clusterID)
}

func deleteAPIBindingOnCleanup(t *testing.T, cfg *rest.Config, clusterID, name string) {
	t.Helper()
	t.Cleanup(func() { deleteAPIBindingAndWait(t, cfg, clusterID, name) })
}

func groupSubject(name string) rbacv1.Subject {
	return rbacv1.Subject{Kind: rbacv1.GroupKind, APIGroup: rbacv1.GroupName, Name: name}
}

func subjectsCell(subjects []rbacv1.Subject) string {
	if len(subjects) == 0 {
		return "no subject"
	}
	parts := make([]string, 0, len(subjects))
	for _, subject := range subjects {
		parts = append(parts, subject.Kind+" `"+subject.Name+"`")
	}
	return strings.Join(parts, ", ")
}

func statusMessage(err error) string {
	if err == nil {
		return ""
	}
	var status apierrors.APIStatus
	if errors.As(err, &status) {
		return status.Status().Message
	}
	return fmt.Sprint(err)
}

func requireRefusedBindTo(t *testing.T, outcome bindOutcome, export tenancyv1alpha1.APIExportReference) {
	t.Helper()
	require.Error(t, outcome.err, "the bind must be refused")
	require.Contains(t, outcome.message, bindRefusal+exportPathOf(export), "the refusal must be kcp's APIBinding admission message, the bind SubjectAccessReview allowed by nothing in the provider workspace")
	require.GreaterOrEqual(t, outcome.held, refusalHold, "the refusal must hold with the ClusterRoleBinding in place, above the shard's RBAC informer lag")
}

func requireBindOutcomeTo(t *testing.T, outcome bindOutcome, export tenancyv1alpha1.APIExportReference, subjects []rbacv1.Subject, admitted bool) {
	t.Helper()
	if !admitted {
		requireRefusedBindTo(t, outcome, export)
		return
	}
	require.NoError(t, outcome.err, "the bind of %s must be admitted by a ClusterRoleBinding naming %s, got status %d: %s", exportPathOf(export), subjectsCell(subjects), outcome.status, outcome.message)
	require.Equal(t, http.StatusCreated, outcome.status, "the admitted bind answers 201")
	require.Equal(t, string(apisv1alpha2.APIBindingPhaseBound), outcome.phase, "the admitted APIBinding must reach Bound")
}

func exportPathOf(export tenancyv1alpha1.APIExportReference) string {
	return logicalcluster.NewPath(export.Path).Join(export.Export).String()
}
