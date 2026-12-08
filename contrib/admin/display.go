package admin

import (
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/internal/naming"
	"github.com/oliverhaas/djangogo/internal/pyjson"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// resolvedColumn describes one column in a changelist's ListDisplay after
// resolving field names, relation paths, "__str__", or custom DisplayColumns.
type resolvedColumn struct {
	// rawName is the entry as written in ModelAdmin.ListDisplay.
	rawName string
	// cssName is the normalized CSS identifier used in column-<name> / field-<name>.
	cssName string
	// label is the column header text.
	label string
	// orderField is the ORM OrderBy key for sorting this column, or "" if unsortable.
	orderField string
	// orderExpr is the expression that sorts this column in place of
	// orderField (DisplayColumn.OrderExpr), or nil.
	orderExpr any
	// field is the direct model field when this column is a local field.
	field *orm.Field
	// pathSteps holds the sequence of concrete fields along a "__"-spanning FK/O2O path.
	pathSteps []*orm.Field
	// pathModels holds the owning *orm.Model of each step in pathSteps.
	pathModels []*orm.Model
	// isStr reports whether this column renders the object's string representation.
	isStr bool
	// isActionCheckbox reports whether this column is the leading selection checkbox.
	isActionCheckbox bool
	// custom holds the custom DisplayColumn definition when matched in ModelAdmin.DisplayColumns.
	custom *DisplayColumn
	// method is the model method the column shows: of a name that is no
	// field, or of a DisplayColumns entry without a Value.
	method *modelMethod
	// keyColumn reports a column that names the column of a foreign key,
	// such as "site_id": it shows the raw key, as Django shows the attribute
	// of a FieldIsAForeignKeyColumnName.
	keyColumn bool
	// reverse is the reverse one-to-one relation that the column shows, such
	// as "restaurant" of a place: the related object or the empty value.
	reverse *orm.ReverseRelation
	// gfk is the generic foreign key the column shows the object of, or nil.
	// The changelist prefetches the objects.
	gfk *orm.PrivateField
}

// modelMethod is a method of a model that ListDisplay and ReadonlyFields can
// name, Django's model method or property: exported, without arguments, and
// with one result or a result and an error. A name refers to it by its Go
// name or in snake_case, as a template does: ModelYear is model_year.
type modelMethod struct {
	// name is the snake_case name of the method.
	name string
	// index is the index of the method in the method set of the pointer to
	// the model.
	index int
	// withErr reports whether the method returns an error as well.
	withErr bool
}

// errorType is the type of the error result of a model method.
var errorType = reflect.TypeFor[error]()

// findModelMethod returns the method of m that name refers to. String is no
// such method: "__str__" names it.
func findModelMethod(m *orm.Model, name string) (modelMethod, bool) {
	t := reflect.PointerTo(m.GoType())
	for i := range t.NumMethod() {
		meth := t.Method(i)
		key := naming.SnakeCase(meth.Name)
		if meth.Name == "String" || (name != meth.Name && name != key) {
			continue
		}
		// The receiver is the first input of a method taken from a type.
		mt := meth.Type
		if mt.NumIn() != 1 {
			return modelMethod{}, false
		}
		switch {
		case mt.NumOut() == 1:
			return modelMethod{name: key, index: i}, true
		case mt.NumOut() == 2 && mt.Out(1) == errorType:
			return modelMethod{name: key, index: i, withErr: true}, true
		}
		return modelMethod{}, false
	}
	return modelMethod{}, false
}

// call calls the method on obj, a pointer to the model.
func (mm modelMethod) call(obj any) (any, error) {
	res := reflect.ValueOf(obj).Method(mm.index).Call(nil)
	if mm.withErr && !res[1].IsNil() {
		err, _ := res[1].Interface().(error)
		return nil, err
	}
	return res[0].Interface(), nil
}

// value returns the value that a DisplayColumn or model method column shows
// for obj: the result of the Value of the DisplayColumn, of the model
// method, or nil.
func (col resolvedColumn) value(obj any) (any, error) {
	switch {
	case col.custom != nil && col.custom.Value != nil:
		return col.custom.Value(obj), nil
	case col.method != nil:
		return col.method.call(obj)
	}
	return nil, nil
}

// resolveModelField looks up a concrete field on m by Go struct name, attribute
// name, column name, or "pk".
func resolveModelField(m *orm.Model, name string) (*orm.Field, bool) {
	if name == "pk" {
		pk := m.PrimaryKey()
		return pk, pk != nil
	}
	if f, ok := m.FieldByName(name); ok {
		return f, true
	}
	if f, ok := m.FieldByAttr(name); ok {
		return f, true
	}
	if f, ok := m.FieldByColumn(name); ok {
		return f, true
	}
	if attr, ok := strings.CutSuffix(name, "_id"); ok {
		if f, found := m.FieldByAttr(attr); found && f.Rel != nil {
			return f, true
		}
	}
	return nil, false
}

// normalizeFieldPath translates a field name or "__"-separated path whose
// segments may use Go struct field names (e.g. "Author__Name") into ORM
// snake_case attribute paths ("author__name").
func normalizeFieldPath(m *orm.Model, raw string) string {
	if m == nil || raw == "" {
		return raw
	}
	desc := strings.HasPrefix(raw, "-")
	bare := strings.TrimPrefix(raw, "-")
	parts := strings.Split(bare, "__")
	cur := m
	out := make([]string, len(parts))
	for i, part := range parts {
		if cur == nil {
			out[i] = part
			continue
		}
		if part == "pk" {
			out[i] = "pk"
			continue
		}
		if f, ok := cur.FieldByName(part); ok {
			out[i] = f.Attr
			if f.Rel != nil && f.Rel.Target != nil {
				cur = f.Rel.Target
			} else {
				cur = nil
			}
			continue
		}
		if f, ok := cur.FieldByAttr(part); ok {
			out[i] = f.Attr
			if f.Rel != nil && f.Rel.Target != nil {
				cur = f.Rel.Target
			} else {
				cur = nil
			}
			continue
		}
		if f, ok := cur.ManyToManyField(part); ok {
			out[i] = f.Attr
			if f.Rel != nil && f.Rel.Target != nil {
				cur = f.Rel.Target
			} else {
				cur = nil
			}
			continue
		}
		if info, ok := orm.ResolveLookupPath(cur, part); ok && info.Reverse != nil {
			out[i] = info.Reverse.QueryName
			cur = info.TargetModel
			continue
		}
		out[i] = part
		cur = nil
	}
	joined := strings.Join(out, "__")
	if desc {
		return "-" + joined
	}
	return joined
}

// resolveDisplayColumn resolves one entry of ModelAdmin.ListDisplay into a
// resolvedColumn. Returns ok=false for unrecognized names.
func resolveDisplayColumn(e *entry, name string) (resolvedColumn, bool) {
	if name == "action_checkbox" {
		return resolvedColumn{
			rawName:          name,
			cssName:          "action-checkbox",
			isActionCheckbox: true,
		}, true
	}
	if name == "__str__" {
		singular, _ := modelVerboseNames(e.model)
		return resolvedColumn{
			rawName: name,
			cssName: "__str__",
			label:   capFirst(singular),
			isStr:   true,
		}, true
	}
	if col, ok := e.admin.DisplayColumns[name]; ok {
		c := col
		// The changelist template applies capfirst to the header, as
		// Django's change_list_results.html does.
		label := capFirst(c.Description)
		if label == "" {
			label = prettyName(name)
		}
		orderField := ""
		if c.OrderField != "" {
			orderField = normalizeFieldPath(e.model, c.OrderField)
		}
		col := resolvedColumn{
			rawName:    name,
			cssName:    name,
			label:      label,
			orderField: orderField,
			orderExpr:  c.OrderExpr,
			custom:     &c,
		}
		if c.Value == nil {
			if mm, ok := findModelMethod(e.model, name); ok {
				col.method = &mm
			}
		}
		return col, true
	}
	if f, ok := resolveModelField(e.model, name); ok {
		// The column of a foreign key, such as "site_id", is Django's
		// FieldIsAForeignKeyColumnName: its label is the pretty name, it
		// shows the raw key, and it does not sort.
		if isRelationColumnName(f, name) {
			return resolvedColumn{
				rawName:   name,
				cssName:   name,
				label:     prettyName(name),
				field:     f,
				keyColumn: true,
			}, true
		}
		return resolvedColumn{
			rawName:    name,
			cssName:    f.Attr,
			label:      fieldLabel(f),
			orderField: f.Attr,
			field:      f,
		}, true
	}
	// A reverse one-to-one relation shows the related object, as Django's
	// list_display shows the accessor of a OneToOneRel. Its header is the
	// verbose name of the related model, and it sorts by the relation.
	if rev, ok := e.model.ReverseRelation(name); ok && rev.Kind == orm.RelO2O {
		singular, _ := modelVerboseNames(rev.Source)
		return resolvedColumn{
			rawName:    name,
			cssName:    name,
			label:      capFirst(singular),
			orderField: rev.QueryName,
			reverse:    rev,
		}, true
	}
	// A generic foreign key shows the object it refers to, as Django's
	// lookup_field reads the attribute. It has the pretty name and does not
	// sort.
	if pf, ok := e.model.PrivateField(name); ok && pf.Type == reflect.TypeFor[contenttypes.GenericForeignKey]() {
		return resolvedColumn{
			rawName: name,
			cssName: pf.Attr,
			label:   prettyName(pf.Attr),
			gfk:     pf,
		}, true
	}
	// A model method that no DisplayColumns entry describes has its pretty
	// name and does not sort, as a method without @admin.display.
	if mm, ok := findModelMethod(e.model, name); ok {
		return resolvedColumn{
			rawName: name,
			cssName: mm.name,
			label:   prettyName(mm.name),
			method:  &mm,
		}, true
	}
	// "__"-spanning forward FK/O2O path such as "parent__name" or "parent__parent__name".
	if strings.Contains(name, "__") {
		parts := strings.Split(name, "__")
		cur := e.model
		steps := make([]*orm.Field, 0, len(parts))
		models := make([]*orm.Model, 0, len(parts))
		normParts := make([]string, 0, len(parts))
		for i, part := range parts {
			if cur == nil {
				return resolvedColumn{}, false
			}
			f, ok := resolveModelField(cur, part)
			if !ok {
				return resolvedColumn{}, false
			}
			steps = append(steps, f)
			models = append(models, cur)
			normParts = append(normParts, f.Attr)
			if i < len(parts)-1 {
				if f.Rel == nil || (f.Rel.Kind != orm.RelFK && f.Rel.Kind != orm.RelO2O) || f.Rel.Target == nil {
					return resolvedColumn{}, false
				}
				cur = f.Rel.Target
			}
		}
		normPath := strings.Join(normParts, "__")
		// Django's label_for_field gives a path the pretty name of the
		// whole path, such as "Site  domain" for "site__domain".
		return resolvedColumn{
			rawName:    name,
			cssName:    normPath,
			label:      prettyName(name),
			orderField: normPath,
			pathSteps:  steps,
			pathModels: models,
		}, true
	}
	return resolvedColumn{}, false
}

// selectRelatedForColumns collects the forward FK/O2O and reverse O2O
// select_related paths needed to render cols without N+1 queries.
func selectRelatedForColumns(cols []resolvedColumn) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(path string) {
		if path != "" && !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}
	for _, col := range cols {
		if col.reverse != nil {
			add(col.reverse.QueryName)
			continue
		}
		if col.field != nil && col.field.Rel != nil && (col.field.Rel.Kind == orm.RelFK || col.field.Rel.Kind == orm.RelO2O) {
			add(col.field.Attr)
			continue
		}
		if len(col.pathSteps) > 0 {
			// Select every relation hop along the path; if the terminal field
			// itself is a forward FK/O2O, include it too.
			limit := len(col.pathSteps) - 1
			last := col.pathSteps[len(col.pathSteps)-1]
			if last.Rel != nil && (last.Rel.Kind == orm.RelFK || last.Rel.Kind == orm.RelO2O) {
				limit = len(col.pathSteps)
			}
			if limit > 0 {
				segs := make([]string, limit)
				for i := range limit {
					segs[i] = col.pathSteps[i].Attr
				}
				add(strings.Join(segs, "__"))
			}
		}
	}
	return out
}

