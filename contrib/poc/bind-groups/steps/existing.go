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

package steps

import (
	"os"
	"path/filepath"
	"testing"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
)

// Every row starts its own harness. These variables point a row at a kcp started elsewhere
// instead.
const (
	EnvUseExistingKcp        = "USE_EXISTING_KCP"
	EnvExistingKcpKubeconfig = "EXISTING_KCP_KUBECONFIG"
	EnvExistingKcpContext    = "EXISTING_KCP_CONTEXT"

	defaultExistingContext = "base"
)

// ExistingKcpEnv is what the environment says about an already running kcp.
type ExistingKcpEnv struct {
	Use        bool
	Kubeconfig string
	Context    string
}

// ParseExistingKcpEnv reads USE_EXISTING_KCP, EXISTING_KCP_KUBECONFIG and
// EXISTING_KCP_CONTEXT, defaulting the context to base, the front proxy entry in the file
// sharded-test-server writes.
func ParseExistingKcpEnv() ExistingKcpEnv {
	kubeContext := os.Getenv(EnvExistingKcpContext)
	if kubeContext == "" {
		kubeContext = defaultExistingContext
	}
	return ExistingKcpEnv{
		Use:        useExisting(os.Getenv(EnvUseExistingKcp)),
		Kubeconfig: os.Getenv(EnvExistingKcpKubeconfig),
		Context:    kubeContext,
	}
}

func useExisting(value string) bool {
	switch value {
	case "", "false", "0":
		return false
	}
	return true
}

// Session is the kcp a row talks to: the admin config and the work dir holding the client CA
// that signs the client certificates of the rows.
type Session struct {
	Admin   *rest.Config
	WorkDir string
	// Existing is true for a kcp started elsewhere.
	Existing bool
}

// Start returns the Session for a row: the existing kcp when USE_EXISTING_KCP names one,
// otherwise a harness started with opts and stopped on cleanup.
func Start(tb testing.TB, opts harness.Options) Session {
	tb.Helper()
	env := ParseExistingKcpEnv()
	if !env.Use {
		h := harness.Start(tb, opts)
		return Session{Admin: h.AdminConfig(), WorkDir: h.WorkDir()}
	}
	if env.Kubeconfig == "" {
		tb.Fatalf("%s is set but %s is empty; the kubeconfig of the running kcp must be named", EnvUseExistingKcp, EnvExistingKcpKubeconfig)
	}
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		&clientcmd.ClientConfigLoadingRules{ExplicitPath: env.Kubeconfig},
		&clientcmd.ConfigOverrides{CurrentContext: env.Context},
	).ClientConfig()
	if err != nil {
		tb.Fatalf("loading context %q from %s: %v", env.Context, env.Kubeconfig, err)
	}
	return Session{Admin: cfg, WorkDir: workDirFromAdminKubeconfig(env.Kubeconfig), Existing: true}
}

// workDirFromAdminKubeconfig is the directory two levels above the admin kubeconfig, which
// holds the .kcp* directories sharded-test-server writes, the client CA among them.
func workDirFromAdminKubeconfig(path string) string {
	return filepath.Dir(filepath.Dir(path))
}
