// Package admincustomurls_test ports Django's tests/admin_custom_urls. It
// lives in its own package so that the models keep the names of Django's
// models, which the names of the admin routes carry.
package admincustomurls_test

// Action is tests/admin_custom_urls/models.py::Action, with a primary key
// that is a CharField.
type Action struct {
	Name        string `orm:"pk;max_length=50"`
	Description string `orm:"max_length=70"`
}

// String returns the name, as Django's Action.__str__.
func (a Action) String() string { return a.Name }

// Person is tests/admin_custom_urls/models.py::Person.
type Person struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// Car is tests/admin_custom_urls/models.py::Car.
type Car struct {
	ID   int64
	Name string `orm:"max_length=20"`
}
