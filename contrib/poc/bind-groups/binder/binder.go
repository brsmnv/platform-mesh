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

// Package binder holds the identities the bind-groups rows bind as, kcp-free: the user extras
// kcp reads on the receiving side, the group stock kcp gives a user outside its scope, the
// warrant, and the impersonation headers of a binder that sends extras or warrants itself.
package binder

import (
	"encoding/json"
	"fmt"
	"slices"

	"k8s.io/client-go/rest"
)

// The user extras kcp reads on the receiving side (kcp-dev/kubernetes,
// pkg/registry/rbac/validation/kcp.go).
const (
	ScopesExtra      = "authentication.kcp.io/scopes"
	ClusterNameExtra = "authentication.kcp.io/cluster-name"
	WarrantExtra     = "authorization.kcp.io/warrant"
)

const clusterGroupPrefix = "system:cluster:"

// ClusterGroup is the group kcp adds to an out-of-scope user for every cluster of its
// effective scope.
func ClusterGroup(id string) string {
	return clusterGroupPrefix + id
}

// Warrant is the part of kcp's Warrant type the rows set. A warrant with no user and no
// scope extra becomes an effective user that is in scope in every cluster, so only its
// groups count.
type Warrant struct {
	User   string              `json:"user,omitempty"`
	Groups []string            `json:"groups,omitempty"`
	Extra  map[string][]string `json:"extra,omitempty"`
}

// Value is the warrant as one value of the warrant extra.
func (w Warrant) Value() (string, error) {
	raw, err := json.Marshal(w)
	if err != nil {
		return "", fmt.Errorf("encoding the warrant %+v: %w", w, err)
	}
	return string(raw), nil
}

// Forged is a binder as the rows impersonate it: what a requester sends when it tries to
// give itself an identity kcp did not give it.
type Forged struct {
	User   string
	Groups []string
	// Scopes are the values of the scopes extra.
	Scopes      []string
	ClusterName string
	// Extra are further extras, sent as given.
	Extra    map[string][]string
	Warrants []Warrant
}

// Impersonation is the forged binder as client-go impersonation headers.
func (f Forged) Impersonation() (rest.ImpersonationConfig, error) {
	extra := map[string][]string{}
	for key, values := range f.Extra {
		extra[key] = slices.Clone(values)
	}
	if len(f.Scopes) > 0 {
		extra[ScopesExtra] = slices.Clone(f.Scopes)
	}
	if f.ClusterName != "" {
		extra[ClusterNameExtra] = []string{f.ClusterName}
	}
	for _, w := range f.Warrants {
		value, err := w.Value()
		if err != nil {
			return rest.ImpersonationConfig{}, err
		}
		extra[WarrantExtra] = append(extra[WarrantExtra], value)
	}
	return rest.ImpersonationConfig{UserName: f.User, Groups: slices.Clone(f.Groups), Extra: extra}, nil
}
