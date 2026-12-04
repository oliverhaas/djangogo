package orm_test

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// meSuit is the type of tests/model_enums/tests.py::Suit.
type meSuit int

// The members of Suit.
const (
	meDiamond meSuit = iota + 1
	meSpade
	meHeart
	meClub
)

// meSuits is tests/model_enums/tests.py::Suit.
var meSuits = orm.NewEnum(
	orm.Member("DIAMOND", meDiamond, "Diamond"),
	orm.Member("SPADE", meSpade, "Spade"),
	orm.Member("HEART", meHeart, "Heart"),
	orm.Member("CLUB", meClub, "Club"),
)

// meYear is the type of tests/model_enums/tests.py::YearInSchool.
type meYear string

// meYearsInSchool is tests/model_enums/tests.py::YearInSchool.
var meYearsInSchool = orm.NewEnum(
	orm.Member[meYear]("FRESHMAN", "FR", "Freshman"),
	orm.Member[meYear]("SOPHOMORE", "SO", "Sophomore"),
	orm.Member[meYear]("JUNIOR", "JR", "Junior"),
	orm.Member[meYear]("SENIOR", "SR", "Senior"),
	orm.Member[meYear]("GRADUATE", "GR", "Graduate"),
)

// meVehicles is tests/model_enums/tests.py::Vehicle.
var meVehicles = orm.NewEnum(
	orm.Member("CAR", 1, "Carriage"),
	orm.Member("TRUCK", 2, ""),
	orm.Member("JET_SKI", 3, ""),
).WithEmpty("(Unknown)")

// meGenders is tests/model_enums/tests.py::Gender.
var meGenders = orm.NewEnum(
	orm.Member("MALE", "M", ""),
	orm.Member("FEMALE", "F", ""),
	orm.Member("NOT_SPECIFIED", "X", ""),
).WithEmpty("(Undeclared)")

// Go: an Enum has no class of its own, so Django's repr and isinstance
// checks have no counterpart, and a label is a string.
//
// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_integerchoices
func TestEnumIntegerChoices(t *testing.T) {
	djangotest.AssertEqual(t, meSuits.Choices(), []orm.Choice{
		orm.ChoiceOf(meDiamond, "Diamond"), orm.ChoiceOf(meSpade, "Spade"),
		orm.ChoiceOf(meHeart, "Heart"), orm.ChoiceOf(meClub, "Club"),
	})
	djangotest.AssertEqual(t, meSuits.Choices()[0].Value, "1")
	djangotest.AssertEqual(t, meSuits.Labels(), []string{"Diamond", "Spade", "Heart", "Club"})
	djangotest.AssertEqual(t, meSuits.Values(), []meSuit{1, 2, 3, 4})
	djangotest.AssertEqual(t, meSuits.Names(), []string{"DIAMOND", "SPADE", "HEART", "CLUB"})

	diamond, ok := meSuits.ByName("DIAMOND")
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, diamond.Label, "Diamond")
	djangotest.AssertEqual(t, diamond.Value, meDiamond)
	byValue, ok := meSuits.ByValue(1)
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, byValue, diamond)
	djangotest.AssertEqual(t, meSuits.Label(meDiamond), "Diamond")
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_integerchoices_auto_label
func TestEnumIntegerChoicesAutoLabel(t *testing.T) {
	djangotest.AssertEqual(t, meVehicles.Label(1), "Carriage")
	djangotest.AssertEqual(t, meVehicles.Label(2), "Truck")
	djangotest.AssertEqual(t, meVehicles.Label(3), "Jet Ski")
}

