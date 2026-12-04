package forms

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/templates"
)

// Media is the stylesheets and scripts a widget or a form needs, Django's
// forms.Media. Media values add up with Add, which keeps every file once and
// keeps the relative order of the files of each part. A page renders the media
// of its forms in its <head>:
//
//	forms.NewMedia(map[string][]string{"all": {"app/forms.css"}}, []string{"app/forms.js"})
//
// A path that starts with "http://", "https://" or "/" is used as it is. Any
// other path names a static file and gets the static URL in front
// (templates.Static). A file that needs its own tag, such as a script with an
// integrity attribute, is an Asset given to NewMediaAssets, or a whole tag as
// SafeHTML. The zero Media holds no files.
type Media struct {
	cssLists []map[string][]string
	jsLists  [][]string
	// assets holds the first item of each key of NewMediaAssets: the asset
	// that renders the file, or nil for a path that came first. The first
	// one wins, as the first equal object does in Django's merge.
	assets map[string]Asset
}

// NewMedia returns the media of the stylesheets css, keyed by the media types
// they apply to ("all", "screen", "screen, print"), and the scripts js.
func NewMedia(css map[string][]string, js []string) Media {
	return Media{cssLists: []map[string][]string{css}, jsLists: [][]string{js}}
}

// NewMediaAssets is NewMedia for lists that hold assets beside paths, Django's
// Media with MediaAsset objects. Each item is a path string, an Asset, or a
// value with an HTML method such as a SafeHTML tag, which renders as that
// HTML and is one file with an equal tag (Django's mark_safe strings). Any
// other item is used as a path in its fmt.Sprint form. An asset and a path
// with the same key are one file, and the first of them renders it.
func NewMediaAssets(css map[string][]any, js []any) Media {
	assets := map[string]Asset{}
	keys := func(items []any) []string {
		out := make([]string, len(items))
		for i, item := range items {
			var asset Asset
			switch v := item.(type) {
			case Asset:
				out[i], asset = v.Key(), v
			case string:
				out[i] = v
			case interface{ HTML() string }:
				out[i] = v.HTML()
				asset = htmlAsset(out[i])
			default:
				out[i] = fmt.Sprint(v)
			}
			if _, seen := assets[out[i]]; !seen {
				assets[out[i]] = asset
			}
		}
		return out
	}
	cssKeys := make(map[string][]string, len(css))
	for _, medium := range slices.Sorted(maps.Keys(css)) {
		cssKeys[medium] = keys(css[medium])
	}
	return Media{cssLists: []map[string][]string{cssKeys}, jsLists: [][]string{keys(js)}, assets: assets}
}

// Asset is a stylesheet or script that renders its own tag, Django's
// MediaAsset or any object with __html__ in a Media list. Key identifies the
// file: an asset and a path string equal to its key are the same file.
type Asset interface {
	// Key returns the path that identifies the file.
	Key() string
	// HTML returns the tag that loads the file.
	HTML() string
}

// htmlAsset is a whole tag in a media list, Django's mark_safe string in a
// Media: it renders as it is, and the tag is its key so that equal tags are
// one file, as equal strings are in Django's merge.
type htmlAsset string

// Key returns the tag.
func (h htmlAsset) Key() string { return string(h) }

// HTML returns the tag.
func (h htmlAsset) HTML() string { return string(h) }

// MediaAsset is a file with attributes on its tag, Django's MediaAsset. Its
// tag is Template, where {path} stands for the URL of the file and
// {attributes} for the attributes; an empty Template renders the URL alone.
// NewScript returns the <script> asset of Django's Script, and NewStylesheet
// the <link> asset of Django's Stylesheet.
type MediaAsset struct {
	// Template is the tag of the asset, Django's element_template.
	Template string
	// Class names the kind of asset in the error of RenderWithAttrs, Django's
	// class name: "Script" for NewScript, "Stylesheet" for NewStylesheet, and
	// "MediaAsset" when empty.
	Class string
	path  string
	attrs Attrs
}

