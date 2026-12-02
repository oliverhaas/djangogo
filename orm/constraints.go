package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/validators"
)

// defaultViolationMessage is the message of a violated constraint that sets
// no ViolationErrorMessage (Django's BaseConstraint.default_violation_error_message).
const defaultViolationMessage = "Constraint “%(name)s” is violated."

// Constraint is a table constraint of Meta.Constraints, a CheckConstraint or
// a UniqueConstraint (Django's BaseConstraint). Both work as a value or as a
// pointer.
type Constraint interface {
	// ConstraintName returns the name of the constraint in the database.
	ConstraintName() string
	// ViolationMessage returns the message of the validation error that
	// Validate reports, with "%(name)s" replaced by the constraint's name.
	ViolationMessage() string
	// Validate checks instance, a registered model of db, against the
	// constraint, as Django's constraint.validate(model, instance, exclude)
	// does. A violation is a *ValidationError. A constraint that refers to a
	// field named in exclude is skipped, and an instance with a set primary
	// key is not compared with its own row.
	Validate(ctx context.Context, db *DB, instance any, exclude ...string) error

	// prepare checks the options of the constraint for model m and returns
	// the copy that m keeps, named name, with its fields as Go names.
	prepare(m *Model, name string) (Constraint, error)
	// validate is Validate for a prepared constraint, with the exclusions
	// normalized to attribute names.
	validate(ctx context.Context, db *DB, m *Model, rv reflect.Value, exclude map[string]bool, adding bool) error
	// ddl returns the SQL of a prepared constraint: a table constraint of
	// CREATE TABLE, or a statement that runs after it. Both are empty when
	// the database cannot enforce the constraint.
	ddl(db *DB, m *Model) (tableDef, stmt string, err error)
}

// CheckConstraint requires every row of the table to meet Condition (Django's
// CheckConstraint). The database checks it on every write, and FullClean
// checks an instance before it is saved. As in SQL, a condition that is
// unknown because of a NULL value is met. FullClean skips a condition that
// holds a RawSQL expression, whose text names columns in place of the
// values of the instance.
type CheckConstraint struct {
	// Name is the name of the constraint in the database. "%(app_label)s"
	// and "%(class)s" are replaced by the lowercased app label and model name
	// when the model is registered.
	Name string
	// Condition is the condition every row meets. It refers to fields of the
	// model's own table only.
	Condition Cond
	// ViolationErrorCode is the code of the validation error of a violation.
	ViolationErrorCode string
	// ViolationErrorMessage overrides the message of the validation error of
	// a violation. "%(name)s" is replaced by the constraint's name.
	ViolationErrorMessage string
}

// Deferrable is when the database checks a deferrable unique constraint,
// Django's models.Deferrable. The zero value makes a constraint that is not
// deferrable, which the database checks after each statement.
type Deferrable int

const (
	// DeferrableDeferred checks the constraint when the transaction commits,
	// Django's Deferrable.DEFERRED, so a transaction can repeat a value
	// until it ends, as a swap of two values does.
	DeferrableDeferred Deferrable = iota + 1
	// DeferrableImmediate checks the constraint after each statement,
	// Django's Deferrable.IMMEDIATE, until SET CONSTRAINTS defers it for the
	// rest of a transaction.
	DeferrableImmediate
)

// UniqueConstraint requires the values of Fields, or of Expressions, to be
// unique across the rows of the table that meet Condition (Django's
// UniqueConstraint). Rows whose values hold a NULL never conflict, unless
// NullsNotDistinct is set.
type UniqueConstraint struct {
	// Name is the name of the constraint in the database, which takes the
	// placeholders of CheckConstraint.Name.
	Name string
	// Fields lists the fields whose values are unique together. Entries
	// accept Go struct names, attribute names, or column names.
	Fields []string
	// Expressions lists expressions whose values are unique together, such
	// as orm.Lower("name"), in place of Fields. orm.OrderBy(e.Desc()) orders
	// the index of e, which the uniqueness ignores.
	Expressions []Expr
	// Condition limits the constraint to the rows that meet it (a partial
	// unique index).
	Condition Cond
	// Deferrable makes the database check the constraint when the
	// transaction commits, or after each statement until SET CONSTRAINTS
	// defers it, Django's deferrable. PostgreSQL creates it; on SQLite,
	// which cannot, the constraint is validated by FullClean only and not
	// created in the database, as Django does. It does not combine with
	// Condition, Expressions, Include or OpClasses.
	Deferrable Deferrable
	// Include lists the fields that the unique index stores without making
	// them part of the uniqueness, Django's include, so that a query that
	// reads them can use the index alone. PostgreSQL writes them in
	// INCLUDE; on SQLite, which has no covering indexes, the constraint is
	// validated by FullClean only and not created in the database, as
	// Django does.
	Include []string
	// OpClasses names the PostgreSQL operator class of each entry of Fields,
	// such as "varchar_pattern_ops", Django's opclasses. Other databases
	// leave them out. It does not combine with Expressions.
	OpClasses []string
	// NullsNotDistinct makes NULL values equal to each other, so that two
	// rows with NULL in the same place conflict (Django's nulls_distinct=False).
	// PostgreSQL 15 enforces it; on SQLite, which cannot, the constraint is
	// validated by FullClean only and not created in the database, as Django
	// does.
	NullsNotDistinct bool
	// ViolationErrorCode is the code of the validation error of a violation.
	ViolationErrorCode string
	// ViolationErrorMessage overrides the message of the validation error of
	// a violation. Without it, a constraint on Fields without a Condition
	// reports the message of a unique field or of unique_together.
	ViolationErrorMessage string
}

