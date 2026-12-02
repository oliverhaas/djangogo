package orm

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// OrderWrt is the type of the field that holds the order of a row among the
// rows with the same value of Meta.OrderWithRespectTo, Django's OrderWrt
// field. The field has the attribute name and the column "_order", and it is
// not editable. A model with Meta.OrderWithRespectTo declares exactly one
// such field:
//
//	type Answer struct {
//		ID       int64
//		Question orm.FK[Question] `orm:"on_delete=cascade"`
//		Order    orm.OrderWrt
//	}
//
//	func (Answer) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "question"} }
//
// A save that inserts a row sets the field to one more than the highest
// order of the rows with the same value, or to 0 for the first row.
// BulkCreate sets the field of the objects whose field is zero, as Django
// sets the objects whose _order is None. SaveRaw keeps the value of the
// field, so that the rows of a fixture keep their order, where Django's raw
// save computes it as any insert does.
type OrderWrt int

// orderWrtType is the reflect type of OrderWrt.
var orderWrtType = reflect.TypeFor[OrderWrt]()

// OrderWrtPrivateField is implemented by the type of a private field that
// Meta.OrderWithRespectTo can name, such as contenttypes.GenericForeignKey.
// The rows whose private fields refer to the same object then keep an order
// of their own.
type OrderWrtPrivateField interface {
	PrivateFieldType
	// OrderWrtFields returns the fields of m that hold the value of its
	// private field pf, Django's get_filter_kwargs_for_object: for a generic
	// foreign key its object id field and its content type field.
	OrderWrtFields(m *Model, pf *PrivateField) ([]*Field, error)
	// OrderOwnerFilter returns the Filter arguments that select the rows of
	// m whose private field pf refers to the row of owner with the primary
	// key pk, Django's get_forward_related_filter.
	OrderOwnerFilter(m *Model, pf *PrivateField, owner *Model, pk any) ([]any, error)
}

// OrderWithRespectTo returns the field of Meta.OrderWithRespectTo, Django's
// Options.order_with_respect_to, or nil when the model sets none or names a
// private field (see OrderWithRespectToPrivate).
func (m *Model) OrderWithRespectTo() *Field { return m.orderWrt }

// OrderWithRespectToPrivate returns the private field that
// Meta.OrderWithRespectTo names, such as a generic foreign key, or nil when
// the model sets none or names a field.
func (m *Model) OrderWithRespectToPrivate() *PrivateField { return m.orderWrtPrivate }

// IsOrderWrt reports whether f has the type OrderWrt: the _order field of a
// model with Meta.OrderWithRespectTo.
func (f *Field) IsOrderWrt() bool { return f.orderWrt }

// OrderingClash reports whether Meta sets both an ordering and
// OrderWithRespectTo, Django's Options._ordering_clash (models.E021).
func (m *Model) OrderingClash() bool { return m.orderingClash }

// resolveOrderWrt resolves Meta.OrderWithRespectTo of m during registration,
// as Django's Options._prepare: it finds the field it names and the OrderWrt
// field of m, and orders the rows by "_order".
func resolveOrderWrt(m *Model, meta Meta) error {
	var order *Field
	for _, f := range m.fields {
		if !f.orderWrt || f.inheritedFrom != nil {
			continue
		}
		if order != nil {
			return fmt.Errorf("orm: model %s: more than one field of type orm.OrderWrt", m.name)
		}
		order = f
	}
	query := meta.OrderWithRespectTo
	switch {
	case query == "" && order == nil:
		return nil
	case query == "":
		return fmt.Errorf("orm: model %s: a field of type orm.OrderWrt needs Meta.OrderWithRespectTo", m.name)
	case order == nil:
		return fmt.Errorf("orm: model %s: Meta.OrderWithRespectTo needs a field of type orm.OrderWrt", m.name)
	}
	wrt, ok := lookupField(m, query)
	var private *PrivateField
	if !ok {
		private = orderWrtPrivateField(m, query)
	}
	if (wrt == nil && private == nil) || query == "pk" {
		return fmt.Errorf("orm: %s has no field named '%s'", m.name, query)
	}
	terms, err := parseOrderArgs([]any{"_order"})
	if err != nil {
		return err
	}
	m.orderWrt = wrt
	m.orderWrtPrivate = private
	m.orderField = order
	m.orderingClash = len(m.ordering) > 0
	m.ordering = terms
	return nil
}

