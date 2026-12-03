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
	"fmt"
	"strings"

	"github.com/kcp-dev/logicalcluster/v3"

	tenancyv1alpha1 "github.com/kcp-dev/sdk/apis/tenancy/v1alpha1"
)

const (
	// OrgsPath is the universal workspace every tree starts in.
	OrgsPath = "root:orgs"

	TypeUniversal tenancyv1alpha1.WorkspaceTypeName = "universal"
	TypeOrg       tenancyv1alpha1.WorkspaceTypeName = "org"
	TypeAccount   tenancyv1alpha1.WorkspaceTypeName = "account"

	rootPath      = "root"
	pathSeparator = ":"
)

// Level is one workspace of a tree: the path it is created in, its name and its type.
type Level struct {
	Parent string
	Name   string
	Type   tenancyv1alpha1.WorkspaceTypeReference
}

// Path is the level's own workspace path.
func (l Level) Path() string {
	return logicalcluster.NewPath(l.Parent).Join(l.Name).String()
}

// TypeRef names a WorkspaceType that lives in root.
func TypeRef(name tenancyv1alpha1.WorkspaceTypeName) tenancyv1alpha1.WorkspaceTypeReference {
	return tenancyv1alpha1.WorkspaceTypeReference{Name: name, Path: rootPath}
}

// Levels lists the workspaces of treePath top-down, starting with the universal OrgsPath
// workspace: the first segment below it is an org, every deeper one an account.
func Levels(treePath string) ([]Level, error) {
	orgs := logicalcluster.NewPath(OrgsPath)
	if !logicalcluster.NewPath(treePath).HasPrefix(orgs) {
		return nil, fmt.Errorf("tree path %q must be %s or below it", treePath, OrgsPath)
	}
	levels, err := UniversalLevels(OrgsPath)
	if err != nil {
		return nil, err
	}
	parent := orgs
	for i, name := range segmentsBelow(treePath, OrgsPath) {
		typeName := TypeAccount
		if i == 0 {
			typeName = TypeOrg
		}
		levels = append(levels, Level{Parent: parent.String(), Name: name, Type: TypeRef(typeName)})
		parent = parent.Join(name)
	}
	return levels, nil
}

// UniversalLevels lists the workspaces of path top-down, every one of type universal, for
// paths such as the provider workspace that need no policy type.
func UniversalLevels(path string) ([]Level, error) {
	root := logicalcluster.NewPath(rootPath)
	if !logicalcluster.NewPath(path).HasPrefix(root) || path == rootPath {
		return nil, fmt.Errorf("path %q must be below root", path)
	}
	var levels []Level
	parent := root
	for _, name := range segmentsBelow(path, rootPath) {
		levels = append(levels, Level{Parent: parent.String(), Name: name, Type: TypeRef(TypeUniversal)})
		parent = parent.Join(name)
	}
	return levels, nil
}

func segmentsBelow(path, prefix string) []string {
	rest := strings.TrimPrefix(strings.TrimPrefix(path, prefix), pathSeparator)
	if rest == "" {
		return nil
	}
	return strings.Split(rest, pathSeparator)
}