// renderColumnCell renders one changelist cell as safe HTML (pre-escaped) and
// returns the extra CSS classes (such as "nowrap") for the cell. It returns
// the error of a model method, other than orm.ErrDoesNotExist, which shows
// the empty value as Django shows ObjectDoesNotExist. A datetime shows in
// the time zone loc.
func renderColumnCell(col resolvedColumn, obj any, m *orm.Model, emptyVal string, avoidLink bool, loc *time.Location) (string, []string, error) {
	if col.isStr {
		label := orm.Label(m, obj)
		if strings.TrimSpace(label) == "" {
			label = emptyVal
		}
		return forms.Escape(label), nil, nil
	}
	if col.custom != nil || col.method != nil {
		colEmpty, boolean := emptyVal, false
		if col.custom != nil {
			if col.custom.EmptyValue != "" {
				colEmpty = col.custom.EmptyValue
			}
			boolean = col.custom.Boolean
		}
		val, err := col.value(obj)
		if errors.Is(err, orm.ErrDoesNotExist) {
			return forms.Escape(colEmpty), nil, nil
		}
		if err != nil {
			return "", nil, err
		}
		// Django does not wrap a cell with a date or a time.
		var classes []string
		switch val.(type) {
		case time.Time, orm.Date, orm.Time:
			classes = []string{"nowrap"}
		}
		return formatDisplayValueHTML(inZone(val, loc), colEmpty, boolean), classes, nil
	}
	if col.reverse != nil {
		related, loaded := orm.CachedOne(m, obj, col.reverse.Name)
		if !loaded {
			return "", nil, fmt.Errorf("admin: the column %q of %s shows a reverse one-to-one relation; embed orm.RelCache in the model to load it",
				col.rawName, m.Label())
		}
		if related == nil {
			return forms.Escape(emptyVal), nil, nil
		}
		return formatDisplayValueHTML(orm.Label(col.reverse.Source, related), emptyVal, false), nil, nil
	}
	if col.gfk != nil {
		target, _ := contenttypes.GenericForeignKey{}.CachedObject(col.gfk, obj)
		if rv := reflect.ValueOf(target); !rv.IsValid() || (rv.Kind() == reflect.Pointer && rv.IsNil()) {
			return forms.Escape(emptyVal), nil, nil
		}
		if s, ok := target.(fmt.Stringer); ok {
			return formatDisplayValueHTML(s.String(), emptyVal, false), nil, nil
		}
		return formatDisplayValueHTML(target, emptyVal, false), nil, nil
	}
	if col.keyColumn {
		pk, ok := fkKey(reflect.ValueOf(obj).Elem().FieldByIndex(col.field.Index))
		if !ok {
			pk = nil
		}
		return formatDisplayValueHTML(pk, emptyVal, false), nil, nil
	}
	if col.field != nil {
		elem := reflect.ValueOf(obj).Elem()
		out, classes := formatFieldHTML(m, obj, col.field, elem.FieldByIndex(col.field.Index), emptyVal, avoidLink, loc)
		return out, classes, nil
	}
	if len(col.pathSteps) > 0 {
		curObj := obj
		for i, step := range col.pathSteps {
			rv := reflect.ValueOf(curObj)
			if !rv.IsValid() || (rv.Kind() == reflect.Pointer && rv.IsNil()) {
				return forms.Escape(emptyVal), nil, nil
			}
			if rv.Kind() == reflect.Pointer {
				rv = rv.Elem()
			}
			fv := rv.FieldByIndex(step.Index)
			if i == len(col.pathSteps)-1 {
				out, classes := formatFieldHTML(col.pathModels[i], curObj, step, fv, emptyVal, avoidLink, loc)
				return out, classes, nil
			}
			relObj, loaded := fkObject(fv)
			if !loaded || relObj == nil {
				return forms.Escape(emptyVal), nil, nil
			}
			curObj = relObj
		}
	}
	return forms.Escape(emptyVal), nil, nil
}

