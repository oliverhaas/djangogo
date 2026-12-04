package admindocs

import (
	"reflect"
	"strconv"

	"github.com/oliverhaas/djangogo/orm"
)

// Describer is implemented by a custom value type (see orm.CustomValue) that
// describes its fields on the model documentation pages, as the description
// attribute of a Django field subclass does.
type Describer interface {
	Description() string
}

// fieldDescriptions are the descriptions of Django's field classes, keyed by
// the class name. "%(max_length)s" is filled in by ReadableFieldDataType.
var fieldDescriptions = map[string]string{
	"AutoField":                  "Integer",
	"BigAutoField":               "Big (8 byte) integer",
	"SmallAutoField":             "Small integer",
	"BooleanField":               "Boolean (Either True or False)",
	"CharField":                  "String (up to %(max_length)s)",
	"DateField":                  "Date (without time)",
	"DateTimeField":              "Date (with time)",
	"DecimalField":               "Decimal number",
	"DurationField":              "Duration",
	"EmailField":                 "Email address",
	"FilePathField":              "File path",
	"FloatField":                 "Floating point number",
	"IntegerField":               "Integer",
	"BigIntegerField":            "Big (8 byte) integer",
	"SmallIntegerField":          "Small integer",
	"GenericIPAddressField":      "IP address",
	"PositiveBigIntegerField":    "Positive big integer",
	"PositiveIntegerField":       "Positive integer",
	"PositiveSmallIntegerField":  "Positive small integer",
	"SlugField":                  "Slug (up to %(max_length)s)",
	"TextField":                  "Text",
	"TimeField":                  "Time",
	"URLField":                   "URL",
	"BinaryField":                "Raw binary data",
	"UUIDField":                  "Universally unique identifier",
	"JSONField":                  "A JSON object",
	"FileField":                  "File",
	"ImageField":                 "Image",
	"ForeignKey":                 "Foreign Key (type determined by related field)",
	"OneToOneField":              "One-to-one relationship",
	"ManyToManyField":            "Many-to-many relationship",
}

// ReadableFieldDataType returns the description of the type of a field,
// Django's get_readable_field_data_type: "Boolean (Either True or False)" or
// "String (up to 255)". A field of a custom value type that implements
// Describer has its Description; any other custom value type has "Field of
// type: <Type>", the description of Django's Field.
func ReadableFieldDataType(f *orm.Field) string {
	if rt := f.CustomType(); rt != nil {
		if d, ok := reflect.Zero(rt).Interface().(Describer); ok {
			return d.Description()
		}
		if d, ok := reflect.New(rt).Interface().(Describer); ok {
			return d.Description()
		}
		return "Field of type: " + rt.Name()
	}
	class := f.InternalType()
	if f.Rel == nil {
		class = f.Kind.FieldClassName()
	}
	desc, ok := fieldDescriptions[class]
	if !ok {
		return "Field of type: " + class
	}
	switch class {
	case "CharField":
		if f.MaxLength == 0 {
			// Django's CharField with max_length=None.
			return "String (unlimited)"
		}
		return "String (up to " + strconv.Itoa(f.MaxLength) + ")"
	case "SlugField":
		return "Slug (up to " + strconv.Itoa(f.MaxLength) + ")"
	}
	return desc
}
