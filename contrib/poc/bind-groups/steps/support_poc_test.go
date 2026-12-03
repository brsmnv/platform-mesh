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

	authnv1 "k8s.io/api/authentication/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"

	"go.platform-mesh.io/contrib/poc/bind-groups/binder"
	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
	"go.platform-mesh.io/contrib/poc/bind-groups/steps"
)

const (
	workspaceAuthenticationGate = "WorkspaceAuthentication"
	otherOrgName                = "other-corp"
	belowAccountName            = "team"
	bindRefusal                 = "no permission to bind to export "
	apiBindingsResource         = "apibindings"
	authenticatedGroup          = "system:authenticated"

	rbacLagTimeout = 90 * time.Second
	readyTimeout   = 90 * time.Second
	cleanupTimeout = time.Minute
	poll           = 250 * time.Millisecond
	refusalHold    = 2 * time.Second

	outcomeAdmitted = "admitted, Bound"
	outcomeRefused  = "403, " + bindRefusal + "<export>, held"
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
	provider      string
	providerID    string
	providerShard string
	org           string
	orgID         string
	orgShard      string
	otherOrgID    string
	account       string
	accountID     string
	accountShard  fixtures.Shard
	export        tenancyv1alpha1.APIExportReference
}

func buildTree(t *testing.T, session steps.Session, spec fixtures.Spec) bindTree {
	t.Helper()
	spec = spec.WithDefaults()
	applied := applyFixtures(t, session.Admin, spec)
	org := orgPath(t, spec)
	account := spec.TreePath
	otherOrgID := ensureOtherOrg(t, session.Admin, spec)
	ensureOfferExport(t, session.Admin, spec.ProviderPath)
	createBindOfferRole(t, session.Admin, spec.ProviderPath)
	deleteBindOfferRoleBinding(t, session.Admin, spec.ProviderPath)
	accountShard := shardOf(t, session.Admin, account)
	return bindTree{
		provider:      spec.ProviderPath,
		providerID:    applied.Clusters[spec.ProviderPath],
		providerShard: applied.Shards[spec.ProviderPath],
		org:           org,
		orgID:         applied.Clusters[org],
		orgShard:      applied.Shards[org],
		otherOrgID:    otherOrgID,
		account:       account,
		accountID:     applied.Clusters[account],
		accountShard:  accountShard,
		export:        fixtures.OfferReference(spec.ProviderPath),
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

func typeRef(name tenancyv1alpha1.WorkspaceTypeName) *tenancyv1alpha1.WorkspaceTypeReference {
	ref := fixtures.TypeRef(name)
	return &ref
}

func shardOf(t *testing.T, cfg *rest.Config, path string) fixtures.Shard {
	t.Helper()
	shard, err := fixtures.ShardOf(t.Context(), cfg, path)
	require.NoError(t, err, "reading the shard of %s", path)
	return shard
}

func clusterClient(t *testing.T, cfg *rest.Config) kcpclientset.ClusterInterface {
	t.Helper()
	client, err := kcpclientset.NewForConfig(cfg)
	require.NoError(t, err)
	return client
}

func ensureOfferExport(t *testing.T, cfg *rest.Config, provider string) {
	t.Helper()
	require.NoError(t, fixtures.EnsureOfferExport(t.Context(), cfg, provider), "creating the APIExport offer in %s", provider)
}

func createBindOfferRole(t *testing.T, cfg *rest.Config, provider string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := fixtures.DeleteBindOfferRole(ctx, cfg, provider); err != nil {
			t.Errorf("deleting the bind ClusterRole in %s: %v", provider, err)
		}
	})
	require.NoError(t, fixtures.CreateBindOfferRole(t.Context(), cfg, provider), "creating the bind ClusterRole in %s", provider)
}

