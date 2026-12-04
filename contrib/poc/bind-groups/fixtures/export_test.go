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

package fixtures_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

func TestExportServesNoResourceSchemaAndIsStillBindable(t *testing.T) {
	export := fixtures.Export("offer")

	require.Equal(t, "offer", export.Name)
	require.Empty(t, export.Spec.Resources, "an APIExport needs no schema to be the target of a bind")
	require.Empty(t, export.Spec.PermissionClaims)
	require.Nil(t, export.Spec.MaximalPermissionPolicy, "no maximal permission policy, so only the bind check in the provider workspace decides a bind")
}

func TestExportReferenceNamesTheAPIExportInTheProviderWorkspace(t *testing.T) {
	ref := fixtures.ExportReference("root:poc-provider", "offer")

	require.Equal(t, "root:poc-provider", ref.Path)
	require.Equal(t, "offer", ref.Export)
}
