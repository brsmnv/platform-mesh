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

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// OfferedLabel set to "true" on an APIExport opts it into the marketplace.
	OfferedLabel = "marketplace.platform-mesh.io/offered"

	// DisplayNameAnnotation on an APIExport is the display name of its item.
	DisplayNameAnnotation = "marketplace.platform-mesh.io/display-name"

	// DescriptionAnnotation on an APIExport is the description of its item.
	DescriptionAnnotation = "marketplace.platform-mesh.io/description"
)

// ItemSpec describes the offer and the APIExports that belong to it.
type ItemSpec struct {
	// DisplayName is the name shown to users.
	DisplayName string `json:"displayName,omitempty"`

	// Description of the marketplace item.
	Description string `json:"description,omitempty"`

	// Exports are the APIExports that belong to the offer.
	// +kubebuilder:validation:MinItems=1
	Exports []ItemExport `json:"exports"`
}

// ItemExport is an APIExport of the offer.
type ItemExport struct {
	ExportReference `json:",inline"`

	// APIBindingName is the name of the APIBinding in the requesting workspace binding the APIExport.
	APIBindingName string `json:"apiBindingName,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Cluster

// Item is one offer in the marketplace.
type Item struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec ItemSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// ItemList contains a list of Item.
type ItemList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Item `json:"items"`
}