// NewMediaAsset returns the asset of the file at path with the tag attributes
// attrs, which it copies.
func NewMediaAsset(path string, attrs Attrs) MediaAsset {
	return MediaAsset{path: path, attrs: maps.Clone(attrs)}
}

// NewScript returns the asset of a script with the tag attributes attrs,
// Django's Script: <script src="..." integrity="..."></script>.
func NewScript(src string, attrs Attrs) MediaAsset {
	a := NewMediaAsset(src, attrs)
	a.Template = `<script src="{path}"{attributes}></script>`
	a.Class = "Script"
	return a
}

// NewStylesheet returns the asset of a stylesheet with the tag attributes
// attrs and rel="stylesheet", Django's Stylesheet: <link href="..."
// rel="stylesheet">. The media type goes in attrs, such as Attrs{"media":
// "print"}.
func NewStylesheet(href string, attrs Attrs) MediaAsset {
	return MediaAsset{
		Template: `<link href="{path}"{attributes}>`,
		Class:    "Stylesheet",
		path:     href,
		attrs:    mergeAttrs(Attrs{"rel": "stylesheet"}, attrs),
	}
}

// Key returns the path as given, which identifies the file.
func (a MediaAsset) Key() string { return a.path }

// Path returns the URL of the file, Django's MediaAsset.path: the path as
// given when it starts with "http://", "https://" or "/", and the static URL
// of the path otherwise.
func (a MediaAsset) Path() string { return mediaPath(a.path) }

// Attributes returns a copy of the tag attributes.
func (a MediaAsset) Attributes() Attrs { return maps.Clone(a.attrs) }

// HTML returns the tag of the asset.
func (a MediaAsset) HTML() string { return a.render(a.attrs) }

// RenderWithAttrs returns the tag of the asset with attrs added to its own
// attributes, Django's MediaAsset.render(attrs=...). A page adds the CSP nonce
// of a response this way. An attribute that the asset sets itself is an
// error, so that a page does not replace it without notice.
func (a MediaAsset) RenderWithAttrs(attrs Attrs) (string, error) {
	var conflicts []string
	for name := range attrs {
		if _, ok := a.attrs[name]; ok {
			conflicts = append(conflicts, name)
		}
	}
	if len(conflicts) > 0 {
		slices.Sort(conflicts)
		class := a.Class
		if class == "" {
			class = "MediaAsset"
		}
		return "", fmt.Errorf("%s has conflicting attributes: %s", class, strings.Join(conflicts, ", "))
	}
	return a.render(mergeAttrs(attrs, a.attrs)), nil
}

// render returns the tag of the asset with the attributes attrs.
func (a MediaAsset) render(attrs Attrs) string {
	template := a.Template
	if template == "" {
		template = "{path}"
	}
	return strings.NewReplacer("{path}", escape(a.Path()), "{attributes}", RenderAttrs(attrs)).Replace(template)
}

// String returns HTML, as str() of a Django MediaAsset does.
func (a MediaAsset) String() string { return a.HTML() }

// holds reports whether a list of m names the file key.
func (m Media) holds(key string) bool {
	for _, css := range m.cssLists {
		for _, list := range css {
			if slices.Contains(list, key) {
				return true
			}
		}
	}
	for _, js := range m.jsLists {
		if slices.Contains(js, key) {
			return true
		}
	}
	return false
}

// Add returns the media of m followed by the media of other, Django's
// Media.__add__. A part of other that m already holds is left out, and m is
// not changed.
func (m Media) Add(other Media) Media {
	out := Media{cssLists: slices.Clone(m.cssLists), jsLists: slices.Clone(m.jsLists), assets: m.assets}
	if len(other.assets) > 0 {
		out.assets = maps.Clone(m.assets)
		if out.assets == nil {
			out.assets = map[string]Asset{}
		}
		for key, asset := range other.assets {
			if _, seen := out.assets[key]; !seen && !m.holds(key) {
				out.assets[key] = asset
			}
		}
	}
	for _, css := range other.cssLists {
		if len(css) > 0 && !slices.ContainsFunc(m.cssLists, func(have map[string][]string) bool {
			return maps.EqualFunc(have, css, slices.Equal)
		}) {
			out.cssLists = append(out.cssLists, css)
		}
	}
	for _, js := range other.jsLists {
		if len(js) > 0 && !slices.ContainsFunc(m.jsLists, func(have []string) bool { return slices.Equal(have, js) }) {
			out.jsLists = append(out.jsLists, js)
		}
	}
	return out
}

