package orm

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidLabel reports a model label that is not of the form
// "app_label.ModelName" (the ValueError of Django's apps.get_model).
var ErrInvalidLabel = errors.New("orm: model label is not of the form 'app_label.ModelName'")

// ErrModelNotFound reports a model label that names no registered model (the
// LookupError of Django's apps.get_model).
var ErrModelNotFound = errors.New("orm: no model is registered under the label")

// Swap gives the setting a value: the label "app_label.ModelName" of the model
// that replaces the models whose Meta.Swappable names the setting, as
// Django's settings AUTH_USER_MODEL and the others that Meta.swappable names
// do. A model is swapped out when the value names another model, compared
// without regard to the case of the model name, or is not of that form; an
// empty value removes the setting. A swapped model keeps its registration:
// Get, ModelOf and AppModels find it, but Models leaves it out, it has no
// table, its fields add no reverse relations and no join tables, and a query
// of it fails.
//
// Call Swap before Resolve, or call Resolve again. A proxy of a swapped model
// cannot be registered after Swap.
func (r *Registry) Swap(setting, label string) error {
	if r.frozen {
		return fmt.Errorf("orm: Swap(%q): the registry is frozen", setting)
	}
	if r.swaps == nil {
		r.swaps = make(map[string]string)
	}
	if label == "" {
		delete(r.swaps, setting)
	} else {
		r.swaps[setting] = label
	}
	for _, m := range r.models {
		m.swapped = r.swappedFor(m)
	}
	return nil
}

// SwapValue returns the value that Swap gave the setting, and whether it gave
// one.
func (r *Registry) SwapValue(setting string) (string, bool) {
	label, ok := r.swaps[setting]
	return label, ok
}

// swappedFor returns the value of the setting of the Meta.Swappable of m when
// it names another model than m, and "" otherwise (Django's
// Options.swapped).
func (r *Registry) swappedFor(m *Model) string {
	if m.swappable == "" {
		return ""
	}
	value := r.swaps[m.swappable]
	if value == "" {
		return ""
	}
	app, name, ok := strings.Cut(value, ".")
	if !ok || strings.Contains(name, ".") {
		return value
	}
	if strings.ToLower(app+"."+name) != m.LabelLower() {
		return value
	}
	return ""
}

// SwappedModels returns the registered models that Swap swapped out, in
// registration order.
func (r *Registry) SwappedModels() []*Model {
	var out []*Model
	for _, m := range r.models {
		if m.swapped != "" {
			out = append(out, m)
		}
	}
	return out
}

// GetModel returns the model registered under label, "app_label.ModelName",
// with the model name in any case (Django's apps.get_model). The error wraps
// ErrInvalidLabel for a label not of that form and ErrModelNotFound for one
// that names no registered model. A swapped model is found.
func (r *Registry) GetModel(label string) (*Model, error) {
	app, name, ok := strings.Cut(label, ".")
	if !ok || strings.Contains(name, ".") {
		return nil, fmt.Errorf("%w: %q", ErrInvalidLabel, label)
	}
	for _, m := range r.models {
		if m.app == app && strings.EqualFold(m.name, name) {
			return m, nil
		}
	}
	return nil, fmt.Errorf("%w: %q", ErrModelNotFound, label)
}

// Swappable returns the setting that Meta.Swappable names, or "".
func (m *Model) Swappable() string { return m.swappable }

// Swapped returns the value of the setting that Meta.Swappable names when it
// names another model than m, and "" otherwise (Django's Options.swapped).
// See Registry.Swap.
func (m *Model) Swapped() string { return m.swapped }

// swappedError returns the error of a query or a write of the swapped model
// m, with the message of Django's Manager on a swapped model, or nil.
func swappedError(m *Model) error {
	if m == nil || m.swapped == "" {
		return nil
	}
	return fmt.Errorf("orm: Manager isn't available; '%s' has been swapped for '%s'", m.Label(), m.swapped) //nolint:revive,staticcheck // Django's message
}