// formatFieldHTML formats a concrete model field value as HTML matching
// Django's display_for_field (the summary of the password of a user, choices
// via orm.GetDisplay, boolean icons, URL links, JSON, FK labels, empty value
// placeholder, and nowrap classes). A datetime shows in the time zone loc.
func formatFieldHTML(m *orm.Model, obj any, f *orm.Field, fv reflect.Value, emptyVal string, avoidLink bool, loc *time.Location) (string, []string) {
	// Django checks field.model == get_user_model(); a model of a user is
	// one that implements auth.BaseUser, the custom user models among them.
	if _, isUser := obj.(auth.BaseUser); isUser && f.Attr == "password" && fv.Kind() == reflect.String {
		return auth.RenderPasswordAsHash(fv.String()), nil
	}
	var extraClasses []string
	if f.Kind == orm.KindDate || f.Kind == orm.KindTime || (f.Rel != nil && (f.Rel.Kind == orm.RelFK || f.Rel.Kind == orm.RelO2O)) {
		extraClasses = append(extraClasses, "nowrap")
	}

	// Forward FK or O2O relation field.
	if f.Rel != nil && (f.Rel.Kind == orm.RelFK || f.Rel.Kind == orm.RelO2O) {
		pk, ok := fkKey(fv)
		if !ok || pk == nil {
			return forms.Escape(emptyVal), extraClasses
		}
		if relObj, loaded := fkObject(fv); loaded && relObj != nil && f.Rel.Target != nil {
			lbl := orm.Label(f.Rel.Target, relObj)
			if strings.TrimSpace(lbl) == "" {
				lbl = emptyVal
			}
			return forms.Escape(lbl), extraClasses
		}
		return forms.Escape(fmt.Sprint(pk)), extraClasses
	}

	// Django checks the choices before the boolean icon, so a boolean field
	// with choices shows the label of its choice.
	if f.HasChoices && len(f.FlatChoices()) > 0 {
		_, isNil := derefValue(fv)
		if isNil {
			// Check if choices declare a label for nil.
			for _, ch := range f.FlatChoices() {
				if ch.Raw == nil && ch.Value == "" {
					return forms.Escape(ch.Label), extraClasses
				}
			}
			return forms.Escape(emptyVal), extraClasses
		}
		disp := orm.GetDisplay(m, obj, f.Name)
		if disp == nil {
			return forms.Escape(emptyVal), extraClasses
		}
		s := fmt.Sprint(disp)
		if strings.TrimSpace(s) == "" {
			return forms.Escape(emptyVal), extraClasses
		}
		return forms.Escape(s), extraClasses
	}

	// Boolean field renders Django's icon HTML.
	if f.Kind == orm.KindBool {
		val, isNil := derefValue(fv)
		if isNil {
			return booleanIconHTML(nil), extraClasses
		}
		return booleanIconHTML(val), extraClasses
	}

	val, isNil := derefValue(fv)
	if isNil {
		return forms.Escape(emptyVal), extraClasses
	}

	// A file links to its URL unless avoidLink is set; a file whose URL
	// fails shows its name.
	if ff, ok := val.(orm.FieldFile); ok && f.Kind.IsFile() {
		if ff.Name == "" {
			return forms.Escape(emptyVal), extraClasses
		}
		if !avoidLink {
			if u, err := f.BindFile(ff).URL(); err == nil {
				return fmt.Sprintf(`<a href="%s">%s</a>`, forms.Escape(u), forms.Escape(ff.Name)), extraClasses
			}
		}
		return forms.Escape(ff.Name), extraClasses
	}

	// Safe URL link unless avoidLink is true (field is already in list_display_links).
	if f.Kind == orm.KindURL {
		s := strings.TrimSpace(fmt.Sprint(val))
		if s == "" {
			return forms.Escape(emptyVal), extraClasses
		}
		if !avoidLink && isSafeHTTPURL(s) {
			esc := forms.Escape(s)
			return fmt.Sprintf(`<a href="%s">%s</a>`, esc, esc), extraClasses
		}
		return forms.Escape(s), extraClasses
	}

	// Django shows JSON as json.dumps(value, ensure_ascii=False), and a
	// value that does not encode as display_for_value does.
	if f.Kind == orm.KindJSON && !isEmptyValue(val) {
		if s, err := pyjson.Marshal(val, pyjson.Options{Indent: -1}); err == nil {
			return forms.Escape(s), extraClasses
		}
	}

	if f.Kind == orm.KindDateTime {
		val = inZone(val, loc)
	}
	return formatDisplayValueHTML(val, emptyVal, false), extraClasses
}