// JS returns the scripts in the order they load, every script once.
func (m Media) JS() []string { return MergeMedia(m.jsLists...) }

// CSS returns the stylesheets by media type, in the order they load, every
// stylesheet once per media type.
func (m Media) CSS() map[string][]string {
	byMedium := map[string][][]string{}
	for _, css := range m.cssLists {
		for medium, list := range css {
			byMedium[medium] = append(byMedium[medium], list)
		}
	}
	out := make(map[string][]string, len(byMedium))
	for medium, lists := range byMedium {
		out[medium] = MergeMedia(lists...)
	}
	return out
}

// CSSOnly returns the stylesheets of m without its scripts, Django's
// media["css"].
func (m Media) CSSOnly() Media {
	out := NewMedia(m.CSS(), nil)
	out.assets = m.assets
	return out
}

// JSOnly returns the scripts of m without its stylesheets, Django's
// media["js"].
func (m Media) JSOnly() Media {
	out := NewMedia(nil, m.JS())
	out.assets = m.assets
	return out
}

// RenderJS returns a <script> tag for each script; an asset renders its own
// tag.
func (m Media) RenderJS() []string {
	// Without attributes to add there is no conflict.
	out, _ := m.renderJS(nil)
	return out
}

// renderJS returns the tags of RenderJS with attrs, Django's render_js.
func (m Media) renderJS(attrs Attrs) ([]string, error) {
	js := m.JS()
	out := make([]string, len(js))
	for i, path := range js {
		tag, err := renderAsset(m.assets[path], NewScript(path, nil), attrs)
		if err != nil {
			return nil, err
		}
		out[i] = tag
	}
	return out, nil
}

// RenderCSS returns a <link> tag for each stylesheet, the media types in
// alphabetical order; an asset renders its own tag.
func (m Media) RenderCSS() []string {
	// Without attributes to add there is no conflict.
	out, _ := m.renderCSS(nil)
	return out
}

// renderCSS returns the tags of RenderCSS with attrs, Django's render_css.
func (m Media) renderCSS(attrs Attrs) ([]string, error) {
	css := m.CSS()
	var out []string
	for _, medium := range slices.Sorted(maps.Keys(css)) {
		for _, path := range css[medium] {
			tag, err := renderAsset(m.assets[path], NewStylesheet(path, Attrs{"media": medium}), attrs)
			if err != nil {
				return nil, err
			}
			out = append(out, tag)
		}
	}
	return out, nil
}

// renderAsset returns the tag of a file with attrs added. A file without an
// asset renders as plain, the Script or Stylesheet of its path, as Django's
// Media turns a path into one. An asset that cannot take attributes, such as
// a SafeHTML tag, renders its own tag, as Django renders __html__.
func renderAsset(asset Asset, plain MediaAsset, attrs Attrs) (string, error) {
	switch a := asset.(type) {
	case nil:
		return plain.RenderWithAttrs(attrs)
	case interface {
		RenderWithAttrs(attrs Attrs) (string, error)
	}:
		return a.RenderWithAttrs(attrs)
	}
	return asset.HTML(), nil
}

// Render returns the <link> tags of the stylesheets, then the <script> tags of
// the scripts, one per line.
func (m Media) Render() string {
	return strings.Join(append(m.RenderCSS(), m.RenderJS()...), "\n")
}

// RenderWithAttrs is Render with attrs added to the tag of every file,
// Django's Media.render(attrs=...): a page adds the CSP nonce of a response
// to every <link> and <script> tag this way. An asset that renders its own
// tag, such as a SafeHTML tag, does not take them. An attribute that an asset
// sets itself is an error, see MediaAsset.RenderWithAttrs.
func (m Media) RenderWithAttrs(attrs Attrs) (string, error) {
	css, err := m.renderCSS(attrs)
	if err != nil {
		return "", err
	}
	js, err := m.renderJS(attrs)
	if err != nil {
		return "", err
	}
	return strings.Join(append(css, js...), "\n"), nil
}

