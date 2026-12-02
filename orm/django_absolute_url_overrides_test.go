package orm_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// auoTestA is the model TestA of test_get_absolute_url.
type auoTestA struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// GetAbsoluteURL returns /test-a/<pk>/.
func (o *auoTestA) GetAbsoluteURL() string { return fmt.Sprintf("/test-a/%d/", o.ID) }

// auoTestB is the model TestB of test_override_get_absolute_url.
type auoTestB struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// GetAbsoluteURL returns /test-b/<pk>/, which the override replaces.
func (o *auoTestB) GetAbsoluteURL() string { return fmt.Sprintf("/test-b/%d/", o.ID) }

// auoTestC is the model TestC of test_insert_get_absolute_url, without a
// GetAbsoluteURL method.
type auoTestC struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Ported from Django: tests/absolute_url_overrides/tests.py::AbsoluteUrlOverrideTests.test_get_absolute_url
func TestAbsoluteURLOverridesGetAbsoluteURL(t *testing.T) {
	djangotest.NewRegistry(t, djangotest.App("absolute_url_overrides", &auoTestA{}))
	djangotest.AssertEqual(t, orm.HasAbsoluteURL(reflect.TypeFor[auoTestA]()), true)
	obj := auoTestA{ID: 1, Name: "Foo"}
	got, ok := orm.AbsoluteURL(obj)
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, got, fmt.Sprintf("/test-a/%d/", obj.ID))
}

// Ported from Django: tests/absolute_url_overrides/tests.py::AbsoluteUrlOverrideTests.test_override_get_absolute_url
func TestAbsoluteURLOverridesOverrideGetAbsoluteURL(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("absolute_url_overrides", &auoTestB{}))
	reg.OverrideAbsoluteURLs(map[string]func(obj any) string{
		"absolute_url_overrides.auotestb": func(o any) string {
			return fmt.Sprintf("/overridden-test-b/%d/", o.(*auoTestB).ID)
		},
	})
	obj := &auoTestB{ID: 1, Name: "Foo"}
	got, ok := orm.AbsoluteURL(obj)
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, got, fmt.Sprintf("/overridden-test-b/%d/", obj.ID))
}

// Ported from Django: tests/absolute_url_overrides/tests.py::AbsoluteUrlOverrideTests.test_insert_get_absolute_url
func TestAbsoluteURLOverridesInsertGetAbsoluteURL(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("absolute_url_overrides", &auoTestC{}))
	djangotest.AssertEqual(t, orm.HasAbsoluteURL(reflect.TypeFor[auoTestC]()), false)
	reg.OverrideAbsoluteURLs(map[string]func(obj any) string{
		"absolute_url_overrides.auotestc": func(o any) string {
			return fmt.Sprintf("/test-c/%d/", o.(*auoTestC).ID)
		},
	})
	djangotest.AssertEqual(t, orm.HasAbsoluteURL(reflect.TypeFor[auoTestC]()), true)
	obj := auoTestC{ID: 1, Name: "Foo"}
	got, ok := orm.AbsoluteURL(obj)
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, got, fmt.Sprintf("/test-c/%d/", obj.ID))
}