// ConstraintName returns the name of the constraint.
func (c CheckConstraint) ConstraintName() string { return c.Name }

// ViolationMessage returns the message of a violation.
func (c CheckConstraint) ViolationMessage() string {
	return violationMessage(c.Name, c.ViolationErrorMessage)
}

// ContainsRawSQL reports whether the condition holds a RawSQL expression,
// at any depth. Validate does not check such a constraint, and the check
// framework warns about it (Django's models.W045).
func (c CheckConstraint) ContainsRawSQL() bool { return condHas(c.Condition, isRawSQL) }

// Validate checks instance against the constraint.
func (c CheckConstraint) Validate(ctx context.Context, db *DB, instance any, exclude ...string) error {
	return validateOne(ctx, db, c, c.Name, instance, exclude)
}

// ConstraintName returns the name of the constraint.
func (c UniqueConstraint) ConstraintName() string { return c.Name }

// ViolationMessage returns the message of a violation.
func (c UniqueConstraint) ViolationMessage() string {
	return violationMessage(c.Name, c.ViolationErrorMessage)
}

// Validate checks instance against the constraint.
func (c UniqueConstraint) Validate(ctx context.Context, db *DB, instance any, exclude ...string) error {
	return validateOne(ctx, db, c, c.Name, instance, exclude)
}

// violationMessage returns message, or the default message, with the name
// of the constraint filled in (Django's get_violation_error_message).
func violationMessage(name, message string) string {
	if message == "" {
		message = defaultViolationMessage
	}
	return validators.FormatMessage(message, map[string]any{"name": name})
}

// Constraints returns the constraints of Meta.Constraints, with their names
// and fields resolved as the model registered them.
func (m *Model) Constraints() []Constraint { return slices.Clone(m.constraints) }

// applyConstraints checks Meta.Constraints and stores them on m. It reports
// the bad field references of all constraints together, as Django's checks
// do.
func applyConstraints(m *Model, constraints []Constraint) error {
	if slices.Contains(constraints, nil) {
		return fmt.Errorf("orm: model %s: Meta.Constraints holds a nil constraint", m.name)
	}
	var refErrs []error
	for _, c := range constraints {
		if err := checkConstraintRefs(m, c); err != nil {
			refErrs = append(refErrs, err)
		}
	}
	if len(refErrs) > 0 {
		return fmt.Errorf("orm: model %s: %w", m.name, errors.Join(refErrs...))
	}
	seen := make(map[string]bool, len(constraints))
	for _, c := range constraints {
		name := strings.NewReplacer(
			"%(app_label)s", strings.ToLower(m.app),
			"%(class)s", strings.ToLower(m.name),
		).Replace(c.ConstraintName())
		prepared, err := c.prepare(m, name)
		if err != nil {
			return fmt.Errorf("orm: model %s: %w", m.name, err)
		}
		if seen[name] {
			return fmt.Errorf("orm: constraint name '%s' is not unique for model %s", name, m.Label())
		}
		seen[name] = true
		m.constraints = append(m.constraints, prepared)
	}
	return nil
}