// String returns Render.
func (m Media) String() string { return m.Render() }

// HTML returns Render; templates print it without escaping.
func (m Media) HTML() string { return m.Render() }

// TemplateValue returns the media in the form a template uses: printed it is
// Render, and {{ media.js }} and {{ media.css }} print one kind of tag.
func (m Media) TemplateValue() any {
	return TemplateMedia{
		"js":  SafeHTML(m.JSOnly().Render()),
		"css": SafeHTML(m.CSSOnly().Render()),
		"all": SafeHTML(m.Render()),
	}
}

// TemplateMedia is media in a template. Printed, it is all the tags; its keys
// "js" and "css" hold one kind of tag.
type TemplateMedia map[string]any

// HTML returns all the tags; templates print it without escaping.
func (t TemplateMedia) HTML() string {
	s, _ := t["all"].(SafeHTML)
	return string(s)
}

// String returns HTML.
func (t TemplateMedia) String() string { return t.HTML() }

// mediaPath returns the URL of a media file, Django's Media.absolute_path.
func mediaPath(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "/") {
		return path
	}
	return templates.Static(path)
}

// MergeMedia merges lists of files into one list that keeps the relative order
// of the files of each list, every file once, Django's Media.merge. Files that
// no list orders come in the order they first appear. When two lists order the
// same files the opposite way, the files come in the order they first appear,
// where Django also warns with MediaOrderConflictWarning.
func MergeMedia(lists ...[]string) []string {
	type node struct {
		preds int
		succs []string
	}
	nodes := map[string]*node{}
	var order []string
	get := func(name string) *node {
		if n, ok := nodes[name]; ok {
			return n
		}
		n := &node{}
		nodes[name] = n
		order = append(order, name)
		return n
	}
	for _, list := range lists {
		if len(list) == 0 {
			continue
		}
		head := list[0]
		get(head)
		for _, item := range list[1:] {
			if item != head {
				get(item).preds++
				h := get(head)
				h.succs = append(h.succs, item)
			}
			head = item
		}
	}
	// Kahn's algorithm in batches, as Python's graphlib.TopologicalSorter:
	// each round emits every file whose predecessors are all out.
	var ready []string
	for _, name := range order {
		if nodes[name].preds == 0 {
			ready = append(ready, name)
		}
	}
	out := make([]string, 0, len(order))
	for len(ready) > 0 {
		batch := ready
		ready = nil
		out = append(out, batch...)
		for _, name := range batch {
			for _, succ := range nodes[name].succs {
				n := nodes[succ]
				n.preds--
				if n.preds == 0 {
					ready = append(ready, succ)
				}
			}
		}
	}
	if len(out) == len(order) {
		return out
	}
	out = out[:0]
	seen := map[string]bool{}
	for _, list := range lists {
		for _, item := range list {
			if !seen[item] {
				seen[item] = true
				out = append(out, item)
			}
		}
	}
	return out
}

// MediaWidget is a widget that needs stylesheets or scripts, Django's
// Widget.media. A widget that embeds another one inherits its Media method; to
// extend it, it returns the embedded widget's media Add its own.
type MediaWidget interface {
	Widget
	// Media returns the files the widget needs.
	Media() Media
}

// WidgetMedia returns the media of w, the zero Media for a widget that needs
// none.
func WidgetMedia(w Widget) Media {
	if mw, ok := w.(MediaWidget); ok {
		return mw.Media()
	}
	return Media{}
}

// Media returns the media of the widgets of the form's fields, followed by the
// form's ExtraMedia, Django's Form.media.
func (f *Form) Media() Media {
	var out Media
	for _, name := range f.names {
		out = out.Add(WidgetMedia(f.fields[name].Base().Widget))
	}
	return out.Add(f.ExtraMedia)
}
