package templates

import (
	"errors"
	"fmt"
	"strings"
)

// DefaultEngineName is the name of an engine added without one, the NAME
// Django gives an entry of TEMPLATES with the DjangoTemplates backend.
const DefaultEngineName = "django"

// Engines holds the named template engines of a project in the order they
// were added, Django's django.template.engines. The first is the default
// engine. FindTemplate searches every engine, as Django's get_template,
// select_template and render_to_string do without using; Get picks one by
// name, their using argument.
type Engines struct {
	names   []string
	engines map[string]*Engine
}

// NewEngines returns an empty set of engines.
func NewEngines() *Engines {
	return &Engines{engines: map[string]*Engine{}}
}

// Add appends e under name. An empty name is DefaultEngineName. A name that
// is already taken is an error, as Django refuses aliases that aren't unique.
func (es *Engines) Add(name string, e *Engine) error {
	if name == "" {
		name = DefaultEngineName
	}
	if _, ok := es.engines[name]; ok {
		return fmt.Errorf("Template engine aliases aren't unique, duplicates: %s. "+ //nolint:revive,staticcheck // Django's message
			"Set a unique Name for each engine of Settings.Templates and Settings.ExtraTemplates.", name)
	}
	es.names = append(es.names, name)
	es.engines[name] = e
	return nil
}

// Get returns the engine named name, Django's engines[alias].
func (es *Engines) Get(name string) (*Engine, error) {
	e, ok := es.engines[name]
	if !ok {
		return nil, fmt.Errorf("templates: no template engine named %q", name)
	}
	return e, nil
}

// Names returns the names of the engines in order.
func (es *Engines) Names() []string { return append([]string(nil), es.names...) }

// All returns the engines in order, Django's engines.all().
func (es *Engines) All() []*Engine {
	out := make([]*Engine, len(es.names))
	for i, name := range es.names {
		out[i] = es.engines[name]
	}
	return out
}

// Default returns the first engine, Django's Engine.get_default(). Every
// engine runs the Django template language, so the first one is the first
// DjangoTemplates backend.
func (es *Engines) Default() (*Engine, error) {
	if len(es.names) == 0 {
		return nil, errors.New("No DjangoTemplates backend is configured.") //nolint:revive,staticcheck // Django's message
	}
	return es.engines[es.names[0]], nil
}

// FindTemplate returns the first of names that an engine has, and that
// engine. Every engine is asked for a name before the next name is tried, as
// in Django's select_template, so one name is Django's get_template. The
// error is a *TemplateDoesNotExist whose Chain holds the error of each
// engine when no engine has any of the names; a template that is found but
// does not compile is an error right away.
func (es *Engines) FindTemplate(names ...string) (*Engine, string, error) {
	if len(names) == 0 {
		return nil, "", &TemplateDoesNotExist{Name: "No template names provided"}
	}
	var chain []*TemplateDoesNotExist
	var tried []TriedSource
	for _, name := range names {
		for _, alias := range es.names {
			e := es.engines[alias]
			_, err := e.load(name)
			if err == nil {
				return e, name, nil
			}
			var miss *TemplateDoesNotExist
			if !errors.As(err, &miss) || miss.Name != name {
				return nil, "", err
			}
			chain = append(chain, &TemplateDoesNotExist{Name: name, Tried: miss.Tried, Engine: alias})
			tried = append(tried, miss.Tried...)
		}
	}
	return nil, "", &TemplateDoesNotExist{Name: strings.Join(names, ", "), Tried: tried, Chain: chain}
}
