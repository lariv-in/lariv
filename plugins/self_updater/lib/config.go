package lib

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"strings"
)

// Config is the [self_updater] table in config.toml.
type Config struct {
	// PublicKey is an Ed25519 public key: base64 of the raw 32-byte key,
	// base64 of the PKIX DER wrapper, or a PEM "PUBLIC KEY" block.
	PublicKey string `toml:"publicKey"`
}

// parsePublicKey decodes an Ed25519 public key.
// OpenSSL pubout writes a SubjectPublicKeyInfo DER wrapper around the raw key;
// that form is accepted both as PEM and as base64.
func parsePublicKey(encoded string) (ed25519.PublicKey, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return nil, fmt.Errorf("public key is empty")
	}
	if bytes.Contains([]byte(encoded), []byte("-----BEGIN")) {
		block, _ := pem.Decode([]byte(encoded))
		if block == nil {
			return nil, fmt.Errorf("decode public key PEM")
		}
		return publicKeyFromDER(block.Bytes)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode public key: %w", err)
	}
	if len(raw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(raw), nil
	}
	return publicKeyFromDER(raw)
}

func publicKeyFromDER(der []byte) (ed25519.PublicKey, error) {
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	key, ok := pub.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("public key type %T, want Ed25519", pub)
	}
	return key, nil
}
