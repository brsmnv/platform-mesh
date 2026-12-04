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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
)

// OrgType is the WorkspaceType of the first level under OrgsPath. It sits only under a
// universal workspace. Unlike Platform Mesh's org type it binds nothing by default: the
// tests bind by hand and need the type only to carry the WAC.
func OrgType() *tenancyv1alpha1.WorkspaceType {
	return treeType(TypeOrg, TypeRef(TypeUniversal))
}

// AccountType is the WorkspaceType of every deeper level. It sits under an org or another
// account.
func AccountType() *tenancyv1alpha1.WorkspaceType {
	return treeType(TypeAccount, TypeRef(TypeOrg), TypeRef(TypeAccount))
}

func treeType(name tenancyv1alpha1.WorkspaceTypeName, parents ...tenancyv1alpha1.WorkspaceTypeReference) *tenancyv1alpha1.WorkspaceType {
	return &tenancyv1alpha1.WorkspaceType{
		ObjectMeta: metav1.ObjectMeta{Name: tenancyv1alpha1.ObjectName(name)},
		Spec: tenancyv1alpha1.WorkspaceTypeSpec{
			// Extending universal inherits its tenancy.kcp.io binding, without which a workspace
			// of this type could not hold children.
			Extend:              tenancyv1alpha1.WorkspaceTypeExtension{With: []tenancyv1alpha1.WorkspaceTypeReference{TypeRef(TypeUniversal)}},
			LimitAllowedParents: &tenancyv1alpha1.WorkspaceTypeSelector{Types: parents},
		},
	}
}
