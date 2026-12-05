package files

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"sync/atomic"
	"time"
)

// DefaultStorageAlias is the alias of the default storage in Storages
// (Django's DEFAULT_STORAGE_ALIAS).
const DefaultStorageAlias = "default"

// ErrInvalidStorage reports an alias that names no storage (Django's
// InvalidStorageError).
var ErrInvalidStorage = errors.New("files: invalid storage")

// Config holds the file settings of Django. Start from DefaultConfig, which
// holds Django's defaults.
type Config struct {
	// MediaRoot is the directory of a FileSystemStorage without a Location
	// (MEDIA_ROOT). Empty means the current directory.
	MediaRoot string
	// MediaURL is the URL prefix of a FileSystemStorage without a BaseURL
	// (MEDIA_URL).
	MediaURL string
	// FileUploadPermissions is the mode of a file that a FileSystemStorage
	// saves (FILE_UPLOAD_PERMISSIONS). Zero means 0o666 less the umask.
	FileUploadPermissions fs.FileMode
	// FileUploadDirectoryPermissions is the mode of a directory that a
	// FileSystemStorage creates (FILE_UPLOAD_DIRECTORY_PERMISSIONS). Zero
	// means 0o777 less the umask.
	FileUploadDirectoryPermissions fs.FileMode
	// FileUploadTempDir is the directory of the temporary files of
	// NewTemporaryUploadedFile and TemporaryFileUploadHandler
	// (FILE_UPLOAD_TEMP_DIR). Empty means os.TempDir.
	FileUploadTempDir string
	// FileUploadMaxMemorySize is the longest request body, in bytes, whose
	// files MemoryFileUploadHandler keeps in memory
	// (FILE_UPLOAD_MAX_MEMORY_SIZE). The files of a longer body go to
	// TemporaryFileUploadHandler. Zero keeps no file in memory.
	FileUploadMaxMemorySize int64
	// FileUploadHandlers build the upload handlers of a request, in order
	// (FILE_UPLOAD_HANDLERS). Without handlers, ParseForm parses the values
	// of a multipart body and leaves its files out.
	FileUploadHandlers []func(*http.Request) UploadHandler
	// DataUploadMaxMemorySize is the most bytes of form data, without the
	// uploaded files, that ParseForm and ReadBody accept
	// (DATA_UPLOAD_MAX_MEMORY_SIZE). Zero sets no limit.
	DataUploadMaxMemorySize int64
	// DataUploadMaxNumberFields is the most form fields that ParseForm
	// accepts (DATA_UPLOAD_MAX_NUMBER_FIELDS). Zero sets no limit.
	DataUploadMaxNumberFields int
	// DataUploadMaxNumberFiles is the most uploaded files that ParseForm
	// accepts (DATA_UPLOAD_MAX_NUMBER_FILES). Zero sets no limit.
	DataUploadMaxNumberFiles int
	// UseTZ makes the time methods of FileSystemStorage return UTC (USE_TZ).
	// Without it they return times in Location.
	UseTZ bool
	// Location is the current time zone (TIME_ZONE). Nil means time.Local.
	Location *time.Location
	// Storages maps aliases to storages (STORAGES). The alias
	// DefaultStorageAlias names the storage of Default.
	Storages map[string]Storage
}

// defaultStorage is the default storage of DefaultConfig. It reads the
// settings at each call, so one value serves every configuration.
var defaultStorage = &FileSystemStorage{}

// DefaultConfig returns Django's default file settings, with a
// FileSystemStorage as the default storage.
func DefaultConfig() Config {
	return Config{
		FileUploadPermissions:   0o644,
		FileUploadMaxMemorySize: 2621440,
		FileUploadHandlers: []func(*http.Request) UploadHandler{
			NewMemoryFileUploadHandler, NewTemporaryFileUploadHandler,
		},
		DataUploadMaxMemorySize:   2621440,
		DataUploadMaxNumberFields: 1000,
		DataUploadMaxNumberFiles:  100,
		UseTZ:                     true,
		Storages:                  map[string]Storage{DefaultStorageAlias: defaultStorage},
	}
}

// current is the active configuration. It is replaced as a whole, so a
// reader never sees a half-applied change.
var current atomic.Pointer[Config]

// Configure replaces the file settings and returns a function that puts the
// previous ones back. Call it at startup, before files are stored; a test
// that changes the settings defers the restore function and must not run in
// parallel with other tests.
func Configure(cfg Config) (restore func()) {
	next := cfg
	prev := current.Swap(&next)
	return func() { current.Store(prev) }
}

// CurrentConfig returns the active settings: those passed to Configure, or
// DefaultConfig before the first call.
func CurrentConfig() Config {
	if cfg := current.Load(); cfg != nil {
		return *cfg
	}
	return DefaultConfig()
}

// location returns the current time zone.
func (c Config) location() *time.Location {
	if c.Location != nil {
		return c.Location
	}
	return time.Local
}

// inZone returns t in UTC when UseTZ is set and in Location otherwise, as
// the time getters of the storages return it.
func inZone(t time.Time) time.Time {
	cfg := CurrentConfig()
	if cfg.UseTZ {
		return t.UTC()
	}
	return t.In(cfg.location())
}

// Get returns the storage of alias in Storages (Django's storages[alias]).
// An alias without a storage gives an error that matches ErrInvalidStorage.
func Get(alias string) (Storage, error) {
	if s := CurrentConfig().Storages[alias]; s != nil {
		return s, nil
	}
	return nil, &messageError{
		msg:  fmt.Sprintf("Could not find config for '%s' in settings.STORAGES.", alias),
		kind: ErrInvalidStorage,
	}
}

// Default returns the default storage, the one of DefaultStorageAlias
// (Django's default_storage).
func Default() (Storage, error) {
	return Get(DefaultStorageAlias)
}
