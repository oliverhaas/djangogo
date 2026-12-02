package forms_test

import (
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// enumSuit is an integer enumeration whose String method returns the label.
type enumSuit int

// The members of enumSuit.
const (
	enumDiamond enumSuit = iota + 1
	enumSpade
	enumHeart
)

// enumSuits is the Enum of enumSuit.
var enumSuits = orm.NewEnum(
	orm.Member("DIAMOND", enumDiamond, "Diamond"),
	orm.Member("SPADE", enumSpade, "Spade"),
	orm.Member("HEART", enumHeart, "Heart"),
)

// String returns the label of s.
func (s enumSuit) String() string { return enumSuits.Label(s) }

// enumCard has a field of the enumeration enumSuit.
type enumCard struct {
	ID   int64
	Suit enumSuit
}

// Meta gives Suit the choices of enumSuits.
func (enumCard) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"Suit": enumSuits.Choices()}}
}

// A model form for an enumeration with a String method renders the values of
// the members as the option values and cleans a submitted value to a member.
func TestModelFormEnumChoices(t *testing.T) {
	m, err := orm.NewRegistry().RegisterApp("enums", &enumCard{})
	if err != nil {
		t.Fatal(err)
	}
	form := forms.FromStruct(m, &enumCard{Suit: enumSpade})
	assertHTMLEqual(t, form.Field("suit").String(), `<select name="suit" required id="id_suit">`+
		`<option value="">---------</option><option value="1">Diamond</option><option value="2" selected>Spade</option>`+
		`<option value="3">Heart</option></select>`)

	form = forms.FromModel(m).Bind(url.Values{"suit": {"3"}})
	djangotest.AssertEqual(t, form.IsValid(), true)
	var card enumCard
	djangotest.AssertEqual(t, forms.PopulateStruct(m, form.CleanedData(), &card), nil)
	djangotest.AssertEqual(t, card.Suit, enumHeart)
}
