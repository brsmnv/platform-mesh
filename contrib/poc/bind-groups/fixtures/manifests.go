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
	"embed"
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
)

const clustersURLSegment = "/clusters/"

//go:embed rbac/*.yaml
var rbacManifests embed.FS

func decodeManifest[T runtime.Object](name string) (T, error) {
	var zero T
	data, err := rbacManifests.ReadFile(name)
	if err != nil {
		return zero, fmt.Errorf("reading %s: %w", name, err)
	}
	obj, _, err := scheme.Codecs.UniversalDeserializer().Decode(data, nil, nil)
	if err != nil {
		return zero, fmt.Errorf("decoding %s: %w", name, err)
	}
	typed, ok := obj.(T)
	if !ok {
		return zero, fmt.Errorf("%s holds a %T, want %T", name, obj, zero)
	}
	return typed, nil
}

// KubeClient is the plain kubernetes clientset addressed at one workspace by path or by
// logical cluster ID, the same URL form the kcp cluster clients build.
func KubeClient(cfg *rest.Config, path string) (kubernetes.Interface, error) {
	scoped := rest.CopyConfig(cfg)
	scoped.Host = strings.TrimSuffix(cfg.Host, "/") + clustersURLSegment + path
	client, err := kubernetes.NewForConfig(scoped)
	if err != nil {
		return nil, fmt.Errorf("building the kubernetes client for %s: %w", path, err)
	}
	return client, nil
}
