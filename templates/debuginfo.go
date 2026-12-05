package templates

import (
	"bytes"
	"errors"

	"github.com/flosch/pongo2/v6"
)

// DebugInfo is where in its template source an error happened, Django's
// template_debug, which Django's debug page shows for a template error. An
// error of a partial, "page.html#card", points into the source of
// page.html.
type DebugInfo struct {
	// Name is the template name, "" for a template given as a string.
	Name string
	// Origin is where the engine read the template, as a TriedSource names
	// it: the file path for a DirSource, "label:name" for the other
	// sources, "" for a template given as a string. Django's debug page
	// shows it as the name of the template.
	Origin string
	// Message is the message of the error.
	Message string
	// SourceLines are the lines around the error: at most 10 before the
	// line of the error, that line and at most 10 after it.
	SourceLines []SourceLine
	// Line is the number of the line of the error, counted from 1.
	Line int
	// Before, During and After split the line of the error: the text
	// before the tag that failed, the tag and the text after it, with the
	// line break.
	Before, During, After string
	// Top is the number of the first line in SourceLines and Bottom the
	// number after the last one.
	Top, Bottom int
	// Total is the number of lines of the source plus one: as in Django,
	// the count starts with an empty line 0.
	Total int
	// Start and End are the byte offsets of the tag in the source.
	Start, End int
}

// SourceLine is a line of a template source in a DebugInfo.
type SourceLine struct {
	// Number is the number of the line, counted from 1.
	Number int
	// Text is the line with its line break.
	Text string
}

// debugContextLines is the number of lines DebugInfo shows before and after
// the line of the error, Django's context_lines.
const debugContextLines = 10

// noMessage is the message of a missing error, as Django's for an
// exception without arguments.
const noMessage = "(Could not get exception message)"

// TemplateDebug returns where in its template the error err happened, the
// template_debug Django adds to an error a template raises while it
// compiles or renders. ok is false for other errors, for an error without
// a line and when the source of the template cannot be read again.
//
// Django adds the info with the debug option of the engine only; here every
// error of a template has it, as the engine reads the source only when the
// error happens.
func TemplateDebug(err error) (info *DebugInfo, ok bool) {
	var perr *pongoError
	if !errors.As(err, &perr) || perr.info == nil {
		return nil, false
	}
	return perr.info, true
}

// ExceptionInfo returns the DebugInfo of err for the bytes start to end of
// the source of the template name, Django's Template.get_exception_info.
// For a partial, "page.html#card", the offsets count in the source of
// page.html, as Django's PartialTemplate.get_exception_info asks its
// template. The error is a *TemplateDoesNotExist when no source has the
// template.
func (e *Engine) ExceptionInfo(name string, err error, start, end int) (*DebugInfo, error) {
	src, where := e.loader.source(name)
	if src == nil {
		if miss := e.loader.missing(name); miss != nil {
			return nil, miss
		}
	}
	msg := noMessage
	if err != nil {
		msg = err.Error()
	}
	info := exceptionInfo(src, originName(name), msg, start, end)
	info.Origin = where
	return info, nil
}

// debugInfo returns where in its template the pongo2 error perr happened,
// nil when pongo2 gives no line or the source cannot be read. src is the
// source of a template given as a string, nil for one loaded by name, whose
// source the engine reads again.
func (e *Engine) debugInfo(perr *pongo2.Error, src []byte) *DebugInfo {
	if perr.Line <= 0 {
		return nil
	}
	filename := perr.Filename
	if perr.Token != nil && perr.Token.Filename != "" {
		filename = perr.Token.Filename
	}
	name, where := originName(filename), ""
	if name != "" || isKept(parseServed(filename).name) {
		src, where = e.loader.source(filename)
	}
	if src == nil {
		return nil
	}
	msg := noMessage
	if perr.OrigError != nil {
		msg = perr.OrigError.Error()
	}
	start, end := errorSpan(src, perr.Line, perr.Column, perr.Token)
	info := exceptionInfo(src, name, msg, start, end)
	info.Origin = where
	return info
}

// errorSpan returns the byte offsets in src of the tag on the given line,
// counted from 1, that raised an error at pongo2's column col, the
// position of Django's token. pongo2 parses the source after rewrite,
// whose columns can differ, so the tag is the one on the line that holds
// the value of the token tok, nearest to col. Without a tag on the line
// both offsets are the start of the line.
func errorSpan(src []byte, line, col int, tok *pongo2.Token) (start, end int) {
	upto := 0
	for range line - 1 {
		i := bytes.IndexByte(src[upto:], '\n')
		if i < 0 {
			return len(src), len(src)
		}
		upto += i + 1
	}
	text := src[upto:]
	if i := bytes.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	pos := col - 1
	var val []byte
	if tok != nil {
		val = []byte(tok.Val)
	}
	spans := tagRe.FindAllIndex(text, -1)
	best, bestDist, bestHolds := -1, 0, false
	for i, loc := range spans {
		holds := len(val) > 0 && bytes.Contains(text[loc[0]:loc[1]], val)
		dist := 0
		switch {
		case pos < loc[0]:
			dist = loc[0] - pos
		case pos >= loc[1]:
			dist = pos - loc[1] + 1
		}
		if best < 0 || holds && !bestHolds || holds == bestHolds && dist < bestDist {
			best, bestDist, bestHolds = i, dist, holds
		}
	}
	if best < 0 {
		return upto, upto
	}
	return upto + spans[best][0], upto + spans[best][1]
}

// exceptionInfo is Django's Template.get_exception_info for the error
// message msg at the bytes start to end of src, the source of the template
// name.
func exceptionInfo(src []byte, name, msg string, start, end int) *DebugInfo {
	text := func(from, to int) string {
		from, to = max(0, min(from, len(src))), max(0, min(to, len(src)))
		if from >= to {
			return ""
		}
		return string(src[from:to])
	}
	// The offsets where the lines start, Django's linebreak_iter: line 0
	// is empty, and the last offset lies past the end.
	breaks := make([]int, 1, bytes.Count(src, []byte{'\n'})+2)
	for i, c := range src {
		if c == '\n' {
			breaks = append(breaks, i+1)
		}
	}
	breaks = append(breaks, len(src)+1)

	info := &DebugInfo{Name: name, Message: msg, Start: start, End: end}
	lines := make([]SourceLine, 0, len(breaks))
	upto := 0
	for num, next := range breaks {
		if start >= upto && end <= next {
			info.Line = num
			info.Before = text(upto, start)
			info.During = text(start, end)
			info.After = text(end, next)
		}
		lines = append(lines, SourceLine{Number: num, Text: text(upto, next)})
		upto = next
	}
	info.Total = len(lines)
	info.Top = max(1, info.Line-debugContextLines)
	info.Bottom = min(info.Total, info.Line+1+debugContextLines)
	if info.Top < info.Bottom {
		info.SourceLines = lines[info.Top:info.Bottom]
	}
	return info
}
