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
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"

	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
)

const (
	// MarketplacePath is the workspace of the marketplace service. It holds the two
	// APIExports the service works through and the service's own RBAC.
	MarketplacePath = "root:poc-marketplace"
	// PolicyExportName is the APIExport orgs bind to get the kind MarketplacePolicy.
	PolicyExportName = "marketplace.platform-mesh.io"
	// ProvidersExportName is the APIExport provider workspaces bind, accepting its claims on
	// clusterroles and clusterrolebindings.
	ProvidersExportName = "marketplace-providers.platform-mesh.io"
	// MarketplaceUser is the identity the marketplace service runs as.
	MarketplaceUser = "marketplace"

	marketplaceWorkspaceManifest = "marketplace/marketplace-workspace.yaml"
	orgWorkspaceManifest         = "marketplace/org-workspace.yaml"
	providerWorkspaceManifest    = "marketplace/provider-workspace.yaml"

	manifestBufferSize   = 4096
	exportServedTimeout  = 90 * time.Second
	providersClaimsCount = 2
)

//go:embed marketplace/*.yaml
var marketplaceManifests embed.FS

var manifestResources = map[string]schema.GroupVersionResource{
	"APIResourceSchema":  {Group: "apis.kcp.io", Version: "v1alpha1", Resource: "apiresourceschemas"},
	"APIExport":          {Group: "apis.kcp.io", Version: "v1alpha2", Resource: "apiexports"},
	"APIBinding":         {Group: "apis.kcp.io", Version: "v1alpha2", Resource: "apibindings"},
	"ClusterRole":        {Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterroles"},
	"ClusterRoleBinding": {Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterrolebindings"},
}

// Marketplace is what the marketplace service is started with: the URLs of the virtual
// workspaces of its two APIExports.
type Marketplace struct {
	PoliciesURL  string
	ProvidersURL string
}

// ApplyMarketplace creates whatever is missing of the marketplace: its workspace with the
// objects of marketplace/marketplace-workspace.yaml, the org's APIBinding to the policy
// export and the provider's APIBinding to the providers export with its claims accepted. It
// returns once both bindings are Bound, the claims applied and both virtual workspace URLs
// published. Existing objects are left as they are.
func ApplyMarketplace(ctx context.Context, cfg *rest.Config, orgPath, providerPath string) (Marketplace, error) {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return Marketplace{}, fmt.Errorf("building the kcp client: %w", err)
	}
	a := applier{client: client}
	levels, err := UniversalLevels(MarketplacePath)
	if err != nil {
		return Marketplace{}, err
	}
	for _, level := range levels {
		if _, err := a.ensureWorkspace(ctx, level, nil); err != nil {
			return Marketplace{}, err
		}
	}
	for _, apply := range []struct{ manifest, path string }{
		{marketplaceWorkspaceManifest, MarketplacePath},
		{orgWorkspaceManifest, orgPath},
		{providerWorkspaceManifest, providerPath},
	} {
		if err := applyManifest(ctx, cfg, apply.path, apply.manifest); err != nil {
			return Marketplace{}, err
		}
	}
	if err := a.waitBound(ctx, orgPath, PolicyExportName, 0); err != nil {
		return Marketplace{}, err
	}
	if err := a.waitBound(ctx, providerPath, ProvidersExportName, providersClaimsCount); err != nil {
		return Marketplace{}, err
	}
	policiesURL, err := a.waitEndpointURL(ctx, PolicyExportName)
	if err != nil {
		return Marketplace{}, err
	}
	providersURL, err := a.waitEndpointURL(ctx, ProvidersExportName)
	if err != nil {
		return Marketplace{}, err
	}
	return Marketplace{PoliciesURL: policiesURL, ProvidersURL: providersURL}, nil
}

// EnsureExport creates an APIExport like OfferExport named name in providerPath unless it
// exists, with no ClusterRole and no ClusterRoleBinding: whoever may bind it is left to the
// marketplace.
func EnsureExport(ctx context.Context, cfg *rest.Config, providerPath, name string) error {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	export := OfferExport()
	export.Name = name
	return applier{client: client}.ensureExport(ctx, logicalcluster.NewPath(providerPath), export)
}

// CreatePolicy creates policy in the workspace at path, as an org admin would. The kind is
// served a moment after the APIBinding reports Bound, so the create is repeated for a
// bounded time while kcp does not know the kind yet.
func CreatePolicy(ctx context.Context, cfg *rest.Config, path string, policy marketplace.Policy) error {
	obj, err := policy.Object()
	if err != nil {
		return err
	}
	policies, err := policyClient(cfg, path)
	if err != nil {
		return err
	}
	var lastErr error
	err = wait.PollUntilContextTimeout(ctx, pollInterval, exportServedTimeout, true, func(ctx context.Context) (bool, error) {
		_, lastErr = policies.Create(ctx, obj, metav1.CreateOptions{})
		if lastErr == nil {
			return true, nil
		}
		return false, ignoreNotFound(lastErr)
	})
	if err != nil {
		return fmt.Errorf("creating MarketplacePolicy %s in %s: %w", policy.Name, path, errors.Join(err, lastErr))
	}
	return nil
}

// UpdatePolicy replaces the spec of the MarketplacePolicy policy.Name in the workspace at
// path with policy's.
func UpdatePolicy(ctx context.Context, cfg *rest.Config, path string, policy marketplace.Policy) error {
	obj, err := policy.Object()
	if err != nil {
		return err
	}
	policies, err := policyClient(cfg, path)
	if err != nil {
		return err
	}
	current, err := policies.Get(ctx, policy.Name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("reading MarketplacePolicy %s in %s: %w", policy.Name, path, err)
	}
	current.Object["spec"] = obj.Object["spec"]
	if _, err := policies.Update(ctx, current, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("updating MarketplacePolicy %s in %s: %w", policy.Name, path, err)
	}
	return nil
}

// DeletePolicy deletes the MarketplacePolicy name from the workspace at path; absent is fine.
func DeletePolicy(ctx context.Context, cfg *rest.Config, path, name string) error {
	policies, err := policyClient(cfg, path)
	if err != nil {
		return err
	}
	if err := policies.Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting MarketplacePolicy %s in %s: %w", name, path, err)
	}
	return nil
}

