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

import "k8s.io/client-go/rest"

// BearerConfig is a copy of base with every credential removed and token set, keeping the
// serving CA, so a request carries only the JWT and the front proxy authenticates it through
// the WorkspaceAuthenticationConfiguration of the addressed workspace's type.
func BearerConfig(base *rest.Config, token string) *rest.Config {
	cfg := rest.CopyConfig(base)
	cfg.BearerToken = token
	cfg.BearerTokenFile = ""
	cfg.Username = ""
	cfg.Password = ""
	cfg.AuthProvider = nil
	cfg.ExecProvider = nil
	cfg.Impersonate = rest.ImpersonationConfig{}
	cfg.TLSClientConfig.CertFile = ""
	cfg.TLSClientConfig.KeyFile = ""
	cfg.TLSClientConfig.CertData = nil
	cfg.TLSClientConfig.KeyData = nil
	return cfg
}
