package staticfiles

import (
	"cmp"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/oliverhaas/djangogo/internal/pyjson"
)

const (
	// ManifestName is the default file name of the manifest in the static
	// root (Django's ManifestFilesMixin.manifest_name).
	ManifestName = "staticfiles.json"
	// ManifestVersion is the format version that Save writes (Django's
	// manifest_version). Load also accepts the older "1.0".
	ManifestVersion = "1.1"
	// DefaultMaxPasses is the number of passes that NewManifest allows for
	// the references between rewritten files to settle (Django's
	// max_post_process_passes).
	DefaultMaxPasses = 5
)

var (
	// ErrMissingEntry matches the error of Manifest.URL for a name that the
	// manifest does not hold while Strict is set.
	ErrMissingEntry = errors.New("staticfiles: missing manifest entry")
	// ErrInvalidManifest matches the error of Manifest.Load for a file that
	// is not a manifest of version 1.0 or 1.1.
	ErrInvalidManifest = errors.New("staticfiles: invalid manifest")
	// ErrMaxPasses matches the error of a post-processing run whose rewritten
	// files still changed in the last pass, as files that refer to each other
	// in a cycle do.
	ErrMaxPasses = errors.New("staticfiles: max post-process passes exceeded")
	// ErrNotUTF8 matches the error of post-processing a file that a pattern
	// selects but that is not valid UTF-8.
	ErrNotUTF8 = errors.New("staticfiles: file is not valid UTF-8")
)

// messageError is an error with a message of Django that matches one of the
// errors above.
type messageError struct {
	msg  string
	kind error
}

// Error returns Django's message.
func (e *messageError) Error() string { return e.msg }

// Unwrap returns the error that the message stands for.
func (e *messageError) Unwrap() error { return e.kind }

// PostProcessError reports the file whose post-processing failed. Collect
// writes Django's line "Post-processing '<Path>' failed!" and a blank line to
// CollectOptions.ErrOut before it returns the error.
type PostProcessError struct {
	// Path is the path of the file below the static root. After ErrMaxPasses
	// it lists the files that still changed, sorted and joined by ", ".
	Path string
	// Err is the cause.
	Err error
}

// Error names the file and the cause.
func (e *PostProcessError) Error() string {
	return fmt.Sprintf("staticfiles: post-process %s: %v", e.Path, e.Err)
}

// Unwrap returns the cause.
func (e *PostProcessError) Unwrap() error { return e.Err }

// Manifest maps the paths of the static files to the names of their hashed
// copies (Django's ManifestStaticFilesStorage). Collect builds it when
// CollectOptions.Manifest is set: it writes a copy of each file with the hash
// of its content in the name, rewrites the references in the files that
// Patterns select, and saves the mapping to the manifest file. An application
// calls Load at startup and resolves the URLs with URL, for example through
// templates.SetStaticURLFunc.
//
// The methods are safe for concurrent use, but Collect must not run while
// another goroutine changes the fields.
type Manifest struct {
	// Root is the static root (STATIC_ROOT): Collect writes the hashed copies
	// there, and a file that a reference or a non-strict lookup names is read
	// from there.
	Root string
	// StaticURL is the prefix of the URLs (STATIC_URL). A reference that
	// starts with it is resolved from the static root; a reference that
	// starts with another "/" is left alone.
	StaticURL string
	// Dir is the directory of the manifest file. Empty means Root (Django's
	// manifest_storage).
	Dir string
	// Name is the file name of the manifest. Empty means ManifestName.
	Name string
	// Strict makes URL fail for a name that the manifest does not hold
	// (manifest_strict). Without it URL hashes the file in Root.
	Strict bool
	// MaxPasses is the number of passes over the rewritten files after the
	// first one (max_post_process_passes). Zero rewrites each file once.
	MaxPasses int
	// KeepIntermediateFiles also keeps the copy of a rewritten file under
	// the hash of its original content (keep_intermediate_files).
	KeepIntermediateFiles bool
	// Patterns are the rewrite rules. NewManifest sets DefaultPatterns.
	Patterns []Pattern
	// FileHash returns the hash for the name of a file from its content
	// (file_hash); the name is empty for the hash of the manifest itself. An
	// empty hash leaves the name unchanged. Nil means the first 12 hex
	// digits of the MD5 sum, as in Django.
	FileHash func(name string, content io.Reader) (string, error)

	mu    sync.RWMutex
	paths map[string]string
	hash  string
}

