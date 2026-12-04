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

	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// The labels on everything the marketplace writes into a provider workspace. They name the
// policy the objects come from, so the marketplace finds its own objects again.
const (
	PolicyClusterLabel = "marketplace.platform-mesh.io/policy-cluster"
	PolicyLabel        = "marketplace.platform-mesh.io/policy"
	ExportLabel        = "marketplace.platform-mesh.io/export"

	grantNamePrefix    = "marketplace"
	grantNameSeparator = ":"
	bindVerb           = "bind"
	apisGroup          = "apis.kcp.io"
	apiExportsResource = "apiexports"
	clusterRoleKind    = "ClusterRole"
)

// Grant is what one policy allows for one APIExport: the groups that may bind it. In the
// provider workspace it is one ClusterRole and one ClusterRoleBinding of the same name.
type Grant struct {
	// ProviderCluster is the logical cluster of the provider workspace the objects live in.
	ProviderCluster string
	Export          string
	PolicyCluster   string
	Policy          string
	Groups          []string
}

// Grants are the grants of policy: one per APIExport it allows the bind of, to the groups of
// its subjects. A subject kcp has no group for is left out.
func Grants(policy Policy) []Grant {
	var groups []string
	for _, subject := range policy.Spec.Subjects {
		if group, ok := GroupFor(subject); ok && !slices.Contains(groups, group) {
			groups = append(groups, group)
		}
	}
	slices.Sort(groups)
	var grants []Grant
	for _, rule := range policy.Spec.Exports {
		if rule.Bind != Allow {
			continue
		}
		grants = append(grants, Grant{
			ProviderCluster: rule.Export.Path,
			Export:          rule.Export.Name,
			PolicyCluster:   policy.Cluster,
			Policy:          policy.Name,
			Groups:          groups,
		})
	}
	return grants
}

// Name is the name of both objects: marketplace:<policy cluster>:<policy>:<export>.
func (g Grant) Name() string {
	return strings.Join([]string{grantNamePrefix, g.PolicyCluster, g.Policy, g.Export}, grantNameSeparator)
}

// ClusterRole allows the bind of the APIExport and nothing else. kcp's APIBinding admission
// asks the provider workspace for exactly this verb on this APIExport.
func (g Grant) ClusterRole() *rbacv1.ClusterRole {
	return &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{Name: g.Name(), Labels: g.labels()},
		Rules: []rbacv1.PolicyRule{{
			APIGroups:     []string{apisGroup},
			Resources:     []string{apiExportsResource},
			ResourceNames: []string{g.Export},
			Verbs:         []string{bindVerb},
		}},
	}
}

// ClusterRoleBinding gives the ClusterRole to the groups.
func (g Grant) ClusterRoleBinding() *rbacv1.ClusterRoleBinding {
	subjects := make([]rbacv1.Subject, 0, len(g.Groups))
	for _, group := range g.Groups {
		subjects = append(subjects, rbacv1.Subject{Kind: rbacv1.GroupKind, APIGroup: rbacv1.GroupName, Name: group})
	}
	return &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: g.Name(), Labels: g.labels()},
		Subjects:   subjects,
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: clusterRoleKind, Name: g.Name()},
	}
}

// GrantFrom reads a grant back from a ClusterRoleBinding the marketplace wrote into the
// provider workspace providerCluster.
func GrantFrom(providerCluster string, binding *rbacv1.ClusterRoleBinding) Grant {
	grant := Grant{
		ProviderCluster: providerCluster,
		Export:          binding.Labels[ExportLabel],
		PolicyCluster:   binding.Labels[PolicyClusterLabel],
		Policy:          binding.Labels[PolicyLabel],
	}
	for _, subject := range binding.Subjects {
		grant.Groups = append(grant.Groups, subject.Name)
	}
	slices.Sort(grant.Groups)
	return grant
}

func (g Grant) labels() map[string]string {
	return map[string]string{PolicyClusterLabel: g.PolicyCluster, PolicyLabel: g.Policy, ExportLabel: g.Export}
}
