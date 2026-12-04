package manage

import (
	"io"
	"maps"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// ColorsEnv is the environment variable with the palette of the color
// styles, in the format ParseColorSetting reads. The name is Django's.
const ColorsEnv = "DJANGO_COLORS"

// The names of the built-in palettes (Django's termcolors palette names).
const (
	NoColorPalette = "nocolor"
	DarkPalette    = "dark"
	LightPalette   = "light"
	// DefaultPalette is the palette of an empty palette definition.
	DefaultPalette = DarkPalette
)

// colorNames are the ANSI colors in the order of their codes, Django's
// termcolors.color_names: a foreground color is 30 plus the index, a
// background color 40 plus the index.
var colorNames = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

// optCodes are the codes of the display options, Django's termcolors.opt_dict.
var optCodes = map[string]string{
	"bold":       "1",
	"underscore": "4",
	"blink":      "5",
	"reverse":    "7",
	"conceal":    "8",
}

// ColorSpec is the look of a style role: the foreground and background colors
// and the display options, the arguments fg, bg and opts of Django's
// termcolors.colorize.
type ColorSpec struct {
	// Fg and Bg name colors: black, red, green, yellow, blue, magenta, cyan or
	// white. An empty or unknown name sets no color.
	Fg, Bg string
	// Opts are display options: bold, underscore, blink, reverse and conceal,
	// and noreset, which leaves out the reset code after the text. An unknown
	// option is ignored.
	Opts []string
}

// isZero reports whether the spec sets nothing.
func (c ColorSpec) isZero() bool {
	return c.Fg == "" && c.Bg == "" && len(c.Opts) == 0
}

// Colorize returns text enclosed in the ANSI graphics codes of spec, Django's
// termcolors.colorize. The reset code follows the text unless spec has the
// option noreset. With empty text and the single option "reset" the result is
// the reset code alone.
func Colorize(text string, spec ColorSpec) string {
	if text == "" && len(spec.Opts) == 1 && spec.Opts[0] == "reset" {
		return "\x1b[0m"
	}
	var codes []string
	if i := slices.Index(colorNames, spec.Fg); i >= 0 {
		codes = append(codes, "3"+strconv.Itoa(i))
	}
	if i := slices.Index(colorNames, spec.Bg); i >= 0 {
		codes = append(codes, "4"+strconv.Itoa(i))
	}
	for _, o := range spec.Opts {
		if code, ok := optCodes[o]; ok {
			codes = append(codes, code)
		}
	}
	if !slices.Contains(spec.Opts, "noreset") {
		text += "\x1b[0m"
	}
	return "\x1b[" + strings.Join(codes, ";") + "m" + text
}

// Palette maps the style roles to their looks. The keys are Django's role
// names in upper case: ERROR, SUCCESS, WARNING, NOTICE, SQL_FIELD,
// SQL_COLTYPE, SQL_KEYWORD, SQL_TABLE, HTTP_INFO, HTTP_SUCCESS, HTTP_REDIRECT,
// HTTP_NOT_MODIFIED, HTTP_BAD_REQUEST, HTTP_NOT_FOUND, HTTP_SERVER_ERROR,
// MIGRATE_HEADING and MIGRATE_LABEL.
type Palette map[string]ColorSpec

// styleRoles are the roles of a Style, the keys of Django's nocolor palette.
var styleRoles = []string{
	"ERROR", "SUCCESS", "WARNING", "NOTICE",
	"SQL_FIELD", "SQL_COLTYPE", "SQL_KEYWORD", "SQL_TABLE",
	"HTTP_INFO", "HTTP_SUCCESS", "HTTP_REDIRECT", "HTTP_NOT_MODIFIED",
	"HTTP_BAD_REQUEST", "HTTP_NOT_FOUND", "HTTP_SERVER_ERROR",
	"MIGRATE_HEADING", "MIGRATE_LABEL",
}

// bold is the option list of the roles that are only bold.
var bold = []string{"bold"}

// palettes are Django's termcolors.PALETTES without the nocolor palette,
// which BuiltinPalette builds from styleRoles.
var palettes = map[string]Palette{
	DarkPalette: {
		"ERROR":             {Fg: "red", Opts: bold},
		"SUCCESS":           {Fg: "green", Opts: bold},
		"WARNING":           {Fg: "yellow", Opts: bold},
		"NOTICE":            {Fg: "red"},
		"SQL_FIELD":         {Fg: "green", Opts: bold},
		"SQL_COLTYPE":       {Fg: "green"},
		"SQL_KEYWORD":       {Fg: "yellow"},
		"SQL_TABLE":         {Opts: bold},
		"HTTP_INFO":         {Opts: bold},
		"HTTP_SUCCESS":      {},
		"HTTP_REDIRECT":     {Fg: "green"},
		"HTTP_NOT_MODIFIED": {Fg: "cyan"},
		"HTTP_BAD_REQUEST":  {Fg: "red", Opts: bold},
		"HTTP_NOT_FOUND":    {Fg: "yellow"},
		"HTTP_SERVER_ERROR": {Fg: "magenta", Opts: bold},
		"MIGRATE_HEADING":   {Fg: "cyan", Opts: bold},
		"MIGRATE_LABEL":     {Opts: bold},
	},
	LightPalette: {
		"ERROR":             {Fg: "red", Opts: bold},
		"SUCCESS":           {Fg: "green", Opts: bold},
		"WARNING":           {Fg: "yellow", Opts: bold},
		"NOTICE":            {Fg: "red"},
		"SQL_FIELD":         {Fg: "green", Opts: bold},
		"SQL_COLTYPE":       {Fg: "green"},
		"SQL_KEYWORD":       {Fg: "blue"},
		"SQL_TABLE":         {Opts: bold},
		"HTTP_INFO":         {Opts: bold},
		"HTTP_SUCCESS":      {},
		"HTTP_REDIRECT":     {Fg: "green", Opts: bold},
		"HTTP_NOT_MODIFIED": {Fg: "green"},
		"HTTP_BAD_REQUEST":  {Fg: "red", Opts: bold},
		"HTTP_NOT_FOUND":    {Fg: "red"},
		"HTTP_SERVER_ERROR": {Fg: "magenta", Opts: bold},
		"MIGRATE_HEADING":   {Fg: "cyan", Opts: bold},
		"MIGRATE_LABEL":     {Opts: bold},
	},
}

// BuiltinPalette returns a copy of the built-in palette of that name,
// Django's termcolors.PALETTES[name]: nocolor, which has every role and no
// look, dark or light. It reports false for another name.
func BuiltinPalette(name string) (Palette, bool) {
	if name == NoColorPalette {
		p := make(Palette, len(styleRoles))
		for _, role := range styleRoles {
			p[role] = ColorSpec{}
		}
		return p, true
	}
	p, ok := palettes[name]
	if !ok {
		return nil, false
	}
	out := make(Palette, len(p))
	for role, spec := range p {
		spec.Opts = slices.Clone(spec.Opts)
		out[role] = spec
	}
	return out, true
}

// ParseColorSetting parses a palette definition, the value of the DJANGO_COLORS
// environment variable (Django's termcolors.parse_color_setting). The
// definition is a list of parts separated by semicolons; a part is the name
// of a built-in palette or a role definition, "role=fg", "role=fg/bg",
// "role=fg,option,option" or "role=fg/bg,option,option":
//
//	light;error=yellow/blue,blink;notice=magenta
//
// The parts apply from left to right over the nocolor palette, case is
// ignored, and an unknown palette, role, color or option is skipped. The
// empty definition is the default palette. The result is nil when the
// definition sets no look at all, the counterpart of Django's None.
func ParseColorSetting(config string) Palette {
	if config == "" {
		p, _ := BuiltinPalette(DefaultPalette)
		return p
	}
	palette, _ := BuiltinPalette(NoColorPalette)
	for _, part := range strings.Split(strings.ToLower(config), ";") {
		if named, ok := BuiltinPalette(part); ok {
			maps.Copy(palette, named)
			continue
		}
		role, instructions, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		role = strings.ToUpper(role)
		styles := strings.Split(instructions, ",")
		// The first instruction holds the colors, "fg" or "fg/bg".
		colors := strings.Split(styles[0], "/")
		var spec ColorSpec
		if slices.Contains(colorNames, colors[0]) {
			spec.Fg = colors[0]
		}
		if len(colors) > 1 && slices.Contains(colorNames, colors[1]) {
			spec.Bg = colors[1]
		}
		// Django collects the options from the end of the list.
		for i := len(styles) - 1; i >= 1; i-- {
			if _, ok := optCodes[styles[i]]; ok {
				spec.Opts = append(spec.Opts, styles[i])
			}
		}
		if _, known := palette[role]; known && !spec.isZero() {
			palette[role] = spec
		}
	}
	for _, spec := range palette {
		if !spec.isZero() {
			return palette
		}
	}
	return nil
}

// Style styles the output of a command by role, Django's
// django.core.management.color.Style: each method returns its text in the
// look of the role. A command gets its style from Base.Style. The zero value
// leaves every text as it is.
type Style struct {
	// palette holds the looks; nil styles nothing.
	palette Palette
}

// MakeStyle returns the style of a palette definition in the format of
// ParseColorSetting (Django's color.make_style). The empty definition selects
// the default palette. A role the palette gives no look still gets the reset
// codes around its text, as in Django.
func MakeStyle(config string) Style {
	return Style{palette: ParseColorSetting(config)}
}

// NoStyle returns the style that leaves every text as it is (Django's
// color.no_style).
func NoStyle() Style { return Style{} }

// ColorStyle returns the style of the DJANGO_COLORS environment variable when
// forceColor is set or out supports colors, and NoStyle otherwise (Django's
// color.color_style).
//
// Go: Django asks whether the standard output of the process supports
// colors; the caller passes the stream the output goes to.
func ColorStyle(out io.Writer, forceColor bool) Style {
	if !forceColor && !SupportsColor(out) {
		return NoStyle()
	}
	return MakeStyle(os.Getenv(ColorsEnv))
}

// SupportsColor reports whether w is a terminal that shows colors (Django's
// color.supports_color). On Windows the terminal must also announce that it
// handles the ANSI codes, as Django checks: ANSICON, WT_SESSION or
// TERM_PROGRAM=vscode in the environment.
func SupportsColor(w io.Writer) bool {
	if !isTerminal(w) {
		return false
	}
	if runtime.GOOS != "windows" {
		return true
	}
	_, ansicon := os.LookupEnv("ANSICON")
	_, wt := os.LookupEnv("WT_SESSION")
	return ansicon || wt || os.Getenv("TERM_PROGRAM") == "vscode"
}

// isTerminal reports whether w is a file descriptor of a terminal (Python's
// isatty).
func isTerminal(w io.Writer) bool {
	f, ok := w.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(int(f.Fd()))
}

// apply styles text in the look of role.
func (s Style) apply(role, text string) string {
	if s.palette == nil {
		return text
	}
	return Colorize(text, s.palette[role])
}

// Error styles an error.
func (s Style) Error(text string) string { return s.apply("ERROR", text) }

// Success styles the report of a success.
func (s Style) Success(text string) string { return s.apply("SUCCESS", text) }

// Warning styles a warning.
func (s Style) Warning(text string) string { return s.apply("WARNING", text) }

// Notice styles a notice.
func (s Style) Notice(text string) string { return s.apply("NOTICE", text) }

// SQLField styles a field name in SQL output.
func (s Style) SQLField(text string) string { return s.apply("SQL_FIELD", text) }

// SQLColtype styles a column type in SQL output.
func (s Style) SQLColtype(text string) string { return s.apply("SQL_COLTYPE", text) }

// SQLKeyword styles an SQL keyword.
func (s Style) SQLKeyword(text string) string { return s.apply("SQL_KEYWORD", text) }

// SQLTable styles a table name in SQL output.
func (s Style) SQLTable(text string) string { return s.apply("SQL_TABLE", text) }

// HTTPInfo styles the log line of an informational response (1xx).
func (s Style) HTTPInfo(text string) string { return s.apply("HTTP_INFO", text) }

// HTTPSuccess styles the log line of a successful response (2xx).
func (s Style) HTTPSuccess(text string) string { return s.apply("HTTP_SUCCESS", text) }

// HTTPRedirect styles the log line of a redirect (3xx other than 304).
func (s Style) HTTPRedirect(text string) string { return s.apply("HTTP_REDIRECT", text) }

// HTTPNotModified styles the log line of a 304 Not Modified response.
func (s Style) HTTPNotModified(text string) string { return s.apply("HTTP_NOT_MODIFIED", text) }

// HTTPBadRequest styles the log line of a client error (4xx other than 404).
func (s Style) HTTPBadRequest(text string) string { return s.apply("HTTP_BAD_REQUEST", text) }

// HTTPNotFound styles the log line of a 404 Not Found response.
func (s Style) HTTPNotFound(text string) string { return s.apply("HTTP_NOT_FOUND", text) }

// HTTPServerError styles the log line of a server error (5xx).
func (s Style) HTTPServerError(text string) string { return s.apply("HTTP_SERVER_ERROR", text) }

// HTTPStatus styles the request log message msg by the status of the
// response, as Django's ServerFormatter does: HTTPSuccess for 2xx, HTTPInfo
// for 1xx, HTTPNotModified for 304, HTTPRedirect for the other 3xx,
// HTTPNotFound for 404, HTTPBadRequest for the other 4xx and HTTPServerError
// for the rest. Status 0, Django's record without a status code, leaves msg
// as it is.
func (s Style) HTTPStatus(status int, msg string) string {
	switch {
	case status == 0:
		return msg
	case 200 <= status && status < 300:
		return s.HTTPSuccess(msg)
	case 100 <= status && status < 200:
		return s.HTTPInfo(msg)
	case status == http.StatusNotModified:
		return s.HTTPNotModified(msg)
	case 300 <= status && status < 400:
		return s.HTTPRedirect(msg)
	case status == http.StatusNotFound:
		return s.HTTPNotFound(msg)
	case 400 <= status && status < 500:
		return s.HTTPBadRequest(msg)
	default:
		return s.HTTPServerError(msg)
	}
}

// MigrateHeading styles a heading of the migrate command.
func (s Style) MigrateHeading(text string) string { return s.apply("MIGRATE_HEADING", text) }

// MigrateLabel styles a label of the migrate command.
func (s Style) MigrateLabel(text string) string { return s.apply("MIGRATE_LABEL", text) }
