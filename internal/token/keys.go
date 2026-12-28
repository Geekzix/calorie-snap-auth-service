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
	ID             string
	PrivateKeyPEM  string
	PrivateKeyPath string
	PublicKeyPEM   string
	PublicKeyPath  string
}

type KeySetConfig struct {
	Active        KeySpec
	Previous      []KeySpec
	AlloEphemeral bool // true only in local/dev envs
}

type LoadedKey struct {
	ID         string
	PrivateKey *rsa.PrivateKey // nil if loaded from a public-only PEM
	PublicKey  *rsa.PublicKey
}

type KeySet struct {
	Active   LoadedKey
	Previous []LoadedKey
}

func LoadKeySet(cfg KeySetConfig) (KeySet, error) {
	active, err := loadSingleKey(cfg.Active, true, cfg.AlloEphemeral)
	if err != nil {
		return KeySet{}, fmt.Errorf("load active key: %w", err)
	}

	var prevKeys []LoadedKey
	for i, spec := range cfg.Previous {
		if strings.TrimSpace(spec.ID) == "" &&
			strings.TrimSpace(spec.PrivateKeyPEM) == "" &&
			strings.TrimSpace(spec.PrivateKeyPath) == "" &&
			strings.TrimSpace(spec.PublicKeyPEM) == "" &&
			strings.TrimSpace(spec.PublicKeyPath) == "" {
			continue
		}

		loaded, err := loadSingleKey(spec, false, false)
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

func loadSingleKey(spec KeySpec, requirePrivate, allowEmphemeral bool) (LoadedKey, error) {
	id := strings.TrimSpace(spec.ID)

	// load private pem string or file
	if privatePEM, err := resolvePEM(spec.PrivateKeyPEM, spec.PrivateKeyPath); err != nil {
		return LoadedKey{}, err
	} else if len(privatePEM) > 0 {
		if id == "" {
			return LoadedKey{}, errors.New("Key ID is required when private key is provided")
		}
		privKey, err := ParseRSAPrivateKeyPEM(privatePEM)
		if err != nil {
			return LoadedKey{}, err
		}

		return LoadedKey{
			ID:         id,
			PrivateKey: privKey,
			PublicKey:  &privKey.PublicKey,
		}, nil
	}

	// if priveate key isn't required (i.e. previous key), try loading public key
	if !requirePrivate {
		if pubPEM, err := resolvePEM(spec.PublicKeyPEM, spec.PublicKeyPath); err != nil {
			return LoadedKey{}, err
		} else if len(pubPEM) > 0 {
			if id == "" {
				return LoadedKey{}, errors.New("Key ID is required when public key is provider")
			}

			pubKey, err := ParseRSAPublicKeyPEM(pubPEM)
			if err != nil {
				return LoadedKey{}, err
			}
			return LoadedKey{
				ID:        id,
				PublicKey: pubKey,
			}, nil
		}
		return LoadedKey{}, errors.New("previous key must provide either a private or public key")
	}

	// for dev env
	if allowEmphemeral {
		if id == "" {
			id = "emphemeral-dev-key"
		}
		privKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return LoadedKey{}, fmt.Errorf("generate emphemeral rsa key: %w", err)
		}

		return LoadedKey{
			ID:         id,
			PrivateKey: privKey,
			PublicKey:  &privKey.PublicKey,
		}, nil
	}
	return LoadedKey{}, errors.New("missing RSA private key: provide PrivateKeyPEM or PrivateKeyPath in non-dev environments")
}

func resolvePEM(inlinePEM, filePath string) ([]byte, error) {
	if raw := strings.TrimSpace(inlinePEM); raw != "" {
		normalize := strings.ReplaceAll(raw, `\n`, "\n")
		return []byte(normalize), nil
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

func ParseRSAPublicKeyPEM(pemBytes []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("failed to decode public key PEM block")
	}

	switch block.Type {
	case "RSA PUBLIC KEY":
		key, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKCS#1 public key: %w", err)
		}
		return key, nil
	case "PUBLIC KEY":
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKCS#8 public key: %w", err)
		}
		rsaKey, ok := parsed.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("expected RSA public key in PKCS#8 block, got %T", parsed)
		}
		return rsaKey, nil
	default:
		return nil, fmt.Errorf("unsupported public PEM block type: %s", block.Type)
	}
}
