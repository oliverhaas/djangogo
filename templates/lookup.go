package templates

// SourceTemplate is the file of a template name in one source of an Engine,
// an entry of the search path that Django's admindocs shows for a template.
type SourceTemplate struct {
	// Origin locates the template in the source: a file path for a
	// DirSource, the label and the name for other sources.
	Origin string
	// Exists reports whether the source has the template.
	Exists bool
	// Contents is the text of the template, empty when it does not exist.
	Contents string
}

// LookupAll returns the file of name in each source of the engine, in search
// order. It reports false for a name that leaves the sources, such as
// "/etc/passwd" or "../passwd", where Django's safe_join raises
// SuspiciousFileOperation.
func (e *Engine) LookupAll(name string) ([]SourceTemplate, bool) {
	clean, ok := cleanName(name)
	if !ok {
		return nil, false
	}
	e.loader.mu.RLock()
	sources := e.loader.sources
	e.loader.mu.RUnlock()
	out := make([]SourceTemplate, 0, len(sources))
	for _, s := range sources {
		st := SourceTemplate{Origin: s.origin(clean)}
		// Any read error counts as a missing file, as Path.exists does.
		if data, err := s.read(clean); err == nil {
			st.Exists = true
			st.Contents = string(data)
		}
		out = append(out, st)
	}
	return out, true
}
