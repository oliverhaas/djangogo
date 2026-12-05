package orm

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/oliverhaas/djangogo/validators"
)

// M2M declares a many-to-many relation from the enclosing model to T, the
// counterpart of Django's ManyToManyField. It occupies no column on the
// declaring model's table; associations live in an auto-created join table
// ("<model_table>_<attr>") or an explicit intermediate model named by the
// through= tag option.
//
// Supported orm struct tag options:
//   - related_name=<name>        reverse accessor name on T (default "<source>_set"; "+" suppresses reverse access)
//   - related_query_name=<name>  reverse query lookup name on T
//   - through=<Model>            explicit intermediate model name or "<app>.<Model>" label
//   - through_fields=<src>,<dst> FK field names on the through model when multiple FKs target the same model
//   - symmetrical=true|false     for self-referential M2M only (default true for self-ref)
//   - db_table=<name>            override the auto-created join table name
//   - db_tablespace=<name>       tablespace of the indexes of the auto-created join table
//   - blank                      validation/form flag (blank=True)
//   - editable=true|false        form/admin flag
//   - verbose_name=<text>        human-readable field name
//   - help_text=<text>           form help text
type M2M[T any] struct{}

// relKind reports RelM2M so reflection recognizes many-to-many struct fields.
func (M2M[T]) relKind() RelKind { return RelM2M }

// relTarget reports the related target struct type.
func (M2M[T]) relTarget() reflect.Type { var z T; return reflect.TypeOf(z) }

// applyM2MTagOption applies one parsed orm tag token to an M2M field.
func applyM2MTagOption(f *Field, fieldName, token string) error {
	switch {
	case token == "blank":
		f.Blank = true
	case token == "editable=false":
		f.Editable = false
	case token == "editable=true":
		f.Editable = true
	case strings.HasPrefix(token, "editable="):
		return fmt.Errorf("orm: field %s: invalid %q: editable must be true or false", fieldName, token)
	case strings.HasPrefix(token, "verbose_name="):
		f.VerboseName = token[len("verbose_name="):]
	case strings.HasPrefix(token, "help_text="):
		f.HelpText = token[len("help_text="):]
	case strings.HasPrefix(token, "related_name="):
		rn := token[len("related_name="):]
		if rn == "" {
			return fmt.Errorf("orm: field %s: related_name must not be empty", fieldName)
		}
		f.Rel.RelatedName = rn
	case strings.HasPrefix(token, "related_query_name="):
		rqn := token[len("related_query_name="):]
		if rqn == "" {
			return fmt.Errorf("orm: field %s: related_query_name must not be empty", fieldName)
		}
		f.Rel.RelatedQueryName = rqn
	case strings.HasPrefix(token, "through="):
		th := strings.TrimSpace(token[len("through="):])
		if th == "" {
			return fmt.Errorf("orm: field %s: through must not be empty", fieldName)
		}
		f.Rel.ThroughName = th
	case strings.HasPrefix(token, "through_fields="):
		// A name left out stays "", and Resolve refuses it with Django's
		// message (fields.E337), as Django's through_fields=(None, "b").
		parts := strings.Split(token[len("through_fields="):], ",")
		if len(parts) > 2 {
			return fmt.Errorf("orm: field %s: through_fields must specify two comma-separated field names", fieldName)
		}
		for i, part := range parts {
			f.Rel.ThroughFields[i] = strings.TrimSpace(part)
		}
		f.Rel.throughFieldsSet = true
	case token == "symmetrical=true":
		f.Rel.Symmetrical = true
		f.Rel.symmetricalSet = true
	case token == "symmetrical=false":
		f.Rel.Symmetrical = false
		f.Rel.symmetricalSet = true
	case strings.HasPrefix(token, "symmetrical="):
		return fmt.Errorf("orm: field %s: invalid %q: symmetrical must be true or false", fieldName, token)
	case strings.HasPrefix(token, "db_constraint="):
		return applyDBConstraintTag(f, fieldName, token)
	case strings.HasPrefix(token, "db_table="):
		tbl := strings.TrimSpace(token[len("db_table="):])
		if tbl == "" {
			return fmt.Errorf("orm: field %s: db_table must not be empty", fieldName)
		}
		f.Rel.DBTable = tbl
	case strings.HasPrefix(token, "db_tablespace="):
		return applyDBTablespaceTag(f, fieldName, token)
	case token == "pk", token == "unique", token == "index", token == "null", token == "null=true", token == "null=false",
		strings.HasPrefix(token, "column="), strings.HasPrefix(token, "on_delete="),
		token == "type=text", strings.HasPrefix(token, "max_length="),
		token == "auto_now", token == "auto_now_add", strings.HasPrefix(token, "default="),
		strings.HasPrefix(token, "db_comment="), strings.HasPrefix(token, "db_collation="),
		strings.HasPrefix(token, "db_type="):
		return fmt.Errorf("orm: field %s: %q is not valid on a many-to-many field", fieldName, token)
	default:
		return fmt.Errorf("orm: field %s: unknown tag option %q", fieldName, token)
	}
	return nil
}