// Go: Values leaves out the choice of WithEmpty, as an int cannot be None.
// The choice has the value "", a blank choice.
//
// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_integerchoices_empty_label
func TestEnumIntegerChoicesEmptyLabel(t *testing.T) {
	djangotest.AssertEqual(t, meVehicles.Choices()[0], orm.Choice{Label: "(Unknown)"})
	djangotest.AssertEqual(t, meVehicles.Labels()[0], "(Unknown)")
	djangotest.AssertEqual(t, meVehicles.Values(), []int{1, 2, 3})
	djangotest.AssertEqual(t, meVehicles.Names()[0], "__empty__")
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_integerchoices_functional_api
func TestEnumIntegerChoicesFunctionalAPI(t *testing.T) {
	place := orm.IntegerEnum[int]("FIRST", "SECOND", "THIRD")
	djangotest.AssertEqual(t, place.Labels(), []string{"First", "Second", "Third"})
	djangotest.AssertEqual(t, place.Values(), []int{1, 2, 3})
	djangotest.AssertEqual(t, place.Names(), []string{"FIRST", "SECOND", "THIRD"})
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_integerchoices_containment
func TestEnumIntegerChoicesContainment(t *testing.T) {
	djangotest.AssertEqual(t, meSuits.Contains(meDiamond), true)
	djangotest.AssertEqual(t, meSuits.Contains(1), true)
	djangotest.AssertEqual(t, meSuits.Contains(0), false)
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_textchoices
func TestEnumTextChoices(t *testing.T) {
	djangotest.AssertEqual(t, meYearsInSchool.Choices(), []orm.Choice{
		orm.ChoiceOf(meYear("FR"), "Freshman"), orm.ChoiceOf(meYear("SO"), "Sophomore"),
		orm.ChoiceOf(meYear("JR"), "Junior"), orm.ChoiceOf(meYear("SR"), "Senior"),
		orm.ChoiceOf(meYear("GR"), "Graduate"),
	})
	djangotest.AssertEqual(t, meYearsInSchool.Labels(),
		[]string{"Freshman", "Sophomore", "Junior", "Senior", "Graduate"})
	djangotest.AssertEqual(t, meYearsInSchool.Values(), []meYear{"FR", "SO", "JR", "SR", "GR"})
	djangotest.AssertEqual(t, meYearsInSchool.Names(),
		[]string{"FRESHMAN", "SOPHOMORE", "JUNIOR", "SENIOR", "GRADUATE"})

	freshman, ok := meYearsInSchool.ByName("FRESHMAN")
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, freshman.Label, "Freshman")
	djangotest.AssertEqual(t, freshman.Value, meYear("FR"))
	byValue, ok := meYearsInSchool.ByValue("FR")
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, byValue, freshman)
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_textchoices_auto_label
func TestEnumTextChoicesAutoLabel(t *testing.T) {
	djangotest.AssertEqual(t, meGenders.Label("M"), "Male")
	djangotest.AssertEqual(t, meGenders.Label("F"), "Female")
	djangotest.AssertEqual(t, meGenders.Label("X"), "Not Specified")
}

// Go: see TestEnumIntegerChoicesEmptyLabel.
//
// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_textchoices_empty_label
func TestEnumTextChoicesEmptyLabel(t *testing.T) {
	djangotest.AssertEqual(t, meGenders.Choices()[0], orm.Choice{Label: "(Undeclared)"})
	djangotest.AssertEqual(t, meGenders.Labels()[0], "(Undeclared)")
	djangotest.AssertEqual(t, meGenders.Values(), []string{"M", "F", "X"})
	djangotest.AssertEqual(t, meGenders.Names()[0], "__empty__")
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_textchoices_functional_api
func TestEnumTextChoicesFunctionalAPI(t *testing.T) {
	medal := orm.TextEnum[string]("GOLD", "SILVER", "BRONZE")
	djangotest.AssertEqual(t, medal.Labels(), []string{"Gold", "Silver", "Bronze"})
	djangotest.AssertEqual(t, medal.Values(), []string{"GOLD", "SILVER", "BRONZE"})
	djangotest.AssertEqual(t, medal.Names(), []string{"GOLD", "SILVER", "BRONZE"})
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_textchoices_containment
func TestEnumTextChoicesContainment(t *testing.T) {
	djangotest.AssertEqual(t, meYearsInSchool.Contains("FR"), true)
	djangotest.AssertEqual(t, meYearsInSchool.Contains("XX"), false)
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_textchoices_blank_value
func TestEnumTextChoicesBlankValue(t *testing.T) {
	blankStr := orm.NewEnum(orm.Member("EMPTY", "", "(Empty)"), orm.Member("ONE", "ONE", "One"))
	djangotest.AssertEqual(t, blankStr.Labels(), []string{"(Empty)", "One"})
	djangotest.AssertEqual(t, blankStr.Values(), []string{"", "ONE"})
	djangotest.AssertEqual(t, blankStr.Names(), []string{"EMPTY", "ONE"})
}

// mePanic returns the value f panics with, or nil.
func mePanic(f func()) (recovered any) {
	defer func() { recovered = recover() }()
	f()
	return nil
}

// Go: Member takes one label, which the compiler checks, so the first case
// of Django's test has no counterpart.
//
// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_invalid_definition
func TestEnumInvalidDefinition(t *testing.T) {
	got := mePanic(func() {
		orm.NewEnum(orm.Member("APPLE", 1, "Apple"), orm.Member("PINEAPPLE", 1, "Pineapple"))
	})
	djangotest.AssertEqual(t, got, any("orm: duplicate values found in enum: PINEAPPLE -> APPLE"))
}

// Go: a member is the value itself, so its string form is the one of the
// value.
//
// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_str
func TestEnumStr(t *testing.T) {
	for _, m := range meSuits.Members() {
		got, _ := meSuits.ByName(m.Name)
		djangotest.AssertEqual(t, fmt.Sprint(got.Value), fmt.Sprint(int(m.Value)))
	}
	for _, m := range meYearsInSchool.Members() {
		got, _ := meYearsInSchool.ByName(m.Name)
		djangotest.AssertEqual(t, fmt.Sprint(got.Value), string(m.Value))
	}
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_templates
func TestEnumTemplates(t *testing.T) {
	out, err := templates.New().RenderString("{{ Suit.DIAMOND.label }}|{{ Suit.DIAMOND.value }}",
		map[string]any{"Suit": meSuits})
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, out, "Diamond|1")
}

// Go: the names a template reads as the lists of an Enum are reserved.
//
// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_property_names_conflict_with_member_names
func TestEnumPropertyNamesConflictWithMemberNames(t *testing.T) {
	got := mePanic(func() { orm.TextEnum[string]("choices", "labels", "names", "values") })
	djangotest.AssertEqual(t, got, any(`orm: enum member name "choices" conflicts with the property choices`))
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_label_member
func TestEnumLabelMember(t *testing.T) {
	stationery := orm.TextEnum[string]("label", "stamp", "sticker")
	label, ok := stationery.ByName("label")
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, label, orm.EnumMember[string]{Name: "label", Value: "label", Label: "Label"})
}

// Ported from Django: tests/model_enums/tests.py::ChoicesTests.test_do_not_call_in_templates_member
func TestEnumDoNotCallInTemplatesMember(t *testing.T) {
	special := orm.IntegerEnum[int]("do_not_call_in_templates")
	m, ok := special.ByName("do_not_call_in_templates")
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, m, orm.EnumMember[int]{
		Name: "do_not_call_in_templates", Value: 1, Label: "Do Not Call In Templates",
	})
}

// No Go counterpart: tests/model_enums/tests.py::ChoicesTests.test_do_not_call_in_templates_nonmember
// checks the attribute that keeps Django templates from calling the class;
// a template sees an Enum through its TemplateValue.

// Ported from Django: tests/model_enums/tests.py::CustomChoicesTests.test_labels_valid
//
// Go: the enumerations of Django's custom types use the Go types of their
// fields. Python's bytes is a string, as a []byte is no comparable type, and
// the frozenset enumeration Set has no counterpart, as a map is none either.
func TestEnumLabelsValid(t *testing.T) {
	date := func(y int, m time.Month, d int) orm.Date { return orm.NewDate(y, m, d) }
	dt := func(n int) time.Time { return time.Date(2000+n, time.Month(n), n, n, n, n, 0, time.UTC) }
	for name, labels := range map[string][]string{
		"Separator": orm.NewEnum(
			orm.Member("FS", "\x1c", "File Separator"), orm.Member("GS", "\x1d", "Group Separator"),
			orm.Member("RS", "\x1e", "Record Separator"), orm.Member("US", "\x1f", "Unit Separator"),
		).Labels(),
		"Constants": orm.NewEnum(
			orm.Member("PI", 3.141592653589793, "π"), orm.Member("TAU", 6.283185307179586, "τ"),
		).Labels(),
		"MoonLandings": orm.NewEnum(
			orm.Member("APOLLO_11", date(1969, 7, 20), "Apollo 11 (Eagle)"),
			orm.Member("APOLLO_12", date(1969, 11, 19), "Apollo 12 (Intrepid)"),
			orm.Member("APOLLO_14", date(1971, 2, 5), "Apollo 14 (Antares)"),
			orm.Member("APOLLO_15", date(1971, 7, 30), "Apollo 15 (Falcon)"),
			orm.Member("APOLLO_16", date(1972, 4, 21), "Apollo 16 (Orion)"),
			orm.Member("APOLLO_17", date(1972, 12, 11), "Apollo 17 (Challenger)"),
		).Labels(),
		"DateAndTime": orm.NewEnum(
			orm.Member("A", dt(10), ""), orm.Member("B", dt(11), ""), orm.Member("C", dt(12), ""),
		).Labels(),
		"MealTimes": orm.NewEnum(
			orm.Member("BREAKFAST", orm.NewTime(7, 0, 0, 0), ""),
			orm.Member("LUNCH", orm.NewTime(13, 0, 0, 0), ""),
			orm.Member("DINNER", orm.NewTime(18, 30, 0, 0), ""),
		).Labels(),
		"Frequency": orm.NewEnum(
			orm.Member("WEEK", 7*24*time.Hour, "Week"), orm.Member("DAY", 24*time.Hour, "Day"),
			orm.Member("HOUR", time.Hour, "Hour"), orm.Member("MINUTE", time.Minute, "Hour"),
			orm.Member("SECOND", time.Second, "Second"),
		).Labels(),
		"Number": orm.NewEnum(
			orm.Member("E", orm.MustDecimal("2.718281828459045"), "e"),
			orm.Member("PI", orm.MustDecimal("3.141592653589793"), "π"),
			orm.Member("TAU", orm.MustDecimal("6.283185307179586"), "τ"),
		).Labels(),
		"IPv4Address": orm.NewEnum(
			orm.Member("LOCALHOST", netip.MustParseAddr("127.0.0.1"), "Localhost"),
			orm.Member("GATEWAY", netip.MustParseAddr("192.168.0.1"), "Gateway"),
			orm.Member("BROADCAST", netip.MustParseAddr("192.168.0.255"), "Broadcast"),
		).Labels(),
		"IPv6Address": orm.NewEnum(
			orm.Member("LOCALHOST", netip.MustParseAddr("::1"), "Localhost"),
			orm.Member("UNSPECIFIED", netip.MustParseAddr("::"), "Unspecified"),
		).Labels(),
		"IPv4Network": orm.NewEnum(
			orm.Member("LOOPBACK", netip.MustParsePrefix("127.0.0.0/8"), "Loopback"),
			orm.Member("LINK_LOCAL", netip.MustParsePrefix("169.254.0.0/16"), "Link-Local"),
			orm.Member("PRIVATE_USE_A", netip.MustParsePrefix("10.0.0.0/8"), "Private-Use (Class A)"),
		).Labels(),
		"IPv6Network": orm.NewEnum(
			orm.Member("LOOPBACK", netip.MustParsePrefix("::1/128"), "Loopback"),
			orm.Member("UNSPECIFIED", netip.MustParsePrefix("::/128"), "Unspecified"),
			orm.Member("UNIQUE_LOCAL", netip.MustParsePrefix("fc00::/7"), "Unique-Local"),
			orm.Member("LINK_LOCAL_UNICAST", netip.MustParsePrefix("fe80::/10"), "Link-Local Unicast"),
		).Labels(),
	} {
		for _, label := range labels {
			if label == "" {
				t.Errorf("%s: empty label in %q", name, labels)
			}
		}
	}
}

// No Go counterpart: tests/model_enums/tests.py::CustomChoicesTests.test_bool_unsupported
// and tests/model_enums/tests.py::CustomChoicesTests.test_uuid_unsupported check that Python cannot subclass bool and UUID.
// An Enum takes any comparable type.