// isRelationColumnName reports whether name is the column of the foreign key
// or one-to-one field f, such as "site_id", rather than its name.
func isRelationColumnName(f *orm.Field, name string) bool {
	if f.Rel == nil || (f.Rel.Kind != orm.RelFK && f.Rel.Kind != orm.RelO2O) {
		return false
	}
	return name != f.Name && name != f.Attr
}

// isEmptyValue reports whether val is one of Django's EMPTY_VALUES: None,
// "", or an empty list, tuple or dict, whose Go counterparts are nil, "",
// and an empty slice, array or map.
func isEmptyValue(val any) bool {
	if val == nil {
		return true
	}
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.String, reflect.Slice, reflect.Array, reflect.Map:
		return rv.Len() == 0
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	default:
		return false
	}
}

// inZone returns val in the time zone loc when it is a time.Time, as
// Django's display_for_value and display_for_field show a datetime through
// template_localtime.
func inZone(val any, loc *time.Location) any {
	switch t := val.(type) {
	case time.Time:
		return t.In(loc)
	case *time.Time:
		if t != nil {
			return t.In(loc)
		}
	}
	return val
}

// formatDisplayValueHTML formats an arbitrary value as safe HTML, matching
// Django's display_for_value. A template.HTML value is safe HTML, as
// Django's SafeString.
func formatDisplayValueHTML(val any, emptyVal string, boolean bool) string {
	if boolean {
		return booleanIconHTML(val)
	}
	if val == nil {
		return forms.Escape(emptyVal)
	}
	if h, ok := val.(template.HTML); ok {
		if strings.TrimSpace(string(h)) == "" {
			return forms.Escape(emptyVal)
		}
		return string(h)
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return forms.Escape(emptyVal)
		}
		val = rv.Elem().Interface()
	}
	if s, ok := val.(string); ok {
		if strings.TrimSpace(s) == "" {
			return forms.Escape(emptyVal)
		}
		return forms.Escape(strings.TrimSpace(s))
	}
	// Django shows a bool as str(value), and a list or a tuple as its
	// items joined by ", ". An empty list, tuple or dict is empty.
	if b, ok := val.(bool); ok {
		if b {
			return "True"
		}
		return "False"
	}
	if rv := reflect.ValueOf(val); rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array || rv.Kind() == reflect.Map {
		if rv.Len() == 0 {
			return forms.Escape(emptyVal)
		}
		if rv.Kind() != reflect.Map && rv.Type().Elem().Kind() != reflect.Uint8 {
			items := make([]string, rv.Len())
			for i := range rv.Len() {
				items[i] = fmt.Sprint(rv.Index(i).Interface())
			}
			return forms.Escape(strings.Join(items, ", "))
		}
	}
	if s, ok := templates.Localize(val); ok {
		if s == "" {
			return forms.Escape(emptyVal)
		}
		return forms.Escape(s)
	}
	return forms.Escape(fmt.Sprint(val))
}

