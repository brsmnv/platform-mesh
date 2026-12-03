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
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	"github.com/kcp-dev/sdk/apis/core"
	corev1alpha1 "github.com/kcp-dev/sdk/apis/core/v1alpha1"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"
)

const (
	DefaultProviderPath = "root:poc-provider"
	DefaultTreePath     = "root:orgs:acme-corp:department"

	pollInterval          = 250 * time.Millisecond
	createRetryTimeout    = 30 * time.Second
	workspaceReadyTimeout = 90 * time.Second
)

// Spec names what Apply creates. Empty fields take the defaults.
type Spec struct {
	// ProviderPath is the workspace holding the export offer; every segment below root is
	// created as a universal workspace.
	ProviderPath string
	// TreePath is the deepest workspace of the tree under OrgsPath.
	TreePath string
	// Shards places workspaces by path onto a shard by name; DefaultShard places every
	// other workspace Apply creates. Both empty leaves the choice to kcp, which is fine
	// with one shard and random with several.
	Shards       map[string]string
	DefaultShard string
}

// WithDefaults fills empty fields.
func (s Spec) WithDefaults() Spec {
	if s.ProviderPath == "" {
		s.ProviderPath = DefaultProviderPath
	}
	if s.TreePath == "" {
		s.TreePath = DefaultTreePath
	}
	return s
}

// Applied is what a row needs from the fixtures.
type Applied struct {
	// Clusters maps every created or found workspace path to its cluster ID (spec.cluster).
	Clusters map[string]string
	// Shards maps the same paths to the shard kcp scheduled them onto.
	Shards map[string]string
}

// Apply creates whatever of spec is missing, in order: the provider workspace, the org and
// account types, then the tree top-down, waiting for every workspace to be Ready. Existing
// objects are left as they are.
func Apply(ctx context.Context, cfg *rest.Config, spec Spec) (Applied, error) {
	spec = spec.WithDefaults()
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return Applied{}, fmt.Errorf("building the kcp client: %w", err)
	}
	a := applier{client: client}
	applied := Applied{Clusters: map[string]string{}, Shards: map[string]string{}}

	providerLevels, err := UniversalLevels(spec.ProviderPath)
	if err != nil {
		return Applied{}, fmt.Errorf("provider path: %w", err)
	}
	treeLevels, err := Levels(spec.TreePath)
	if err != nil {
		return Applied{}, fmt.Errorf("tree path: %w", err)
	}
	for _, level := range providerLevels {
		if err := a.place(ctx, spec, level, applied); err != nil {
			return Applied{}, err
		}
	}
	for _, wt := range []*tenancyv1alpha1.WorkspaceType{OrgType(), AccountType()} {
		if err := a.ensureWorkspaceType(ctx, wt); err != nil {
			return Applied{}, err
		}
	}
	for _, level := range treeLevels {
		if err := a.place(ctx, spec, level, applied); err != nil {
			return Applied{}, err
		}
	}
	return applied, nil
}

type applier struct {
	client kcpclientset.ClusterInterface
}

func (a applier) place(ctx context.Context, spec Spec, level Level, applied Applied) error {
	ws, err := a.ensureWorkspace(ctx, level, spec.locationFor(level.Path()))
	if err != nil {
		return err
	}
	applied.Clusters[level.Path()] = ws.Spec.Cluster
	applied.Shards[level.Path()] = ws.Annotations[corev1alpha1.LogicalClusterShardAnnotationKey]
	return nil
}

// ensureWorkspace creates the level's workspace at location unless it exists and returns
// it once it is Ready.
func (a applier) ensureWorkspace(ctx context.Context, level Level, location *tenancyv1alpha1.WorkspaceLocation) (*tenancyv1alpha1.Workspace, error) {
	parent := logicalcluster.NewPath(level.Parent)
	workspaces := a.client.Cluster(parent).TenancyV1alpha1().Workspaces()
	ws := &tenancyv1alpha1.Workspace{
		ObjectMeta: metav1.ObjectMeta{Name: level.Name},
		Spec:       tenancyv1alpha1.WorkspaceSpec{Type: &level.Type, Location: location},
	}
	// Admission checks the type against an informer cache, so a type created a moment ago can
	// be refused until the cache catches up; retrying the create for a bounded time covers it.
	var lastErr error
	err := wait.PollUntilContextTimeout(ctx, pollInterval, createRetryTimeout, true, func(ctx context.Context) (bool, error) {
		_, lastErr = workspaces.Create(ctx, ws, metav1.CreateOptions{})
		return lastErr == nil || apierrors.IsAlreadyExists(lastErr), nil
	})
	if err != nil {
		return nil, fmt.Errorf("creating workspace %s of type %s: %w", level.Path(), level.Type, errors.Join(err, lastErr))
	}

	var current *tenancyv1alpha1.Workspace
	err = wait.PollUntilContextTimeout(ctx, pollInterval, workspaceReadyTimeout, true, func(ctx context.Context) (bool, error) {
		got, err := workspaces.Get(ctx, level.Name, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		current = got
		return got.Status.Phase == corev1alpha1.LogicalClusterPhaseReady, nil
	})
	if err != nil {
		phase := corev1alpha1.LogicalClusterPhaseType("")
		if current != nil {
			phase = current.Status.Phase
		}
		return nil, fmt.Errorf("waiting for workspace %s to be Ready (last phase %q): %w", level.Path(), phase, err)
	}
	return current, nil
}

func (a applier) ensureExport(ctx context.Context, provider logicalcluster.Path, export *apisv1alpha2.APIExport) error {
	_, err := a.client.Cluster(provider).ApisV1alpha2().APIExports().Create(ctx, export, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating APIExport %s in %s: %w", export.Name, provider, err)
	}
	return nil
}

func (a applier) ensureWorkspaceType(ctx context.Context, wt *tenancyv1alpha1.WorkspaceType) error {
	_, err := a.client.Cluster(core.RootCluster.Path()).TenancyV1alpha1().WorkspaceTypes().Create(ctx, wt, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating WorkspaceType %s in root: %w", wt.Name, err)
	}
	return nil
}
