package views_test

import (
	"log/slog"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/views"
)

// No Go counterpart: tests/pagination/tests.py::PaginationTests.test_get_page_hook
// subclasses Paginator to return another Page class from _get_page. Page
// returns a *Page; a caller that needs another page type wraps it.

// No Go counterpart: tests/pagination/tests.py::PaginationTests.test_paginator_async,
// tests/pagination/tests.py::PaginationTests.test_invalid_apage_number_async,
// tests/pagination/tests.py::PaginationTests.test_paginate_misc_classes_async,
// tests/pagination/tests.py::PaginationTests.test_acount_does_not_silence_attribute_error_async,
// tests/pagination/tests.py::PaginationTests.test_acount_does_not_silence_type_error_async,
// tests/pagination/tests.py::PaginationTests.test_page_indexes_async,
// tests/pagination/tests.py::PaginationTests.test_page_sequence_async,
// tests/pagination/tests.py::PaginationTests.test_get_page_hook_async,
// tests/pagination/tests.py::PaginationTests.test_aget_page_async,
// tests/pagination/tests.py::PaginationTests.test_aget_page_empty_object_list_async,
// tests/pagination/tests.py::PaginationTests.test_aget_page_empty_obj_list_and_allow_empty_first_page_false_async,
// tests/pagination/tests.py::PaginationTests.test_paginator_iteration_async,
// tests/pagination/tests.py::PaginationTests.test_aget_elided_page_range_async,
// tests/pagination/tests.py::ModelPaginationTests.test_first_page_async,
// tests/pagination/tests.py::ModelPaginationTests.test_last_page_async,
// tests/pagination/tests.py::ModelPaginationTests.test_page_getitem_async,
// tests/pagination/tests.py::ModelPaginationTests.test_paginating_unordered_queryset_raises_warning_async,
// tests/pagination/tests.py::ModelPaginationTests.test_paginating_empty_queryset_does_not_warn_async,
// tests/pagination/tests.py::ModelPaginationTests.test_paginating_unordered_object_list_raises_warning_async,
// tests/pagination/tests.py::ModelPaginationTests.test_async_page_object_list_raises_type_error_before_await,
// tests/pagination/tests.py::ModelPaginationTests.test_async_page_aiteration,
// tests/pagination/tests.py::ModelPaginationTests.test_aget_object_list:
// these test AsyncPaginator. The async ORM is out of scope; the methods of a
// Paginator take a context.

// unorderedWarning is the message of Django's UnorderedObjectListWarning for
// the object list named name.
func unorderedWarning(name string) string {
	return "Pagination may yield inconsistent results with an unordered object_list: " + name + "."
}

// Go: the warning is a log record at warn level, and the queryset is named
// by the Go type of its model.
//
// Ported from Django: tests/pagination/tests.py::ModelPaginationTests.test_paginating_unordered_queryset_raises_warning
func TestPaginatingUnorderedQuerysetRaisesWarning(t *testing.T) {
	djangotest.EachDB(t, []any{&PaginationArticle{}}, func(t *testing.T, db *orm.DB) {
		logs := captureLogs(t)
		views.NewPaginator(views.QuerySetList(orm.Query[PaginationArticle](db)), 5)
		djangotest.AssertEqual(t, logs.messages(slog.LevelWarn), []string{
			unorderedWarning("views_test.PaginationArticle QuerySet"),
		})
	})
}

// Ported from Django: tests/pagination/tests.py::ModelPaginationTests.test_paginating_empty_queryset_does_not_warn
func TestPaginatingEmptyQuerysetDoesNotWarn(t *testing.T) {
	djangotest.EachDB(t, []any{&PaginationArticle{}}, func(t *testing.T, db *orm.DB) {
		logs := captureLogs(t)
		views.NewPaginator(views.QuerySetList(orm.Query[PaginationArticle](db).None()), 5)
		djangotest.AssertEqual(t, logs.messages(slog.LevelWarn), []string(nil))
	})
}

// unorderedList is the ObjectList of
// test_paginating_unordered_object_list_raises_warning: it reports no order
// and is no queryset.
type unorderedList struct{ views.ObjectList[string] }

// Ordered is the ordered attribute of the object list.
func (unorderedList) Ordered() bool { return false }

// String is the repr of the object list.
func (unorderedList) String() string { return "<ObjectList>" }

// Go: an ObjectList reports its order with an Ordered method and is named by
// its String method, Django's repr.
//
// Ported from Django: tests/pagination/tests.py::ModelPaginationTests.test_paginating_unordered_object_list_raises_warning
func TestPaginatingUnorderedObjectListRaisesWarning(t *testing.T) {
	logs := captureLogs(t)
	views.NewPaginator[string](unorderedList{views.SliceList([]string{"a"})}, 5)
	djangotest.AssertEqual(t, logs.messages(slog.LevelWarn), []string{unorderedWarning("<ObjectList>")})
}

// No Django test exists: an ordered queryset and a slice give no warning.
func TestPaginatingOrderedListDoesNotWarn(t *testing.T) {
	djangotest.EachDB(t, []any{&PaginationArticle{}}, func(t *testing.T, db *orm.DB) {
		logs := captureLogs(t)
		views.NewPaginator(views.QuerySetList(orm.Query[PaginationArticle](db).OrderBy("id")), 5)
		views.NewPaginator(views.SliceList([]string{"a"}), 5)
		djangotest.AssertEqual(t, logs.messages(slog.LevelWarn), []string(nil))
	})
}