// booleanIconHTML returns Django's boolean indicator <img> tag for True, False,
// or None (nil).
func booleanIconHTML(val any) string {
	icon := "unknown"
	alt := "None"
	if val != nil {
		rv := reflect.ValueOf(val)
		if rv.Kind() == reflect.Pointer {
			if !rv.IsNil() {
				val = rv.Elem().Interface()
			} else {
				val = nil
			}
		}
	}
	if b, ok := val.(bool); ok {
		if b {
			icon = "yes"
			alt = "True"
		} else {
			icon = "no"
			alt = "False"
		}
	}
	return fmt.Sprintf(`<img src="/static/admin/img/icon-%s.svg" alt="%s">`, icon, alt)
}

// isSafeHTTPURL reports whether raw parses as an http, https, or ftp URL with
// a non-empty host, preventing javascript: or other unsafe links.
func isSafeHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "ftp":
		return u.Host != ""
	default:
		return false
	}
}

// derefValue unwraps a pointer reflect.Value, returning (nil, true) when nil.
func derefValue(v reflect.Value) (any, bool) {
	if !v.IsValid() {
		return nil, true
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, true
		}
		return v.Elem().Interface(), false
	}
	return v.Interface(), false
}

// pkOf returns the primary key of the struct addressed by elem for model e:
// an int64 for an integer key, else the value of the field, such as a string
// or an orm.UUID, and for a primary key that is a relation the key of the
// related row. It returns nil when the model has no primary key or the key is
// the zero value, for a row that is not saved.
func pkOf(elem reflect.Value, e *entry) any {
	pk := e.model.PrimaryKey()
	if pk == nil {
		return nil
	}
	fv := elem.FieldByIndex(pk.Index)
	if _, ok := fkKey(fv); !ok && fv.IsZero() {
		return nil
	}
	return keyOf(elem, pk)
}