// checkConstraintRefs checks the fields that constraint c of model m refers
// to, as Django's UniqueConstraint.check and BaseConstraint._check_references
// do. It reports every bad reference: a field that does not exist, a
// many-to-many field, a field of a parent model, and a key that joins over a
// relation. "pk" names the primary key.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func checkConstraintRefs(m *Model, c Constraint) error {
	var fields, keys []string
	add := func(list *[]string, name string) {
		if !slices.Contains(*list, name) {
			*list = append(*list, name)
		}
	}
	addKey := func(key string) error {
		add(&keys, key)
		return nil
	}
	noSubquery := func() error { return nil }
	switch c := c.(type) {
	case CheckConstraint:
		if walkKeys(c.Condition, nil, addKey, noSubquery) != nil {
			return nil //nolint:nilerr // prepare reports the error of the condition.
		}
	case UniqueConstraint:
		for _, name := range slices.Concat(c.Fields, c.Include) {
			add(&fields, name)
		}
		if walkKeys(c.Condition, c.Expressions, addKey, noSubquery) != nil {
			return nil //nolint:nilerr // prepare reports the error of the condition.
		}
	default:
		return nil
	}
	var errs []error
	for _, key := range keys {
		parts := strings.Split(key, lookupSep)
		if parts[0] != "pk" {
			add(&fields, parts[0])
		}
		if len(parts) == 1 {
			continue
		}
		f, ok := m.pk, m.pk != nil
		if parts[0] != "pk" {
			f, ok = resolveMetaField(parts[0], m.byName, m.byAttr, m.byColumn)
		}
		// A key joins when its first lookup is not one of a relation.
		if ok && f.Rel != nil && !slices.Contains(relationLookupNames, parts[1]) {
			errs = append(errs, fmt.Errorf("'constraints' refers to the joined field '%s'.", key))
		}
	}
	for _, name := range fields {
		if _, err := localMetaField(m, "constraints", name); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// prepare checks the condition of the constraint.
func (c CheckConstraint) prepare(_ *Model, name string) (Constraint, error) {
	if name == "" {
		return nil, errors.New("a check constraint must be named")
	}
	if c.Condition.err != nil {
		return nil, fmt.Errorf("check constraint %q: %w", name, c.Condition.err)
	}
	if c.Condition.empty() {
		return nil, fmt.Errorf("check constraint %q: CheckConstraint.Condition must not be empty", name)
	}
	c.Name = name
	return c, nil
}

// prepare checks the options of the constraint and resolves its fields.
func (c UniqueConstraint) prepare(m *Model, name string) (Constraint, error) {
	switch {
	case name == "":
		return nil, errors.New("A unique constraint must be named.") //nolint:revive,staticcheck // Django's message
	case len(c.Fields) == 0 && len(c.Expressions) == 0:
		return nil, errors.New("At least one field or expression is required to define a unique constraint.") //nolint:revive,staticcheck // Django's message
	case len(c.Fields) > 0 && len(c.Expressions) > 0:
		return nil, errors.New("UniqueConstraint.fields and expressions are mutually exclusive.") //nolint:revive,staticcheck // Django's message
	case c.Condition.err != nil:
		return nil, fmt.Errorf("unique constraint %q: %w", name, c.Condition.err)
	}
	if err := c.checkOptions(); err != nil {
		return nil, err
	}
	fields, err := constraintFieldNames(m, name, c.Fields)
	if err != nil {
		return nil, err
	}
	include, err := constraintFieldNames(m, name, c.Include)
	if err != nil {
		return nil, err
	}
	c.Name = name
	c.Fields = fields
	c.Include = include
	c.Expressions = slices.Clone(c.Expressions)
	c.OpClasses = slices.Clone(c.OpClasses)
	return c, nil
}

// checkOptions checks Deferrable, Include and OpClasses against the other
// options, as Django's UniqueConstraint.__init__ does.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func (c UniqueConstraint) checkOptions() error {
	deferred := c.Deferrable != 0
	switch {
	case !c.Condition.empty() && deferred:
		return errors.New("UniqueConstraint with conditions cannot be deferred.")
	case len(c.Include) > 0 && deferred:
		return errors.New("UniqueConstraint with include fields cannot be deferred.")
	case len(c.OpClasses) > 0 && deferred:
		return errors.New("UniqueConstraint with opclasses cannot be deferred.")
	case len(c.Expressions) > 0 && deferred:
		return errors.New("UniqueConstraint with expressions cannot be deferred.")
	case len(c.Expressions) > 0 && len(c.OpClasses) > 0:
		return errors.New("UniqueConstraint.opclasses cannot be used with expressions.")
	case c.Deferrable != 0 && c.Deferrable != DeferrableDeferred && c.Deferrable != DeferrableImmediate:
		return errors.New("UniqueConstraint.deferrable must be a Deferrable instance.")
	case len(c.OpClasses) > 0 && len(c.OpClasses) != len(c.Fields):
		return errors.New("UniqueConstraint.fields and UniqueConstraint.opclasses must have the same number of elements.")
	}
	return nil
}

// constraintFieldNames returns the Go names of the fields of m that refs
// names, for the constraint name.
func constraintFieldNames(m *Model, name string, refs []string) ([]string, error) {
	out := make([]string, len(refs))
	for i, ref := range refs {
		f, ok := resolveMetaField(ref, m.byName, m.byAttr, m.byColumn)
		if !ok {
			return nil, fmt.Errorf("unique constraint %q names unknown field %q", name, ref)
		}
		out[i] = f.Name
	}
	return out, nil
}

