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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/cert"
)

const (
	kcpDir           = ".kcp"
	clientCACertFile = "client-ca.crt"
	clientCAKeyFile  = "client-ca.key"
	userCertValidity = 2 * time.Hour
	serialBits       = 128
	certPEMType      = "CERTIFICATE"
	keyPEMType       = "PRIVATE KEY"
)

// ClientCAPaths are the client CA certificate and key sharded-test-server writes into the
// work dir. The front proxy and every shard accept client certificates signed by it
// (--client-ca-file), which is how a test mints an identity without a token file.
func ClientCAPaths(workDir string) (certPath, keyPath string) {
	return filepath.Join(workDir, kcpDir, clientCACertFile), filepath.Join(workDir, kcpDir, clientCAKeyFile)
}

// UserConfig is a copy of base that authenticates as username with groups and nothing
// else: a client certificate with CN=username and O=groups signed by the client CA under
// workDir, every admin credential of base removed, the serving CA kept. A client
// certificate carries no scope extra, so kcp sees the user in scope in every workspace.
func UserConfig(base *rest.Config, workDir, username string, groups ...string) (*rest.Config, error) {
	caCert, caKey, err := loadClientCA(workDir)
	if err != nil {
		return nil, err
	}
	certPEM, keyPEM, err := signUserCert(caCert, caKey, username, groups)
	if err != nil {
		return nil, fmt.Errorf("signing a client certificate for %q: %w", username, err)
	}
	cfg := rest.CopyConfig(base)
	cfg.BearerToken = ""
	cfg.BearerTokenFile = ""
	cfg.Username = ""
	cfg.Password = ""
	cfg.AuthProvider = nil
	cfg.ExecProvider = nil
	cfg.Impersonate = rest.ImpersonationConfig{}
	cfg.TLSClientConfig.CertFile = ""
	cfg.TLSClientConfig.KeyFile = ""
	cfg.TLSClientConfig.CertData = certPEM
	cfg.TLSClientConfig.KeyData = keyPEM
	return cfg, nil
}

func loadClientCA(workDir string) (*x509.Certificate, any, error) {
	certPath, keyPath := ClientCAPaths(workDir)
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the client CA certificate: %w", err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the client CA key: %w", err)
	}
	certs, err := cert.ParseCertsPEM(certPEM)
	if err != nil {
		return nil, nil, fmt.Errorf("parsing %s: %w", certPath, err)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, nil, fmt.Errorf("pairing %s with %s: %w", certPath, keyPath, err)
	}
	return certs[0], pair.PrivateKey, nil
}

func signUserCert(caCert *x509.Certificate, caKey any, username string, groups []string) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generating the key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), serialBits))
	if err != nil {
		return nil, nil, fmt.Errorf("choosing a serial: %w", err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: username, Organization: groups},
		NotBefore:             now.Add(-time.Second),
		NotAfter:              now.Add(userCertValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, nil, fmt.Errorf("creating the certificate: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("encoding the key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: certPEMType, Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: keyPEMType, Bytes: keyDER}),
		nil
}
