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
	"encoding/json"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	"github.com/kcp-dev/sdk/apis/core"
	corev1alpha1 "github.com/kcp-dev/sdk/apis/core/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"
)

// PathAnnotationKey is the annotation kcp keeps a workspace's canonical path in, on its
// LogicalCluster and stamped onto APIBindings, APIExports, WorkspaceTypes and
// CachedResources.
const PathAnnotationKey = core.LogicalClusterPathAnnotationKey

// PathAnnotationPatch is the merge patch that sets PathAnnotationKey to value.
func PathAnnotationPatch(value string) ([]byte, error) {
	patch := map[string]any{"metadata": map[string]any{"annotations": map[string]string{PathAnnotationKey: value}}}
	raw, err := json.Marshal(patch)
	if err != nil {
		return nil, fmt.Errorf("encoding the %s patch: %w", PathAnnotationKey, err)
	}
	return raw, nil
}

// LogicalClusterPath reads PathAnnotationKey off the LogicalCluster of the workspace at
// path, as cfg.
func LogicalClusterPath(ctx context.Context, cfg *rest.Config, path string) (string, error) {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return "", fmt.Errorf("building the kcp client: %w", err)
	}
	lc, err := client.Cluster(logicalcluster.NewPath(path)).CoreV1alpha1().LogicalClusters().Get(ctx, corev1alpha1.LogicalClusterName, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("reading the LogicalCluster of %s: %w", path, err)
	}
	return lc.Annotations[PathAnnotationKey], nil
}

// SetLogicalClusterPath patches PathAnnotationKey on the LogicalCluster of the workspace at
// path to value, as cfg. kcp's refusal stays reachable through errors.As, so a test can read
// its status.
func SetLogicalClusterPath(ctx context.Context, cfg *rest.Config, path, value string) error {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	patch, err := PathAnnotationPatch(value)
	if err != nil {
		return err
	}
	if _, err := client.Cluster(logicalcluster.NewPath(path)).CoreV1alpha1().LogicalClusters().Patch(ctx, corev1alpha1.LogicalClusterName, types.MergePatchType, patch, metav1.PatchOptions{}); err != nil {
		return fmt.Errorf("patching %s on the LogicalCluster of %s: %w", PathAnnotationKey, path, err)
	}
	return nil
}
