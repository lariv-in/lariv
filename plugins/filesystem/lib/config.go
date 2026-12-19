package lib

// FilesystemConfig is the [filesystem] section of config.toml.
//
// storageBackend is "local" (default) or "gcs". localDir is relative to the process working
// directory unless absolute. The gcs* fields are used only when storageBackend is "gcs".
type FilesystemConfig struct {
	StorageBackend     string `toml:"storageBackend"`
	LocalDir           string `toml:"localDir"`
	GCSBucket          string `toml:"gcsBucket"`
	GCSCredentialsFile string `toml:"gcsCredentialsFile"`
	GCSPrefix          string `toml:"gcsPrefix"`
}

// Supported values for FilesystemConfig.StorageBackend.
const (
	StorageLocal = "local"
	StorageGCS   = "gcs"

	defaultLocalDir = "filesystem"
)

func defaultFilesystemConfig() *FilesystemConfig {
	return &FilesystemConfig{StorageBackend: StorageLocal, LocalDir: defaultLocalDir}
}