// orderWrtPrivateField returns the private field of m named name whose type
// implements OrderWrtPrivateField, or nil.
func orderWrtPrivateField(m *Model, name string) *PrivateField {
	for _, pf := range m.privateFields {
		if pf.Attr != name && pf.Name != name {
			continue
		}
		if _, ok := reflect.Zero(pf.Type).Interface().(OrderWrtPrivateField); ok {
			return pf
		}
	}
	return nil
}

// orderKeys returns the fields that the rows of cm, a concrete model with
// Meta.OrderWithRespectTo, share when they share an order, as fields of m,
// the model of the instance: the field the option names, or the fields of
// the private field it names. It returns nil when m lacks one of them. m is
// cm, a proxy of cm or a descendant of cm.
func orderKeys(m, cm *Model) ([]*Field, error) {
	names := []string{}
	if pf := cm.orderWrtPrivate; pf != nil {
		fields, err := reflect.Zero(pf.Type).Interface().(OrderWrtPrivateField).OrderWrtFields(cm, pf)
		if err != nil {
			return nil, fmt.Errorf("orm: model %s field %s: %w", cm.name, pf.Name, err)
		}
		for _, f := range fields {
			names = append(names, f.Attr)
		}
	} else {
		names = append(names, cm.orderWrt.Attr)
	}
	keys := make([]*Field, len(names))
	for i, name := range names {
		f, ok := lookupField(m, name)
		if !ok {
			return nil, nil
		}
		keys[i] = f
	}
	return keys, nil
}

// orderFieldsOf returns the fields that the rows of the concrete model of om
// share when they share an order (see orderKeys) and its OrderWrt field, all
// as fields of m, the model of the instance, or nil when om orders by no
// field. om is m, a model m proxies or an ancestor of m.
func orderFieldsOf(m, om *Model) (keys []*Field, order *Field, err error) {
	cm := om.ConcreteModel()
	if cm.orderField == nil {
		return nil, nil, nil
	}
	order, ok := lookupField(m, cm.orderField.Attr)
	if !ok {
		return nil, nil, nil
	}
	keys, err = orderKeys(m, cm)
	if keys == nil {
		return nil, nil, err
	}
	return keys, order, nil
}

// orderFilter returns the Filter arguments that select the rows that share
// the order of the struct v: each field of keys with its value in v.
func orderFilter(keys []*Field, v reflect.Value) []any {
	args := make([]any, 0, 2*len(keys))
	for _, k := range keys {
		args = append(args, attname(k), orderWrtValue(k, v))
	}
	return args
}

// orderGroup returns a comparable form of the values of the fields of keys,
// as orderFilter selects them.
func orderGroup(values []any) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = fmt.Sprint(v)
	}
	return strings.Join(parts, "\x00")
}

// orderWrtValue returns the value of the field wrt of the struct v that
// rows with the same order share, Django's get_filter_kwargs_for_object: the
// key of a relation, or the value of the field, and nil for NULL.
func orderWrtValue(wrt *Field, v reflect.Value) any {
	if wrt.Rel != nil {
		key, _ := fieldKey(wrt, v)
		return key
	}
	fv := v.FieldByIndex(wrt.Index)
	if fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			return nil
		}
		return fv.Elem().Interface()
	}
	return fv.Interface()
}

// setNextOrder sets the OrderWrt field of v, an instance of m, for the
// INSERT into the table of part, as Django's _save_table: one more than the
// highest order of the rows of the model of part with the same value of
// Meta.OrderWithRespectTo, or 0 for the first such row. It reads the rows
// from the base manager.
func (db *DB) setNextOrder(ctx context.Context, m *Model, part tablePart, v reflect.Value) error {
	pm := part.model
	if pm.orderField == nil {
		return nil
	}
	// The fields of part are indexed into the struct of m.
	i := slices.IndexFunc(part.fields, func(f *Field) bool { return f.orderWrt })
	if i < 0 {
		return nil
	}
	keys, err := orderKeys(m, pm)
	if keys == nil {
		return err
	}
	order := part.fields[i]
	q := managerQuery(db, pm, pm.BaseManager()).filter(orderFilter(keys, v), false)
	res, err := q.runAggregate(ctx, []any{"_order__max", Coalesce(Max("_order").Add(Value(1)), Value(0))})
	if err != nil {
		return err
	}
	next, err := toInt64(res["_order__max"])
	if err != nil {
		return err
	}
	v.FieldByIndex(order.Index).SetInt(next)
	return nil
}

