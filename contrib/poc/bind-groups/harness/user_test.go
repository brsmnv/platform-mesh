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

package harness_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"k8s.io/client-go/rest"

	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
)

func TestUserConfigSignsAClientCertificateWithTheHarnessClientCAAndDropsTheAdminCredentials(t *testing.T) {
	workDir := t.TempDir()
	ca := writeClientCA(t, workDir)
	base := &rest.Config{
		Host:        "https://127.0.0.1:6443",
		BearerToken: "admin-token",
		TLSClientConfig: rest.TLSClientConfig{
			CAData:   []byte("serving-ca-pem"),
			CertFile: "/work/.kcp/kcp-admin.crt",
			KeyFile:  "/work/.kcp/kcp-admin.key",
			CertData: []byte("admin-cert-pem"),
			KeyData:  []byte("admin-key-pem"),
		},
	}
	tests := []struct {
		name     string
		username string
		groups   []string
	}{
		{name: "a user whose one organization is the group it asserts", username: "bob", groups: []string{"system:kcp:binding:cluster:2ya03h62qa7rvf1s"}},
		{name: "a user without groups", username: "lonely"},
		{name: "a user with several groups keeps their order", username: "multi", groups: []string{"poc", "readers"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := harness.UserConfig(base, workDir, tc.username, tc.groups...)

			require.NoError(t, err)
			leaf := parseLeaf(t, got)
			require.Equal(t, tc.username, leaf.Subject.CommonName, "CN must carry the username")
			require.Equal(t, tc.groups, leaf.Subject.Organization, "O must carry the groups")
			require.NoError(t, leaf.CheckSignatureFrom(ca), "the certificate must be signed by the client CA under %s", workDir)
			require.Contains(t, leaf.ExtKeyUsage, x509.ExtKeyUsageClientAuth)
			require.Empty(t, got.BearerToken, "no admin token may remain")
			require.Empty(t, got.TLSClientConfig.CertFile, "no admin cert file may remain")
			require.Empty(t, got.TLSClientConfig.KeyFile, "no admin key file may remain")
			require.Equal(t, base.TLSClientConfig.CAData, got.TLSClientConfig.CAData, "the serving CA must be kept as is")
			require.Equal(t, base.Host, got.Host)
			require.Equal(t, "admin-token", base.BearerToken, "base must not be modified")
		})
	}
}

func TestUserConfigNamesTheMissingClientCAFile(t *testing.T) {
	workDir := t.TempDir()

	got, err := harness.UserConfig(&rest.Config{}, workDir, "nobody")

	require.Nil(t, got)
	require.ErrorContains(t, err, filepath.Join(workDir, ".kcp", "client-ca.crt"))
}

func writeClientCA(t *testing.T, workDir string) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "kcp-client-ca"},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	ca, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	dir := filepath.Join(workDir, ".kcp")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "client-ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "client-ca.key"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return ca
}

func parseLeaf(t *testing.T, cfg *rest.Config) *x509.Certificate {
	t.Helper()
	pair, err := tls.X509KeyPair(cfg.TLSClientConfig.CertData, cfg.TLSClientConfig.KeyData)
	require.NoError(t, err, "cert data:\n%s", cfg.TLSClientConfig.CertData)
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	require.NoError(t, err)
	return leaf
}
