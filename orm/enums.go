package orm

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// EnumMember is one member of an Enum, Django's member of a models.Choices
// enumeration.
type EnumMember[T comparable] struct {
	// Name is the name of the member, such as "DIAMOND".
	Name string
	// Value is the value a field stores for the member.
	Value T
	// Label is the text a form shows for the member.
	Label string
}

// Member returns the EnumMember name with value and label. An empty label
// gives the label Django derives from the name: the name with spaces for
// underscores, in title case, so that JET_SKI gets the label "Jet Ski".
func Member[T comparable](name string, value T, label string) EnumMember[T] {
	if label == "" {
		label = enumLabel(name)
	}
	return EnumMember[T]{Name: name, Value: value, Label: label}
}

// enumLabel returns the label Django's ChoicesType derives from a member
// name: name.replace("_", " ").title().
func enumLabel(name string) string {
	var b strings.Builder
	prevCased := false
	for _, r := range strings.ReplaceAll(name, "_", " ") {
		if prevCased {
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(unicode.ToTitle(r))
		}
		prevCased = unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
	}
	return b.String()
}

// enumProperties are the names of the Enum properties a template reads, which
// no member can have, as Django's Choices rejects them as member names.
var enumProperties = []string{"choices", "labels", "names", "values"}

// Enum is an enumeration of the choices of a field, Django's models.Choices:
// TextChoices for a string type and IntegerChoices for an integer type. A Go
// enumeration is a named type with constants. An Enum gives the constants
// names and labels, and gives the choices of a field:
//
//	type Suit int
//
//	const (
//		Diamond Suit = iota + 1
//		Spade
//	)
//
//	var Suits = orm.NewEnum(
//		orm.Member("DIAMOND", Diamond, "Diamond"),
//		orm.Member("SPADE", Spade, "Spade"),
//	)
//
//	func (Card) Meta() orm.Meta {
//		return orm.Meta{Choices: map[string][]orm.Choice{"Suit": Suits.Choices()}}
//	}
type Enum[T comparable] struct {
	members  []EnumMember[T]
	empty    string
	hasEmpty bool
}

// NewEnum returns the Enum of members, in their order. It panics when two
// members share a name or a value, as Django rejects a duplicate value, and
// when a member has one of the names choices, labels, names and values.
func NewEnum[T comparable](members ...EnumMember[T]) *Enum[T] {
	names := make(map[string]bool, len(members))
	values := make(map[T]string, len(members))
	for _, m := range members {
		if slices.Contains(enumProperties, m.Name) {
			panic(fmt.Sprintf("orm: enum member name %q conflicts with the property %s", m.Name, m.Name))
		}
		if names[m.Name] {
			panic(fmt.Sprintf("orm: duplicate enum member name %q", m.Name))
		}
		names[m.Name] = true
		if first, ok := values[m.Value]; ok {
			panic(fmt.Sprintf("orm: duplicate values found in enum: %s -> %s", m.Name, first))
		}
		values[m.Value] = m.Name
	}
	return &Enum[T]{members: slices.Clone(members)}
}

// TextEnum returns the Enum whose members have names as their values and the
// labels Member derives, Django's TextChoices("Medal", "GOLD SILVER BRONZE").
func TextEnum[T ~string](names ...string) *Enum[T] {
	members := make([]EnumMember[T], len(names))
	for i, name := range names {
		members[i] = Member(name, T(name), "")
	}
	return NewEnum(members...)
}

// IntegerEnum returns the Enum whose members have the values 1, 2, 3 and so on
// in the order of names and the labels Member derives, Django's
// IntegerChoices("Place", "FIRST SECOND THIRD").
func IntegerEnum[T ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64](names ...string) *Enum[T] {
	members := make([]EnumMember[T], len(names))
	for i, name := range names {
		members[i] = Member(name, T(i+1), "")
	}
	return NewEnum(members...)
}

// WithEmpty returns a copy of e with a choice for no value labeled label,
// Django's __empty__. The choice comes first in Choices, Labels and Names,
// with the name "__empty__" and the value "", a blank choice.
func (e *Enum[T]) WithEmpty(label string) *Enum[T] {
	c := *e
	c.empty, c.hasEmpty = label, true
	return &c
}

// Members returns the members of e, without the choice of WithEmpty.
func (e *Enum[T]) Members() []EnumMember[T] {
	return slices.Clone(e.members)
}

// Choices returns the choices of e for Meta.Choices, Django's choices.
func (e *Enum[T]) Choices() []Choice {
	out := make([]Choice, 0, len(e.members)+1)
	if e.hasEmpty {
		out = append(out, Choice{Label: e.empty})
	}
	for _, m := range e.members {
		out = append(out, ChoiceOf(m.Value, m.Label))
	}
	return out
}

// Labels returns the labels of the choices of e, Django's labels.
func (e *Enum[T]) Labels() []string {
	out := make([]string, 0, len(e.members)+1)
	if e.hasEmpty {
		out = append(out, e.empty)
	}
	for _, m := range e.members {
		out = append(out, m.Label)
	}
	return out
}

// Names returns the names of the choices of e, Django's names.
func (e *Enum[T]) Names() []string {
	out := make([]string, 0, len(e.members)+1)
	if e.hasEmpty {
		out = append(out, "__empty__")
	}
	for _, m := range e.members {
		out = append(out, m.Name)
	}
	return out
}

// Values returns the values of the members of e, Django's values without the
// None of WithEmpty, which T cannot hold.
func (e *Enum[T]) Values() []T {
	out := make([]T, len(e.members))
	for i, m := range e.members {
		out[i] = m.Value
	}
	return out
}

// ByName returns the member named name, Django's Suit["DIAMOND"].
func (e *Enum[T]) ByName(name string) (EnumMember[T], bool) {
	for _, m := range e.members {
		if m.Name == name {
			return m, true
		}
	}
	return EnumMember[T]{}, false
}

// ByValue returns the member with value v, Django's Suit(1).
func (e *Enum[T]) ByValue(v T) (EnumMember[T], bool) {
	for _, m := range e.members {
		if m.Value == v {
			return m, true
		}
	}
	return EnumMember[T]{}, false
}

// Label returns the label of the member with value v, or "" when e has no
// such member.
func (e *Enum[T]) Label(v T) string {
	m, _ := e.ByValue(v)
	return m.Label
}

// Contains reports whether a member of e has the value v, Django's 1 in Suit.
func (e *Enum[T]) Contains(v T) bool {
	_, ok := e.ByValue(v)
	return ok
}

// TemplateValue returns e as a template sees it: each member under its name
// with the keys name, value and label, and the lists choices, labels, names
// and values, so that {{ Suit.DIAMOND.label }} renders the label of DIAMOND.
func (e *Enum[T]) TemplateValue() any {
	out := make(map[string]any, len(e.members)+len(enumProperties))
	choices := make([]any, 0, len(e.members)+1)
	values := make([]any, 0, len(e.members)+1)
	if e.hasEmpty {
		choices = append(choices, []any{nil, e.empty})
		values = append(values, nil)
	}
	for _, m := range e.members {
		out[m.Name] = map[string]any{"name": m.Name, "value": m.Value, "label": m.Label}
		choices = append(choices, []any{m.Value, m.Label})
		values = append(values, m.Value)
	}
	out["choices"] = choices
	out["labels"] = e.Labels()
	out["names"] = e.Names()
	out["values"] = values
	return out
}
