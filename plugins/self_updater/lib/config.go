package lib

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
)

// Config is the [self_updater] table in config.toml.
type Config struct {
	// PublicKey is the base64 encoding of a raw 32-byte Ed25519 public key.
	PublicKey string `toml:"publicKey"`
}

// parsePublicKey decodes a base64 raw Ed25519 public key.
func parsePublicKey(encoded string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode public key: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("public key is %d bytes, want %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}