// resolveM2MRelations links every M2M field to its target model and resolves
// or synthesizes its intermediate (through) model. Existing auto-created
// through models are cleared first so Resolve remains idempotent.
func (r *Registry) resolveM2MRelations() error {
	r.autoThroughModels = nil

	for _, m := range r.models {
		if m.Proxy() {
			// The fields of a proxy model share the relation of the concrete
			// model, which this loop resolves.
			continue
		}
		for _, f := range m.m2mFields {
			if f.inheritedFrom != nil {
				// The field shares the relation of the parent field.
				continue
			}
			tm, ok := r.byType[f.Rel.targetType]
			if !ok {
				return fmt.Errorf(
					"orm: model %s field %s references unregistered model %s",
					m.name, f.Name, f.Rel.targetType,
				)
			}
			f.Rel.Target = tm
			if m.swapped != "" {
				// A swapped model has no table, and so no join table, as
				// Django creates no intermediary model for it.
				continue
			}
			if f.Rel.ThroughName != "" && f.Rel.DBTable != "" {
				return fmt.Errorf("orm: model %s field %s: Cannot specify a db_table if an intermediary model is used.", m.name, f.Name) //nolint:revive,staticcheck // Django's message
			}
			if f.Rel.ThroughName != "" && f.Rel.NoDBConstraint {
				return fmt.Errorf("orm: model %s field %s: cannot specify both through and db_constraint=false", m.name, f.Name)
			}
			if m == tm {
				if !f.Rel.symmetricalSet {
					f.Rel.Symmetrical = true
				}
			} else if f.Rel.Symmetrical {
				return fmt.Errorf("orm: model %s field %s: symmetrical=true is only valid on self-referential M2M fields", m.name, f.Name)
			}

			if f.Rel.ThroughName != "" {
				if err := r.resolveExplicitThrough(m, f, tm); err != nil {
					return err
				}
				continue
			}

			through, srcField, dstField := synthesizeThroughModel(m, f, tm)
			f.Rel.AutoCreated = true
			f.Rel.Through = through
			f.Rel.SourceField = srcField
			f.Rel.TargetField = dstField
			r.autoThroughModels = append(r.autoThroughModels, through)
		}
	}
	return r.bindThroughs()
}

// lookupThroughModel resolves a through= name against r, preferring the
// declaring model's app when no app prefix is present.
func (r *Registry) lookupThroughModel(declaring *Model, throughName string) (*Model, bool) {
	if strings.Contains(throughName, ".") {
		return r.Get(throughName)
	}
	if declaring.app != "" {
		if m, ok := r.byLabel[declaring.app+"."+throughName]; ok {
			return m, true
		}
	}
	return r.Get(throughName)
}

