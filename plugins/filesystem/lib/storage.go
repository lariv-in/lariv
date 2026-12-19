package lib

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"cloud.google.com/go/storage"
	"github.com/google/uuid"
	"google.golang.org/api/option"
)

// Filestore stores uploaded file bytes. Save returns the key that the node keeps in
// file_path. Keys are opaque and random, so moving a folder never moves a blob.
type Filestore interface {
	Save(ctx context.Context, r io.Reader, ext string) (string, error)
	Open(ctx context.Context, key string) (io.ReadCloser, int64, error)
	Size(ctx context.Context, key string) (int64, error)
	Delete(ctx context.Context, key string) error
}

// ErrMissingBlob is returned when a key has no stored bytes.
var ErrMissingBlob = errors.New("stored file is missing")

// saveCounted saves r and returns its key and the number of bytes stored. Save reads r to the end,
// so the count is the size of the stored blob, and the node can cache it without another read.
func saveCounted(ctx context.Context, store Filestore, r io.Reader, ext string) (string, int64, error) {
	counter := &byteCounter{r: r}
	key, err := store.Save(ctx, counter, ext)
	return key, counter.n, err
}

// byteCounter counts the bytes read through it.
type byteCounter struct {
	r io.Reader
	n int64
}

func (c *byteCounter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// storeHolder builds the Filestore on first use, from the config the config plugin fills in.
//
// It is lazy because the filesystem cannot rely on its own Run phase. The commands plugin
// runs `serve` inside its Run phase, and that call blocks. Plugins that come after commands
// in the dependency order, such as this one (through users), never get their Run phase while
// the server is up. Config is parsed before commands runs, so reading it on first use is safe.
type storeHolder struct {
	cfg  *FilesystemConfig
	once sync.Once
	s    Filestore
	err  error
}

func (h *storeHolder) get() (Filestore, error) {
	h.once.Do(func() {
		h.s, h.err = NewFilestore(context.Background(), *h.cfg)
	})
	return h.s, h.err
}

// NewFilestore builds the backend named by storageBackend.
func NewFilestore(ctx context.Context, cfg FilesystemConfig) (Filestore, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.StorageBackend)) {
	case "", StorageLocal:
		return NewLocalFilestore(cfg.LocalDir)
	case StorageGCS:
		return NewGCSFilestore(ctx, cfg.GCSBucket, cfg.GCSCredentialsFile, cfg.GCSPrefix)
	default:
		return nil, fmt.Errorf("filesystem storageBackend %q is not supported; use %q or %q", cfg.StorageBackend, StorageLocal, StorageGCS)
	}
}

