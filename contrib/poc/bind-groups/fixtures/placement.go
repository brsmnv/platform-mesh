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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	"github.com/kcp-dev/sdk/apis/core"
	corev1alpha1 "github.com/kcp-dev/sdk/apis/core/v1alpha1"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"
)

const (
	// RootShard and SecondShard are the names sharded-test-server gives shard 0 and shard 1
	// (kcp v0.32.3 cmd/sharded-test-server/shard.go).
	RootShard   = "root"
	SecondShard = "shard-1"

	// Every shard labels its own Shard object with its name (kcp v0.32.3
	// pkg/server/server.go, the Shard it creates on start); kcp's own e2e places workspaces
	// with this label (sdk testing/workspaces.go, WithShard).
	shardNameLabel = "name"
)

// OnShard is the Workspace location that schedules a workspace onto the shard named name.
// Without a location kcp picks any valid shard at random.
func OnShard(name string) *tenancyv1alpha1.WorkspaceLocation {
	return &tenancyv1alpha1.WorkspaceLocation{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{shardNameLabel: name}}}
}

// OnShardOrAny is OnShard for a named shard, or nil (kcp's own choice) when name is empty.
func OnShardOrAny(name string) *tenancyv1alpha1.WorkspaceLocation {
	if name == "" {
		return nil
	}
	return OnShard(name)
}

// ShardFor is the shard spec places path on: its entry in Shards, else DefaultShard, else
// empty, which leaves the choice to kcp.
func (s Spec) ShardFor(path string) string {
	if shard, ok := s.Shards[path]; ok {
		return shard
	}
	return s.DefaultShard
}

func (s Spec) locationFor(path string) *tenancyv1alpha1.WorkspaceLocation {
	shard := s.ShardFor(path)
	if shard == "" {
		return nil
	}
	return OnShard(shard)
}

// Shard is where a workspace's logical cluster lives.
type Shard struct {
	Name    string
	BaseURL string
}

// ShardOf reads the shard kcp scheduled the workspace at path onto, from the workspace's
// core.kcp.io/shard annotation, and that Shard's base URL, the shard's own address behind
// the front proxy.
func ShardOf(ctx context.Context, cfg *rest.Config, path string) (Shard, error) {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return Shard{}, fmt.Errorf("building the kcp client: %w", err)
	}
	parent, name := logicalcluster.NewPath(path).Split()
	ws, err := client.Cluster(parent).TenancyV1alpha1().Workspaces().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return Shard{}, fmt.Errorf("reading workspace %s: %w", path, err)
	}
	shardName := ws.Annotations[corev1alpha1.LogicalClusterShardAnnotationKey]
	if shardName == "" {
		return Shard{}, fmt.Errorf("workspace %s carries no %s annotation", path, corev1alpha1.LogicalClusterShardAnnotationKey)
	}
	shard, err := client.Cluster(core.RootCluster.Path()).CoreV1alpha1().Shards().Get(ctx, shardName, metav1.GetOptions{})
	if err != nil {
		return Shard{}, fmt.Errorf("reading Shard %s in root: %w", shardName, err)
	}
	return Shard{Name: shard.Name, BaseURL: shard.Spec.BaseURL}, nil
}
