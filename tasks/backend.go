package tasks

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/oliverhaas/djangogo/checks"
)

// Backend enqueues tasks and keeps their results (Django's BaseTaskBackend).
// A backend embeds BaseBackend for everything but Enqueue.
type Backend interface {
	// Alias returns the alias of the backend in the settings.
	Alias() string
	// Options returns the options of the settings.
	Options() map[string]any
	// Features returns what the backend supports.
	Features() Features
	// ValidateTask returns an *InvalidTaskError when the backend cannot run t.
	ValidateTask(t Task) error
	// Enqueue validates t and queues it with the arguments and keyword
	// arguments.
	Enqueue(ctx context.Context, t Task, args []any, kwargs map[string]any) (*Result, error)
	// GetResult returns the result with that id, or a
	// *ResultDoesNotExistError.
	GetResult(ctx context.Context, id string) (*Result, error)
	// Check returns the findings of the system check of the backend.
	Check() []checks.Message
}

// Features lists what a backend supports.
type Features struct {
	// SupportsDefer is true for a backend that accepts WithRunAfter.
	SupportsDefer bool
	// SupportsGetResult is true for a backend whose GetResult finds the
	// results of any goroutine and process.
	SupportsGetResult bool
	// SupportsPriority is true for a backend that runs the tasks of a higher
	// priority first, and accepts WithPriority.
	SupportsPriority bool
}

// BackendConfig configures one backend (an entry of Django's TASKS).
type BackendConfig struct {
	// Backend names the backend: "immediate", "dummy", a name passed to
	// RegisterBackend, or Django's dotted path of a built-in backend, such
	// as "django.tasks.backends.immediate.ImmediateBackend" (BACKEND).
	Backend string
	// Queues lists the queues the backend accepts (QUEUES). Nil means only
	// DefaultQueueName; an empty, non-nil list means any queue.
	Queues []string
	// Options holds the options of the backend (OPTIONS).
	Options map[string]any
}

// BaseBackend holds the alias, the queues and the options of a backend, and
// validates tasks against its Features. A backend embeds it and adds
// Enqueue, and GetResult when it keeps results.
type BaseBackend struct {
	alias    string
	queues   []string
	options  map[string]any
	features Features
}

// NewBaseBackend returns the base of the backend with that alias, settings
// and features.
func NewBaseBackend(alias string, cfg BackendConfig, f Features) BaseBackend {
	queues := cfg.Queues
	if queues == nil {
		queues = []string{DefaultQueueName}
	}
	options := cfg.Options
	if options == nil {
		options = map[string]any{}
	}
	return BaseBackend{alias: alias, queues: queues, options: options, features: f}
}

// Alias returns the alias of the backend.
func (b *BaseBackend) Alias() string { return b.alias }

// Options returns the options of the backend.
func (b *BaseBackend) Options() map[string]any { return b.options }

// Queues returns the queues the backend accepts; empty means any.
func (b *BaseBackend) Queues() []string { return b.queues }

// Features returns what the backend supports.
func (b *BaseBackend) Features() Features { return b.features }

// ValidateTask returns an *InvalidTaskError when the backend cannot run t:
// t has no top-level function, a priority the backend does not support or
// that is out of range, a run-after time the backend does not support, or a
// queue the backend does not accept.
func (b *BaseBackend) ValidateTask(t Task) error {
	if err := validateFunc(t); err != nil {
		return err
	}
	if !b.features.SupportsPriority && t.priority != DefaultPriority {
		return &InvalidTaskError{Msg: "Backend does not support setting priority of tasks."}
	}
	if err := validatePriority(t.priority); err != nil {
		return err
	}
	if !b.features.SupportsDefer && !t.runAfter.IsZero() {
		return &InvalidTaskError{Msg: "Backend does not support run_after."}
	}
	if len(b.queues) > 0 && !slices.Contains(b.queues, t.queueName) {
		return &InvalidTaskError{Msg: fmt.Sprintf("Queue '%s' is not valid for backend.", t.queueName)}
	}
	return nil
}

// GetResult fails: the base keeps no results.
func (b *BaseBackend) GetResult(context.Context, string) (*Result, error) {
	return nil, ErrGetResultNotSupported
}

// Check finds nothing.
func (b *BaseBackend) Check() []checks.Message { return nil }

// validateFunc checks that the function of t is declared at the top level of
// a package.
func validateFunc(t Task) error {
	if !isTopLevel(t.path) {
		return &InvalidTaskError{Msg: "Task function must be defined at a module level."}
	}
	return nil
}

// validatePriority checks that priority lies between MinPriority and
// MaxPriority.
func validatePriority(priority int) error {
	if priority < MinPriority || priority > MaxPriority {
		return &InvalidTaskError{Msg: fmt.Sprintf("priority must be a whole number between %d and %d.",
			MinPriority, MaxPriority)}
	}
	return nil
}