// validateOne runs the Validate method of a constraint that model m may not
// declare.
func validateOne(ctx context.Context, db *DB, c Constraint, name string, instance any, exclude []string) error {
	if db == nil {
		return errors.New("orm: Validate requires a non-nil *DB")
	}
	m, ok := db.Registry().ModelOf(instance)
	if !ok {
		return fmt.Errorf("orm: %T is not a registered model", instance)
	}
	rv, err := m.inspectInstance(instance)
	if err != nil {
		return err
	}
	prepared, err := c.prepare(m, name)
	if err != nil {
		return fmt.Errorf("orm: model %s: %w", m.name, err)
	}
	return prepared.validate(ctx, db, m, rv, m.normalizeExclude(exclude), instanceAdding(m, rv, cleanConfig{}))
}

// ValidateConstraints checks instance against the constraints of its model's
// Meta.Constraints and returns a dictionary *ValidationError of the
// violations, as Django's Model.validate_constraints(exclude=...) does. The
// error of a unique constraint on one field is stored under that field, and
// any other under NonFieldErrors. It takes WithExclude and WithAdding.
func ValidateConstraints(ctx context.Context, db *DB, instance any, opts ...CleanOption) error {
	if db == nil {
		return errors.New("orm: ValidateConstraints requires a non-nil *DB")
	}
	m, ok := db.Registry().ModelOf(instance)
	if !ok {
		return fmt.Errorf("orm: %T is not a registered model", instance)
	}
	return m.ValidateConstraints(ctx, db, instance, opts...)
}

// ValidateConstraints checks instance against the constraints of
// Meta.Constraints; see the function ValidateConstraints.
func (m *Model) ValidateConstraints(ctx context.Context, db *DB, instance any, opts ...CleanOption) error {
	cfg := defaultCleanConfig(opts)
	return validateConstraintsInternal(ctx, db, m, instance, m.normalizeExclude(cfg.exclude), cfg)
}

// validateConstraintsInternal checks instance against every constraint of m
// and of its parents under multi-table inheritance, as Django's
// Model.get_constraints lists them. The constraints of a parent are checked
// against the part of instance that holds the fields of the parent.
func validateConstraintsInternal(ctx context.Context, db *DB, m *Model, instance any, exclude map[string]bool, cfg cleanConfig) error {
	owners := append([]*Model{m}, m.Parents()...)
	if !slices.ContainsFunc(owners, func(o *Model) bool { return len(o.constraints) > 0 }) {
		return nil
	}
	rv, err := m.inspectInstance(instance)
	if err != nil {
		return err
	}
	adding := instanceAdding(m, rv, cfg)
	errs := map[string][]*ValidationError{}
	for _, owner := range owners {
		idx, ok := m.structIndex(owner)
		if !ok {
			return fmt.Errorf("orm: %s does not embed the struct of its parent %s", m.name, owner.name)
		}
		ov := rv.FieldByIndex(idx)
		for _, c := range owner.constraints {
			err := c.validate(ctx, db, owner, ov, exclude, adding)
			if err == nil {
				continue
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				return err
			}
			if u, ok := c.(UniqueConstraint); ok && ve.Code == "unique" && len(u.Fields) == 1 {
				attr := owner.byName[u.Fields[0]].Attr
				errs[attr] = append(errs[attr], ve)
				continue
			}
			errs = ve.UpdateErrorDict(errs)
		}
	}
	if len(errs) > 0 {
		return &ValidationError{Fields: errs}
	}
	return nil
}

// instanceAdding reports whether the instance is a new row: the WithAdding
// option when given, and otherwise whether its primary key is unset.
func instanceAdding(m *Model, rv reflect.Value, cfg cleanConfig) bool {
	if cfg.hasAdding {
		return cfg.adding
	}
	pk := m.PrimaryKey()
	return pk == nil || pkFieldIsZero(pk, rv.FieldByIndex(pk.Index))
}

// validate checks the condition against the values of the instance. A
// condition with RawSQL passes unchecked. Django runs it, fails on the
// column that its text names, and takes the database error for a pass.
func (c CheckConstraint) validate(ctx context.Context, db *DB, m *Model, rv reflect.Value, exclude map[string]bool, adding bool) error {
	if c.ContainsRawSQL() {
		return nil
	}
	skip, err := refsExcluded(m, c.Name, exclude, c.Condition)
	if err != nil || skip {
		return err
	}
	holds, err := holdsFor(ctx, db, m, rv, adding, c.Condition)
	if err != nil {
		return err
	}
	if !holds {
		return NewValidationError(c.ViolationMessage(), c.ViolationErrorCode)
	}
	return nil
}