// safeExt keeps a file extension only if it cannot escape the directory.
func safeExt(ext string) string {
	if strings.ContainsAny(ext, `/\`) {
		return ""
	}
	return ext
}

// LocalFilestore keeps blobs as files in one directory. Keys are base names only.
type LocalFilestore struct {
	dir string
}

// NewLocalFilestore resolves dir to an absolute path. An empty dir uses "filesystem".
func NewLocalFilestore(dir string) (*LocalFilestore, error) {
	if strings.TrimSpace(dir) == "" {
		dir = defaultLocalDir
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	return &LocalFilestore{dir: abs}, nil
}

func (s *LocalFilestore) path(key string) (string, error) {
	if key == "" || key != filepath.Base(key) || key == "." || key == ".." {
		// A key this store cannot hold, such as an object name left by another backend, has no
		// bytes here, so callers treat it as a missing blob.
		return "", fmt.Errorf("%w: invalid blob key %q", ErrMissingBlob, key)
	}
	return filepath.Join(s.dir, key), nil
}

// Save writes r to a new randomly named file in s.dir with sanitized extension ext.
func (s *LocalFilestore) Save(_ context.Context, r io.Reader, ext string) (string, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	key := "store-" + uuid.NewString() + safeExt(ext)
	path, err := s.path(key)
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(file, r); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return key, nil
}

// Open opens the local blob at key and returns its reader and byte size.
// Unresolvable or missing keys return ErrMissingBlob.
func (s *LocalFilestore) Open(_ context.Context, key string) (io.ReadCloser, int64, error) {
	path, err := s.path(key)
	if err != nil {
		return nil, 0, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, missing(err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, info.Size(), nil
}

// Size returns the byte size of the local blob at key, or ErrMissingBlob if absent or invalid.
func (s *LocalFilestore) Size(_ context.Context, key string) (int64, error) {
	path, err := s.path(key)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, missing(err)
	}
	return info.Size(), nil
}

// Delete removes a blob. A key that is already gone is not an error.
func (s *LocalFilestore) Delete(_ context.Context, key string) error {
	if key == "" {
		return nil
	}
	path, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func missing(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %v", ErrMissingBlob, err)
	}
	return err
}

// GCSFilestore keeps blobs as objects in one bucket. Keys are full object names, which
// include the configured prefix, so changing the prefix does not move old objects.
type GCSFilestore struct {
	client *storage.Client
	bucket string
	prefix string
}

// NewGCSFilestore uses the credentials file when one is set, and Application Default
// Credentials otherwise.
func NewGCSFilestore(ctx context.Context, bucket, credentialsFile, prefix string) (*GCSFilestore, error) {
	bucket = strings.TrimSpace(bucket)
	if bucket == "" {
		return nil, errors.New("filesystem gcsBucket is required when storageBackend is gcs")
	}
	var opts []option.ClientOption
	if path := strings.TrimSpace(credentialsFile); path != "" {
		opts = append(opts, option.WithCredentialsFile(path))
	}
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("create GCS client: %w", err)
	}
	return &GCSFilestore{client: client, bucket: bucket, prefix: normalizeGCSPrefix(prefix)}, nil
}

// normalizeGCSPrefix defaults to "lariv/" and always ends with "/".
func normalizeGCSPrefix(prefix string) string {
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	if prefix == "" {
		return "lariv/"
	}
	return prefix + "/"
}

func (s *GCSFilestore) object(key string) (*storage.ObjectHandle, error) {
	if key == "" {
		return nil, errors.New("empty blob key")
	}
	return s.client.Bucket(s.bucket).Object(key), nil
}

// Save uploads r to a new object under s.prefix with sanitized extension ext.
func (s *GCSFilestore) Save(ctx context.Context, r io.Reader, ext string) (string, error) {
	key := s.prefix + uuid.NewString() + safeExt(ext)
	obj, err := s.object(key)
	if err != nil {
		return "", err
	}
	writer := obj.NewWriter(ctx)
	if _, err := io.Copy(writer, r); err != nil {
		_ = writer.Close()
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	return key, nil
}

// Open opens the GCS object at key and returns its reader and byte size.
// Missing objects return ErrMissingBlob.
func (s *GCSFilestore) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	obj, err := s.object(key)
	if err != nil {
		return nil, 0, err
	}
	reader, err := obj.NewReader(ctx)
	if err != nil {
		return nil, 0, missing(gcsErr(err))
	}
	return reader, reader.Size(), nil
}

// Size returns the byte size of the GCS object at key, or ErrMissingBlob if absent.
func (s *GCSFilestore) Size(ctx context.Context, key string) (int64, error) {
	obj, err := s.object(key)
	if err != nil {
		return 0, err
	}
	attrs, err := obj.Attrs(ctx)
	if err != nil {
		return 0, missing(gcsErr(err))
	}
	return attrs.Size, nil
}

// Delete removes an object. A key that is already gone is not an error.
func (s *GCSFilestore) Delete(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}
	obj, err := s.object(key)
	if err != nil {
		return err
	}
	if err := obj.Delete(ctx); err != nil && !errors.Is(err, storage.ErrObjectNotExist) {
		return err
	}
	return nil
}

// Close releases the client.
func (s *GCSFilestore) Close() error {
	return s.client.Close()
}

func gcsErr(err error) error {
	if errors.Is(err, storage.ErrObjectNotExist) {
		return fmt.Errorf("%w: %v", ErrMissingBlob, err)
	}
	return err
}
