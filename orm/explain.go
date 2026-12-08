package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/validators"
)

// explainOptionName matches the name of an option of Explain, Django's
// EXPLAIN_OPTIONS_PATTERN: letters, digits, underscores and hyphens.
var explainOptionName = regexp.MustCompile(`^[\p{L}\p{N}_-]+$`)

// Explain runs EXPLAIN on the query of the queryset and returns the plan
// that the database reports, Django's QuerySet.explain(format, **options).
// format names an output format, such as "json" or "text" on PostgreSQL,
// and empty means the default of the database; SQLite knows no formats.
// options are the options of PostgreSQL's EXPLAIN, such as
// {"analyze": true, "buffers": true}, with a bool value each, and
// "serialize" with "text" or "binary". Each row of the plan is a line of
// the result, with its columns joined by spaces.
func (qs *QuerySet[T]) Explain(ctx context.Context, format string, options map[string]any) (string, error) {
	return qs.q.explain(ctx, format, options, rowsSQL)
}

// rowsSQL returns the SELECT of the model rows of q, for Explain.
func rowsSQL(q *query) (string, []any, error) {
	query, args, _, err := q.selectSQL()
	return query, args, err
}

// Explain runs EXPLAIN on the query of the queryset; see QuerySet.Explain.
func (vs *ValuesQuerySet) Explain(ctx context.Context, format string, options map[string]any) (string, error) {
	return vs.q.explain(ctx, format, options, valuesSQL)
}

// Explain runs EXPLAIN on the query of the queryset; see QuerySet.Explain.
func (vl *ValuesListQuerySet) Explain(ctx context.Context, format string, options map[string]any) (string, error) {
	return vl.q.explain(ctx, format, options, valuesSQL)
}

// valuesSQL returns the statement of a Values or ValuesList query.
func valuesSQL(q *query) (string, []any, error) {
	_, stmt, err := q.valuesStmt()
	if err != nil {
		return "", nil, err
	}
	w := newSQLWriter(q.db.Dialect())
	stmt.render(w)
	return w.String(), w.args, w.err
}

// explain runs EXPLAIN with the prefix of format and options on the
// statement that render returns for q, as Django's Query.explain.
func (q *query) explain(ctx context.Context, format string, options map[string]any,
	render func(*query) (string, []any, error),
) (string, error) {
	names := slices.Sorted(maps.Keys(options))
	for _, name := range names {
		if !explainOptionName.MatchString(name) || strings.Contains(name, "--") {
			return "", fmt.Errorf("orm: Invalid option name: %s.", validators.PyRepr(name)) //nolint:revive,staticcheck // Django's message
		}
	}
	prefix, err := explainPrefix(q.db.Dialect(), format, options)
	if err != nil {
		return "", err
	}
	query, args, err := render(q.at(ctx))
	if errors.Is(err, errEmptyResultSet) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	rows, err := q.db.conn(ctx).QueryContext(ctx, prefix+" "+query, args...)
	if err != nil {
		return "", fmt.Errorf("orm: explain %s: %w", q.model.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return "", fmt.Errorf("orm: explain %s: %w", q.model.Name(), err)
	}
	var lines []string
	values := make([]sql.NullString, len(cols))
	targets := make([]any, len(cols))
	for i := range values {
		targets[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return "", fmt.Errorf("orm: explain %s: %w", q.model.Name(), err)
		}
		parts := make([]string, len(values))
		for i, v := range values {
			parts[i] = v.String
			if !v.Valid {
				parts[i] = "None"
			}
		}
		lines = append(lines, strings.Join(parts, " "))
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("orm: explain %s: %w", q.model.Name(), err)
	}
	return strings.Join(lines, "\n"), nil
}

// explainPrefix returns the EXPLAIN prefix for format and options on d, as
// Django's explain_query_prefix of the base and the PostgreSQL operations.
func explainPrefix(d Dialect, format string, options map[string]any) (string, error) {
	features := dialectFeatures(d)
	if features.ExplainPrefix == "" {
		return "", errors.New("orm: This backend does not support explaining query execution.") //nolint:revive,staticcheck // Django's message
	}
	options = maps.Clone(options)
	var extra []string
	if slices.Contains(features.ExplainOptions, "SERIALIZE") {
		if v, ok := options["serialize"]; ok {
			delete(options, "serialize")
			if s, ok := v.(string); ok && (strings.EqualFold(s, "TEXT") || strings.EqualFold(s, "BINARY")) {
				extra = append(extra, "SERIALIZE "+strings.ToUpper(s))
			}
		}
	}
	if len(features.ExplainOptions) > 0 && len(options) > 0 {
		normalized := make(map[string]any, len(options))
		for name, v := range options {
			normalized[strings.ToUpper(name)] = v
		}
		options = normalized
		for _, name := range features.ExplainOptions {
			v, ok := options[name]
			if !ok {
				continue
			}
			delete(options, name)
			value := "false"
			if truthy(v) {
				value = "true"
			}
			extra = append(extra, name+" "+value)
		}
	}
	if format != "" && !slices.Contains(features.ExplainFormats, strings.ToUpper(format)) {
		msg := strings.ToUpper(format) + " is not a recognized format."
		if len(features.ExplainFormats) > 0 {
			msg += " Allowed formats: " + strings.Join(slices.Sorted(slices.Values(features.ExplainFormats)), ", ")
		} else {
			msg += " " + features.DisplayName + " does not support any formats."
		}
		return "", errors.New("orm: " + msg)
	}
	if len(options) > 0 {
		return "", errors.New("orm: Unknown options: " + strings.Join(slices.Sorted(maps.Keys(options)), ", ")) //nolint:revive,staticcheck // Django's message
	}
	prefix := features.ExplainPrefix
	if format != "" {
		extra = append(extra, "FORMAT "+format)
	}
	if len(extra) > 0 {
		prefix += " (" + strings.Join(extra, ", ") + ")"
	}
	return prefix, nil
}

// truthy reports whether v is true in Python's sense: not nil and not the
// zero value of its type.
func truthy(v any) bool {
	if v == nil {
		return false
	}
	return !reflect.ValueOf(v).IsZero()
}
