package token

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
)

type KeySpec struct {
	ID       string
	PEM      string
	FilePath string
}

type KeySetConfig struct {
	Active         KeySpec   // Must contain a private key (unless AllowEphemeral is true)
	Previous       []KeySpec // Can contain either a public key OR the old private key
	AllowEphemeral bool      // True only in local/dev environments
}

type LoadedKey struct {
	ID         string
	PrivateKey *rsa.PrivateKey // Nil for previous keys
	PublicKey  *rsa.PublicKey
}

type KeySet struct {
	Active   LoadedKey
	Previous []LoadedKey
}

// LoadKeySet loads the active signing key and any previous verification keys.
func LoadKeySet(cfg KeySetConfig) (KeySet, error) {
	active, err := loadActiveKey(cfg.Active, cfg.AllowEphemeral)
	if err != nil {
		return KeySet{}, fmt.Errorf("load active key: %w", err)
	}

	var prevKeys []LoadedKey
	for i, spec := range cfg.Previous {
		// Skip empty slots when not rotating
		if strings.TrimSpace(spec.ID) == "" &&
			strings.TrimSpace(spec.PEM) == "" &&
			strings.TrimSpace(spec.FilePath) == "" {
			continue
		}

		loaded, err := loadPreviousKey(spec)
		if err != nil {
			return KeySet{}, fmt.Errorf("load previous key[%d] (%s): %w", i, spec.ID, err)
		}
		prevKeys = append(prevKeys, loaded)
	}

	return KeySet{
		Active:   active,
		Previous: prevKeys,
	}, nil
}

func loadActiveKey(spec KeySpec, allowEphemeral bool) (LoadedKey, error) {
	id := strings.TrimSpace(spec.ID)

	pemBytes, err := resolvePEM(spec.PEM, spec.FilePath)
	if err != nil {
		return LoadedKey{}, err
	}

	if len(pemBytes) > 0 {
		if id == "" {
			return LoadedKey{}, errors.New("active key ID is required when key PEM or file is provided")
		}
		privKey, err := ParseRSAPrivateKeyPEM(pemBytes)
		if err != nil {
			return LoadedKey{}, err
		}
		return LoadedKey{
			ID:         id,
			PrivateKey: privKey,
			PublicKey:  &privKey.PublicKey,
		}, nil
	}

	if allowEphemeral {
		if id == "" {
			id = "ephemeral-dev-key"
		}
		privKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return LoadedKey{}, fmt.Errorf("generate ephemeral rsa key: %w", err)
		}
		return LoadedKey{
			ID:         id,
			PrivateKey: privKey,
			PublicKey:  &privKey.PublicKey,
		}, nil
	}

	return LoadedKey{}, errors.New("missing active RSA private key: provide PEM or FilePath in non-dev environments")
}

func loadPreviousKey(spec KeySpec) (LoadedKey, error) {
	id := strings.TrimSpace(spec.ID)
	if id == "" {
		return LoadedKey{}, errors.New("previous key ID is required")
	}

	pemBytes, err := resolvePEM(spec.PEM, spec.FilePath)
	if err != nil {
		return LoadedKey{}, err
	}
	if len(pemBytes) == 0 {
		return LoadedKey{}, errors.New("previous key must provide PEM or FilePath")
	}

	// Accepts either a public key PEM or the old private key PEM
	pubKey, err := ParseAnyRSAPublicKey(pemBytes)
	if err != nil {
		return LoadedKey{}, err
	}

	return LoadedKey{
		ID:        id,
		PublicKey: pubKey, // PrivateKey stays nil
	}, nil
}

func resolvePEM(inlinePEM, filePath string) ([]byte, error) {
	if raw := strings.TrimSpace(inlinePEM); raw != "" {
		normalized := strings.ReplaceAll(raw, `\n`, "\n")
		return []byte(normalized), nil
	}
	if path := strings.TrimSpace(filePath); path != "" {
		pemBytes, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read key file %q: %w", path, err)
		}
		return pemBytes, nil
	}
	return nil, nil
}

// ParseAnyRSAPublicKey accepts a Private OR Public PEM and always returns *rsa.PublicKey.
func ParseAnyRSAPublicKey(pemBytes []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("failed to decode PEM block")
	}

	switch block.Type {
	case "RSA PRIVATE KEY", "PRIVATE KEY":
		priv, err := ParseRSAPrivateKeyPEM(pemBytes)
		if err != nil {
			return nil, err
		}
		return &priv.PublicKey, nil

	case "PUBLIC KEY", "RSA PUBLIC KEY":
		return ParseRSAPublicKeyPEM(pemBytes)

	default:
		return nil, fmt.Errorf("unsupported PEM block type: %s", block.Type)
	}
}

// ParseRSAPrivateKeyPEM decodes either PKCS#1 or PKCS#8 PEM-encoded RSA private keys.
func ParseRSAPrivateKeyPEM(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("failed to decode private key PEM block")
	}

	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKCS#1 private key: %w", err)
		}
		return key, nil

	case "PRIVATE KEY":
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKCS#8 private key: %w", err)
		}
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("expected RSA private key in PKCS#8 block, got %T", parsed)
		}
		return rsaKey, nil

	default:
		return nil, fmt.Errorf("unsupported private PEM block type: %s", block.Type)
	}
}

// ParseRSAPublicKeyPEM decodes either PKIX ("PUBLIC KEY") or PKCS#1 ("RSA PUBLIC KEY") PEM blocks.
func ParseRSAPublicKeyPEM(pemBytes []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("failed to decode public key PEM block")
	}

	switch block.Type {
	case "PUBLIC KEY":
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKIX public key: %w", err)
		}
		rsaKey, ok := parsed.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("expected RSA public key in PKIX block, got %T", parsed)
		}
		return rsaKey, nil

	case "RSA PUBLIC KEY":
		key, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKCS#1 public key: %w", err)
		}
		return key, nil

	default:
		return nil, fmt.Errorf("unsupported public PEM block type: %s", block.Type)
	}
}