// validate looks for another row with the values of the instance, as
// Django's UniqueConstraint.validate does.
func (c UniqueConstraint) validate(ctx context.Context, db *DB, m *Model, rv reflect.Value, exclude map[string]bool, adding bool) error {
	q := newQuery(db, m)
	if len(c.Fields) > 0 {
		args := make([]any, 0, 2*len(c.Fields))
		var generated []*Field
		for _, name := range c.Fields {
			f := m.byName[name]
			if exclude[f.Attr] {
				return nil
			}
			if f.Generated != nil {
				// The value of a generated field is its expression over
				// the values of the instance, compared below.
				skip, err := refsExcluded(m, c.Name, exclude, Cond{}, *f.Generated)
				if err != nil || skip {
					return err
				}
				generated = append(generated, f)
				continue
			}
			fv := rv.FieldByIndex(f.Index)
			if adding && f.usesDBDefault(fv) {
				// The row gets the database default, Django's
				// DatabaseDefault, which a lookup resolves to its
				// expression.
				args = append(args, attname(f), *f.DBDefault)
				continue
			}
			value, isNull, _ := fieldValueState(f, fv.Interface())
			if f.Kind == KindAuto && fv.IsZero() {
				isNull = true
			}
			switch {
			case isNull && !c.NullsNotDistinct:
				// Values that hold a NULL never conflict, since NULL is not
				// equal to NULL in SQL.
				return nil
			case isNull:
				args = append(args, attname(f)+lookupSep+lookupIsNull, true)
			default:
				args = append(args, attname(f), value)
			}
		}
		q = q.filter(args, false)
		if len(generated) > 0 {
			against, err := instanceValues(db, m, rv, adding)
			if err != nil {
				return err
			}
			conds := make([]any, 0, len(generated))
			for i, f := range generated {
				rhs, err := resolveAgainst(db, m, against, F(f.Attr))
				if err != nil {
					return err
				}
				conds = append(conds, c.match(q, i, F(f.Attr), rhs))
			}
			q = q.filter(conds, false)
		}
	} else {
		skip, err := refsExcluded(m, c.Name, exclude, Cond{}, c.Expressions...)
		if err != nil || skip {
			return err
		}
		against, err := instanceValues(db, m, rv, adding)
		if err != nil {
			return err
		}
		conds := make([]any, 0, len(c.Expressions))
		for i, e := range c.Expressions {
			if e.kind == exprOrderBy {
				// The direction of an expression only orders the index.
				e = *e.arg
			}
			rhs, err := resolveAgainst(db, m, against, e)
			if err != nil {
				return err
			}
			conds = append(conds, c.match(q, i, e, rhs))
		}
		q = q.filter(conds, false)
	}
	if pk := m.PrimaryKey(); !adding && pk != nil && !pkFieldIsZero(pk, rv.FieldByIndex(pk.Index)) {
		q = q.filter([]any{attname(pk), rv.FieldByIndex(pk.Index).Interface()}, true)
	}
	if c.Condition.empty() {
		exists, err := queryExists(ctx, q)
		if err != nil || !exists {
			return err
		}
		if len(c.Fields) > 0 && c.ViolationErrorMessage == "" {
			attrs := make([]string, len(c.Fields))
			for i, name := range c.Fields {
				attrs[i] = m.byName[name].Attr
			}
			return uniqueErrorMessage(m, attrs)
		}
		return NewValidationError(c.ViolationMessage(), c.ViolationErrorCode)
	}
	skip, err := refsExcluded(m, c.Name, exclude, c.Condition)
	if err != nil || skip {
		return err
	}
	// The instance conflicts when it meets the condition and another row
	// that meets it holds the same values.
	holds, err := holdsFor(ctx, db, m, rv, adding, c.Condition)
	if err != nil || !holds {
		return err
	}
	exists, err := queryExists(ctx, q.filter([]any{c.Condition}, false))
	if err != nil || !exists {
		return err
	}
	return NewValidationError(c.ViolationMessage(), c.ViolationErrorCode)
}

// match annotates q with lhs, an expression over the columns of a row, and
// rhs, its value for the instance, and returns the condition that a row
// holds the same value: an equal one, or, with NullsNotDistinct, NULL on
// both sides as well.
func (c UniqueConstraint) match(q *query, i int, lhs Expr, rhs sqlNode) Cond {
	// The names hold no "__", which would separate a lookup.
	lhsName := fmt.Sprintf("_constraint_%d", i)
	rhsName := lhsName + "_value"
	q.annotations = append(q.annotations,
		annotation{name: lhsName, expr: lhs, filters: len(q.filters)},
		annotation{name: rhsName, expr: Expr{kind: exprNode, node: rhs}, filters: len(q.filters)},
	)
	cond := Q(lhsName, F(rhsName))
	if c.NullsNotDistinct {
		cond = cond.Or(Q(lhsName+lookupSep+lookupIsNull, true, rhsName+lookupSep+lookupIsNull, true))
	}
	return cond
}

