package forms_test

import (
	"database/sql/driver"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// Person is the Person model of Django's tests/model_forms/models.py.
type Person struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// Category is the Category model of Django's tests/model_forms/models.py. The
// Go ORM has no SlugField: categoryOptions gives the form the slug field.
type Category struct {
	ID   int64
	Name string `orm:"max_length=20"`
	Slug string `orm:"max_length=20"`
	URL  string `orm:"max_length=40;verbose_name=The URL"`
}

// String returns the name, the __str__ of Django's Category.
func (c Category) String() string { return c.Name }

// Writer is the Writer model of Django's tests/model_forms/models.py.
type Writer struct {
	ID       int64
	Name     string `orm:"max_length=50;help_text=Use both first and last names."`
	Archived bool   `orm:"editable=false"`
}

// writerManager is Django's WriterManager: the writers that are not
// archived.
var writerManager = orm.NewManager("objects", func(qs *orm.QuerySet[Writer]) *orm.QuerySet[Writer] {
	return qs.Filter("archived", false)
})

// Meta orders the writers by name, as Django's Writer.Meta.ordering, and
// declares writerManager as the objects manager.
func (Writer) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"name"}, Managers: []orm.AnyManager{writerManager}}
}

// String returns the name, the __str__ of Django's Writer.
func (w Writer) String() string { return w.Name }

// Article is the Article model of Django's tests/model_forms/models.py.
// PubDate and Created are datetimes, there is no DateField, and Status holds
// the choice values as strings, as the ORM accepts choices on string fields
// only.
type Article struct {
	ID         int64
	Headline   string `orm:"max_length=50"`
	Slug       string `orm:"max_length=50"`
	PubDate    time.Time
	Created    time.Time `orm:"editable=false"`
	Writer     orm.FK[Writer]
	Article    string            `orm:"type=text"`
	Categories orm.M2M[Category] `orm:"blank"`
	Status     string            `orm:"max_length=1;blank"`
}

// Choices returns the choices of Article.ARTICLE_STATUS.
func (Article) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{"Status": {{Value: "1", Label: "Draft"}, {Value: "2", Label: "Pending"}, {Value: "3", Label: "Live"}}}
}

// Product is the Product model of Django's tests/model_forms/models.py, with a
// char field where Django has a SlugField.
type Product struct {
	ID   int64
	Slug string `orm:"max_length=50;unique"`
}

// Price is the Price model of Django's tests/model_forms/models.py.
type Price struct {
	ID       int64
	Price    orm.Decimal `orm:"max_digits=10;decimal_places=2"`
	Quantity int         `orm:"type=positive_int"`
}

// Meta declares unique_together on (price, quantity).
func (Price) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"Price", "Quantity"}}}
}

// Book is the Book model of Django's tests/model_forms/models.py.
type Book struct {
	ID        int64
	Title     string         `orm:"max_length=40"`
	Author    orm.FK[Writer] `orm:"null;blank"`
	SpecialID *int           `orm:"blank;null;unique"`
}

// Meta declares unique_together on (title, author).
func (Book) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"Title", "Author"}}}
}

// DerivedBook mirrors Django's DerivedBook for unique_together exclusion tests.
type DerivedBook struct {
	ID      int64
	ISBN    string `orm:"max_length=20"`
	Suffix1 int    `orm:"default=0"`
	Suffix2 int    `orm:"default=0"`
}

// Meta declares unique_together on (suffix1, suffix2).
func (DerivedBook) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"Suffix1", "Suffix2"}}}
}

// Triple mirrors Django's Triple model with overlapping unique_together tuples.
type Triple struct {
	ID     int64
	Left   int
	Middle int
	Right  int
}

// Meta declares overlapping unique_together tuples.
func (Triple) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"Left", "Middle"}, {"Middle", "Right"}}}
}

// ExplicitPK is the ExplicitPK model of Django's tests/model_forms/models.py.
type ExplicitPK struct {
	Key  string `orm:"max_length=20;pk"`
	Desc string `orm:"max_length=20;blank;unique"`
}

// Meta declares unique_together on (key, desc).
func (ExplicitPK) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"Key", "Desc"}}}
}

// Post is the Post model of Django's tests/model_forms/models.py.
type Post struct {
	ID       int64
	Title    string `orm:"max_length=50;unique_for_date=posted;blank"`
	Slug     string `orm:"max_length=50;unique_for_year=posted;blank"`
	Subtitle string `orm:"max_length=50;unique_for_month=posted;blank"`
	Posted   orm.Date
}

// String returns the title, the __str__ of Django's Post.
func (p Post) String() string { return p.Title }

// DateTimePost is the DateTimePost model of Django's
// tests/model_forms/models.py.
type DateTimePost struct {
	ID       int64
	Title    string    `orm:"max_length=50;unique_for_date=posted;blank"`
	Slug     string    `orm:"max_length=50;unique_for_year=posted;blank"`
	Subtitle string    `orm:"max_length=50;unique_for_month=posted;blank"`
	Posted   time.Time `orm:"editable=false"`
}

