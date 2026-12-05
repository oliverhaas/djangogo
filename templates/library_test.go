package templates_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/templates"
)

// shoutLibrary returns a library with the tag {% shout value [as name] %},
// which writes the value in upper case or stores it under name, and the
// tag {% path %}, which writes the path of the request.
func shoutLibrary() *templates.Library {
	lib := templates.NewLibrary()
	lib.Tag("shout", func(p *templates.TagParser) (templates.TagFunc, error) {
		value, err := p.Expr()
		if err != nil {
			return nil, err
		}
		name := ""
		if p.Word("as") {
			var ok bool
			if name, ok = p.Name(); !ok {
				return nil, p.Errorf("%s expects a name after 'as'", p.TagName())
			}
		}
		if p.Remaining() > 0 {
			return nil, p.Errorf("%s takes one value", p.TagName())
		}
		return func(c *templates.TagContext) (string, error) {
			v, err := c.Eval(value)
			if err != nil {
				return "", err
			}
			s, _ := v.(string)
			if name != "" {
				c.Set(name, strings.ToUpper(s))
				return "", nil
			}
			return strings.ToUpper(s), nil
		}, nil
	})
	lib.Tag("path", func(_ *templates.TagParser) (templates.TagFunc, error) {
		return func(c *templates.TagContext) (string, error) {
			if r := c.Request(); r != nil {
				return r.URL.Path, nil
			}
			return "no request", nil
		}, nil
	})
	return lib
}

// No Django test exists: a custom tag reads a value, writes its output and
// stores a variable for the rest of the template.
func TestLibraryTag(t *testing.T) {
	t.Cleanup(templates.Register(shoutLibrary()))
	e := templates.New()
	for _, tt := range []struct{ src, want string }{
		{`{% shout "hi" %}`, "HI"},
		{`{% shout name|lower %}`, "ADA"},
		{`{% shout name as loud %}[{{ loud }}]`, "[ADA]"},
		{`{% path %}`, "no request"},
	} {
		got, err := e.RenderString(tt.src, map[string]any{"name": "Ada"})
		if err != nil {
			t.Fatalf("%s: %v", tt.src, err)
		}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.src, got, tt.want)
		}
	}
}

// No Django test exists: a custom tag reads the request of the render.
func TestLibraryTagRequest(t *testing.T) {
	t.Cleanup(templates.Register(shoutLibrary()))
	e := templates.New(templates.MapSource("t", map[string]string{"path.html": "{% path %}"}))
	got, err := e.RenderRequest(httptest.NewRequest("GET", "/some/path/", nil), "path.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "/some/path/" {
		t.Errorf("got %q, want %q", got, "/some/path/")
	}
}

// No Django test exists: the error of a compilation function is a syntax
// error of the template.
func TestLibraryTagSyntaxError(t *testing.T) {
	t.Cleanup(templates.Register(shoutLibrary()))
	_, err := templates.New().RenderString(`{% shout "a" "b" %}`, nil)
	if err == nil || !strings.Contains(err.Error(), "shout takes one value") {
		t.Errorf("got %v, want the error of the tag", err)
	}
}

// No Django test exists: the function that Register returns removes the
// tags again.
func TestLibraryRestore(t *testing.T) {
	restore := templates.Register(shoutLibrary())
	restore()
	_, err := templates.New().RenderString(`{% shout "a" %}`, nil)
	if err == nil || !strings.Contains(err.Error(), "Did you forget to register or load this tag?") {
		t.Errorf("got %v, want an unknown tag", err)
	}
}

// No Django test exists: a library cannot replace a built-in tag or filter.
func TestLibraryBuiltinName(t *testing.T) {
	for _, lib := range []func(*templates.Library){
		func(l *templates.Library) { l.Tag("for", nil) },
		func(l *templates.Library) { l.Filter("lower", nil) },
	} {
		l := templates.NewLibrary()
		lib(l)
		func() {
			defer func() {
				if recover() == nil {
					t.Error("Register did not panic")
				}
			}()
			templates.Register(l)
		}()
	}
}

// No Django test exists: a value that a custom tag stores is converted as a
// value of the context is, so the label of a ModelMap prints HTML-escaped,
// and as it is with the safe filter, as {{ object }} and {{ object|safe }}
// do in Django.
func TestLibraryTagSetConverts(t *testing.T) {
	lib := templates.NewLibrary()
	lib.Tag("bold_object", func(*templates.TagParser) (templates.TagFunc, error) {
		return func(c *templates.TagContext) (string, error) {
			c.Set("object", templates.ModelMap{"__str__": "<b>bold</b>"})
			return "", nil
		}, nil
	})
	t.Cleanup(templates.Register(lib))
	got, err := templates.New().RenderString("{% bold_object %}{{ object }} {{ object|safe }}", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "&lt;b&gt;bold&lt;/b&gt; <b>bold</b>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