func createBindOfferRoleBinding(t *testing.T, cfg *rest.Config, provider string, subjects []rbacv1.Subject) {
	t.Helper()
	if len(subjects) == 0 {
		return
	}
	t.Cleanup(func() { deleteBindOfferRoleBinding(t, cfg, provider) })
	require.NoError(t, fixtures.CreateBindOfferRoleBinding(t.Context(), cfg, provider, subjects), "creating the bind ClusterRoleBinding in %s for %s", provider, subjectsCell(subjects))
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

func deleteBindOfferRoleBinding(t *testing.T, cfg *rest.Config, provider string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if err := fixtures.DeleteBindOfferRoleBinding(ctx, cfg, provider); err != nil {
		t.Errorf("deleting the bind ClusterRoleBinding in %s: %v", provider, err)
	}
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
	after   time.Duration
	held    time.Duration
}

func createAPIBindingUntil(t *testing.T, cfg *rest.Config, clusterID string, export tenancyv1alpha1.APIExportReference, admitted bool) bindOutcome {
	t.Helper()
	return createNamedAPIBindingUntil(t, cfg, clusterID, export, export.Export, nil, admitted)
}

func createNamedAPIBindingUntil(t *testing.T, cfg *rest.Config, clusterID string, export tenancyv1alpha1.APIExportReference, name string, annotations map[string]string, admitted bool) bindOutcome {
	t.Helper()
	start := time.Now()
	deadline := start.Add(rbacLagTimeout)
	var last bindOutcome
	for {
		last = createNamedAPIBinding(t, cfg, clusterID, export, name, annotations)
		converged := last.err == nil
		if !admitted {
			converged = last.err != nil
		}
		if converged || time.Now().After(deadline) || (last.err != nil && !apierrors.IsForbidden(last.err)) {
			break
		}
		if last.err == nil {
			deleteAPIBindingAndWait(t, cfg, clusterID, name)
		}
		time.Sleep(poll)
	}
	last.after = time.Since(start)
	if !admitted && apierrors.IsForbidden(last.err) {
		last = holdRefusal(t, cfg, clusterID, export, name, annotations, last)
	}
	if last.err == nil {
		last.phase = waitAPIBindingBound(t, cfg, clusterID, name)
	}
	return last
}

func holdRefusal(t *testing.T, cfg *rest.Config, clusterID string, export tenancyv1alpha1.APIExportReference, name string, annotations map[string]string, refused bindOutcome) bindOutcome {
	t.Helper()
	start := time.Now()
	for time.Since(start) < refusalHold {
		time.Sleep(poll)
		attempt := createNamedAPIBinding(t, cfg, clusterID, export, name, annotations)
		if !apierrors.IsForbidden(attempt.err) {
			attempt.after = refused.after
			attempt.held = time.Since(start)
			return attempt
		}
	}
	refused.held = time.Since(start)
	return refused
}

func createNamedAPIBinding(t *testing.T, cfg *rest.Config, clusterID string, export tenancyv1alpha1.APIExportReference, name string, annotations map[string]string) bindOutcome {
	t.Helper()
	binding := &apisv1alpha2.APIBinding{
		ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: annotations},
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

func userSubject(name string) rbacv1.Subject {
	return rbacv1.Subject{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: name}
}

func subjectsCell(subjects []rbacv1.Subject) string {
	if len(subjects) == 0 {
		return "(no ClusterRoleBinding)"
	}
	parts := make([]string, 0, len(subjects))
	for _, subject := range subjects {
		parts = append(parts, subject.Kind+" `"+subject.Name+"`")
	}
	return strings.Join(parts, ", ")
}

func cell(s string) string {
	if s == "" {
		return "(none)"
	}
	return "`" + s + "`"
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

func afterCell(after, held time.Duration) string {
	if held == 0 {
		return after.Round(time.Millisecond).String()
	}
	return fmt.Sprintf("%s, held %s", after.Round(time.Millisecond), held.Round(100*time.Millisecond))
}

func identityCell(info authnv1.UserInfo) string {
	scopes := info.Extra[binder.ScopesExtra]
	warrants := info.Extra[binder.WarrantExtra]
	return fmt.Sprintf("user %s, groups %s, scopes %s, warrants %s",
		cell(info.Username), cell(strings.Join(info.Groups, ", ")), cell(strings.Join(extraValues(scopes), ", ")), cell(strings.Join(extraValues(warrants), " | ")))
}

func extraValues(v authnv1.ExtraValue) []string { return []string(v) }

type rowSink struct {
	rows [][]string
}

func byBuild(stock, fork string) string {
	if steps.ForkBuild() {
		return fork
	}
	return stock
}

func recordSection(t *testing.T, title, intro string, preconditions [][]string, header []string, sink *rowSink) {
	t.Helper()
	preconditions = append([][]string{{"kcp build", byBuild("stock kcp: ", "kcp with the change under test: ") + steps.KcpSource()}}, preconditions...)
	t.Cleanup(func() {
		body := intro + "\n\n" + steps.MarkdownTable([]string{"precondition", "value"}, preconditions) + "\n" + steps.MarkdownTable(header, sink.rows)
		path, err := steps.RecordBindGroups(steps.KcpVersionLabel(context.Background()), title, body)
		if err != nil {
			t.Errorf("recording %q: %v", title, err)
			return
		}
		t.Logf("recorded %q in %s", title, path)
	})
}

func (s *rowSink) add(cells ...string) { s.rows = append(s.rows, cells) }

func expectedCell(admitted bool) string {
	if admitted {
		return outcomeAdmitted
	}
	return outcomeRefused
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

func ownExportSentence(binderName, named string) string {
	return fmt.Sprintf("Each row has its own APIExport in the provider workspace, with a ClusterRole `bind-<export>` that allows `bind` on that APIExport only and a ClusterRoleBinding `bind-<export>` naming %s, and %s binds that APIExport, so no row's grant allows another row's bind and the rows do not depend on their order.", named, binderName)
}

func ownExportRows(tree bindTree, binderName string) [][]string {
	return [][]string{
		{"APIExport " + binderName + " binds", fmt.Sprintf("a row's own, in `%s`, named in the column `APIExport`; no resource schema, no permission claim", tree.provider)},
		{"ClusterRole and ClusterRoleBinding in the provider workspace", "per row, both named `bind-<export>`: the ClusterRole allows verb `bind` on `apis.kcp.io` `apiexports`, resourceNames the row's APIExport only, and the ClusterRoleBinding binds it to the row's subjects, so no row's grant allows another row's bind"},
	}
}

func ownExportPreconditions(tree bindTree, identity authnv1.UserInfo) [][]string {
	rows := append(ownExportRows(tree, "bob"), [][]string{
		{"provider workspace, where the bind SubjectAccessReview is decided", fmt.Sprintf("`%s`, cluster `%s`", tree.provider, tree.providerID)},
		{"org", fmt.Sprintf("`%s`, cluster `%s`", tree.org, tree.orgID)},
		{"account, where bob creates the APIBinding", fmt.Sprintf("`%s`, cluster `%s`", tree.account, tree.accountID)},
	}...)
	return append(rows, wacBobRows(identity)...)
}

func twoShardSpec() fixtures.Spec {
	return fixtures.Spec{
		Shards:       map[string]string{fixtures.DefaultProviderPath: fixtures.SecondShard, "root:orgs:acme-corp": fixtures.SecondShard},
		DefaultShard: fixtures.RootShard,
	}
}