// NewManifest returns an empty manifest of the static root with the settings
// of Django's ManifestStaticFilesStorage: strict, DefaultMaxPasses passes, no
// intermediate files and DefaultPatterns. Call Load to read the manifest
// file of an earlier Collect.
func NewManifest(root, staticURL string) *Manifest {
	return &Manifest{
		Root:      root,
		StaticURL: staticURL,
		Name:      ManifestName,
		Strict:    true,
		MaxPasses: DefaultMaxPasses,
		Patterns:  slices.Clone(DefaultPatterns),
	}
}

// file returns the path of the manifest file.
func (m *Manifest) file() string {
	dir, name := m.Dir, m.Name
	if dir == "" {
		dir = m.Root
	}
	if name == "" {
		name = ManifestName
	}
	return filepath.Join(dir, name)
}

// Paths returns a copy of the mapping from the paths of the static files to
// the names of their hashed copies (Django's hashed_files).
func (m *Manifest) Paths() map[string]string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return maps.Clone(m.paths)
}

// Hash returns the hash of the mapping that Load read or Save wrote (Django's
// manifest_hash). It changes when a file is added, removed or changed, so it
// identifies a deployment of the static files.
func (m *Manifest) Hash() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.hash
}

// Read returns the content of the manifest file (Django's read_manifest). A
// missing file gives an error that matches fs.ErrNotExist; Django returns
// None for it.
func (m *Manifest) Read() ([]byte, error) {
	return os.ReadFile(m.file())
}

// Load replaces the mapping in memory with the one of the manifest file
// (Django's load_manifest). A missing file leaves the manifest empty. A file
// that is not a manifest of version 1.0 or 1.1 gives an error that matches
// ErrInvalidManifest.
func (m *Manifest) Load() error {
	data, err := m.Read()
	if errors.Is(err, fs.ErrNotExist) {
		m.mu.Lock()
		m.paths, m.hash = map[string]string{}, ""
		m.mu.Unlock()
		return nil
	}
	if err != nil {
		return fmt.Errorf("staticfiles: load manifest: %w", err)
	}
	var stored struct {
		Paths   map[string]string `json:"paths"`
		Version string            `json:"version"`
		Hash    string            `json:"hash"`
	}
	if err := json.Unmarshal(data, &stored); err != nil || (stored.Version != "1.0" && stored.Version != "1.1") {
		return &messageError{
			msg: fmt.Sprintf("Couldn't load manifest '%s' (version %s)", //nolint:revive,staticcheck // The texts are Django's messages.
				filepath.Base(m.file()), ManifestVersion),
			kind: ErrInvalidManifest,
		}
	}
	if stored.Paths == nil {
		stored.Paths = map[string]string{}
	}
	m.mu.Lock()
	m.paths, m.hash = stored.Paths, stored.Hash
	m.mu.Unlock()
	return nil
}

// Save writes the mapping in memory to the manifest file (Django's
// save_manifest). The file has the bytes that Django's json.dumps writes, with
// the paths sorted, so an unchanged mapping gives an unchanged file.
func (m *Manifest) Save() error {
	return m.save(perms{})
}