// constraintRef is a field that a constraint refers to: the first part of
// the key as written, and the field of the model's table it resolves to.
type constraintRef struct {
	name  string
	field *Field
}

// constraintRefs returns the fields that cond and exprs refer to. A
// reference to a field of another table is an error: a constraint applies to
// the rows of one table.
func constraintRefs(m *Model, name string, cond Cond, exprs ...Expr) ([]constraintRef, error) {
	var refs []constraintRef
	// add records the field of key, which may end in transforms and, in a
	// condition, a lookup.
	add := func(key string) error {
		p, err := resolvePath(m, strings.Split(key, lookupSep), pathNames{})
		if err != nil {
			return err
		}
		if len(p.hops) > 0 {
			return fmt.Errorf("orm: constraint %q refers to the joined field %q", name, key)
		}
		first, _, _ := strings.Cut(key, lookupSep)
		refs = append(refs, constraintRef{name: first, field: p.field})
		return nil
	}
	subquery := func() error { return fmt.Errorf("orm: constraint %q uses a subquery", name) }
	if err := walkKeys(cond, exprs, add, subquery); err != nil {
		return nil, err
	}
	return refs, nil
}

// walkKeys calls visit with the key of every field reference in cond and
// exprs, Django's _get_expr_references: the key of each lookup of a
// condition and the name of each F expression. It calls subquery for a
// subquery or an outer reference, and stops at the first error.
func walkKeys(cond Cond, exprs []Expr, visit func(key string) error, subquery func() error) error {
	var walkExpr func(e *Expr) error
	var walkCond func(c Cond) error
	walkExpr = func(e *Expr) error {
		if e == nil {
			return nil
		}
		switch e.kind {
		case exprField:
			return visit(e.key)
		case exprSubquery, exprOuterRef:
			return subquery()
		}
		for _, sub := range []*Expr{e.left, e.right, e.arg, e.def} {
			if err := walkExpr(sub); err != nil {
				return err
			}
		}
		for i := range e.args {
			if err := walkExpr(&e.args[i]); err != nil {
				return err
			}
		}
		for _, w := range e.whens {
			then := fieldOrExpr(w.Then)
			if err := walkCond(w.Cond); err != nil {
				return err
			}
			if err := walkExpr(&then); err != nil {
				return err
			}
		}
		if e.filter != nil {
			return walkCond(*e.filter)
		}
		return nil
	}
	walkCond = func(c Cond) error {
		if c.err != nil {
			return c.err
		}
		for _, ch := range c.children {
			switch {
			case ch.sub != nil:
				if err := walkCond(*ch.sub); err != nil {
					return err
				}
				continue
			case ch.expr != nil:
				if err := walkExpr(ch.expr); err != nil {
					return err
				}
				continue
			}
			if err := visit(ch.key); err != nil {
				return err
			}
			var err error
			switch v := ch.value.(type) {
			case Expr:
				err = walkExpr(&v)
			case *Expr:
				err = walkExpr(v)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := walkCond(cond); err != nil {
		return err
	}
	for i := range exprs {
		if err := walkExpr(&exprs[i]); err != nil {
			return err
		}
	}
	return nil
}

// refsExcluded reports whether cond or exprs refer to a field in exclude, which
// makes validation skip the constraint (Django's _expression_refs_exclude).
// "pk" is excluded by name only, as Django's map of field values keeps it.
func refsExcluded(m *Model, name string, exclude map[string]bool, cond Cond, exprs ...Expr) (bool, error) {
	refs, err := constraintRefs(m, name, cond, exprs...)
	if err != nil {
		return false, err
	}
	for _, r := range refs {
		if exclude[r.name] || (r.name != "pk" && exclude[r.field.Attr]) {
			return true, nil
		}
		// A generated field takes its value from the fields that its
		// expression reads.
		if r.field.Generated != nil {
			if skip, err := refsExcluded(m, name, exclude, Cond{}, *r.field.Generated); err != nil || skip {
				return skip, err
			}
		}
	}
	return false, nil
}

// instanceValue is the value of a field of the instance that a constraint is
// checked against. It takes the place of the field's column, as the field
// values of Django's Q.check and UniqueConstraint.validate do.
type instanceValue struct {
	field *Field
	// value is the bound value, nil for NULL.
	value any
	// node is the database default of a new object that leaves the column
	// to it, an expression other than a literal, or nil.
	node sqlNode
}

// render writes the value as a parameter of the field's column type. A
// dialect that types its parameters by their context needs the cast where
// the value stands alone, as in "$1 IS NULL". SQLite compares a decimal,
// bound as text, as text, unless it is cast to a number (Django's
// SQLiteNumericMixin).
func (v *instanceValue) render(w *sqlWriter) {
	if v.node != nil {
		v.node.render(w)
		return
	}
	typ := ""
	if _, ok := w.d.(LiteralDialect); ok {
		typ = castType(w.d, v.field)
	} else if v.field.Kind == KindDecimal {
		typ = "NUMERIC"
	}
	if typ == "" {
		w.param(v.value)
		return
	}
	w.write("CAST(")
	w.param(v.value)
	w.write(" AS " + typ + ")")
}

// instanceValues returns the values of the fields of the instance rv. With
// adding, a field of the new object that leaves its column to its database
// default has that default, as Django's DatabaseDefault does. A generated
// field has its expression over the values of the other fields, as in
// Django's _get_field_expression_map.
func instanceValues(db *DB, m *Model, rv reflect.Value, adding bool) (map[*Field]*instanceValue, error) {
	d := db.Dialect()
	out := make(map[*Field]*instanceValue, len(m.fields))
	var generated []*Field
	for _, f := range m.fields {
		if f.Generated != nil {
			generated = append(generated, f)
			continue
		}
		fv := rv.FieldByIndex(f.Index)
		if adding && f.usesDBDefault(fv) {
			n, err := resolveDBDefault(d, f)
			if err != nil {
				return nil, err
			}
			if p, ok := n.(paramNode); ok {
				out[f] = &instanceValue{field: f, value: p.value}
			} else {
				out[f] = &instanceValue{field: f, node: n}
			}
			continue
		}
		var value any
		switch {
		case f.Kind == KindAuto && fv.IsZero():
			// An auto primary key that is not set yet is NULL.
		case f.Rel != nil && f.Rel.ParentLink && f.Rel.Target.pk.Kind == KindAuto && fv.IsZero():
			// The parent link of a child whose parent has no row yet is
			// NULL, as the auto primary key it reads.
		case f.Rel != nil:
			if pk, isNull, _ := fieldValueState(f, fv.Interface()); !isNull {
				value = pk
			}
		default:
			value = fv.Interface()
		}
		arg, err := bindField(d, f, value)
		if err != nil {
			return nil, err
		}
		out[f] = &instanceValue{field: f, value: arg}
	}
	for _, f := range generated {
		n, err := resolveAgainst(db, m, out, *f.Generated)
		if err != nil {
			return nil, fmt.Errorf("orm: generated field %s: %w", f.Name, err)
		}
		out[f] = &instanceValue{field: f, node: n}
	}
	return out, nil
}

// againstQuery returns a query on m whose columns of m's own table are the
// values of the instance rv.
func againstQuery(db *DB, m *Model, against map[*Field]*instanceValue) *query {
	q := newQuery(db, m)
	q.against = against
	return q
}

// resolveAgainst resolves e with the values of an instance in place of the
// columns.
func resolveAgainst(db *DB, m *Model, against map[*Field]*instanceValue, e Expr) (sqlNode, error) {
	q := againstQuery(db, m, against)
	c := &compiler{q: q, d: db.Dialect(), joins: newJoinSet(m), annots: map[string]sqlNode{}}
	return c.resolveExpr(e)
}

// errOverConstraint refuses a constraint condition against a window, which
// SQL computes after the rows it constrains.
var errOverConstraint = errors.New("orm: a constraint condition must not use a window expression")

// holdsFor reports whether the instance rv meets cond, a condition on the
// fields of m. The database evaluates it with the values of the instance in
// place of the columns, and a condition that is unknown because of a NULL
// holds, as it does for a CHECK constraint (Django's Q.check). adding
// reports that rv is a new object.
func holdsFor(ctx context.Context, db *DB, m *Model, rv reflect.Value, adding bool, cond Cond) (bool, error) {
	against, err := instanceValues(db, m, rv, adding)
	if err != nil {
		return false, err
	}
	c, err := againstQuery(db, m, against).filter([]any{cond}, false).at(ctx).compile()
	switch {
	case err != nil:
		return false, err
	case c.empty:
		return false, nil
	case c.where == nil && c.having == nil && c.qualify == nil:
		return true, nil
	case c.having != nil:
		return false, errors.New("orm: a constraint condition must not use an aggregate")
	case c.qualify != nil:
		return false, errOverConstraint
	}
	w := newSQLWriter(c.d)
	w.write("SELECT 1 WHERE COALESCE(")
	c.where.render(w)
	w.write(", TRUE)")
	rows, err := db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return false, fmt.Errorf("orm: check constraint condition on %s: %w", m.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	holds := rows.Next()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("orm: check constraint condition on %s: %w", m.Name(), err)
	}
	return holds, nil
}

// ddl returns the table constraint "CONSTRAINT name CHECK (condition)".
func (c CheckConstraint) ddl(db *DB, m *Model) (string, string, error) {
	cond, err := conditionSQL(db, m, c.Name, c.Condition)
	if err != nil {
		return "", "", err
	}
	d := db.Dialect()
	return "CONSTRAINT " + d.Quote(c.Name) + " CHECK (" + cond + ")", "", nil
}

// ddl returns the table constraint "CONSTRAINT name UNIQUE (columns)" of a
// constraint on fields, with its Deferrable, and otherwise a CREATE UNIQUE
// INDEX statement, which takes expressions, operator classes, included
// columns, NULLS NOT DISTINCT and a condition (Django's
// SchemaEditor._unique_sql). A deferrable constraint with NullsNotDistinct
// stays a table constraint, which can be deferred. Both are empty when the
// database cannot create the constraint (Django's _unique_supported).
func (c UniqueConstraint) ddl(db *DB, m *Model) (string, string, error) {
	d := db.Dialect()
	features := dialectFeatures(d)
	if c.NullsNotDistinct && !features.UniqueNullsNotDistinct ||
		c.Deferrable != 0 && !features.DeferrableUniqueConstraints ||
		len(c.Include) > 0 && !features.CoveringIndexes {
		return "", "", nil
	}
	cols := make([]string, 0, len(c.Fields)+len(c.Expressions))
	for i, name := range c.Fields {
		col := d.Quote(m.byName[name].Column)
		if features.IndexOpClasses && len(c.OpClasses) > 0 {
			col += " " + c.OpClasses[i]
		}
		cols = append(cols, col)
	}
	exprs, err := indexExpressionsSQL(db, m, c.Name, c.Expressions)
	if err != nil {
		return "", "", err
	}
	cols = append(cols, exprs...)
	nulls := ""
	if c.NullsNotDistinct {
		nulls = " NULLS NOT DISTINCT"
	}
	if c.Condition.empty() && len(c.Expressions) == 0 && len(c.Include) == 0 && len(c.OpClasses) == 0 &&
		(!c.NullsNotDistinct || c.Deferrable != 0) {
		def := "CONSTRAINT " + d.Quote(c.Name) + " UNIQUE" + nulls + " (" + strings.Join(cols, ", ") + ")"
		switch c.Deferrable {
		case DeferrableDeferred:
			def += " DEFERRABLE INITIALLY DEFERRED"
		case DeferrableImmediate:
			def += " DEFERRABLE INITIALLY IMMEDIATE"
		}
		return def, "", nil
	}
	stmt := "CREATE UNIQUE INDEX " + d.Quote(c.Name) + " ON " + d.Quote(m.Table()) + " (" + strings.Join(cols, ", ") + ")"
	if len(c.Include) > 0 {
		include := make([]string, len(c.Include))
		for i, name := range c.Include {
			include[i] = d.Quote(m.byName[name].Column)
		}
		stmt += " INCLUDE (" + strings.Join(include, ", ") + ")"
	}
	stmt += nulls
	if !c.Condition.empty() {
		cond, err := conditionSQL(db, m, c.Name, c.Condition)
		if err != nil {
			return "", "", err
		}
		stmt += " WHERE " + cond
	}
	return "", stmt, nil
}

// conditionSQL renders cond, a condition on the fields of m's table, for a
// schema statement: the columns unqualified and the values as literals.
func conditionSQL(db *DB, m *Model, name string, cond Cond) (string, error) {
	if _, err := constraintRefs(m, name, cond); err != nil {
		return "", err
	}
	c, err := newQuery(db, m).filter([]any{cond}, false).compile()
	switch {
	case err != nil:
		return "", err
	case c.empty:
		return "", fmt.Errorf("orm: the condition of constraint %q matches no row", name)
	case c.having != nil:
		return "", errors.New("orm: a constraint condition must not use an aggregate")
	case c.qualify != nil:
		return "", errOverConstraint
	case c.where == nil:
		return "", fmt.Errorf("orm: the condition of constraint %q matches every row", name)
	}
	w := newSQLWriter(c.d)
	w.ddl = true
	c.where.render(w)
	if w.err != nil {
		return "", fmt.Errorf("orm: constraint %q: %w", name, w.err)
	}
	return w.String(), nil
}

// constraintsDDL returns the table constraints of m's Meta.Constraints for
// CREATE TABLE and the statements that create the others after it.
func (db *DB) constraintsDDL(m *Model) (tableDefs, stmts []string, err error) {
	for _, c := range m.constraints {
		def, stmt, err := c.ddl(db, m)
		if err != nil {
			return nil, nil, fmt.Errorf("orm: create table %s: %w", m.Table(), err)
		}
		if def != "" {
			tableDefs = append(tableDefs, def)
		}
		if stmt != "" {
			stmts = append(stmts, stmt)
		}
	}
	return tableDefs, stmts, nil
}