// String returns the title, the __str__ of Django's DateTimePost.
func (p DateTimePost) String() string { return p.Title }

// FlexibleDatePost is the FlexibleDatePost model of Django's
// tests/model_forms/models.py.
type FlexibleDatePost struct {
	ID       int64
	Title    string    `orm:"max_length=50;unique_for_date=posted;blank"`
	Slug     string    `orm:"max_length=50;unique_for_year=posted;blank"`
	Subtitle string    `orm:"max_length=50;unique_for_month=posted;blank"`
	Posted   *orm.Date `orm:"blank;null"`
}

// Character is the Character model of Django's tests/model_forms/models.py.
type Character struct {
	ID         int64
	Username   string `orm:"max_length=100"`
	LastAction time.Time
}

// String returns the user name, the __str__ of Django's Character.
func (c Character) String() string { return c.Username }

// Student is the Student model of Django's tests/model_forms/models.py.
type Student struct {
	ID        int64
	Character orm.FK[Character]
	Study     string `orm:"max_length=30"`
}

// Award is the Award model of Django's tests/model_forms/models.py, a model
// with ForeignKey(blank=False, null=True).
type Award struct {
	ID        int64
	Name      string            `orm:"max_length=30"`
	Character orm.FK[Character] `orm:"null;on_delete=set_null"`
}

// PublicationDefaults is the PublicationDefaults model of Django's
// tests/model_forms/models.py with the defaults a tag can express: the ORM has
// no callable defaults, DateField or FileField.
type PublicationDefaults struct {
	ID     int64
	Title  string `orm:"max_length=30"`
	Mode   string `orm:"max_length=2;default=di"`
	Active bool   `orm:"default=true"`
}

// Choices returns the choices of PublicationDefaults.MODE_CHOICES.
func (PublicationDefaults) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{"Mode": {{Value: "di", Label: "direct"}, {Value: "de", Label: "delayed"}}}
}

// ArticleStatus is the ArticleStatus model of Django's
// tests/model_forms/models.py.
type ArticleStatus struct {
	ID     int64
	Status string `orm:"max_length=2;blank"`
}

// Choices returns the choices of ArticleStatus.ARTICLE_STATUS_CHAR.
func (ArticleStatus) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{"Status": {{Value: "d", Label: "Draft"}, {Value: "p", Label: "Pending"}, {Value: "l", Label: "Live"}}}
}

// CustomErrorMessage is the CustomErrorMessage model of Django's
// tests/model_forms/models.py.
type CustomErrorMessage struct {
	ID    int64
	Name1 string `orm:"max_length=50"`
	Name2 string `orm:"max_length=50"`
}

// Meta attaches ValidateSlug and model-level custom invalid messages.
func (CustomErrorMessage) Meta() orm.Meta {
	return orm.Meta{
		Validators: map[string][]orm.Validator{
			"Name1": {forms.ValidateSlug},
			"Name2": {forms.ValidateSlug},
		},
		ErrorMessages: map[string]map[string]string{
			"Name1": {"invalid": "Model custom error message."},
			"Name2": {"invalid": "Model custom error message."},
		},
	}
}

// Clean implements Django's CustomErrorMessage.clean().
func (c *CustomErrorMessage) Clean() error {
	switch c.Name1 {
	case "FORBIDDEN_VALUE":
		return orm.ValidationErrorDict(map[string]any{
			"name1": orm.ValidationErrors(orm.NewValidationError("Model.clean() error messages.", "")),
		})
	case "FORBIDDEN_VALUE2":
		return orm.ValidationErrorDict(map[string]any{
			"name1": "Model.clean() error messages (simpler syntax).",
		})
	case "GLOBAL_ERROR":
		return orm.NewValidationError("Global error message.", "")
	}
	return nil
}

// NullableUniqueCharFieldModel is Django's NullableUniqueCharFieldModel.
type NullableUniqueCharFieldModel struct {
	ID       int64
	Codename *string `orm:"max_length=50;blank;null;unique"`
	Email    *string `orm:"type=email;blank;null"`
	Slug     *string `orm:"type=slug;blank;null"`
	URL      *string `orm:"type=url;blank;null"`
}

// ConstraintsModel is the ConstraintsModel of Django's
// tests/model_forms/models.py.
type ConstraintsModel struct {
	ID       int64
	Name     string      `orm:"max_length=100"`
	Category string      `orm:"max_length=50;default=uncategorized"`
	Price    orm.Decimal `orm:"max_digits=10;decimal_places=2;default=0"`
}

// Meta declares the constraints of Django's ConstraintsModel.
func (ConstraintsModel) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{
			Expressions:           []orm.Expr{orm.F("name"), orm.F("category")},
			Name:                  "unique_name_category",
			ViolationErrorMessage: "This product already exists.",
		},
		orm.CheckConstraint{
			Condition:             orm.Q("price__gt", 0),
			Name:                  "price_gte_zero",
			ViolationErrorMessage: "Price must be greater than zero.",
		},
	}}
}