// save is Save with the modes of a Collect run.
func (m *Manifest) save(p perms) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := slices.Sorted(maps.Keys(m.paths))
	// Django hashes the json.dumps of the sorted (path, hashed name) pairs.
	var pairs strings.Builder
	pairs.WriteByte('[')
	for i, key := range keys {
		if i > 0 {
			pairs.WriteString(", ")
		}
		pairs.WriteByte('[')
		pyjson.WriteString(&pairs, key)
		pairs.WriteString(", ")
		pyjson.WriteString(&pairs, m.paths[key])
		pairs.WriteByte(']')
	}
	pairs.WriteByte(']')
	hash, err := m.fileHash("", strings.NewReader(pairs.String()))
	if err != nil {
		return fmt.Errorf("staticfiles: save manifest: %w", err)
	}
	var payload strings.Builder
	payload.WriteString(`{"paths": {`)
	for i, key := range keys {
		if i > 0 {
			payload.WriteString(", ")
		}
		pyjson.WriteString(&payload, key)
		payload.WriteString(": ")
		pyjson.WriteString(&payload, m.paths[key])
	}
	payload.WriteString(`}, "version": `)
	pyjson.WriteString(&payload, ManifestVersion)
	payload.WriteString(`, "hash": `)
	pyjson.WriteString(&payload, hash)
	payload.WriteString("}")
	file := m.file()
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("staticfiles: save manifest: %w", err)
	}
	if err := p.write(file, strings.NewReader(payload.String())); err != nil {
		return fmt.Errorf("staticfiles: save manifest: %w", err)
	}
	m.hash = hash
	return nil
}

// URL returns the URL of the hashed copy of a static file (the url method of
// Django's ManifestStaticFilesStorage, which its {% static %} tag calls):
// StaticURL followed by the hashed name of the path, with the query and the
// fragment of name kept. A name that ends in "/" is not hashed.
//
// A name that the manifest does not hold gives an error that matches
// ErrMissingEntry when Strict is set; otherwise the file in Root is hashed,
// and a missing file gives an error that matches fs.ErrNotExist.
//
// Django percent-decodes the name and returns the URL decoded. Here the name
// is the path of the file as it is, so a file whose name holds a "%" is
// found, and the path of the URL is percent-encoded as Django's
// StaticFilesStorage encodes it without a manifest.
func (m *Manifest) URL(name string) (string, error) {
	resolved, err := resolveRef(name, m.storedName)
	if err != nil {
		return "", err
	}
	base := m.StaticURL
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	cut := strings.IndexAny(resolved, "?#")
	if cut < 0 {
		cut = len(resolved)
	}
	return base + strings.TrimLeft(filepathToURI(resolved[:cut]), "/") + resolved[cut:], nil
}

// storedName returns the hashed name of a name without a fragment, with its
// query kept (Django's ManifestFilesMixin.stored_name).
func (m *Manifest) storedName(name string) (string, error) {
	parts := splitURL(name)
	clean := strings.TrimSpace(parts.path)
	m.mu.RLock()
	hashed, ok := m.paths[clean]
	m.mu.RUnlock()
	if !ok {
		if m.Strict {
			return "", &messageError{
				msg:  fmt.Sprintf("Missing staticfiles manifest entry for '%s'", clean),
				kind: ErrMissingEntry,
			}
		}
		var err error
		if hashed, err = m.hashedRef(clean); err != nil {
			return "", err
		}
	}
	parts.path = hashed
	if strings.Contains(name, "?#") && parts.query == "" {
		parts.path += "?"
	}
	return parts.String(), nil
}

// resolveRef returns the hashed form of a reference with its query and
// fragment, without the static URL (Django's _url): stored maps the
// reference without its fragment to the hashed name. A path that ends in "/"
// is a directory and is not hashed. The "?#" of the @font-face hack
// (url(font.eot?#iefix)) stays.
func resolveRef(name string, stored func(string) (string, error)) (string, error) {
	clean, fragment := urldefrag(name)
	hashed := clean
	if !strings.HasSuffix(splitURL(clean).path, "/") {
		var err error
		if hashed, err = stored(clean); err != nil {
			return "", err
		}
	}
	queryFragment := strings.Contains(name, "?#")
	if fragment == "" && !queryFragment {
		return hashed, nil
	}
	parts := splitURL(hashed)
	if fragment != "" && parts.fragment == "" {
		parts.fragment = fragment
	}
	if queryFragment && parts.query == "" {
		parts.path += "?"
	}
	return parts.String(), nil
}

