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

package issuer_test

import (
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/issuer"
)

type discovery struct {
	Issuer  string `json:"issuer"`
	JWKSURI string `json:"jwks_uri"`
}

type jwks struct {
	Keys []struct {
		KeyID    string `json:"kid"`
		Modulus  string `json:"n"`
		Exponent string `json:"e"`
	} `json:"keys"`
}

type claims struct {
	jwt.RegisteredClaims
	Email  string   `json:"email"`
	Groups []string `json:"groups"`
}

func TestDiscoveryDocumentNamesTheIssuerURL(t *testing.T) {
	iss := issuer.Start(t)

	doc := fetchDiscovery(t, iss)

	require.Equal(t, iss.URL, doc.Issuer, "the discovery issuer must equal Issuer.URL so a WAC pointing at URL accepts the document")
	require.NotEmpty(t, doc.JWKSURI, "the discovery document must point at a JWKS")
}

func TestTokenVerifiesAgainstTheServedJWKSAndCarriesTheIdentityClaims(t *testing.T) {
	iss := issuer.Start(t)
	keys := fetchJWKS(t, iss, fetchDiscovery(t, iss).JWKSURI)

	token, err := iss.Token("sub-1", "alice@example.com", []string{"team-a", "team-b"})

	require.NoError(t, err)
	got := parseAndVerify(t, token, keys)
	require.Equal(t, iss.URL, got.Issuer, "iss must equal Issuer.URL")
	require.Contains(t, got.Audience, iss.Audience, "aud must contain Issuer.Audience")
	require.Equal(t, "sub-1", got.Subject, "sub must be the subject passed in")
	require.Equal(t, "alice@example.com", got.Email, "email claim must be the email passed in")
	require.Equal(t, []string{"team-a", "team-b"}, got.Groups, "groups claim must be the groups passed in")
	require.NotNil(t, got.ExpiresAt, "the token must expire")
}

func TestTokenWithAudienceSwapsTheIssuerAudienceForTheGivenOne(t *testing.T) {
	iss := issuer.Start(t)
	keys := fetchJWKS(t, iss, fetchDiscovery(t, iss).JWKSURI)

	token, err := iss.TokenWithAudience("other", "sub-2", "bob@example.com", []string{"team-c"})

	require.NoError(t, err)
	got := parseAndVerify(t, token, keys)
	require.Contains(t, got.Audience, "other", "aud must contain the audience passed in")
	require.NotContains(t, got.Audience, iss.Audience, "aud must not contain Issuer.Audience")
	require.Equal(t, iss.URL, got.Issuer, "iss must still equal Issuer.URL")
	require.Equal(t, "bob@example.com", got.Email, "email claim must be the email passed in")
}

func TestStartStopsTheIssuerOnTestCleanup(t *testing.T) {
	var iss *issuer.Issuer
	t.Run("starts inside a subtest so cleanup runs before the parent continues", func(t *testing.T) {
		iss = issuer.Start(t)
		fetchDiscovery(t, iss)
	})

	_, err := httpClient(t, iss).Get(discoveryURL(iss))

	require.Error(t, err, "the issuer must refuse connections once the subtest that started it has finished")
}

func discoveryURL(iss *issuer.Issuer) string {
	return iss.URL + "/.well-known/openid-configuration"
}

func httpClient(t *testing.T, iss *issuer.Issuer) *http.Client {
	t.Helper()
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(iss.CAPEM), "CAPEM must parse as a PEM certificate bundle")
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
}

func fetchJSON(t *testing.T, iss *issuer.Issuer, url string, into any) {
	t.Helper()
	resp, err := httpClient(t, iss).Get(url)
	require.NoError(t, err, "GET %s must succeed through the CA from CAPEM", url)
	defer func() { require.NoError(t, resp.Body.Close()) }()
	require.Equal(t, http.StatusOK, resp.StatusCode, "GET %s", url)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(into), "decoding %s", url)
}

func fetchDiscovery(t *testing.T, iss *issuer.Issuer) discovery {
	t.Helper()
	var doc discovery
	fetchJSON(t, iss, discoveryURL(iss), &doc)
	return doc
}

func fetchJWKS(t *testing.T, iss *issuer.Issuer, url string) map[string]*rsa.PublicKey {
	t.Helper()
	var set jwks
	fetchJSON(t, iss, url, &set)
	require.NotEmpty(t, set.Keys, "the JWKS must carry at least one key")
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		keys[k.KeyID] = rsaPublicKey(t, k.Modulus, k.Exponent)
	}
	return keys
}

func rsaPublicKey(t *testing.T, modulus, exponent string) *rsa.PublicKey {
	t.Helper()
	n, err := base64.RawURLEncoding.DecodeString(modulus)
	require.NoError(t, err, "JWK n must be base64url")
	e, err := base64.RawURLEncoding.DecodeString(exponent)
	require.NoError(t, err, "JWK e must be base64url")
	return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
}

func parseAndVerify(t *testing.T, token string, keys map[string]*rsa.PublicKey) claims {
	t.Helper()
	var got claims
	_, err := jwt.ParseWithClaims(token, &got, func(tok *jwt.Token) (any, error) {
		kid, _ := tok.Header["kid"].(string)
		key, ok := keys[kid]
		if !ok {
			return nil, fmt.Errorf("no JWKS key with kid %q", kid)
		}
		return key, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}))
	require.NoError(t, err, "the token must verify against the served JWKS")
	return got
}
