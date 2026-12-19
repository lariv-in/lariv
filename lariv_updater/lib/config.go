package lib

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"path/filepath"
	"strings"
)

// Config is the [lariv_updater] table in config.toml.
//
//	[http_server]
//	Network = "tcp"
//	Address = ":8080"
//
//	[lariv_updater.deployments.myapp]
//	binary_path   = "/opt/myapp/myapp"
//	start_command = "/opt/myapp/myapp serve"
//	start_cwd     = "/opt/myapp/run"
//	stop_command  = "systemctl stop myapp"
//	cwd           = "/opt/myapp"
//	public_key    = "<base64 Ed25519 key>"
type Config struct {
	Deployments map[string]DeploymentConfig `toml:"deployments"`
}

// DeploymentConfig defines the target binary, start/stop commands, working
// directories, and signing key for a single deployment.
type DeploymentConfig struct {
	BinaryPath   string `toml:"binary_path"`
	StartCommand string `toml:"start_command"`
	StartCwd     string `toml:"start_cwd"`
	StopCommand  string `toml:"stop_command"`
	Cwd          string `toml:"cwd"`
	PublicKey    string `toml:"public_key"`

	parsedKey ed25519.PublicKey
}

// validateConfig checks every deployment and returns a copy with parsed keys.
func validateConfig(cfg *Config) (map[string]DeploymentConfig, error) {
	if cfg == nil || len(cfg.Deployments) == 0 {
		return nil, fmt.Errorf("[lariv_updater] has no deployments configured")
	}
	out := make(map[string]DeploymentConfig, len(cfg.Deployments))
	for name, dep := range cfg.Deployments {
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("deployment name cannot be empty")
		}
		if strings.TrimSpace(dep.BinaryPath) == "" {
			return nil, fmt.Errorf("deployment %q: binary_path is required", name)
		}
		if strings.TrimSpace(dep.StartCommand) == "" {
			return nil, fmt.Errorf("deployment %q: start_command is required", name)
		}
		if strings.TrimSpace(dep.StopCommand) == "" {
			return nil, fmt.Errorf("deployment %q: stop_command is required", name)
		}
		if strings.TrimSpace(dep.Cwd) == "" {
			dep.Cwd = filepath.Dir(dep.BinaryPath)
		}
		if strings.TrimSpace(dep.StartCwd) == "" {
			dep.StartCwd = dep.Cwd
		}
		pub, err := parsePublicKey(dep.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("deployment %q: invalid public_key: %w", name, err)
		}
		dep.parsedKey = pub
		out[name] = dep
	}
	return out, nil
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
