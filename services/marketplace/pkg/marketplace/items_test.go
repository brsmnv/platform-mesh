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
	"errors"
	"maps"
	"testing"

	"github.com/stretchr/testify/require"

	pmmarketplacev1alpha1 "go.platform-mesh.io/apis/marketplace/v1alpha1"

	"k8s.io/apimachinery/pkg/apis/meta/internalversion"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	genericapirequest "k8s.io/apiserver/pkg/endpoints/request"
	ctrlruntimeclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/kcp-dev/logicalcluster/v3"
	mcpcache "github.com/kcp-dev/multicluster-provider/pkg/cache"
	kcpapisv1alpha1 "github.com/kcp-dev/sdk/apis/apis/v1alpha1"
	kcpapisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	"github.com/kcp-dev/virtual-workspace-framework/pkg/forwardingregistry"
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

type failingLister struct {
	err error
}

func (l failingLister) List(context.Context, ctrlruntimeclient.ObjectList, ...ctrlruntimeclient.ListOption) error {
	return l.err
}

func listItems(
	t *testing.T,
	exports mcpcache.Lister,
	bindings func(context.Context, string) (ctrlruntimeclient.Client, error),
) (runtime.Object, error) {
	t.Helper()

	var funcs forwardingregistry.StoreFuncs
	Items(exports, bindings).Decorate(schema.GroupResource{}, &funcs)

	ctx := genericapirequest.WithCluster(t.Context(), genericapirequest.Cluster{
		Name: logicalcluster.Name(testOrgClusterID),
	})

	return funcs.ListerFunc(ctx, &internalversion.ListOptions{})
}

func TestItems(t *testing.T) {
	offered := map[string]string{"marketplace.platform-mesh.io/offered": "true"}
	mpAnnotations := map[string]string{
		"marketplace.platform-mesh.io/display-name": "Storage",
		"marketplace.platform-mesh.io/description":  "Object storage buckets.",
	}

	tests := []struct {
		name             string
		export           kcpapisv1alpha2.APIExport
		bindingWorkspace string
		want             []pmmarketplacev1alpha1.Item
	}{
		{
			name:             "offered export bound in the requested workspace",
			export:           storageExport("provider1", "hash", offered, mpAnnotations),
			bindingWorkspace: testOrgClusterID,
			want: []pmmarketplacev1alpha1.Item{{
				TypeMeta:   metav1.TypeMeta{Kind: "Item", APIVersion: "marketplace.platform-mesh.io/v1alpha1"},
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
			name:             "no offered exports",
			export:           storageExport("provider1", "hash", nil, mpAnnotations),
			bindingWorkspace: testOrgClusterID,
		},
		{
			name:             "binding in another workspace",
			export:           storageExport("provider1", "hash", offered, mpAnnotations),
			bindingWorkspace: "another-workspace",
			want: []pmmarketplacev1alpha1.Item{{
				TypeMeta:   metav1.TypeMeta{Kind: "Item", APIVersion: "marketplace.platform-mesh.io/v1alpha1"},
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := marketplaceTestScheme(t)
			exports := fake.NewClientBuilder().WithScheme(s).WithObjects(&tt.export).Build()
			withoutBinding := fake.NewClientBuilder().WithScheme(s).Build()
			withBinding := fake.NewClientBuilder().WithScheme(s).WithObjects(&kcpapisv1alpha1.APIBinding{
				ObjectMeta: metav1.ObjectMeta{Name: "my-storage"},
				Spec: kcpapisv1alpha1.APIBindingSpec{Reference: kcpapisv1alpha1.BindingReference{
					Export: &kcpapisv1alpha1.ExportBindingReference{Name: "storage"},
				}},
				Status: kcpapisv1alpha1.APIBindingStatus{APIExportClusterName: "provider1"},
			}).Build()
			bindings := func(_ context.Context, cluster string) (ctrlruntimeclient.Client, error) {
				if cluster == tt.bindingWorkspace {
					return withBinding, nil
				}
				return withoutBinding, nil
			}

			obj, err := listItems(t, exports, bindings)

			require.NoError(t, err, "the list must succeed")
			list, ok := obj.(*unstructured.UnstructuredList)
			require.True(t, ok, "the list must be unstructured, got %T", obj)
			require.Equal(t, "ItemList", list.GetKind(), "the list must carry its kind")
			require.Equal(t, "marketplace.platform-mesh.io/v1alpha1", list.GetAPIVersion(), "the list must carry its apiVersion")

			var items []pmmarketplacev1alpha1.Item
			for _, u := range list.Items {
				var item pmmarketplacev1alpha1.Item
				err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &item)
				require.NoError(t, err, "every entry must convert to an Item")
				items = append(items, item)
			}
			require.Equal(t, tt.want, items, "the list must hold the items of the offered exports")
		})
	}
}

func TestItemsReadErrors(t *testing.T) {
	errRead := errors.New("read failed")
	s := marketplaceTestScheme(t)
	empty := fake.NewClientBuilder().WithScheme(s).Build()
	failing := fake.NewClientBuilder().WithScheme(s).WithInterceptorFuncs(interceptor.Funcs{
		List: func(context.Context, ctrlruntimeclient.WithWatch, ctrlruntimeclient.ObjectList, ...ctrlruntimeclient.ListOption) error {
			return errRead
		},
	}).Build()

	tests := []struct {
		name        string
		exports     mcpcache.Lister
		bindings    ctrlruntimeclient.Client
		bindingsErr error
	}{
		{
			name:        "client for the requested workspace",
			exports:     empty,
			bindingsErr: errRead,
		},
		{
			name:     "bindings of the requested workspace",
			exports:  empty,
			bindings: failing,
		},
		{
			name:     "exports",
			exports:  failingLister{err: errRead},
			bindings: empty,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bindings := func(context.Context, string) (ctrlruntimeclient.Client, error) {
				return tt.bindings, tt.bindingsErr
			}

			_, err := listItems(t, tt.exports, bindings)

			require.ErrorIs(t, err, errRead, "the read error must reach the caller")
		})
	}
}