// resolveExplicitThrough validates and attaches an explicit through= model and
// its source and target foreign keys to f.Rel. It refuses the intermediate
// models that Django's checks report, with Django's messages: a model that
// is not registered (fields.E331), foreign keys that are ambiguous or
// missing (fields.E333 to fields.E336) and through fields that are left out
// (fields.E337), unknown (fields.E338) or no foreign keys to the expected
// models (fields.E339). A self-referential intermediate model also needs two
// foreign keys to the model, which Django leaves to the queries.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func (r *Registry) resolveExplicitThrough(src *Model, f *Field, target *Model) error {
	prefix := fmt.Sprintf("orm: model %s field %s: ", src.name, f.Name)
	through, ok := r.lookupThroughModel(src, f.Rel.ThroughName)
	if !ok {
		return fmt.Errorf("%sField specifies a many-to-many relation through model '%s', which has not been installed.", prefix, f.Rel.ThroughName)
	}
	label := src.Label() + "." + f.Attr
	var srcField, dstField *Field
	switch {
	case f.Rel.throughFieldsSet:
		if f.Rel.ThroughFields[0] == "" || f.Rel.ThroughFields[1] == "" {
			return fmt.Errorf("%sField specifies 'through_fields' but does not provide the names of the two link fields "+
				"that should be used for the relation through model '%s'.", prefix, through.Label())
		}
		var srcErr, dstErr error
		srcField, srcErr = throughFK(through, f.Rel.ThroughFields[0], src)
		dstField, dstErr = throughFK(through, f.Rel.ThroughFields[1], target)
		var errs []error
		for _, err := range []error{srcErr, dstErr} {
			if err != nil {
				errs = append(errs, fmt.Errorf("%s%w", prefix, err))
			}
		}
		if len(errs) > 0 {
			return errors.Join(errs...)
		}
	case src == target:
		matches := throughFKsTo(through, src)
		if len(matches) > 2 {
			return fmt.Errorf("%sThe model is used as an intermediate model by '%s', but it has more than two foreign keys "+
				"to '%s', which is ambiguous. You must specify which two foreign keys Django should use via the "+
				"through_fields keyword argument. Use through_fields to specify which two foreign keys Django should use.",
				prefix, label, src.name)
		}
		if len(matches) < 2 {
			return fmt.Errorf("%sthrough model %s must have two foreign keys to %s", prefix, through.name, src.name)
		}
		srcField, dstField = matches[0], matches[1]
	default:
		srcMatches, dstMatches := throughFKsTo(through, src), throughFKsTo(through, target)
		var errs []error
		if len(srcMatches) > 1 {
			errs = append(errs, fmt.Errorf("%sThe model is used as an intermediate model by '%s', but it has more than one "+
				"foreign key from '%s', which is ambiguous. You must specify which foreign key Django should use via the "+
				"through_fields keyword argument.", prefix, label, src.name))
		}
		if len(dstMatches) > 1 {
			errs = append(errs, fmt.Errorf("%sThe model is used as an intermediate model by '%s', but it has more than one "+
				"foreign key to '%s', which is ambiguous. You must specify which foreign key Django should use via the "+
				"through_fields keyword argument.", prefix, label, target.name))
		}
		if len(srcMatches) == 0 || len(dstMatches) == 0 {
			errs = append(errs, fmt.Errorf("%sThe model is used as an intermediate model by '%s', but it does not have "+
				"a foreign key to '%s' or '%s'.", prefix, label, src.name, target.name))
		}
		if len(errs) > 0 {
			return errors.Join(errs...)
		}
		srcField, dstField = srcMatches[0], dstMatches[0]
	}
	f.Rel.AutoCreated = false
	f.Rel.Through = through
	f.Rel.SourceField = srcField
	f.Rel.TargetField = dstField
	return nil
}

// throughFKsTo returns the foreign keys and one-to-one fields of through to
// target, in field order.
func throughFKsTo(through, target *Model) []*Field {
	var out []*Field
	for _, tf := range through.fields {
		if tf.Rel != nil && isForwardToOne(tf.Rel.Kind) && tf.Rel.Target == target {
			out = append(out, tf)
		}
	}
	return out
}

// throughFK returns the field of through that the through_fields= entry
// name names, which has to be a foreign key to want. The errors are
// Django's messages (fields.E338, fields.E339), with the foreign keys of
// through to want as the hint.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func throughFK(through *Model, name string, want *Model) (*Field, error) {
	var hint string
	if candidates := throughFKsTo(through, want); len(candidates) > 0 {
		names := make([]string, len(candidates))
		for i, c := range candidates {
			names[i] = c.Attr
		}
		hint = fmt.Sprintf(" Did you mean one of the following foreign keys to '%s': %s?", want.name, strings.Join(names, ", "))
	}
	tf, ok := resolveMetaField(name, through.byName, through.byAttr, through.byColumn)
	if !ok {
		return nil, fmt.Errorf("The intermediary model '%s' has no field '%s'.%s", through.Label(), name, hint)
	}
	if tf.Rel == nil || !isForwardToOne(tf.Rel.Kind) || tf.Rel.Target != want {
		return nil, fmt.Errorf("'%s.%s' is not a foreign key to '%s'.%s", through.name, name, want.name, hint)
	}
	return tf, nil
}