// MarketplaceManifests are the manifests ApplyMarketplace applies, by file name.
func MarketplaceManifests() (map[string]string, error) {
	manifests := map[string]string{}
	for _, name := range []string{marketplaceWorkspaceManifest, orgWorkspaceManifest, providerWorkspaceManifest} {
		data, err := marketplaceManifests.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", name, err)
		}
		manifests[name] = string(data)
	}
	return manifests, nil
}

func policyClient(cfg *rest.Config, path string) (dynamic.ResourceInterface, error) {
	client, err := dynamicClient(cfg, path)
	if err != nil {
		return nil, err
	}
	return client.Resource(marketplace.PolicyGVR), nil
}

func dynamicClient(cfg *rest.Config, path string) (dynamic.Interface, error) {
	scoped := rest.CopyConfig(cfg)
	scoped.Host = strings.TrimSuffix(cfg.Host, "/") + clustersURLSegment + path
	client, err := dynamic.NewForConfig(scoped)
	if err != nil {
		return nil, fmt.Errorf("building the dynamic client for %s: %w", path, err)
	}
	return client, nil
}

func ignoreNotFound(err error) error {
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

// applyManifest creates every object of the manifest in the workspace at path unless it
// exists. kcp admits some of them against informer caches, an APIBinding against the APIExport
// created a moment ago for one, so a refused create is repeated for a bounded time.
func applyManifest(ctx context.Context, cfg *rest.Config, path, manifest string) error {
	objects, err := decodeObjects(manifest)
	if err != nil {
		return err
	}
	client, err := dynamicClient(cfg, path)
	if err != nil {
		return err
	}
	for _, obj := range objects {
		resource, ok := manifestResources[obj.GetKind()]
		if !ok {
			return fmt.Errorf("%s holds a %s, which applyManifest does not know", manifest, obj.GetKind())
		}
		var lastErr error
		err := wait.PollUntilContextTimeout(ctx, pollInterval, createRetryTimeout, true, func(ctx context.Context) (bool, error) {
			_, lastErr = client.Resource(resource).Create(ctx, obj, metav1.CreateOptions{})
			return lastErr == nil || apierrors.IsAlreadyExists(lastErr), nil
		})
		if err != nil {
			return fmt.Errorf("creating %s %s in %s: %w", obj.GetKind(), obj.GetName(), path, errors.Join(err, lastErr))
		}
	}
	return nil
}

func decodeObjects(manifest string) ([]*unstructured.Unstructured, error) {
	data, err := marketplaceManifests.ReadFile(manifest)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", manifest, err)
	}
	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), manifestBufferSize)
	var objects []*unstructured.Unstructured
	for {
		obj := &unstructured.Unstructured{}
		err := decoder.Decode(&obj.Object)
		if errors.Is(err, io.EOF) {
			return objects, nil
		}
		if err != nil {
			return nil, fmt.Errorf("decoding %s: %w", manifest, err)
		}
		if len(obj.Object) > 0 {
			objects = append(objects, obj)
		}
	}
}

// waitBound waits until the APIBinding name in the workspace at path is Bound and reports
// claims permission claims as applied.
func (a applier) waitBound(ctx context.Context, path, name string, claims int) error {
	bindings := a.client.Cluster(logicalcluster.NewPath(path)).ApisV1alpha2().APIBindings()
	var phase apisv1alpha2.APIBindingPhaseType
	var applied int
	var lastErr error
	err := wait.PollUntilContextTimeout(ctx, pollInterval, exportServedTimeout, true, func(ctx context.Context) (bool, error) {
		binding, err := bindings.Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			lastErr = err
			return false, nil
		}
		lastErr = nil
		phase, applied = binding.Status.Phase, len(binding.Status.AppliedPermissionClaims)
		return phase == apisv1alpha2.APIBindingPhaseBound && applied == claims, nil
	})
	if err != nil {
		return fmt.Errorf("waiting for APIBinding %s in %s to be Bound with %d claims applied (last phase %q, %d applied): %w", name, path, claims, phase, applied, errors.Join(err, lastErr))
	}
	return nil
}

// waitEndpointURL waits for the virtual workspace URL of the APIExport export in
// MarketplacePath. kcp creates an APIExportEndpointSlice named after every APIExport and
// publishes the URL on it once a workspace on the shard binds the export.
func (a applier) waitEndpointURL(ctx context.Context, export string) (string, error) {
	slices := a.client.Cluster(logicalcluster.NewPath(MarketplacePath)).ApisV1alpha1().APIExportEndpointSlices()
	var url string
	err := wait.PollUntilContextTimeout(ctx, pollInterval, exportServedTimeout, true, func(ctx context.Context) (bool, error) {
		slice, err := slices.Get(ctx, export, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if len(slice.Status.APIExportEndpoints) == 0 {
			return false, nil
		}
		url = slice.Status.APIExportEndpoints[0].URL
		return url != "", nil
	})
	if err != nil {
		return "", fmt.Errorf("waiting for the virtual workspace URL of APIExport %s in %s: %w", export, MarketplacePath, err)
	}
	return url, nil
}
