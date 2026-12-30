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

package marketplace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	pmmarketplacev1alpha1 "go.platform-mesh.io/apis/marketplace/v1alpha1"

	"k8s.io/apimachinery/pkg/apis/meta/internalversion"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	genericapirequest "k8s.io/apiserver/pkg/endpoints/request"
	ctrlruntimeclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kcp-dev/logicalcluster/v3"
	mcpcache "github.com/kcp-dev/multicluster-provider/pkg/cache"
	kcpapisv1alpha1 "github.com/kcp-dev/sdk/apis/apis/v1alpha1"
	kcpapisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	"github.com/kcp-dev/virtual-workspace-framework/pkg/forwardingregistry"
)

// Items answers list requests for the items resource, one for every APIExport
// a provider offers.
// An Item names the APIBinding of the requested workspace if it
// already binds the export.
func Items(
	exports mcpcache.Lister,
	bindings func(context.Context, string) (ctrlruntimeclient.Client, error),
) forwardingregistry.StorageWrapper {
	return forwardingregistry.StorageWrapperFunc(func(_ schema.GroupResource, storage *forwardingregistry.StoreFuncs) {
		storage.ListerFunc = func(ctx context.Context, _ *internalversion.ListOptions) (runtime.Object, error) {
			cluster := genericapirequest.ClusterFrom(ctx).Name.String()

			cl, err := bindings(ctx, cluster)
			if err != nil {
				return nil, fmt.Errorf("getting client for %s: %w", cluster, err)
			}

			var bindingList kcpapisv1alpha1.APIBindingList
			if err := cl.List(ctx, &bindingList); err != nil {
				return nil, fmt.Errorf("listing apibindings of %s: %w", cluster, err)
			}

			var exportList kcpapisv1alpha2.APIExportList
			if err := exports.List(ctx, &exportList); err != nil {
				return nil, fmt.Errorf("listing apiexports: %w", err)
			}

			var results unstructured.UnstructuredList
			results.SetGroupVersionKind(pmmarketplacev1alpha1.SchemeGroupVersion.WithKind("ItemList"))

			for _, item := range itemsFrom(exportList.Items, bindingList.Items) {
				obj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&item)
				if err != nil {
					return nil, fmt.Errorf("converting item %s to unstructured: %w", item.Name, err)
				}

				us := unstructured.Unstructured{Object: obj}
				us.SetGroupVersionKind(pmmarketplacev1alpha1.SchemeGroupVersion.WithKind("Item"))
				results.Items = append(results.Items, us)
			}

			return &results, nil
		}
	})
}

// itemsFrom returns one item per offered APIExport, ordered by name. The
// bindings are the APIBindings of the requesting workspace.
func itemsFrom(exports []kcpapisv1alpha2.APIExport, bindings []kcpapisv1alpha1.APIBinding) []pmmarketplacev1alpha1.Item {
	var items []pmmarketplacev1alpha1.Item
	for _, export := range exports {
		if export.Labels[pmmarketplacev1alpha1.OfferedLabel] != "true" {
			continue
		}
		// Without an identity the export cannot be bound yet.
		if export.Status.IdentityHash == "" {
			continue
		}

		cluster := logicalcluster.From(&export).String()

		var apiBindingName string
		idx := slices.IndexFunc(bindings, func(binding kcpapisv1alpha1.APIBinding) bool {
			return binding.Spec.Reference.Export.Name == export.Name &&
				binding.Status.APIExportClusterName == cluster
		})
		if idx != -1 {
			apiBindingName = bindings[idx].Name
		}

		items = append(items, pmmarketplacev1alpha1.Item{
			ObjectMeta: metav1.ObjectMeta{Name: cluster + "." + export.Name},
			Spec: pmmarketplacev1alpha1.ItemSpec{
				DisplayName: export.Annotations[pmmarketplacev1alpha1.DisplayNameAnnotation],
				Description: export.Annotations[pmmarketplacev1alpha1.DescriptionAnnotation],
				Exports: []pmmarketplacev1alpha1.ItemExport{{
					ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: cluster, Name: export.Name},
					APIBindingName:  apiBindingName,
				}},
			},
		})
	}

	slices.SortFunc(items, func(a, b pmmarketplacev1alpha1.Item) int {
		return strings.Compare(a.Name, b.Name)
	})

	return items
}
