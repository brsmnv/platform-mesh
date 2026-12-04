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

package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Options configures one sharded kcp started by Run. The zero value starts a single
// shard with the binaries from TEST_KCP_ASSETS or the repository bin.
type Options struct {
	// AssetsDir holds kcp, kcp-front-proxy, cache-server and sharded-test-server.
	// Empty means DefaultAssetsDir from the current directory.
	AssetsDir string
	// NumberOfShards defaults to 1. sharded-test-server names shard 0 root and shard n
	// shard-n.
	NumberOfShards int
	// WorkDir receives the .kcp* directories. Empty means a fresh directory under the
	// module's .test directory.
	WorkDir string
	// ProxyFeatureGates become --proxy-feature-gates, ShardFeatureGates --shard-feature-gates.
	ProxyFeatureGates map[string]bool
	ShardFeatureGates map[string]bool
	// ExtraProxyArgs and ExtraShardArgs are flags as the component itself takes them,
	// for example --v=4; Run prefixes them for sharded-test-server.
	ExtraProxyArgs []string
	ExtraShardArgs []string
	// StartTimeout and StopTimeout default to the envtest values (2m and 20s).
	StartTimeout time.Duration
	StopTimeout  time.Duration
}

const (
	defaultNumberOfShards = 1
	testDirName           = ".test"
	workDirPrefix         = "harness-"
	moduleMarker          = "go.mod"
)

func (o Options) withDefaults() (Options, error) {
	if o.NumberOfShards == 0 {
		o.NumberOfShards = defaultNumberOfShards
	}
	cwd, err := os.Getwd()
	if err != nil {
		return o, fmt.Errorf("getting working directory: %w", err)
	}
	if o.AssetsDir == "" {
		dir, err := DefaultAssetsDir(cwd)
		if err != nil {
			return o, err
		}
		o.AssetsDir = dir
	}
	if o.WorkDir == "" {
		dir, err := freshWorkDir(cwd)
		if err != nil {
			return o, err
		}
		o.WorkDir = dir
	}
	abs, err := filepath.Abs(o.WorkDir)
	if err != nil {
		return o, fmt.Errorf("resolving work dir %q: %w", o.WorkDir, err)
	}
	o.WorkDir = abs
	return o, nil
}

func freshWorkDir(startDir string) (string, error) {
	root, err := findUp(startDir, moduleMarker)
	if err != nil {
		return "", fmt.Errorf("locating the module root for the work dir: %w", err)
	}
	testDir := filepath.Join(root, testDirName)
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		return "", fmt.Errorf("creating %s: %w", testDir, err)
	}
	dir, err := os.MkdirTemp(testDir, workDirPrefix)
	if err != nil {
		return "", fmt.Errorf("creating work dir under %s: %w", testDir, err)
	}
	return dir, nil
}

func findUp(startDir, marker string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", fmt.Errorf("resolving %q: %w", startDir, err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s found in %s or any parent", marker, startDir)
		}
		dir = parent
	}
}
