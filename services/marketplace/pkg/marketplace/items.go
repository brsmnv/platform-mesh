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
	"slices"
	"strings"

	pmmarketplacev1alpha1 "go.platform-mesh.io/apis/marketplace/v1alpha1"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kcp-dev/logicalcluster/v3"
	kcpapisv1alpha1 "github.com/kcp-dev/sdk/apis/apis/v1alpha1"
	kcpapisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
)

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