// fkKindForPK returns the column Kind for a foreign key referencing pk.
func fkKindForPK(pk *Field) Kind {
	if pk == nil || pk.Kind == KindAuto {
		return KindInt
	}
	return pk.Kind
}

// synthesizeThroughModel constructs the synthetic auto-created intermediate
// *Model for an M2M field, matching Django's naming for table, columns,
// related names, verbose names and unique_together constraints. The join
// table is managed unless both models are unmanaged, as in Django's
// create_many_to_many_intermediary_model.
func synthesizeThroughModel(src *Model, f *Field, target *Model) (through *Model, srcField, dstField *Field) {
	table := f.Rel.DBTable
	if table == "" {
		table = src.Table() + "_" + f.Attr
	}

	srcLower := strings.ToLower(src.name)
	dstLower := strings.ToLower(target.name)
	var srcAttr, dstAttr, srcFieldName, dstFieldName string
	if srcLower == dstLower {
		srcAttr = "from_" + srcLower
		dstAttr = "to_" + dstLower
		srcFieldName = "From" + src.name
		dstFieldName = "To" + target.name
	} else {
		srcAttr = srcLower
		dstAttr = dstLower
		srcFieldName = src.name
		dstFieldName = target.name
	}

	srcPK := targetRootKey(src.PrimaryKey())
	dstPK := targetRootKey(target.PrimaryKey())

	// The foreign keys are editable and hidden from their targets by the
	// related name "<through>+", as in Django; an inline formset of a bound
	// through type takes its prefix from that name.
	throughName := src.name + "_" + f.Attr
	idField := &Field{
		Name:       "ID",
		Attr:       "id",
		Column:     "id",
		Kind:       KindAuto,
		PrimaryKey: true,
		Editable:   true,
	}
	srcCol := srcAttr + "_id"
	srcField = &Field{
		Name:     srcFieldName,
		Attr:     srcAttr,
		Column:   srcCol,
		Editable: true,
		Rel: &Relation{
			Kind:           RelFK,
			Column:         srcCol,
			OnDelete:       OnDeleteCascade,
			NoDBConstraint: f.Rel.NoDBConstraint,
			RelatedName:    throughName + "+",
			targetType:     src.goType,
			Target:         src,
		},
	}
	applyFKTargetKind(srcField, srcPK)
	dstCol := dstAttr + "_id"
	dstField = &Field{
		Name:     dstFieldName,
		Attr:     dstAttr,
		Column:   dstCol,
		Editable: true,
		Rel: &Relation{
			Kind:           RelFK,
			Column:         dstCol,
			OnDelete:       OnDeleteCascade,
			NoDBConstraint: f.Rel.NoDBConstraint,
			RelatedName:    throughName + "+",
			targetType:     target.goType,
			Target:         target,
		},
	}
	applyFKTargetKind(dstField, dstPK)
	srcField.DBTablespace = f.DBTablespace
	dstField.DBTablespace = f.DBTablespace

	fields := []*Field{idField, srcField, dstField}
	byName := map[string]*Field{idField.Name: idField, srcField.Name: srcField, dstField.Name: dstField}
	byAttr := map[string]*Field{idField.Attr: idField, srcField.Attr: srcField, dstField.Attr: dstField}
	byColumn := map[string]*Field{idField.Column: idField, srcField.Column: srcField, dstField.Column: dstField}

	through = &Model{
		app:         src.app,
		name:        throughName,
		table:       table,
		fields:      fields,
		pk:          idField,
		byName:      byName,
		byAttr:      byAttr,
		byColumn:    byColumn,
		autoCreated: true,
		unmanaged:   src.unmanaged && target.unmanaged,
		// Django's migrations create the join table with the table of src,
		// so a database that src does not fit gets neither.
		requiredDBFeatures: src.requiredDBFeatures,
		requiredDBVendor:   src.requiredDBVendor,
		// The join table goes to the tablespace of the table of src, and
		// its indexes to the one of the field, as in Django.
		tablespace:             src.Tablespace(),
		defaultIndexTablespace: src.defaultIndexTablespace,
		uniqueTogether:         [][]string{{srcField.Name, dstField.Name}},
		// Django names the relationship by the lowercase model names, the
		// attribute names of the foreign keys.
		verboseName:       srcAttr + "-" + dstAttr + " relationship",
		verboseNamePlural: srcAttr + "-" + dstAttr + " relationships",
	}
	for _, f := range fields {
		f.owner = through
	}
	return through, srcField, dstField
}

