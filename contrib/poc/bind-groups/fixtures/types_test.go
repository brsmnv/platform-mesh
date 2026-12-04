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

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"

	"go.platform-mesh.io/contrib/poc/bind-groups/fixtures"
)

func TestOrgAndAccountTypesBindNothingByDefaultAndNestAsTheTreeNeeds(t *testing.T) {
	org := fixtures.OrgType()
	account := fixtures.AccountType()

	require.Equal(t, "org", org.Name)
	require.Empty(t, org.Spec.DefaultAPIBindings, "the tests bind by hand; a default binding would bind with system credentials and skip the bind check")
	require.Equal(t, []tenancyv1alpha1.WorkspaceTypeReference{{Name: "universal", Path: "root"}}, org.Spec.LimitAllowedParents.Types)
	require.Equal(t, "account", account.Name)
	require.Empty(t, account.Spec.DefaultAPIBindings)
	require.Equal(t, []tenancyv1alpha1.WorkspaceTypeReference{{Name: "org", Path: "root"}, {Name: "account", Path: "root"}}, account.Spec.LimitAllowedParents.Types)
	require.Equal(t, []tenancyv1alpha1.WorkspaceTypeReference{{Name: "universal", Path: "root"}}, account.Spec.Extend.With, "extending universal keeps tenancy.kcp.io bound so the type can hold children")
}
