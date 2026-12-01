package lib

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

var (
	errBadSignatureSize = errors.New("invalid signature length")
	errBadSignature     = errors.New("signature does not match binary")
)

// maxBinaryBytes is the largest replacement binary accepted in one request.
const maxBinaryBytes = 512 << 20

// executablePath resolves the running binary. Tests replace it.
var executablePath = currentExecutable

// execProcess replaces the current process image. Tests replace it.
var execProcess = defaultExec

func currentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

func defaultExec(exe string) error {
	return syscall.Exec(exe, os.Args, os.Environ())
}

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

// replaceExecutable overwrites the file at exe with data.
// Linux refuses to open a running executable for write (ETXTBSY), so the new
// bytes are written beside exe and renamed onto that path. The caller then
// re-execs exe, not the staging name.
func replaceExecutable(exe string, data []byte) error {
	staging := exe + ".new"
	f, err := os.OpenFile(staging, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("create staging binary: %w", err)
	}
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
	if err := os.Rename(staging, exe); err != nil {
		os.Remove(staging)
		return fmt.Errorf("replace current binary: %w", err)
	}
	return nil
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