// hashedRef returns the hashed name of a reference to a file in Root, with
// its query and fragment kept (Django's hashed_name without content). The
// name of a directory comes back unchanged.
func (m *Manifest) hashedRef(name string) (string, error) {
	parts := splitURL(name)
	clean := strings.TrimSpace(parts.path)
	hashed, err := m.hashedFile(clean)
	if err != nil || hashed == "" {
		return name, err
	}
	parts.path = hashed
	if strings.Contains(name, "?#") && parts.query == "" {
		parts.path += "?"
	}
	return parts.String(), nil
}

// hashedFile returns the hashed name of the file at a slash-separated path
// below Root, or "" when the path is a directory.
func (m *Manifest) hashedFile(name string) (string, error) {
	if strings.Trim(name, "/") == "" {
		return "", nil
	}
	notFound := &messageError{
		msg: fmt.Sprintf("The file '%s' could not be found in '%s'.", //nolint:revive,staticcheck // The texts are Django's messages.
			name, m.Root),
		kind: fs.ErrNotExist,
	}
	// A reference that leaves the static root, such as "../../secret", names
	// no static file.
	local, err := filepath.Localize(name)
	if err != nil {
		return "", notFound
	}
	f, err := os.Open(filepath.Join(m.Root, local))
	if errors.Is(err, fs.ErrNotExist) {
		return "", notFound
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", nil
	}
	return m.hashedPath(name, f)
}

// hashedPath returns the path with the hash of content before its extension
// (the naming of Django's hashed_name): "css/base.css" becomes
// "css/base.<hash>.css".
func (m *Manifest) hashedPath(name string, content io.Reader) (string, error) {
	hash, err := m.fileHash(name, content)
	if err != nil {
		return "", err
	}
	dir, file := splitName(name)
	root, ext := splitExt(file)
	if hash != "" {
		hash = "." + hash
	}
	return joinName(dir, root+hash+ext), nil
}

// fileHash returns the hash of content with FileHash, or the first 12 hex
// digits of its MD5 sum.
func (m *Manifest) fileHash(name string, content io.Reader) (string, error) {
	if m.FileHash != nil {
		return m.FileHash(name, content)
	}
	// The hash names a version of a file, as in Django, and protects nothing.
	sum := md5.New()
	if _, err := io.Copy(sum, content); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil))[:12], nil
}

// postProcess hashes the collected files and rewrites the references in the
// files that a pattern selects (Django's post_process of HashedFilesMixin and
// ManifestFilesMixin). files are the matches that Collect took, in order.
// report receives each file once with its hashed name and whether a copy was
// written: the other files as they are done, the rewritten ones at the end
// with their final names. On success the mapping replaces the one in memory
// and is saved to the manifest file; on an error the mapping stays as it was.
func (m *Manifest) postProcess(files []Match, p perms, report func(name, hashed string, processed bool)) error {
	r := &run{m: m, hashed: map[string]string{}, perms: p}
	adjustable := map[string]bool{}
	for _, f := range files {
		adjustable[f.Path] = slices.ContainsFunc(m.Patterns, func(pat Pattern) bool {
			return fnmatch(pat.Glob, f.Path)
		})
	}
	// The deepest files come first, so that a file is often hashed before a
	// file of a parent directory refers to it. The passes below settle the
	// other references.
	sorted := slices.Clone(files)
	slices.SortStableFunc(sorted, func(a, b Match) int {
		return cmp.Compare(level(b.Path), level(a.Path))
	})
	type outcome struct {
		hashed    string
		processed bool
	}
	pending := make([]Match, 0, len(sorted))
	results := map[string]outcome{}
	for _, f := range sorted {
		hashed, processed, _, err := r.process(f, adjustable[f.Path])
		if err != nil {
			return &PostProcessError{Path: f.Path, Err: err}
		}
		if !adjustable[f.Path] {
			report(f.Path, hashed, processed)
			continue
		}
		pending = append(pending, f)
		results[f.Path] = outcome{hashed, processed}
	}
	unresolved := make([]string, 0, len(pending))
	for range m.MaxPasses {
		unresolved = unresolved[:0]
		for _, f := range pending {
			hashed, processed, changed, err := r.process(f, true)
			if err != nil {
				return &PostProcessError{Path: f.Path, Err: err}
			}
			results[f.Path] = outcome{hashed, processed}
			if changed {
				unresolved = append(unresolved, f.Path)
			}
		}
		if len(unresolved) == 0 {
			break
		}
	}
	if len(unresolved) > 0 {
		slices.Sort(unresolved)
		return &PostProcessError{
			Path: strings.Join(unresolved, ", "),
			Err:  &messageError{msg: "Max post-process passes exceeded.", kind: ErrMaxPasses},
		}
	}
	m.mu.Lock()
	m.paths = r.hashed
	m.mu.Unlock()
	for _, f := range pending {
		res := results[f.Path]
		report(f.Path, res.hashed, res.processed)
	}
	return m.save(p)
}

