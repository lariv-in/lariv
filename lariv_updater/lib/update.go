package lib

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

var (
	errBadSignatureSize = errors.New("invalid signature length")
	errBadSignature     = errors.New("signature does not match binary")
)

// maxBinaryBytes is the largest replacement binary accepted in one request.
const maxBinaryBytes = 512 << 20

// verifySignature reports whether sig is a valid Ed25519 signature of binary.
func verifySignature(pub ed25519.PublicKey, binary, sig []byte) error {
	if len(sig) != ed25519.SignatureSize {
		return errBadSignatureSize
	}
	if !ed25519.Verify(pub, binary, sig) {
		return errBadSignature
	}
	return nil
}

// replaceExecutable atomically overwrites the file at targetPath with data.
// Linux refuses to open a running executable for write (ETXTBSY), so the new
// bytes are written beside targetPath and renamed onto that path.
func replaceExecutable(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	f, err := os.CreateTemp(dir, base+".new.*")
	if err != nil {
		return fmt.Errorf("create staging binary: %w", err)
	}
	staging := f.Name()

	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		os.Remove(staging)
		return fmt.Errorf("write staging binary: %w", writeErr)
	}
	if closeErr != nil {
		os.Remove(staging)
		return fmt.Errorf("close staging binary: %w", closeErr)
	}
	if err := os.Chmod(staging, 0o755); err != nil {
		os.Remove(staging)
		return fmt.Errorf("chmod staging binary: %w", err)
	}
	if err := os.Rename(staging, targetPath); err != nil {
		os.Remove(staging)
		return fmt.Errorf("replace binary: %w", err)
	}
	return nil
}

// defaultRestartCommand runs command through sh and returns its combined
// stdout and stderr, whether or not it succeeded.
func defaultRestartCommand(ctx context.Context, command string) ([]byte, error) {
	return exec.CommandContext(ctx, "sh", "-c", command).CombinedOutput()
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("payload exceeds %d bytes", limit)
	}
	return data, nil
}