// assignBulkOrders sets the OrderWrt field of the rows of BulkCreate whose
// field is zero, as Django's QuerySet._handle_order_with_respect_to: the
// rows with the same value of Meta.OrderWithRespectTo get the orders after
// the highest order of the stored rows with that value, in the order of
// rows. One query reads the highest orders.
func (db *DB) assignBulkOrders(ctx context.Context, m *Model, rows []reflect.Value) error {
	keys, order, err := orderFieldsOf(m, m)
	if keys == nil || len(rows) == 0 {
		return err
	}
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = attname(k)
	}
	next := make(map[string]int64)
	groups := make([]string, len(rows))
	var cond Cond
	for i, v := range rows {
		args := orderFilter(keys, v)
		values := make([]any, len(keys))
		for j := range keys {
			values[j] = args[2*j+1]
		}
		group := orderGroup(values)
		groups[i] = group
		if _, ok := next[group]; ok {
			continue
		}
		next[group] = 0
		if i == 0 {
			cond = Q(args...)
		} else {
			cond = cond.Or(Q(args...))
		}
	}
	cm := m.ConcreteModel()
	q := managerQuery(db, cm, cm.BaseManager()).filter([]any{cond}, false).withValues(names)
	stored, err := (&ValuesListQuerySet{q: q}).Annotate("_order__max", Max("_order").Add(Value(1))).All(ctx)
	if err != nil {
		return err
	}
	for _, row := range stored {
		n, err := toInt64(row[len(keys)])
		if err != nil {
			return err
		}
		next[orderGroup(row[:len(keys)])] = n
	}
	for i, v := range rows {
		fv := v.FieldByIndex(order.Index)
		if fv.Int() != 0 {
			continue
		}
		fv.SetInt(next[groups[i]])
		next[groups[i]]++
	}
	return nil
}

// orderOwnerFilter returns q restricted to the rows of its model T whose
// field of Meta.OrderWithRespectTo relates to owner, Django's
// get_forward_related_filter of the field.
func orderOwnerFilter(db *DB, q *query, owner any) *query {
	if q.err != nil {
		return q
	}
	m := q.model
	if pf := m.ConcreteModel().orderWrtPrivate; pf != nil {
		return privateOrderOwnerFilter(db, q, pf, owner)
	}
	keys, _, err := orderFieldsOf(m, m)
	if keys == nil || keys[0].Rel == nil {
		if err == nil {
			err = fmt.Errorf("orm: %s does not set Meta.OrderWithRespectTo to a relation", m.Name())
		}
		cp := q.clone()
		cp.setErr(err)
		return cp
	}
	wrt := keys[0]
	ownerModel, ownerVal, _, err := inspectOwner(db.Registry(), owner)
	target := wrt.Rel.Target.ConcreteModel()
	if err == nil && ownerModel.ConcreteModel() != target && !slices.Contains(ownerModel.Parents(), target) {
		err = fmt.Errorf("orm: %s orders %s, not %s", wrt.Rel.Target.Name(), m.Name(), ownerModel.Name())
	}
	if err != nil {
		cp := q.clone()
		cp.setErr(err)
		return cp
	}
	key, _ := fieldKey(ownerModel.relatedKeyOf(wrt.Rel), ownerVal)
	return q.filter([]any{attname(wrt), key}, false)
}

// privateOrderOwnerFilter is orderOwnerFilter for the private field pf that
// Meta.OrderWithRespectTo of the model of q names: it restricts q to the
// rows whose pf refers to owner, a row of any model.
func privateOrderOwnerFilter(db *DB, q *query, pf *PrivateField, owner any) *query {
	ownerModel, ownerVal, _, err := inspectOwner(db.Registry(), owner)
	var args []any
	if err == nil {
		pk, _ := fieldKey(ownerModel.pk, ownerVal)
		cm := q.model.ConcreteModel()
		args, err = reflect.Zero(pf.Type).Interface().(OrderWrtPrivateField).OrderOwnerFilter(cm, pf, ownerModel, pk)
	}
	if err != nil {
		cp := q.clone()
		cp.setErr(err)
		return cp
	}
	return q.filter(args, false)
}

