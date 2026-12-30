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
	"maps"

	kcpapidefinition "github.com/kcp-dev/virtual-workspace-framework/pkg/dynamic/apidefinition"
	dynamiccontext "github.com/kcp-dev/virtual-workspace-framework/pkg/dynamic/context"
)

type mergedAPIDefinitionSetProvider struct {
	getters []kcpapidefinition.APIDefinitionSetGetter
}

// merge returns a getter that serves the resources of all given getters.
func merge(getters ...kcpapidefinition.APIDefinitionSetGetter) kcpapidefinition.APIDefinitionSetGetter {
	return &mergedAPIDefinitionSetProvider{getters: getters}
}

func (m *mergedAPIDefinitionSetProvider) GetAPIDefinitionSet(ctx context.Context, key dynamiccontext.APIDomainKey) (apis kcpapidefinition.APIDefinitionSet, apisExist bool, err error) {
	apis = kcpapidefinition.APIDefinitionSet{}
	for _, getter := range m.getters {
		set, _, err := getter.GetAPIDefinitionSet(ctx, key)
		if err != nil {
			return nil, false, fmt.Errorf("getting API definition set: %w", err)
		}
		maps.Copy(apis, set)
	}

	return apis, len(apis) > 0, nil
}

var _ kcpapidefinition.APIDefinitionSetGetter = &mergedAPIDefinitionSetProvider{}
