package token

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type Manager struct {
	activeKey  LoadedKey
	verifyKeys map[string]*rsa.PublicKey // All valid keys (active + previous)
	issuer     string
	accessTTL  time.Duration
	jwksJSON   []byte // Pre-marshaled JWKS payload cached in memory
}

type CustomClaims struct {
	jwt.RegisteredClaims
	// Add optional claims like Roles or Scopes here if needed
}

type jwk struct {
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwksResponse struct {
	Keys []jwk `json:"keys"`
}

func NewManager(keys KeySet, issuer string, accessTTL time.Duration) (*Manager, error) {
	if keys.Active.PrivateKey == nil || keys.Active.PublicKey == nil || keys.Active.ID == "" {
		return nil, errors.New("active key must include ID, private key, and public key")
	}

	verifyKeys := make(map[string]*rsa.PublicKey, 1+len(keys.Previous))
	jwkList := make([]jwk, 0, 1+len(keys.Previous))

	addKey := func(k LoadedKey) error {
		if _, exists := verifyKeys[k.ID]; exists {
			return fmt.Errorf("duplicate key ID in key set: %s", k.ID)
		}
		verifyKeys[k.ID] = k.PublicKey
		jwkList = append(jwkList, jwk{
			Kty: "RSA",
			Alg: "RS256",
			Use: "sig",
			Kid: k.ID,
			N:   base64.RawURLEncoding.EncodeToString(k.PublicKey.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.PublicKey.E)).Bytes()),
		})
		return nil
	}

	// Add active signing key
	if err := addKey(keys.Active); err != nil {
		return nil, err
	}

	// Add previous keys still within their grace period
	for _, prev := range keys.Previous {
		if err := addKey(prev); err != nil {
			return nil, err
		}
	}

	rawJWKS, err := json.Marshal(jwksResponse{Keys: jwkList})
	if err != nil {
		return nil, fmt.Errorf("marshal jwks: %w", err)
	}

	return &Manager{
		activeKey:  keys.Active,
		verifyKeys: verifyKeys,
		issuer:     issuer,
		accessTTL:  accessTTL,
		jwksJSON:   rawJWKS,
	}, nil
}

// IssueAccessToken signs a new RS256 JWT using the active key.
func (m *Manager) IssueAccessToken(userID uuid.UUID) (string, error) {
	now := time.Now().UTC()

	claims := CustomClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
			ID:        uuid.NewString(),
		},
	}

	t := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	t.Header["kid"] = m.activeKey.ID

	return t.SignedString(m.activeKey.PrivateKey)
}

// VerifyAccessToken validates the token against any active or previous public key matching its kid.
func (m *Manager) VerifyAccessToken(tokenString string) (uuid.UUID, error) {
	t, err := jwt.ParseWithClaims(
		tokenString,
		&CustomClaims{},
		func(t *jwt.Token) (any, error) {
			kid, ok := t.Header["kid"].(string)
			if !ok || kid == "" {
				return nil, errors.New("missing kid header")
			}

			pubKey, exists := m.verifyKeys[kid]
			if !exists {
				return nil, fmt.Errorf("unknown key id: %s", kid)
			}
			return pubKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return uuid.Nil, err
	}

	claims, ok := t.Claims.(*CustomClaims)
	if !ok || !t.Valid {
		return uuid.Nil, errors.New("invalid token claims")
	}

	return uuid.Parse(claims.Subject)
}

// ServeJWKS serves all active and grace-period public keys at /.well-known/jwks.json.
func (m *Manager) ServeJWKS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300") // Keep cache shorter than rotation window
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(m.jwksJSON)
}