// extractModelPK reads the primary key value of struct value sv for any
// supported primary-key field kind (integer, O2O, string, UUID, etc.),
// reporting whether the primary key is unset (zero).
func extractModelPK(m *Model, sv reflect.Value) (val any, zero bool, err error) {
	pk := m.PrimaryKey()
	if pk == nil {
		return nil, true, fmt.Errorf("orm: model %s has no primary key", m.Name())
	}
	val, zero = fieldKey(pk, sv)
	return val, zero, nil
}

// fieldKey reads the value of the key field pk of struct value sv as
// extractModelPK does, reporting whether it is unset (zero).
func fieldKey(pk *Field, sv reflect.Value) (val any, zero bool) {
	fv := sv.FieldByIndex(pk.Index)
	// The parent link of a model with a parent model holds the primary key
	// of the parent, a plain value without a Key method.
	if keyed, ok := fv.Interface().(interface{ Key() any }); ok && pk.Rel != nil {
		key := keyed.Key()
		return key, key == nil
	}
	return keyValue(fv)
}

// keyValue returns the value of fv, the field of a key, reporting whether
// it is unset. The field of a nullable key, such as the *string of a
// to_field= target, is unset when nil and holds the value it points at.
func keyValue(fv reflect.Value) (val any, zero bool) {
	switch fv.Kind() {
	case reflect.Pointer:
		if fv.IsNil() {
			return nil, true
		}
		val, _ = keyValue(fv.Elem())
		return val, false
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n := fv.Int()
		return n, n == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n := int64(fv.Uint())
		return n, n == 0
	case reflect.String:
		s := fv.String()
		return s, s == ""
	default:
		return fv.Interface(), fv.IsZero()
	}
}

// cannotAddNone returns Django's error for an object of m, the struct value
// obj, whose value for throughFK, the foreign key of the through model to
// m, is nil.
func cannotAddNone(m *Model, obj reflect.Value, throughFK *Field) error {
	return fmt.Errorf("orm: Cannot add \"<%s: %s>\": the value for field \"%s\" is None", //nolint:revive,staticcheck // Django's message
		m.Name(), Label(m, obj.Interface()), throughFK.Attr)
}

// normalizeKeyArg converts a caller-supplied value of the field key of
// targetModel (int, int64, numeric string, string, UUID, or model instance)
// into a canonical Go key. The key is the target key of an M2M relation: the
// primary key, or the field of the to_field of throughFK, the foreign key of
// the through model to targetModel.
func normalizeKeyArg(reg *Registry, targetModel *Model, key, throughFK *Field, raw any) (any, error) {
	if raw == nil {
		return nil, fmt.Errorf("orm: M2M primary key must not be nil")
	}
	if m, ok := reg.ModelOf(raw); ok {
		if m != targetModel {
			return nil, fmt.Errorf("orm: '%s' instance expected, got %s", targetModel.Name(), m.Name())
		}
		rv := reflect.ValueOf(raw)
		if rv.Kind() == reflect.Pointer {
			if rv.IsNil() {
				return nil, fmt.Errorf("orm: '%s' instance must not be nil", targetModel.Name())
			}
			rv = rv.Elem()
		}
		val, zero := fieldKey(key, rv)
		switch {
		case key.PrimaryKey && zero:
			return nil, fmt.Errorf("orm: cannot add unsaved %s instance; save it first", targetModel.Name())
		case val == nil:
			return nil, cannotAddNone(targetModel, rv, throughFK)
		}
		return val, nil
	}
	pkField := targetRootKey(key)
	if keyed, ok := raw.(interface{ Key() any }); ok {
		raw = keyed.Key()
		if raw == nil {
			return nil, fmt.Errorf("orm: M2M primary key must not be nil")
		}
	}
	if pkField.Kind == KindUUID {
		return toUUID(raw)
	}
	if valuer, ok := raw.(driver.Valuer); ok {
		v, err := valuer.Value()
		if err != nil {
			return nil, err
		}
		raw = v
	}
	switch pkField.Kind {
	case KindAuto, KindInt, KindSmallInt, KindBigInt, KindPositiveSmallInt, KindPositiveInt, KindPositiveBigInt:
		switch v := raw.(type) {
		case int64:
			return v, nil
		case int:
			return int64(v), nil
		case int32:
			return int64(v), nil
		case int16:
			return int64(v), nil
		case int8:
			return int64(v), nil
		case uint64:
			return int64(v), nil
		case uint:
			return int64(v), nil
		case uint32:
			return int64(v), nil
		case string:
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("orm: Field '%s' expected a number but got %s.", pkField.Attr, validators.PyRepr(v)) //nolint:revive,staticcheck // Django's message
			}
			return n, nil
		default:
			return nil, fmt.Errorf("orm: Field '%s' expected a number but got '%v'.", pkField.Attr, raw) //nolint:revive,staticcheck // Django's message
		}
	case KindChar, KindText, KindSlug, KindEmail, KindURL, KindFilePath:
		switch v := raw.(type) {
		case string:
			return v, nil
		case []byte:
			return string(v), nil
		default:
			return fmt.Sprint(v), nil
		}
	default:
		return raw, nil
	}
}

