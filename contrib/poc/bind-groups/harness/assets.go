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
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// EnvAssetsDir overrides the assets directory, the same convention as the operators'
	// envtest suites.
	EnvAssetsDir = "TEST_KCP_ASSETS"
	// EnvNoGoRun makes the kcp sdk resolve binaries from KCP_ASSET_* instead of go run.
	EnvNoGoRun = "NO_GORUN"

	repoMarker = ".git"
	binDirName = "bin"
)

// Binaries that sharded-test-server resolves through KCP_ASSET_<NAME> (and envtest for
// sharded-test-server itself), keyed by the environment variable.
var binaries = map[string]string{
	"KCP_ASSET_KCP":                 "kcp",
	"KCP_ASSET_KCP_FRONT_PROXY":     "kcp-front-proxy",
	"KCP_ASSET_CACHE_SERVER":        "cache-server",
	"KCP_ASSET_SHARDED_TEST_SERVER": "sharded-test-server",
}

// DefaultAssetsDir is TEST_KCP_ASSETS when set, otherwise bin at the repository root found
// by walking up from startDir.
func DefaultAssetsDir(startDir string) (string, error) {
	if dir := os.Getenv(EnvAssetsDir); dir != "" {
		return dir, nil
	}
	root, err := findUp(startDir, repoMarker)
	if err != nil {
		return "", fmt.Errorf("locating the repository bin for the kcp binaries (set %s to override): %w", EnvAssetsDir, err)
	}
	return filepath.Join(root, binDirName), nil
}

func checkBinaries(assetsDir string) error {
	var missing []error
	for _, name := range binaries {
		path := filepath.Join(assetsDir, name)
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, fmt.Errorf("%s: %w", path, err))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("kcp binaries missing in %s (run task kcp): %w", assetsDir, errors.Join(missing...))
}

// exportBinaries publishes the binaries to the process environment. sharded-test-server
// resolves kcp, kcp-front-proxy and cache-server from its own environment through the kcp
// sdk, and envtest resolves sharded-test-server the same way, so the variables must be set
// on this process before Start, not passed as arguments.
func exportBinaries(assetsDir string) error {
	if err := os.Setenv(EnvNoGoRun, "true"); err != nil {
		return fmt.Errorf("setting %s: %w", EnvNoGoRun, err)
	}
	for env, name := range binaries {
		if err := os.Setenv(env, filepath.Join(assetsDir, name)); err != nil {
			return fmt.Errorf("setting %s: %w", env, err)
		}
	}
	return nil
}