// Factory makes the backend with that alias from its settings.
type Factory func(alias string, cfg BackendConfig) (Backend, error)

// factories holds the factories by name.
var factories = struct {
	sync.RWMutex
	m map[string]Factory
}{m: map[string]Factory{
	"immediate": func(alias string, cfg BackendConfig) (Backend, error) { return NewImmediateBackend(alias, cfg), nil },
	"dummy":     func(alias string, cfg BackendConfig) (Backend, error) { return NewDummyBackend(alias, cfg), nil },
}}

// RegisterBackend makes a backend available under name, for
// BackendConfig.Backend. It replaces a backend of the same name.
func RegisterBackend(name string, f Factory) {
	factories.Lock()
	defer factories.Unlock()
	factories.m[name] = f
}

// BackendNames returns the names of the available backends, sorted.
func BackendNames() []string {
	factories.RLock()
	defer factories.RUnlock()
	names := make([]string, 0, len(factories.m))
	for name := range factories.m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// HasBackend reports whether a backend of that name, or of Django's dotted
// path of a built-in backend, is available.
func HasBackend(name string) bool {
	factories.RLock()
	defer factories.RUnlock()
	_, ok := factories.m[backendName(name)]
	return ok
}

// backendName returns the name of the built-in backend that Django's dotted
// path "django.tasks.backends.<name>.<Class>" selects, or name unchanged.
func backendName(name string) string {
	if short, ok := strings.CutPrefix(name, "django.tasks.backends."); ok {
		if module, _, ok := strings.Cut(short, "."); ok {
			return module
		}
	}
	return name
}

// DefaultConfig returns Django's default TASKS: the "default" alias with the
// immediate backend.
func DefaultConfig() map[string]BackendConfig {
	return map[string]BackendConfig{DefaultBackendAlias: {Backend: "immediate"}}
}

// handler holds the configured backends and the backends built from them
// (Django's TaskBackendHandler).
var handler = struct {
	sync.Mutex
	config   map[string]BackendConfig
	backends map[string]Backend
}{config: DefaultConfig(), backends: map[string]Backend{}}

// Configure replaces the backends by alias and returns a function that puts
// the previous ones back. Nil means DefaultConfig; an empty, non-nil map
// configures no backend. Each backend is built on first use. Call it at
// startup; a test that changes the backends defers the restore function and
// must not run in parallel with other tests.
func Configure(cfg map[string]BackendConfig) (restore func()) {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	handler.Lock()
	defer handler.Unlock()
	prevConfig, prevBackends := handler.config, handler.backends
	handler.config, handler.backends = cfg, map[string]Backend{}
	return func() {
		handler.Lock()
		defer handler.Unlock()
		handler.config, handler.backends = prevConfig, prevBackends
	}
}

// Get returns the backend with that alias, built on first use. It fails with
// an *InvalidTaskBackendError when no backend has that alias or the backend
// cannot be built.
func Get(alias string) (Backend, error) {
	handler.Lock()
	defer handler.Unlock()
	if b, ok := handler.backends[alias]; ok {
		return b, nil
	}
	cfg, ok := handler.config[alias]
	if !ok {
		return nil, &InvalidTaskBackendError{Msg: fmt.Sprintf("The connection '%s' doesn't exist.", alias)}
	}
	factories.RLock()
	f, ok := factories.m[backendName(cfg.Backend)]
	factories.RUnlock()
	if !ok {
		return nil, &InvalidTaskBackendError{Msg: fmt.Sprintf(
			"Could not find backend '%s': no task backend has that name; the backends are %s.",
			cfg.Backend, strings.Join(BackendNames(), ", "))}
	}
	b, err := f(alias, cfg)
	if err != nil {
		return nil, &InvalidTaskBackendError{Msg: fmt.Sprintf("Could not create backend '%s': %v", cfg.Backend, err)}
	}
	handler.backends[alias] = b
	return b, nil
}

// Default returns the backend with the alias DefaultBackendAlias.
func Default() (Backend, error) { return Get(DefaultBackendAlias) }

// Aliases returns the configured aliases, sorted.
func Aliases() []string {
	handler.Lock()
	defer handler.Unlock()
	aliases := make([]string, 0, len(handler.config))
	for alias := range handler.config {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	return aliases
}

// All returns the configured backends, sorted by alias. It fails on the first
// backend that cannot be built.
func All() ([]Backend, error) {
	aliases := Aliases()
	backends := make([]Backend, 0, len(aliases))
	for _, alias := range aliases {
		b, err := Get(alias)
		if err != nil {
			return nil, err
		}
		backends = append(backends, b)
	}
	return backends, nil
}
