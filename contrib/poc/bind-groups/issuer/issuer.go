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

// Package issuer runs a mock OIDC issuer over TLS for tests, following the recipe of
// kcp's own e2e fixture (test/e2e/fixtures/authfixtures/mockoidc.go at v0.32.3), so a
// kcp WorkspaceAuthenticationConfiguration can trust it and verify the tokens it mints.
package issuer

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"sync"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/xrstf/mockoidc"
	"k8s.io/apimachinery/pkg/util/sets"

	"github.com/kcp-dev/sdk/testing/third_party/library-go/crypto"
)

// KCPAudience is kcp's own API audience. kcp's e2e fixture puts it on every token next
// to the WAC audience, because the front proxy also checks tokens against the server's
// audience list; without it a token that satisfies the WAC is still refused upstream.
const KCPAudience = "https://kcp.default.svc"

const (
	caName         = "mockoidc-ca"
	caExpireDays   = 1
	certExpireDays = 30
	tokenScope     = "openid groups email"
	tokenNonce     = "noften"
	codeChallenge  = "nothing-to-see-here"
)

// Issuer is a running mock OIDC issuer.
type Issuer struct {
	// URL is the issuer URL, the "iss" claim and what the WAC's issuer.url must equal.
	URL string
	// Audience is the client ID mockoidc issues for; the WAC's issuer.audiences entry and the "aud" claim.
	Audience string
	// CAPEM is the PEM of the CA that signed the issuer's serving certificate, for the WAC's certificateAuthority.
	CAPEM []byte

	mock *mockoidc.MockOIDC
	// NewSession is not safe for concurrent use and tests mint tokens in parallel.
	tokenLock sync.Mutex
}

// Run starts an issuer on a random localhost port over TLS with a throwaway CA kept in
// memory. The caller stops it with Stop.
func Run() (*Issuer, error) {
	caConfig, err := crypto.MakeSelfSignedCAConfig(caName, caExpireDays)
	if err != nil {
		return nil, fmt.Errorf("making the issuer CA: %w", err)
	}
	ca := &crypto.CA{Config: caConfig, SerialGenerator: &crypto.RandomSerialGenerator{}}
	caPEM, _, err := ca.Config.GetPEMBytes()
	if err != nil {
		return nil, fmt.Errorf("encoding the issuer CA: %w", err)
	}

	tlsConfig, err := servingTLSConfig(ca)
	if err != nil {
		return nil, err
	}
	mock, err := mockoidc.RunTLS(tlsConfig)
	if err != nil {
		return nil, fmt.Errorf("starting mockoidc: %w", err)
	}
	cfg := mock.Config()
	return &Issuer{
		URL:      cfg.Issuer,
		Audience: cfg.ClientID,
		CAPEM:    caPEM,
		mock:     mock,
	}, nil
}

func servingTLSConfig(ca *crypto.CA) (*tls.Config, error) {
	cert, err := ca.MakeServerCert(sets.New("localhost"), certExpireDays, func(c *x509.Certificate) error {
		c.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("making the issuer serving certificate: %w", err)
	}
	tlsCert := tls.Certificate{PrivateKey: cert.Key}
	for _, c := range cert.Certs {
		tlsCert.Certificate = append(tlsCert.Certificate, c.Raw)
	}
	caPool := x509.NewCertPool()
	caPool.AddCert(ca.Config.Certs[0])
	return &tls.Config{
		RootCAs:      caPool,
		ServerName:   "localhost",
		Certificates: []tls.Certificate{tlsCert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// Start is Run for tests: it fails the test when the issuer does not come up and stops
// it on cleanup.
func Start(tb testing.TB) *Issuer {
	tb.Helper()
	iss, err := Run()
	if err != nil {
		tb.Fatalf("starting the mock OIDC issuer: %v", err)
	}
	tb.Cleanup(func() {
		if err := iss.Stop(); err != nil {
			tb.Errorf("stopping the mock OIDC issuer: %v", err)
		}
	})
	return iss
}

// Stop shuts the issuer down.
func (i *Issuer) Stop() error {
	if err := i.mock.Shutdown(); err != nil {
		return fmt.Errorf("shutting down mockoidc: %w", err)
	}
	return nil
}

// Token mints a signed ID token for subject with the email and groups claims, for
// Audience (and KCPAudience).
func (i *Issuer) Token(subject, email string, groups []string) (string, error) {
	return i.TokenWithAudience(i.Audience, subject, email, groups)
}

// TokenWithAudience is Token with another audience in place of Audience, for the case
// where a WAC must reject a token meant for someone else.
func (i *Issuer) TokenWithAudience(audience, subject, email string, groups []string) (string, error) {
	cfg := i.mock.Config()
	now := mockoidc.NowFunc()

	i.tokenLock.Lock()
	defer i.tokenLock.Unlock()

	user := &mockoidc.MockUser{Subject: subject, Email: email, Groups: groups}
	session, err := i.mock.SessionStore.NewSession(tokenScope, tokenNonce, user, codeChallenge, cfg.CodeChallengeMethodsSupported[0])
	if err != nil {
		return "", fmt.Errorf("opening a mockoidc session for %q: %w", subject, err)
	}

	// session.IDToken cannot set the audience, so the claims are assembled by hand.
	claims, err := session.User.Claims(session.Scopes, &mockoidc.IDTokenClaims{
		RegisteredClaims: &jwt.RegisteredClaims{
			Audience:  jwt.ClaimStrings{audience, KCPAudience},
			ExpiresAt: jwt.NewNumericDate(now.Add(cfg.AccessTTL)),
			ID:        session.SessionID,
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    cfg.Issuer,
			NotBefore: jwt.NewNumericDate(now),
			Subject:   session.User.ID(),
		},
		Nonce: tokenNonce,
	})
	if err != nil {
		return "", fmt.Errorf("building claims for %q: %w", subject, err)
	}
	token, err := i.mock.Keypair.SignJWT(claims)
	if err != nil {
		return "", fmt.Errorf("signing the token for %q: %w", subject, err)
	}
	return token, nil
}
