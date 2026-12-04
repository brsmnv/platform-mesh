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
	"testing"

	"k8s.io/client-go/rest"

	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
)

// Session is the kcp a test talks to: the admin config and the work dir holding the client
// CA that signs the client certificates of the test.
type Session struct {
	Admin   *rest.Config
	WorkDir string
}

// Start starts a kcp of the test's own with opts and stops it on cleanup.
func Start(tb testing.TB, opts harness.Options) Session {
	tb.Helper()
	h := harness.Start(tb, opts)
	return Session{Admin: h.AdminConfig(), WorkDir: h.WorkDir()}
}
