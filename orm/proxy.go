package orm

import (
	"fmt"
	"reflect"
)

// registerProxy registers st, the struct of a proxy model (Meta.Proxy), under
// app and label. The model gets copies of the fields of the model whose
// struct st embeds, with the index sequences that lead through the embedded
// struct, and reads and writes the table of the concrete model. It is
// Django's ModelBase.__new__ for a class with Meta.proxy.
func (r *Registry) registerProxy(app, label string, st reflect.Type, meta Meta) (*Model, error) {
	name := structName(st)
	base, at, err := r.proxyBase(st)
	if err != nil {
		return nil, err
	}
	if base.swapped != "" {
		return nil, fmt.Errorf("orm: %s cannot proxy the swapped model '%s'", name, base.swapped)
	}
	if meta.Table != "" || len(meta.UniqueTogether) > 0 || len(meta.Indexes) > 0 || len(meta.Constraints) > 0 {
		return nil, fmt.Errorf(
			"orm: proxy model %s: Meta.Table, Meta.UniqueTogether, Meta.Indexes and Meta.Constraints belong to the concrete model %s",
			name, base.ConcreteModel().Label())
	}
	if len(meta.Choices) > 0 || len(meta.ChoicesFunc) > 0 || len(meta.Validators) > 0 ||
		len(meta.ErrorMessages) > 0 || len(meta.LimitChoicesTo) > 0 || len(meta.LimitChoicesToFunc) > 0 ||
		len(meta.DefaultFunc) > 0 || len(meta.DBDefault) > 0 || len(meta.OnDeleteSet) > 0 ||
		len(meta.UploadTo) > 0 || len(meta.Storage) > 0 {
		return nil, fmt.Errorf("orm: proxy model %s: the options of the fields belong to the concrete model %s",
			name, base.ConcreteModel().Label())
	}

	prefix := func(index []int) []int {
		if index == nil {
			return nil
		}
		return append([]int{at}, index...)
	}
	m := &Model{
		app:        app,
		name:       name,
		table:      base.table,
		goType:     st,
		cacheIndex: prefix(base.cacheIndex),
		proxyFor:   base,
		concrete:   base.ConcreteModel(),

		defaultTablespace:      r.defaultTablespace,
		defaultIndexTablespace: r.defaultIndexTablespace,
		embedded:               base,
		embedIndex:             []int{at},
		byName:                 make(map[string]*Field, len(base.fields)),
		byAttr:                 make(map[string]*Field, len(base.fields)),
		byColumn:               make(map[string]*Field, len(base.fields)),
		byM2MName:              make(map[string]*Field, len(base.m2mFields)),
		byM2MAttr:              make(map[string]*Field, len(base.m2mFields)),
	}
	// copies are the copies of the parent links of base.
	copies := make(map[*Field]*Field, len(base.mtiParents))
	for _, f := range base.fields {
		cp := *f
		cp.Index = prefix(f.Index)
		m.fields = append(m.fields, &cp)
		m.byName[cp.Name] = &cp
		m.byAttr[cp.Attr] = &cp
		m.byColumn[cp.Column] = &cp
		if f == base.pk {
			m.pk = &cp
		}
		if f == base.parentLink {
			m.parentLink = &cp
		}
		for _, p := range base.mtiParents {
			if p.link == f {
				copies[f] = &cp
			}
		}
	}
	for _, p := range base.mtiParents {
		if cp, ok := copies[p.link]; ok {
			p.link = cp
		}
		m.mtiParents = append(m.mtiParents, p)
	}
	for _, f := range base.m2mFields {
		cp := *f
		cp.Index = prefix(f.Index)
		m.m2mFields = append(m.m2mFields, &cp)
		m.byM2MName[cp.Name] = &cp
		m.byM2MAttr[cp.Attr] = &cp
	}
	for _, pf := range base.privateFields {
		cp := *pf
		cp.Index = prefix(pf.Index)
		m.privateFields = append(m.privateFields, &cp)
	}
	for _, gr := range base.genericRels {
		cp := *gr
		m.genericRels = append(m.genericRels, &cp)
	}

	if err := applyModelMeta(m, meta, []fieldOptions{{meta: meta}}); err != nil {
		return nil, err
	}
	if m.ordering == nil {
		m.ordering = base.ordering
	}
	if m.getLatestBy == nil {
		m.getLatestBy = base.getLatestBy
	}
	m.uniqueTogether = base.uniqueTogether
	m.indexes = base.indexes
	m.constraints = base.constraints
	if m.parentLink != nil {
		m.buildParts()
	}

	m.swapped = r.swappedFor(m)
	r.models = append(r.models, m)
	r.byType[st] = m
	r.byLabel[label] = m
	r.byName[name] = append(r.byName[name], m)
	return m, nil
}

// proxyBase returns the registered model whose struct the proxy struct st
// embeds and the index of the embedded field. It reports Django's errors for
// a proxy with two such models, without one, and with fields of its own, in
// Django's order.
func (r *Registry) proxyBase(st reflect.Type) (*Model, int, error) {
	name := structName(st)
	var base *Model
	at := -1
	var fieldErr error
	for i := range st.NumField() {
		sf := st.Field(i)
		if sf.Anonymous {
			if bm, ok := r.byType[sf.Type]; ok {
				if base != nil {
					return nil, 0, fmt.Errorf("orm: proxy model %s has more than one non-abstract model base class", name)
				}
				base, at = bm, i
				continue
			}
			if _, ok := abstractMeta(sf.Type); ok {
				if abstractDeclaresFields(name, sf.Type) {
					return nil, 0, fmt.Errorf("orm: abstract base class containing model fields not permitted for proxy model %s", name)
				}
				continue
			}
		}
		if fieldErr == nil {
			fieldErr = proxyFieldError(name, sf, i)
		}
	}
	if base == nil {
		return nil, 0, fmt.Errorf(
			"orm: proxy model %s has no non-abstract model base class (embed the struct of a model registered before it)",
			name)
	}
	if fieldErr != nil {
		return nil, 0, fieldErr
	}
	return base, at, nil
}

// abstractDeclaresFields reports whether t, the struct of an abstract base
// that the proxy struct named name embeds, declares a field of a model,
// itself or through an abstract base of its own.
func abstractDeclaresFields(name string, t reflect.Type) bool {
	for i := range t.NumField() {
		sf := t.Field(i)
		if sf.Type == relCacheType {
			continue
		}
		if _, ok := abstractMeta(sf.Type); ok && sf.Anonymous {
			if abstractDeclaresFields(name, sf.Type) {
				return true
			}
			continue
		}
		if proxyFieldError(name, sf, i) != nil {
			return true
		}
	}
	return false
}

// proxyFieldError returns the error for sf, the field at index i of the
// proxy struct named name, when sf declares a field of the model.
func proxyFieldError(name string, sf reflect.StructField, i int) error {
	if sf.Type == relCacheType {
		return fmt.Errorf("orm: proxy model %s: declare the orm.RelCache on the concrete model", name)
	}
	_, _, private, err := parsePrivateField(sf, []int{i})
	if err != nil {
		return fmt.Errorf("orm: model %s: %w", name, err)
	}
	if !private {
		_, private, err = parseStructField(sf, []int{i})
		if err != nil {
			return fmt.Errorf("orm: model %s: %w", name, err)
		}
	}
	if private {
		return fmt.Errorf("orm: proxy model %s contains model fields", name)
	}
	return nil
}