// ManyValues returns the related target primary keys for owner on the forward
// many-to-many field f. It is the reflection-friendly entry point used by
// forms and admin widgets that operate without a compile-time target type.
func ManyValues(ctx context.Context, db *DB, owner any, f *Field) ([]any, error) {
	if f == nil || f.Rel == nil || f.Rel.Kind != RelM2M {
		return nil, fmt.Errorf("orm: ManyValues requires an M2M field")
	}
	// An owner without a primary key has no related objects, as in Django's
	// ManyToManyField.value_from_object.
	if om, val, _, err := inspectOwner(db.Registry(), owner); err == nil {
		if _, zero := fieldKey(om.PrimaryKey(), val); zero {
			return []any{}, nil
		}
	}
	m, err := newDynamicManyManager(db, owner, f)
	if err != nil {
		return nil, err
	}
	// Django's value_from_object reads the related objects on the database
	// of a read of the target model.
	if m, err = m.routed(m.targetModel, false); err != nil {
		return nil, err
	}
	keys, err := m.fetchAllTargetPKs(ctx)
	if err != nil || m.targetFK.Rel.targetKey == nil || len(keys) == 0 {
		return keys, err
	}
	return newQuery(m.db, m.targetModel).filter(m.keyLookup(keys), false).pks(ctx)
}

// keysOfPKs returns the target keys of the target rows whose primary keys
// are pks, for a target foreign key with to_field.
func (c *manyCore) keysOfPKs(ctx context.Context, pks []any) ([]any, error) {
	if c.targetFK.Rel.targetKey == nil || len(pks) == 0 {
		return pks, nil
	}
	q := newHintedQuery(c.db, c.targetModel, c.hints).filter([]any{"pk__in", pks}, false)
	return (&ValuesListQuerySet{q: q.withValues([]string{c.targetKey.Attr})}).Flat(ctx)
}

// SetManyPKs replaces the related target primary keys for owner on the forward
// many-to-many field f, firing m2m_changed signals and honoring ManyOptions
// such as SetClear and ThroughDefaults. It is the reflection-friendly entry
// point used by ModelForm and admin widgets. For a through model whose
// foreign key to the target has a to_field, the signals get the values of
// that field, as in Django.
func SetManyPKs(ctx context.Context, db *DB, owner any, f *Field, pks []any, opts ...ManyOption) error {
	if f == nil || f.Rel == nil || f.Rel.Kind != RelM2M {
		return fmt.Errorf("orm: SetManyPKs requires an M2M field")
	}
	m, err := newDynamicManyManager(db, owner, f)
	if err != nil {
		return err
	}
	keys, err := m.keysOfPKs(ctx, pks)
	if err != nil {
		return err
	}
	return m.setPKs(ctx, keys, opts...)
}
