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
	"maps"
	"testing"

	"github.com/stretchr/testify/require"

	pmmarketplacev1alpha1 "go.platform-mesh.io/apis/marketplace/v1alpha1"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kcpapisv1alpha1 "github.com/kcp-dev/sdk/apis/apis/v1alpha1"
	kcpapisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
)

func storageExport(cluster, identityHash string, labels, annotations map[string]string) kcpapisv1alpha2.APIExport {
	allAnnotations := map[string]string{"kcp.io/cluster": cluster}
	maps.Copy(allAnnotations, annotations)

	return kcpapisv1alpha2.APIExport{
		ObjectMeta: metav1.ObjectMeta{Name: "storage", Labels: labels, Annotations: allAnnotations},
		Status:     kcpapisv1alpha2.APIExportStatus{IdentityHash: identityHash},
	}
}

func TestItemsFrom(t *testing.T) {
	offered := map[string]string{"marketplace.platform-mesh.io/offered": "true"}
	mpAnnotations := map[string]string{
		"marketplace.platform-mesh.io/display-name": "Storage",
		"marketplace.platform-mesh.io/description":  "Object storage buckets.",
	}

	tests := []struct {
		name     string
		exports  []kcpapisv1alpha2.APIExport
		bindings []kcpapisv1alpha1.APIBinding
		want     []pmmarketplacev1alpha1.Item
	}{
		{
			name:    "offered export",
			exports: []kcpapisv1alpha2.APIExport{storageExport("provider1", "hash", offered, mpAnnotations)},
			want: []pmmarketplacev1alpha1.Item{{
				ObjectMeta: metav1.ObjectMeta{Name: "provider1.storage"},
				Spec: pmmarketplacev1alpha1.ItemSpec{
					DisplayName: "Storage",
					Description: "Object storage buckets.",
					Exports: []pmmarketplacev1alpha1.ItemExport{{
						ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: "provider1", Name: "storage"},
					}},
				},
			}},
		},
		{
			name:    "export without the label",
			exports: []kcpapisv1alpha2.APIExport{storageExport("provider1", "hash", nil, mpAnnotations)},
		},
		{
			name: "label with another value",
			exports: []kcpapisv1alpha2.APIExport{
				storageExport("provider1", "hash", map[string]string{"marketplace.platform-mesh.io/offered": "false"}, mpAnnotations),
			},
		},
		{
			name:    "export without annotations",
			exports: []kcpapisv1alpha2.APIExport{storageExport("provider1", "hash", offered, nil)},
			want: []pmmarketplacev1alpha1.Item{{
				ObjectMeta: metav1.ObjectMeta{Name: "provider1.storage"},
				Spec: pmmarketplacev1alpha1.ItemSpec{
					Exports: []pmmarketplacev1alpha1.ItemExport{{
						ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: "provider1", Name: "storage"},
					}},
				},
			}},
		},
		{
			name:    "export without an identity hash",
			exports: []kcpapisv1alpha2.APIExport{storageExport("provider1", "", offered, mpAnnotations)},
		},
		{
			name:    "export bound in the requesting workspace",
			exports: []kcpapisv1alpha2.APIExport{storageExport("provider1", "hash", offered, mpAnnotations)},
			bindings: []kcpapisv1alpha1.APIBinding{{
				ObjectMeta: metav1.ObjectMeta{Name: "my-storage"},
				Spec: kcpapisv1alpha1.APIBindingSpec{Reference: kcpapisv1alpha1.BindingReference{
					Export: &kcpapisv1alpha1.ExportBindingReference{Name: "storage"},
				}},
				Status: kcpapisv1alpha1.APIBindingStatus{APIExportClusterName: "provider1"},
			}},
			want: []pmmarketplacev1alpha1.Item{{
				ObjectMeta: metav1.ObjectMeta{Name: "provider1.storage"},
				Spec: pmmarketplacev1alpha1.ItemSpec{
					DisplayName: "Storage",
					Description: "Object storage buckets.",
					Exports: []pmmarketplacev1alpha1.ItemExport{{
						ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: "provider1", Name: "storage"},
						APIBindingName:  "my-storage",
					}},
				},
			}},
		},
		{
			name:    "binding to an export of the same name in another provider workspace",
			exports: []kcpapisv1alpha2.APIExport{storageExport("provider1", "hash", offered, mpAnnotations)},
			bindings: []kcpapisv1alpha1.APIBinding{{
				ObjectMeta: metav1.ObjectMeta{Name: "my-storage"},
				Spec: kcpapisv1alpha1.APIBindingSpec{Reference: kcpapisv1alpha1.BindingReference{
					Export: &kcpapisv1alpha1.ExportBindingReference{Name: "storage"},
				}},
				Status: kcpapisv1alpha1.APIBindingStatus{APIExportClusterName: "provider2"},
			}},
			want: []pmmarketplacev1alpha1.Item{{
				ObjectMeta: metav1.ObjectMeta{Name: "provider1.storage"},
				Spec: pmmarketplacev1alpha1.ItemSpec{
					DisplayName: "Storage",
					Description: "Object storage buckets.",
					Exports: []pmmarketplacev1alpha1.ItemExport{{
						ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: "provider1", Name: "storage"},
					}},
				},
			}},
		},
		{
			name:    "binding to another export of the same provider",
			exports: []kcpapisv1alpha2.APIExport{storageExport("provider1", "hash", offered, mpAnnotations)},
			bindings: []kcpapisv1alpha1.APIBinding{{
				ObjectMeta: metav1.ObjectMeta{Name: "my-compute"},
				Spec: kcpapisv1alpha1.APIBindingSpec{Reference: kcpapisv1alpha1.BindingReference{
					Export: &kcpapisv1alpha1.ExportBindingReference{Name: "compute"},
				}},
				Status: kcpapisv1alpha1.APIBindingStatus{APIExportClusterName: "provider1"},
			}},
			want: []pmmarketplacev1alpha1.Item{{
				ObjectMeta: metav1.ObjectMeta{Name: "provider1.storage"},
				Spec: pmmarketplacev1alpha1.ItemSpec{
					DisplayName: "Storage",
					Description: "Object storage buckets.",
					Exports: []pmmarketplacev1alpha1.ItemExport{{
						ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: "provider1", Name: "storage"},
					}},
				},
			}},
		},
		{
			name: "offered exports of two providers",
			exports: []kcpapisv1alpha2.APIExport{
				storageExport("provider2", "hash", offered, mpAnnotations),
				storageExport("provider1", "hash", offered, mpAnnotations),
			},
			want: []pmmarketplacev1alpha1.Item{
				{
					ObjectMeta: metav1.ObjectMeta{Name: "provider1.storage"},
					Spec: pmmarketplacev1alpha1.ItemSpec{
						DisplayName: "Storage",
						Description: "Object storage buckets.",
						Exports: []pmmarketplacev1alpha1.ItemExport{{
							ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: "provider1", Name: "storage"},
						}},
					},
				},
				{
					ObjectMeta: metav1.ObjectMeta{Name: "provider2.storage"},
					Spec: pmmarketplacev1alpha1.ItemSpec{
						DisplayName: "Storage",
						Description: "Object storage buckets.",
						Exports: []pmmarketplacev1alpha1.ItemExport{{
							ExportReference: pmmarketplacev1alpha1.ExportReference{Cluster: "provider2", Name: "storage"},
						}},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := itemsFrom(tt.exports, tt.bindings)

			require.Equal(t, tt.want, items, "the items for the offered exports")
		})
	}
}
