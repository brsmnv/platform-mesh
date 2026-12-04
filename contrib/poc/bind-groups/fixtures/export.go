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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"

	apisv1alpha2 "github.com/kcp-dev/sdk/apis/apis/v1alpha2"
	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
	kcpclientset "github.com/kcp-dev/sdk/client/clientset/versioned/cluster"
)

// Export is an APIExport with no resource schema and no permission claim: enough to be the
// target of an APIBinding, and nothing a binder could read or write through it.
func Export(name string) *apisv1alpha2.APIExport {
	return &apisv1alpha2.APIExport{ObjectMeta: metav1.ObjectMeta{Name: name}}
}

// ExportReference is the APIExport export in providerPath as an APIBinding refers to it.
func ExportReference(providerPath, export string) tenancyv1alpha1.APIExportReference {
	return tenancyv1alpha1.APIExportReference{Path: providerPath, Export: export}
}

// EnsureExport creates Export(name) in providerPath unless it exists, with no ClusterRole and
// no ClusterRoleBinding: who may bind it is left to whoever writes RBAC into the provider
// workspace.
func EnsureExport(ctx context.Context, cfg *rest.Config, providerPath, name string) error {
	client, err := kcpclientset.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("building the kcp client: %w", err)
	}
	_, err = client.Cluster(logicalcluster.NewPath(providerPath)).ApisV1alpha2().APIExports().Create(ctx, Export(name), metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating APIExport %s in %s: %w", name, providerPath, err)
	}
	return nil
}