// AttnameConstraintsModel is the AttnameConstraintsModel of Django's
// tests/model_forms/models.py.
type AttnameConstraintsModel struct {
	ID    int64
	Left  orm.FK[AttnameConstraintsModel] `orm:"null;on_delete=set_null;related_name=+"`
	Right orm.FK[AttnameConstraintsModel] `orm:"null;on_delete=set_null;related_name=+"`
}

// Meta declares the check constraint of Django's AttnameConstraintsModel,
// which names the column of the right foreign key.
func (AttnameConstraintsModel) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{
			Name:      "%(app_label)s_%(class)s_left_not_right",
			Condition: orm.Not(orm.Q("left", orm.F("right_id"))),
		},
	}}
}

// Markup is the value of Django's MarkupField in tests/model_forms/models.py,
// a custom value type over a char field.
type Markup string

// Scan reads the markup from its column.
func (m *Markup) Scan(src any) error {
	s, _ := src.(string)
	*m = Markup(s)
	return nil
}

// Value returns the markup for its column.
func (m Markup) Value() (driver.Value, error) { return string(m), nil }

// FormField returns nil, as MarkupField.formfield: the field stays out of
// every model form.
func (Markup) FormField(*orm.Field, forms.Field) forms.Field { return nil }

// CustomFieldForExclusionModel is the CustomFieldForExclusionModel of
// Django's tests/model_forms/models.py.
type CustomFieldForExclusionModel struct {
	ID     int64
	Name   string `orm:"max_length=10"`
	Markup Markup `orm:"max_length=20"`
}

// Cost is a custom value type over a decimal field.
type Cost struct {
	Amount orm.Decimal
}

// Scan reads the amount from the value of the decimal field.
func (c *Cost) Scan(src any) error { return c.Amount.Scan(src) }

// Value returns the amount for the decimal column.
func (c Cost) Value() (driver.Value, error) { return c.Amount.Value() }

// CostItem is a model with a field of the custom value type Cost.
type CostItem struct {
	ID   int64
	Name string `orm:"max_length=20"`
	Cost Cost   `orm:"type=decimal;max_digits=6;decimal_places=2"`
}

// mfModels returns the models of the ported tests/model_forms tests.
func mfModels() []any {
	return []any{
		&Person{}, &Category{}, &Writer{}, &Article{}, &Product{}, &Price{}, &Book{},
		&DerivedBook{}, &Triple{}, &ExplicitPK{}, &Post{}, &DateTimePost{}, &FlexibleDatePost{},
		&Character{}, &Student{},
		&Award{}, &PublicationDefaults{}, &ArticleStatus{}, &CustomErrorMessage{},
		&NullableUniqueCharFieldModel{}, &ConstraintsModel{}, &AttnameConstraintsModel{},
		&CustomFieldForExclusionModel{}, &CostItem{},
	}
}

// eachMF runs fn on every database with the model_forms models.
func eachMF(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	djangotest.EachDB(t, mfModels(), fn)
}

// categoryOptions is the Meta of Django's CategoryForm variants: every
// field, with the slug field that the ORM cannot express as a model field.
func categoryOptions(extra ...forms.ModelFormOption) []forms.ModelFormOption {
	return append([]forms.ModelFormOption{
		forms.WithFormField("slug", forms.NewSlugField(forms.MaxLength(20))),
	}, extra...)
}

// articleOptions gives the Article form the date field of Django's pub_date.
func articleOptions(extra ...forms.ModelFormOption) []forms.ModelFormOption {
	return append([]forms.ModelFormOption{
		forms.WithFormField("slug", forms.NewSlugField(forms.MaxLength(50))),
		forms.WithFormField("pub_date", forms.NewDateField()),
	}, extra...)
}

// assertErrContains fails the test unless err is an error whose message
// contains want, the Go side of assertRaisesMessage.
func assertErrContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v, want one containing %q", err, want)
	}
}

// Inventory is the Inventory model of Django's tests/model_forms/models.py.
type Inventory struct {
	orm.RelCache
	ID      int64
	Barcode uint32            `orm:"unique"`
	Parent  orm.FK[Inventory] `orm:"on_delete=set_null;to_field=barcode;blank;null"`
	Name    string            `orm:"max_length=20"`
}

// Meta orders the items by name, as Django's Inventory.Meta.ordering.
func (Inventory) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name, the __str__ of Django's Inventory.
func (i Inventory) String() string { return i.Name }

// Color is the Color model of Django's tests/model_forms/models.py.
type Color struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// String returns the name, the __str__ of Django's Color.
func (c Color) String() string { return c.Name }

// ColorfulItem is the ColorfulItem model of Django's
// tests/model_forms/models.py. It embeds orm.RelCache to keep its prefetched
// colors.
type ColorfulItem struct {
	orm.RelCache
	ID     int64
	Name   string `orm:"max_length=50"`
	Colors orm.M2M[Color]
}