// level is the number of path elements of a name, by which post-processing
// orders the files.
func level(name string) int {
	return strings.Count(name, "/") + 1
}

// run holds the state of one post-processing run.
type run struct {
	m *Manifest
	// hashed maps the paths done so far to their hashed names.
	hashed map[string]string
	perms  perms
}

// full returns the file in the static root of a slash-separated name.
func (r *run) full(name string) string {
	return filepath.Join(r.m.Root, filepath.FromSlash(name))
}

// exists reports whether the static root holds a file of the name.
func (r *run) exists(name string) bool {
	_, err := os.Lstat(r.full(name))
	return err == nil
}

// remove deletes a file of the static root.
func (r *run) remove(name string) error {
	if err := os.Remove(r.full(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// process handles one file in one pass (Django's _post_process). It returns
// the hashed name, whether a copy was written and whether the rewritten
// content got a new hash. The hash of the original content names a file the
// first time; later passes start from the name of the pass before.
func (r *run) process(f Match, adjustable bool) (hashed string, processed, changed bool, err error) {
	hashed, ok := r.hashed[f.Path]
	if !ok {
		src, err := f.open()
		if err != nil {
			return "", false, false, err
		}
		hashed, err = r.m.hashedPath(f.Path, src)
		_ = src.Close()
		if err != nil {
			return "", false, false, err
		}
	}
	exists := r.exists(hashed)
	changed = true
	if adjustable {
		old := hashed
		data, err := r.read(f)
		if err != nil {
			return "", false, false, err
		}
		if !utf8.Valid(data) {
			return "", false, false, &messageError{
				msg:  fmt.Sprintf("'%s' is not valid UTF-8", f.Path),
				kind: ErrNotUTF8,
			}
		}
		content := string(data)
		name := f.name()
		for _, pat := range r.m.Patterns {
			if !fnmatch(pat.Glob, name) {
				continue
			}
			if content, err = r.substitute(f.Path, content, pat); err != nil {
				return "", false, false, err
			}
		}
		if exists {
			if err := r.remove(hashed); err != nil {
				return "", false, false, err
			}
		}
		if r.m.KeepIntermediateFiles {
			if err := r.perms.write(r.full(hashed), strings.NewReader(content)); err != nil {
				return "", false, false, err
			}
		}
		if hashed, err = r.m.hashedPath(f.Path, strings.NewReader(content)); err != nil {
			return "", false, false, err
		}
		if err := r.remove(hashed); err != nil {
			return "", false, false, err
		}
		if err := r.perms.write(r.full(hashed), strings.NewReader(content)); err != nil {
			return "", false, false, err
		}
		changed = old != hashed
		processed = true
	} else if !exists {
		src, err := f.open()
		if err != nil {
			return "", false, false, err
		}
		err = r.perms.write(r.full(hashed), src)
		_ = src.Close()
		if err != nil {
			return "", false, false, err
		}
		processed = true
	}
	r.hashed[f.Path] = hashed
	return hashed, processed, changed, nil
}

// read returns the content of the file of a match.
func (r *run) read(f Match) ([]byte, error) {
	src, err := f.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()
	return io.ReadAll(src)
}

// substitute applies one pattern to the content of the file name (Django's
// pattern.sub with url_converter).
func (r *run) substitute(name, content string, pat Pattern) (string, error) {
	matches := pat.Regexp.FindAllStringSubmatchIndex(content, -1)
	if matches == nil {
		return content, nil
	}
	names := pat.Regexp.SubexpNames()
	var b strings.Builder
	last := 0
	for _, loc := range matches {
		groups := map[string]string{}
		for i, group := range names {
			if group == "" || loc[2*i] < 0 {
				continue
			}
			if _, seen := groups[group]; !seen {
				groups[group] = content[loc[2*i]:loc[2*i+1]]
			}
		}
		replacement, err := r.convert(name, groups, pat.Template)
		if err != nil {
			return "", err
		}
		b.WriteString(content[last:loc[0]])
		b.WriteString(replacement)
		last = loc[1]
	}
	b.WriteString(content[last:])
	return b.String(), nil
}

// absoluteRef matches a reference with a scheme, such as "data:" or
// "https:". Django matches lower-case schemes only.
var absoluteRef = regexp.MustCompile(`^[a-z]+:`)

// convert returns the replacement of one match in the file name (Django's
// url_converter). A reference with a scheme, a protocol-relative one, an
// absolute one outside StaticURL and one without a path stay as they are.
// The others get the hashed name of their target in place of their last
// element.
func (r *run) convert(name string, groups map[string]string, template string) (string, error) {
	matched, ref := groups["matched"], groups["url"]
	staticURL := r.m.StaticURL
	if absoluteRef.MatchString(ref) || strings.HasPrefix(ref, "//") {
		return matched, nil
	}
	if strings.HasPrefix(ref, "/") && !strings.HasPrefix(ref, staticURL) {
		return matched, nil
	}
	refPath, fragment := urldefrag(ref)
	if refPath == "" {
		return matched, nil
	}
	var target string
	if strings.HasPrefix(refPath, "/") {
		target = strings.TrimPrefix(refPath, staticURL)
	} else {
		target = joinName(dirName(name), refPath)
	}
	hashed, err := resolveRef(unquote(target), r.storedName)
	if err != nil {
		return "", err
	}
	elems := strings.Split(refPath, "/")
	elems[len(elems)-1] = hashed[strings.LastIndexByte(hashed, '/')+1:]
	transformed := strings.Join(elems, "/")
	if fragment != "" {
		if strings.Contains(ref, "?#") {
			transformed += "?#" + fragment
		} else {
			transformed += "#" + fragment
		}
	}
	groups["url"] = unquote(transformed)
	return expand(template, groups), nil
}

// storedName returns the hashed name of a target during the run (Django's
// _stored_name): the name of this run when the target is done, else the
// hash of the file in the static root.
func (r *run) storedName(name string) (string, error) {
	name = path.Clean(name)
	if hashed, ok := r.hashed[name]; ok {
		return hashed, nil
	}
	return r.m.hashedRef(name)
}

// templateField matches a field of a Template.
var templateField = regexp.MustCompile(`%\((\w+)\)s|%%`)

// expand fills the fields of a template with the groups of a match, as
// Python's % operator does with a dict.
func expand(template string, groups map[string]string) string {
	if template == "" {
		template = defaultTemplate
	}
	return templateField.ReplaceAllStringFunc(template, func(field string) string {
		if field == "%%" {
			return "%"
		}
		return groups[field[2:len(field)-2]]
	})
}

// perms holds the modes of the files and directories that a Collect run
// creates (the file_permissions_mode and directory_permissions_mode of
// Django's static files storage). Zero leaves the mode to the umask.
type perms struct {
	file, dir fs.FileMode
}

// mkdirAll creates a directory and its missing parents. Django sets the
// umask while it creates them, so that the parents get the mode as well; a
// chmod of each new directory reaches the same modes without changing the
// umask of the process.
func (p perms) mkdirAll(dir string) error {
	if p.dir == 0 {
		return os.MkdirAll(dir, 0o777)
	}
	var created []string
	for d := dir; ; {
		if _, err := os.Lstat(d); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		created = append(created, d)
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	if err := os.MkdirAll(dir, p.dir); err != nil {
		return err
	}
	for _, d := range created {
		if err := os.Chmod(d, p.dir); err != nil {
			return err
		}
	}
	return nil
}

// write creates the file, which must not exist, with the content. Creating
// it exclusively keeps the write from following a symbolic link that
// appeared at the destination. A failed write leaves no file behind: the
// next run would take it for an unmodified copy.
func (p perms) write(name string, content io.Reader) error {
	if err := p.mkdirAll(filepath.Dir(name)); err != nil {
		return err
	}
	mode := p.file
	if mode == 0 {
		mode = 0o666
	}
	dst, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, content)
	if err == nil && p.file != 0 {
		// The umask applies to the mode of OpenFile; Django chmods the file
		// after writing it.
		err = dst.Chmod(p.file)
	}
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// urlParts are the parts of a reference that post-processing tells apart.
type urlParts struct {
	path, query, fragment string
}

// splitURL splits a reference as Python's urlsplit does one without a scheme
// or host: it drops tabs and line breaks, strips leading control characters
// and spaces, and cuts the fragment at the first "#" and the query at the
// first "?" before it.
func splitURL(s string) urlParts {
	s = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimLeftFunc(s, func(r rune) bool { return r <= ' ' })
	var parts urlParts
	s, parts.fragment, _ = strings.Cut(s, "#")
	parts.path, parts.query, _ = strings.Cut(s, "?")
	return parts
}

// String joins the parts as Python's urlunsplit does: an empty query or
// fragment is left out with its separator.
func (p urlParts) String() string {
	s := p.path
	if p.query != "" {
		s += "?" + p.query
	}
	if p.fragment != "" {
		s += "#" + p.fragment
	}
	return s
}

// urldefrag is Python's urllib.parse.urldefrag: a reference with a "#" is
// split and joined again without its fragment.
func urldefrag(s string) (string, string) {
	if !strings.Contains(s, "#") {
		return s, ""
	}
	parts := splitURL(s)
	fragment := parts.fragment
	parts.fragment = ""
	return parts.String(), fragment
}

// unquote is Python's urllib.parse.unquote: it decodes the valid %XX escapes,
// keeps the others and replaces bytes that do not form UTF-8.
func unquote(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi, okHi := unhex(s[i+1])
			lo, okLo := unhex(s[i+2])
			if okHi && okLo {
				b = append(b, hi<<4|lo)
				i += 2
				continue
			}
		}
		b = append(b, s[i])
	}
	return strings.ToValidUTF8(string(b), "�")
}

// unhex returns the value of a hex digit.
func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// filepathToURI percent-encodes a path for a URL as Django's
// filepath_to_uri does: the bytes other than letters, digits and _.-~/!*()'
// are encoded.
func filepathToURI(name string) string {
	const safe = "_.-~/!*()'"
	const digits = "0123456789ABCDEF"
	var b strings.Builder
	for i := range len(name) {
		c := name[i]
		if c < 0x80 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.IndexByte(safe, c) >= 0) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(digits[c>>4])
		b.WriteByte(digits[c&15])
	}
	return b.String()
}

// splitName is Python's posixpath.split: the part before the last slash,
// without trailing slashes, and the part after it.
func splitName(name string) (dir, file string) {
	i := strings.LastIndexByte(name, '/') + 1
	dir, file = name[:i], name[i:]
	if strings.Trim(dir, "/") != "" {
		dir = strings.TrimRight(dir, "/")
	}
	return dir, file
}

// dirName is Python's posixpath.dirname.
func dirName(name string) string {
	dir, _ := splitName(name)
	return dir
}

// joinName is Python's posixpath.join of two parts. Unlike path.Join it does
// not clean the result, so that a reference keeps its "..".
func joinName(dir, name string) string {
	if strings.HasPrefix(name, "/") || dir == "" {
		return name
	}
	if strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// splitExt is Python's os.path.splitext of a file name: the extension starts
// at the last dot, and leading dots do not start one, so ".hidden" has
// none.
func splitExt(file string) (root, ext string) {
	dot := strings.LastIndexByte(file, '.')
	if dot < 0 || strings.Trim(file[:dot], ".") == "" {
		return file, ""
	}
	return file[:dot], file[dot:]
}