// keyOf returns the value of the field f of the struct addressed by elem as
// a key: an int64 for an integer field, the key of the related row for a
// relation, nil for a relation or a pointer that is not set, and else the
// value of the field, such as a string or an orm.UUID.
func keyOf(elem reflect.Value, f *orm.Field) any {
	fv := elem.FieldByIndex(f.Index)
	if key, ok := fkKey(fv); ok {
		return key
	}
	if fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			return nil
		}
		fv = fv.Elem()
	}
	if fv.CanInt() {
		return fv.Int()
	}
	return fv.Interface()
}

// serializableValue returns the value of the field of obj, an instance of
// e, called name as text, the primary key when name is "", Django's
// Model.serializable_value: the value that a popup gives the field of its
// opener.
func serializableValue(e *entry, obj any, name string) string {
	elem := reflect.ValueOf(obj).Elem()
	if name != "" {
		if f, ok := toFieldNamed(e.model, name); ok {
			return pkText(keyOf(elem, f))
		}
	}
	return pkText(pkOf(elem, e))
}

// fkKey reports whether v is an orm.FK[..] or orm.O2O[..] value and, if so,
// returns its related primary key, nil when it is not set, by calling its Key
// method via reflection.
func fkKey(v reflect.Value) (any, bool) {
	m := v.MethodByName("Key")
	if !m.IsValid() {
		return nil, false
	}
	mt := m.Type()
	if mt.NumIn() != 0 || mt.NumOut() != 1 || mt.Out(0).Kind() != reflect.Interface {
		return nil, false
	}
	return m.Call(nil)[0].Interface(), true
}

// fkObject reports whether v is a loaded orm.FK[..] or orm.O2O[..] value and
// returns its loaded related *T pointer.
func fkObject(v reflect.Value) (any, bool) {
	m := v.MethodByName("Object")
	if !m.IsValid() {
		return nil, false
	}
	mt := m.Type()
	if mt.NumIn() != 0 || mt.NumOut() != 2 || mt.Out(1).Kind() != reflect.Bool {
		return nil, false
	}
	res := m.Call(nil)
	if !res[1].Bool() || res[0].IsNil() {
		return nil, false
	}
	return res[0].Interface(), true
}
