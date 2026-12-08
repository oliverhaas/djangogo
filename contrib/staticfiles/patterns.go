package staticfiles

import "regexp"

// Pattern is one rewrite rule of post-processing (an entry of Django's
// HashedFilesMixin.patterns): in the files that Glob selects, Regexp finds
// the references to other static files, and each is replaced by Template
// with the URL of the hashed copy.
type Pattern struct {
	// Glob selects the files by their path below the static root, with the
	// rules of the ignore patterns: "*.css" matches the CSS files of every
	// directory.
	Glob string
	// Regexp finds the references. Its group "matched" is the text that is
	// replaced and a group "url" holds the reference. Go has no
	// backreferences, so a pattern that allows several quotes repeats the
	// group in each branch: the first "url" group that takes part in a match
	// counts.
	Regexp *regexp.Regexp
	// Template is the replacement in Python's %-format with named fields:
	// %(url)s stands for the rewritten reference and %(name)s for the text of
	// any other group. Empty means `url("%(url)s")`, Django's
	// default_template.
	Template string
}

// defaultTemplate is Django's HashedFilesMixin.default_template.
const defaultTemplate = `url("%(url)s")`

// DefaultPatterns are the rewrite rules of Django's HashedFilesMixin.patterns:
// url() and @import in CSS, and the source map comments of CSS and
// JavaScript. Django compiles every pattern with re.IGNORECASE, so each
// starts with (?i).
var DefaultPatterns = []Pattern{
	{
		Glob: "*.css",
		// Django matches the closing quote with the backreference
		// (?P=quote); the three branches spell out its cases.
		Regexp: regexp.MustCompile(`(?i)(?P<matched>url\((?:"\s*(?P<url>.*?)"|'\s*(?P<url>.*?)'|\s*(?P<url>.*?))\))`),
	},
	{
		Glob:     "*.css",
		Regexp:   regexp.MustCompile(`(?i)(?P<matched>@import\s*["']\s*(?P<url>.*?)["'])`),
		Template: `@import url("%(url)s")`,
	},
	{
		Glob:     "*.css",
		Regexp:   regexp.MustCompile(`(?im)^(?P<matched>/\*#[ \t](?-i:sourceMappingURL)=(?P<url>.*)[ \t]*\*/)$`),
		Template: "/*# sourceMappingURL=%(url)s */",
	},
	{
		Glob:     "*.js",
		Regexp:   regexp.MustCompile(`(?im)^(?P<matched>//# (?-i:sourceMappingURL)=(?P<url>.*))$`),
		Template: "//# sourceMappingURL=%(url)s",
	},
}

// JSModulePatterns rewrite the static imports and exports and the dynamic
// imports of JavaScript modules (Django's
// _js_module_import_aggregation_patterns). Append them to
// Manifest.Patterns to get Django's support_js_module_import_aggregation.
var JSModulePatterns = []Pattern{
	{
		Glob: "*.js",
		Regexp: regexp.MustCompile(`(?i)(?P<matched>import(?s:(?P<import>[\s\{].*?|\*\s*as\s*\w+))` +
			`\s*from\s*['"](?P<url>[./].*?)["']\s*;)`),
		Template: `import%(import)s from "%(url)s";`,
	},
	{
		Glob: "*.js",
		Regexp: regexp.MustCompile(`(?i)(?P<matched>export(?s:(?P<exports>[\s\{].*?))` +
			`\s*from\s*["'](?P<url>[./].*?)["']\s*;)`),
		Template: `export%(exports)s from "%(url)s";`,
	},
	{
		Glob:     "*.js",
		Regexp:   regexp.MustCompile(`(?i)(?P<matched>import\s*['"](?P<url>[./].*?)["']\s*;)`),
		Template: `import"%(url)s";`,
	},
	{
		Glob:     "*.js",
		Regexp:   regexp.MustCompile(`(?i)(?P<matched>import\(["'](?P<url>.*?)["']\))`),
		Template: `import("%(url)s")`,
	},
}