// GetOrder returns the primary keys of the rows of T that relate to owner
// through the field of Meta.OrderWithRespectTo of T, in their order,
// Django's owner.get_<model>_order(). The rows come from the default
// manager of T.
//
//	ids, err := orm.GetOrder[Answer](db, question).Flat(ctx)
func GetOrder[T any](db *DB, owner any) *ValuesListQuerySet {
	q := orderOwnerFilter(db, DefaultQuery[T](db).q, owner)
	return &ValuesListQuerySet{q: q.withValues([]string{"pk"})}
}

// SetOrder gives the rows of T that relate to owner through the field of
// Meta.OrderWithRespectTo of T the order of ids, their primary keys,
// Django's owner.set_<model>_order(ids): the row of ids[i] gets the order
// i. It writes with BulkUpdate on the default manager of T, so a key of a
// row that relates to another owner changes nothing.
//
//	err := orm.SetOrder[Answer](ctx, db, question, []any{3, 1, 2})
func SetOrder[T any](ctx context.Context, db *DB, owner any, ids []any) error {
	qs := DefaultQuery[T](db)
	q := orderOwnerFilter(db, qs.q, owner)
	if q.err != nil {
		return q.err
	}
	m := q.model
	_, order, err := orderFieldsOf(m, m)
	if err != nil {
		return err
	}
	objs := make([]*T, len(ids))
	for i, id := range ids {
		obj := new(T)
		elem := reflect.ValueOf(obj).Elem()
		if err := setAttr(ctx, db, m, elem, "pk", id); err != nil {
			return err
		}
		elem.FieldByIndex(order.Index).SetInt(int64(i))
		objs[i] = obj
	}
	_, err = (&QuerySet[T]{q: q}).BulkUpdate(ctx, objs, []string{"_order"})
	return err
}

// GetNextInOrder returns the row of T that follows obj in the order of the
// rows with the same value of Meta.OrderWithRespectTo, Django's
// obj.get_next_in_order(). The rows come from the default manager of T. The
// error matches ErrDoesNotExist when no row follows obj.
func GetNextInOrder[T any](ctx context.Context, db *DB, obj *T) (T, error) {
	return getNextOrPreviousInOrder(ctx, db, obj, true)
}

// GetPreviousInOrder returns the row of T that precedes obj in the order of
// the rows with the same value of Meta.OrderWithRespectTo, Django's
// obj.get_previous_in_order(); see GetNextInOrder.
func GetPreviousInOrder[T any](ctx context.Context, db *DB, obj *T) (T, error) {
	return getNextOrPreviousInOrder(ctx, db, obj, false)
}

// getNextOrPreviousInOrder implements GetNextInOrder, or GetPreviousInOrder
// when isNext is false, as Django's Model._get_next_or_previous_in_order:
// the order of obj is read from the database.
func getNextOrPreviousInOrder[T any](ctx context.Context, db *DB, obj *T, isNext bool) (T, error) {
	var zero T
	qs := DefaultQuery[T](db)
	if qs.q.err != nil {
		return zero, qs.q.err
	}
	m := qs.q.model
	keys, _, err := orderFieldsOf(m, m)
	if err != nil {
		return zero, err
	}
	if keys == nil {
		return zero, fmt.Errorf("orm: %s does not set Meta.OrderWithRespectTo", m.Name())
	}
	pk, ok := m.PKOf(obj)
	if !ok {
		return zero, errNextUnsaved
	}
	op, order := "gt", "_order"
	if !isNext {
		op, order = "lt", "-_order"
	}
	own := DefaultQuery[T](db).Filter("pk", pk).Values("_order")
	next := qs.Filter(orderFilter(keys, reflect.ValueOf(obj).Elem())...).
		Filter("_order__"+op, Subquery(own)).OrderBy().OrderBy(order)
	return first[T](ctx, next.q)
}
