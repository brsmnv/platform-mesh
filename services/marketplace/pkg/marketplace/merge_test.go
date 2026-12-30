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
	"testing"

	"github.com/stretchr/testify/require"

	"k8s.io/apimachinery/pkg/runtime/schema"

	kcpapidefinition "github.com/kcp-dev/virtual-workspace-framework/pkg/dynamic/apidefinition"
	dynamiccontext "github.com/kcp-dev/virtual-workspace-framework/pkg/dynamic/context"
)

type namedDefinition struct {
	kcpapidefinition.APIDefinition
	name string
}

type fakeGetter struct {
	apis    kcpapidefinition.APIDefinitionSet
	exist   bool
	err     error
	onlyKey dynamiccontext.APIDomainKey
}

func (f fakeGetter) GetAPIDefinitionSet(_ context.Context, key dynamiccontext.APIDomainKey) (kcpapidefinition.APIDefinitionSet, bool, error) {
	if f.onlyKey != "" && f.onlyKey != key {
		return nil, false, nil
	}
	return f.apis, f.exist, f.err
}

func TestMerge(t *testing.T) {
	const requestKey dynamiccontext.APIDomainKey = "request-key"

	errGetter := errors.New("getter error")

	items := schema.GroupVersionResource{Group: "example.io", Version: "v1", Resource: "items"}
	policies := schema.GroupVersionResource{Group: "example.io", Version: "v1", Resource: "policies"}

	itemsSet := kcpapidefinition.APIDefinitionSet{items: namedDefinition{name: "items"}}
	policiesSet := kcpapidefinition.APIDefinitionSet{policies: namedDefinition{name: "policies"}}
	bothSets := kcpapidefinition.APIDefinitionSet{
		items:    namedDefinition{name: "items"},
		policies: namedDefinition{name: "policies"},
	}

	tests := []struct {
		name      string
		getters   []kcpapidefinition.APIDefinitionSetGetter
		wantAPIs  kcpapidefinition.APIDefinitionSet
		wantExist bool
		wantErr   error
	}{
		{
			name: "two getters with one resource each",
			getters: []kcpapidefinition.APIDefinitionSetGetter{
				fakeGetter{apis: itemsSet, exist: true},
				fakeGetter{apis: policiesSet, exist: true},
			},
			wantAPIs:  bothSets,
			wantExist: true,
		},
		{
			name:     "no getters",
			wantAPIs: kcpapidefinition.APIDefinitionSet{},
		},
		{
			name: "getters without resources",
			getters: []kcpapidefinition.APIDefinitionSetGetter{
				fakeGetter{apis: kcpapidefinition.APIDefinitionSet{}},
				fakeGetter{apis: kcpapidefinition.APIDefinitionSet{}},
			},
			wantAPIs: kcpapidefinition.APIDefinitionSet{},
		},
		{
			name: "getter that fails",
			getters: []kcpapidefinition.APIDefinitionSetGetter{
				fakeGetter{apis: itemsSet, exist: true},
				fakeGetter{err: errGetter},
			},
			wantErr: errGetter,
		},
		{
			name: "key of the request",
			getters: []kcpapidefinition.APIDefinitionSetGetter{
				fakeGetter{apis: itemsSet, exist: true, onlyKey: requestKey},
				fakeGetter{apis: policiesSet, exist: true, onlyKey: requestKey},
			},
			wantAPIs:  bothSets,
			wantExist: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			merged := merge(tt.getters...)

			apis, exist, err := merged.GetAPIDefinitionSet(t.Context(), requestKey)

			require.ErrorIs(t, err, tt.wantErr, "the error must wrap the getter's error")
			require.Equal(t, tt.wantAPIs, apis, "the set must hold the resources of all getters")
			require.Equal(t, tt.wantExist, exist, "exist must tell whether the set holds a resource")
		})
	}
}
