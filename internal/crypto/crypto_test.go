package crypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAESGCMRoundTrip(t *testing.T) {
	cipher, err := NewCipher("oops-crypto-secret-key-please-change-in-production")
	require.NoError(t, err)

	encrypted, err := cipher.Encrypt("super-secret-k8s-token")
	require.NoError(t, err)
	assert.NotEqual(t, "super-secret-k8s-token", encrypted)

	decrypted, err := cipher.Decrypt(encrypted)
	require.NoError(t, err)
	assert.Equal(t, "super-secret-k8s-token", decrypted)

	// Empty key is pass-through
	noop, err := NewCipher("")
	require.NoError(t, err)
	out, err := noop.Encrypt("plain")
	require.NoError(t, err)
	assert.Equal(t, "plain", out)
}

func TestNanoIDFormat(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z0-9]{24}$`)
	seen := make(map[string]struct{})
	for i := 0; i < 100; i++ {
		id := NewNanoID()
		assert.Regexp(t, pattern, id)
		assert.NotContains(t, seen, id)
		seen[id] = struct{}{}
	}
}

func TestJWTAndPassword(t *testing.T) {
	_, err := NewJWTManager("too-short", time.Hour)
	require.Error(t, err)
	mgr, err := NewJWTManager("integration-jwt-secret-key-at-least-32-chars", time.Hour)
	require.NoError(t, err)
	token, err := mgr.Generate("uid123", "admin", "ADMIN")
	require.NoError(t, err)

	claims, err := mgr.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, "admin", claims.Subject)
	assert.Equal(t, "uid123", claims.UserID)
	assert.Equal(t, "ADMIN", claims.Role)

	hash, err := HashPassword("admin123")
	require.NoError(t, err)
	assert.True(t, VerifyPassword("admin123", hash))
	assert.False(t, VerifyPassword("wrong", hash))
}

func TestPEMCertificateAndPKCS8Key(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "*.example.com"},
		DNSNames:     []string{"*.example.com", "example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))

	meta, err := ParseCertificate(certPEM)
	require.NoError(t, err)
	assert.True(t, HostMatchesCert("example.com", meta.DNSNames))
	assert.False(t, HostMatchesCert("other.org", meta.DNSNames))

	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	require.NoError(t, err)
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}))
	assert.NoError(t, ValidatePrivateKey(keyPEM))

	ecDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)
	legacyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: ecDER}))
	err = ValidatePrivateKey(legacyPEM)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PKCS#1")
}
