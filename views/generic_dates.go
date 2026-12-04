package views

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/timezone"
)

// The periods of the date views. They are also kinds of QuerySet.Dates.
const (
	periodYear  = "year"
	periodMonth = "month"
	periodWeek  = "week"
	periodDay   = "day"
)

// ArchiveIndexView renders the latest objects of model T by a date field,
// Django's ArchiveIndexView. It answers GET and HEAD:
//
//	mux.Handle("/posts/archive/", views.ArchiveIndexView[Post]{DB: db, Engine: engine, DateField: "pub_date"})
//
// The template is "<app>/<model>_archive.html". Its context holds the objects
// under "object_list" and "latest", ordered by the date field descending, and
// the years with objects under "date_list", newest first. A date in
// "date_list" is an orm.Date for a date field and a time.Time in the current
// time zone for a datetime field. With PaginateBy the context also holds
// "paginator", "page_obj" and "is_paginated", as in ListView.
//
// As in all date views, objects dated after now are left out unless
// AllowFuture is set, and a request without objects is answered with the 404
// page unless AllowEmpty is set. Set DB also when Queryset is set: the model
// name, the default template name and the template form of the objects come
// from the registry of DB.
//
// An unpaginated archive costs two queries, a paginated one four.
type ArchiveIndexView[T any] struct {
	// DB is the database of the model (model).
	DB *orm.DB
	// Engine renders the template and the error templates.
	Engine *templates.Engine
	// Queryset is the list to show (queryset). Nil shows all objects of T.
	Queryset *orm.QuerySet[T]
	// GetQueryset replaces overriding get_queryset.
	GetQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	// DateField is the date or datetime field the view filters by
	// (date_field). It is required.
	DateField string
	// AllowFuture shows objects dated after now (allow_future).
	AllowFuture bool
	// AllowEmpty renders a page without objects instead of the 404 page
	// (allow_empty).
	AllowEmpty bool
	// DateListPeriod is the period of the dates in "date_list": "year",
	// "month", "week" or "day" (date_list_period, default "year").
	DateListPeriod string
	// Ordering orders the objects by these columns, "-" first for descending
	// (ordering, default the date field descending).
	Ordering []string
	// PaginateBy is the page size (paginate_by). Zero shows the whole list.
	PaginateBy int
	// PaginateOrphans is the number of items the last page holds on top of
	// PaginateBy (paginate_orphans).
	PaginateOrphans int
	// PageKwarg names the path value or query parameter with the page number
	// (page_kwarg, default "page").
	PageKwarg string
	// GetPaginator replaces overriding get_paginator.
	GetPaginator func(list ObjectList[T], perPage, orphans int, allowEmptyFirstPage bool) *Paginator[T]
	// ContextObjectName is the context key of the list next to "object_list"
	// (context_object_name, default "latest").
	ContextObjectName string
	// TemplateName is the template to render (template_name). The default
	// name stays a second candidate.
	TemplateName string
	// TemplateNameSuffix is the suffix of the default template name
	// (template_name_suffix, default "_archive").
	TemplateNameSuffix string
	// ContentType overrides the Content-Type header (content_type).
	ContentType string
	// ExtraContext is added to the context (extra_context).
	ExtraContext map[string]any
	// GetContextData replaces overriding get_context_data.
	GetContextData ContextFunc
	// GetTemplateNames replaces overriding get_template_names.
	GetTemplateNames func(r *http.Request) ([]string, error)
}

// ServeHTTP renders the archive for GET and HEAD.
func (v ArchiveIndexView[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dispatch(w, r, v.Engine, methodHandlers{get: v.get})
}

// core maps the exported fields to the shared date list machinery.
func (v ArchiveIndexView[T]) core() *dateListCore[T] {
	return &dateListCore[T]{
		name: "ArchiveIndexView", self: v, db: v.DB, engine: v.Engine,
		queryset: v.Queryset, getQueryset: v.GetQueryset, dateField: v.DateField,
		allowFuture: v.AllowFuture, allowEmpty: v.AllowEmpty, ordering: v.Ordering,
		templateName: v.TemplateName, templateNameSuffix: orDefault(v.TemplateNameSuffix, "_archive"),
		contentType: v.ContentType, extraContext: v.ExtraContext,
		getContextData: v.GetContextData, getTemplateNames: v.GetTemplateNames,
		list: ListView[T]{
			DB: v.DB, PaginateBy: v.PaginateBy, PaginateOrphans: v.PaginateOrphans,
			PageKwarg: v.PageKwarg, GetPaginator: v.GetPaginator,
			ContextObjectName: orDefault(v.ContextObjectName, "latest"),
		},
	}
}

// get renders the archive, Django's BaseArchiveIndexView.get_dated_items.
func (v ArchiveIndexView[T]) get(w http.ResponseWriter, r *http.Request) error {
	c := v.core()
	q, err := c.query(r)
	if err != nil {
		return err
	}
	qs, rows, err := c.dated(r.Context(), q, true)
	if err != nil {
		return err
	}
	dates, n, err := c.dateList(r.Context(), q, qs, orDefault(v.DateListPeriod, periodYear), "DESC")
	if err != nil {
		return err
	}
	list := c.objects(qs, rows)
	if n == 0 {
		list = QuerySetList(qs.None())
	}
	return c.render(w, r, list, dates, nil)
}

// YearArchiveView renders the objects of model T dated in one year, Django's
// YearArchiveView. It answers GET and HEAD:
//
//	mux.Handle("/posts/{year}/", views.YearArchiveView[Post]{DB: db, Engine: engine, DateField: "pub_date"})
//
// The year comes from Year, the path value "year" or the query parameter
// "year", in this order, and is parsed with YearFormat. The template is
// "<app>/<model>_archive_year.html". Its context holds the months with objects
// under "date_list", the first day of the year under "year", and the first
// days of the next and the previous year under "next_year" and
// "previous_year". Without AllowEmpty these are the nearest years with
// objects, nil when there is none. The objects themselves are only in
// "object_list" and "<model>_list" with MakeObjectList. The fields shared with
// ArchiveIndexView work as there.
type YearArchiveView[T any] struct {
	// DB is the database of the model (model).
	DB *orm.DB
	// Engine renders the template and the error templates.
	Engine *templates.Engine
	// Queryset is the list to filter (queryset). Nil uses all objects of T.
	Queryset *orm.QuerySet[T]
	// GetQueryset replaces overriding get_queryset.
	GetQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	// DateField is the date or datetime field the view filters by
	// (date_field). It is required.
	DateField string
	// AllowFuture shows objects dated after now (allow_future).
	AllowFuture bool
	// AllowEmpty renders a year without objects instead of the 404 page
	// (allow_empty).
	AllowEmpty bool
	// Year is the year to show (year). Empty reads the request.
	Year string
	// YearFormat is the strptime format of the year (year_format, default
	// "%Y").
	YearFormat string
	// DateListPeriod is the period of the dates in "date_list"
	// (date_list_period, default "month").
	DateListPeriod string
	// MakeObjectList puts the objects of the year into the context
	// (make_object_list). Without it the object list is empty.
	MakeObjectList bool
	// Ordering orders the objects by these columns, "-" first for descending
	// (ordering, default the date field descending).
	Ordering []string
	// PaginateBy is the page size (paginate_by). Zero shows the whole list.
	PaginateBy int
	// PaginateOrphans is the number of items the last page holds on top of
	// PaginateBy (paginate_orphans).
	PaginateOrphans int
	// PageKwarg names the path value or query parameter with the page number
	// (page_kwarg, default "page").
	PageKwarg string
	// GetPaginator replaces overriding get_paginator.
	GetPaginator func(list ObjectList[T], perPage, orphans int, allowEmptyFirstPage bool) *Paginator[T]
	// ContextObjectName is the context key of the list next to "object_list"
	// (context_object_name, default "<model>_list").
	ContextObjectName string
	// TemplateName is the template to render (template_name). The default
	// name stays a second candidate.
	TemplateName string
	// TemplateNameSuffix is the suffix of the default template name
	// (template_name_suffix, default "_archive_year").
	TemplateNameSuffix string
	// ContentType overrides the Content-Type header (content_type).
	ContentType string
	// ExtraContext is added to the context (extra_context).
	ExtraContext map[string]any
	// GetContextData replaces overriding get_context_data.
	GetContextData ContextFunc
	// GetTemplateNames replaces overriding get_template_names.
	GetTemplateNames func(r *http.Request) ([]string, error)
}

// ServeHTTP renders the year for GET and HEAD.
func (v YearArchiveView[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dispatch(w, r, v.Engine, methodHandlers{get: v.get})
}

// core maps the exported fields to the shared date list machinery.
func (v YearArchiveView[T]) core() *dateListCore[T] {
	return &dateListCore[T]{
		name: "YearArchiveView", self: v, db: v.DB, engine: v.Engine,
		queryset: v.Queryset, getQueryset: v.GetQueryset, dateField: v.DateField,
		allowFuture: v.AllowFuture, allowEmpty: v.AllowEmpty, ordering: v.Ordering,
		templateName: v.TemplateName, templateNameSuffix: orDefault(v.TemplateNameSuffix, "_archive_year"),
		contentType: v.ContentType, extraContext: v.ExtraContext,
		getContextData: v.GetContextData, getTemplateNames: v.GetTemplateNames,
		list: ListView[T]{
			DB: v.DB, PaginateBy: v.PaginateBy, PaginateOrphans: v.PaginateOrphans,
			PageKwarg: v.PageKwarg, GetPaginator: v.GetPaginator, ContextObjectName: v.ContextObjectName,
		},
	}
}

// get renders the year, Django's BaseYearArchiveView.get_dated_items.
func (v YearArchiveView[T]) get(w http.ResponseWriter, r *http.Request) error {
	c := v.core()
	year, err := periodValue(r, periodYear, v.Year)
	if err != nil {
		return err
	}
	q, err := c.query(r)
	if err != nil {
		return err
	}
	date, err := dateFromString(year, orDefault(v.YearFormat, "%Y"), "", "", "", "")
	if err != nil {
		return err
	}
	end, err := c.periodEnd(periodYear, date)
	if err != nil {
		return err
	}
	ctx := r.Context()
	qs, rows, err := c.dated(ctx, q, v.MakeObjectList, q.between(date, end)...)
	if err != nil {
		return err
	}
	dates, _, err := c.dateList(ctx, q, qs, orDefault(v.DateListPeriod, periodMonth), "ASC")
	if err != nil {
		return err
	}
	list := c.objects(qs, rows)
	if !v.MakeObjectList {
		list = QuerySetList(qs.None())
	}
	extra, err := c.adjacentPeriods(ctx, q, date, periodYear, "next_year", "previous_year")
	if err != nil {
		return err
	}
	extra["year"] = date
	return c.render(w, r, list, dates, extra)
}

// MonthArchiveView renders the objects of model T dated in one month, Django's
// MonthArchiveView. It answers GET and HEAD:
//
//	mux.Handle("/posts/{year}/{month}/", views.MonthArchiveView[Post]{DB: db, Engine: engine, DateField: "pub_date"})
//
// The year and the month come from Year and Month, the path values or the
// query parameters "year" and "month", and are parsed with YearFormat and
// MonthFormat. The default month format "%b" reads English month
// abbreviations in any case ("jan", "Oct"). The template is
// "<app>/<model>_archive_month.html". Its context holds the objects, the days
// with objects under "date_list", the first day of the month under "month",
// and "next_month" and "previous_month" as YearArchiveView has its years. The
// fields shared with ArchiveIndexView work as there.
type MonthArchiveView[T any] struct {
	// DB is the database of the model (model).
	DB *orm.DB
	// Engine renders the template and the error templates.
	Engine *templates.Engine
	// Queryset is the list to filter (queryset). Nil uses all objects of T.
	Queryset *orm.QuerySet[T]
	// GetQueryset replaces overriding get_queryset.
	GetQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	// DateField is the date or datetime field the view filters by
	// (date_field). It is required.
	DateField string
	// AllowFuture shows objects dated after now (allow_future).
	AllowFuture bool
	// AllowEmpty renders a month without objects instead of the 404 page
	// (allow_empty).
	AllowEmpty bool
	// Year is the year to show (year). Empty reads the request.
	Year string
	// YearFormat is the strptime format of the year (year_format, default
	// "%Y").
	YearFormat string
	// Month is the month to show (month). Empty reads the request.
	Month string
	// MonthFormat is the strptime format of the month (month_format, default
	// "%b").
	MonthFormat string
	// DateListPeriod is the period of the dates in "date_list"
	// (date_list_period, default "day").
	DateListPeriod string
	// Ordering orders the objects by these columns, "-" first for descending
	// (ordering, default the date field descending).
	Ordering []string
	// PaginateBy is the page size (paginate_by). Zero shows the whole list.
	PaginateBy int
	// PaginateOrphans is the number of items the last page holds on top of
	// PaginateBy (paginate_orphans).
	PaginateOrphans int
	// PageKwarg names the path value or query parameter with the page number
	// (page_kwarg, default "page").
	PageKwarg string
	// GetPaginator replaces overriding get_paginator.
	GetPaginator func(list ObjectList[T], perPage, orphans int, allowEmptyFirstPage bool) *Paginator[T]
	// ContextObjectName is the context key of the list next to "object_list"
	// (context_object_name, default "<model>_list").
	ContextObjectName string
	// TemplateName is the template to render (template_name). The default
	// name stays a second candidate.
	TemplateName string
	// TemplateNameSuffix is the suffix of the default template name
	// (template_name_suffix, default "_archive_month").
	TemplateNameSuffix string
	// ContentType overrides the Content-Type header (content_type).
	ContentType string
	// ExtraContext is added to the context (extra_context).
	ExtraContext map[string]any
	// GetContextData replaces overriding get_context_data.
	GetContextData ContextFunc
	// GetTemplateNames replaces overriding get_template_names.
	GetTemplateNames func(r *http.Request) ([]string, error)
}

// ServeHTTP renders the month for GET and HEAD.
func (v MonthArchiveView[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dispatch(w, r, v.Engine, methodHandlers{get: v.get})
}

// core maps the exported fields to the shared date list machinery.
func (v MonthArchiveView[T]) core() *dateListCore[T] {
	return &dateListCore[T]{
		name: "MonthArchiveView", self: v, db: v.DB, engine: v.Engine,
		queryset: v.Queryset, getQueryset: v.GetQueryset, dateField: v.DateField,
		allowFuture: v.AllowFuture, allowEmpty: v.AllowEmpty, ordering: v.Ordering,
		templateName: v.TemplateName, templateNameSuffix: orDefault(v.TemplateNameSuffix, "_archive_month"),
		contentType: v.ContentType, extraContext: v.ExtraContext,
		getContextData: v.GetContextData, getTemplateNames: v.GetTemplateNames,
		list: ListView[T]{
			DB: v.DB, PaginateBy: v.PaginateBy, PaginateOrphans: v.PaginateOrphans,
			PageKwarg: v.PageKwarg, GetPaginator: v.GetPaginator, ContextObjectName: v.ContextObjectName,
		},
	}
}

// get renders the month, Django's BaseMonthArchiveView.get_dated_items.
func (v MonthArchiveView[T]) get(w http.ResponseWriter, r *http.Request) error {
	c := v.core()
	year, err := periodValue(r, periodYear, v.Year)
	if err != nil {
		return err
	}
	month, err := periodValue(r, periodMonth, v.Month)
	if err != nil {
		return err
	}
	q, err := c.query(r)
	if err != nil {
		return err
	}
	date, err := dateFromString(year, orDefault(v.YearFormat, "%Y"), month, orDefault(v.MonthFormat, "%b"), "", "")
	if err != nil {
		return err
	}
	end, err := c.periodEnd(periodMonth, date)
	if err != nil {
		return err
	}
	ctx := r.Context()
	qs, rows, err := c.dated(ctx, q, true, q.between(date, end)...)
	if err != nil {
		return err
	}
	dates, _, err := c.dateList(ctx, q, qs, orDefault(v.DateListPeriod, periodDay), "ASC")
	if err != nil {
		return err
	}
	extra, err := c.adjacentPeriods(ctx, q, date, periodMonth, "next_month", "previous_month")
	if err != nil {
		return err
	}
	extra["month"] = date
	return c.render(w, r, c.objects(qs, rows), dates, extra)
}

// weekStarts maps the week formats of WeekArchiveView to the weekday, in the
// numbering of %w, that a week starts on, Django's week_choices.
var weekStarts = map[string]string{"%U": "0", "%V": "1", "%W": "1"}

// WeekArchiveView renders the objects of model T dated in one week, Django's
// WeekArchiveView. It answers GET and HEAD:
//
//	mux.Handle("/posts/{year}/week/{week}/", views.WeekArchiveView[Post]{DB: db, Engine: engine, DateField: "pub_date"})
//
// The year and the week come from Year and Week, the path values or the query
// parameters "year" and "week". WeekFormat decides the numbering: "%U" for
// weeks that start on Sunday (the default), "%W" for weeks that start on
// Monday, and "%V" for ISO weeks, which need the ISO year format "%G". The
// template is "<app>/<model>_archive_week.html". Its context holds the
// objects, the first day of the week under "week", "next_week" and
// "previous_week" as YearArchiveView has its years, and nil under
// "date_list". The fields shared with ArchiveIndexView work as there.
type WeekArchiveView[T any] struct {
	// DB is the database of the model (model).
	DB *orm.DB
	// Engine renders the template and the error templates.
	Engine *templates.Engine
	// Queryset is the list to filter (queryset). Nil uses all objects of T.
	Queryset *orm.QuerySet[T]
	// GetQueryset replaces overriding get_queryset.
	GetQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	// DateField is the date or datetime field the view filters by
	// (date_field). It is required.
	DateField string
	// AllowFuture shows objects dated after now (allow_future).
	AllowFuture bool
	// AllowEmpty renders a week without objects instead of the 404 page
	// (allow_empty).
	AllowEmpty bool
	// Year is the year to show (year). Empty reads the request.
	Year string
	// YearFormat is the strptime format of the year (year_format, default
	// "%Y").
	YearFormat string
	// Week is the week to show (week). Empty reads the request.
	Week string
	// WeekFormat is the strptime format of the week: "%U", "%W" or "%V"
	// (week_format, default "%U").
	WeekFormat string
	// Ordering orders the objects by these columns, "-" first for descending
	// (ordering, default the date field descending).
	Ordering []string
	// PaginateBy is the page size (paginate_by). Zero shows the whole list.
	PaginateBy int
	// PaginateOrphans is the number of items the last page holds on top of
	// PaginateBy (paginate_orphans).
	PaginateOrphans int
	// PageKwarg names the path value or query parameter with the page number
	// (page_kwarg, default "page").
	PageKwarg string
	// GetPaginator replaces overriding get_paginator.
	GetPaginator func(list ObjectList[T], perPage, orphans int, allowEmptyFirstPage bool) *Paginator[T]
	// ContextObjectName is the context key of the list next to "object_list"
	// (context_object_name, default "<model>_list").
	ContextObjectName string
	// TemplateName is the template to render (template_name). The default
	// name stays a second candidate.
	TemplateName string
	// TemplateNameSuffix is the suffix of the default template name
	// (template_name_suffix, default "_archive_week").
	TemplateNameSuffix string
	// ContentType overrides the Content-Type header (content_type).
	ContentType string
	// ExtraContext is added to the context (extra_context).
	ExtraContext map[string]any
	// GetContextData replaces overriding get_context_data.
	GetContextData ContextFunc
	// GetTemplateNames replaces overriding get_template_names.
	GetTemplateNames func(r *http.Request) ([]string, error)
}

// ServeHTTP renders the week for GET and HEAD.
func (v WeekArchiveView[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dispatch(w, r, v.Engine, methodHandlers{get: v.get})
}

// core maps the exported fields to the shared date list machinery.
func (v WeekArchiveView[T]) core() *dateListCore[T] {
	return &dateListCore[T]{
		name: "WeekArchiveView", self: v, db: v.DB, engine: v.Engine,
		queryset: v.Queryset, getQueryset: v.GetQueryset, dateField: v.DateField,
		allowFuture: v.AllowFuture, allowEmpty: v.AllowEmpty, ordering: v.Ordering,
		weekFormat:   orDefault(v.WeekFormat, "%U"),
		templateName: v.TemplateName, templateNameSuffix: orDefault(v.TemplateNameSuffix, "_archive_week"),
		contentType: v.ContentType, extraContext: v.ExtraContext,
		getContextData: v.GetContextData, getTemplateNames: v.GetTemplateNames,
		list: ListView[T]{
			DB: v.DB, PaginateBy: v.PaginateBy, PaginateOrphans: v.PaginateOrphans,
			PageKwarg: v.PageKwarg, GetPaginator: v.GetPaginator, ContextObjectName: v.ContextObjectName,
		},
	}
}

// get renders the week, Django's BaseWeekArchiveView.get_dated_items. An
// unknown week format and "%V" without "%G" are configuration errors (a
// ValueError in Django), reported before the request values are parsed.
func (v WeekArchiveView[T]) get(w http.ResponseWriter, r *http.Request) error {
	c := v.core()
	year, err := periodValue(r, periodYear, v.Year)
	if err != nil {
		return err
	}
	week, err := periodValue(r, periodWeek, v.Week)
	if err != nil {
		return err
	}
	q, err := c.query(r)
	if err != nil {
		return err
	}
	start, ok := weekStarts[c.weekFormat]
	if !ok {
		return improperlyConfigured("Unknown week format '%s'. Choices are: %%U, %%V, %%W", c.weekFormat)
	}
	yearFormat := orDefault(v.YearFormat, "%Y")
	if c.weekFormat == "%V" && yearFormat != "%G" {
		return improperlyConfigured(
			"ISO week directive '%s' is incompatible with the year directive '%s'. Use the ISO year '%%G' instead.",
			c.weekFormat, yearFormat)
	}
	date, err := dateFromString(year, yearFormat, start, "%w", week, c.weekFormat)
	if err != nil {
		return err
	}
	end, err := c.periodEnd(periodWeek, date)
	if err != nil {
		return err
	}
	ctx := r.Context()
	qs, rows, err := c.dated(ctx, q, true, q.between(date, end)...)
	if err != nil {
		return err
	}
	extra, err := c.adjacentPeriods(ctx, q, date, periodWeek, "next_week", "previous_week")
	if err != nil {
		return err
	}
	extra["week"] = date
	return c.render(w, r, c.objects(qs, rows), nil, extra)
}

// DayArchiveView renders the objects of model T dated on one day, Django's
// DayArchiveView. It answers GET and HEAD:
//
//	mux.Handle("/posts/{year}/{month}/{day}/", views.DayArchiveView[Post]{DB: db, Engine: engine, DateField: "pub_date"})
//
// The year, the month and the day come from Year, Month and Day, the path
// values or the query parameters "year", "month" and "day", and are parsed
// with YearFormat, MonthFormat and DayFormat. The template is
// "<app>/<model>_archive_day.html". Its context holds the objects, the date
// under "day", "next_day", "previous_day", "next_month" and "previous_month"
// as YearArchiveView has its years, and nil under "date_list". The fields
// shared with ArchiveIndexView work as there.
type DayArchiveView[T any] struct {
	// DB is the database of the model (model).
	DB *orm.DB
	// Engine renders the template and the error templates.
	Engine *templates.Engine
	// Queryset is the list to filter (queryset). Nil uses all objects of T.
	Queryset *orm.QuerySet[T]
	// GetQueryset replaces overriding get_queryset.
	GetQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	// DateField is the date or datetime field the view filters by
	// (date_field). It is required.
	DateField string
	// AllowFuture shows objects dated after now (allow_future).
	AllowFuture bool
	// AllowEmpty renders a day without objects instead of the 404 page
	// (allow_empty).
	AllowEmpty bool
	// Year is the year to show (year). Empty reads the request.
	Year string
	// YearFormat is the strptime format of the year (year_format, default
	// "%Y").
	YearFormat string
	// Month is the month to show (month). Empty reads the request.
	Month string
	// MonthFormat is the strptime format of the month (month_format, default
	// "%b").
	MonthFormat string
	// Day is the day to show (day). Empty reads the request.
	Day string
	// DayFormat is the strptime format of the day (day_format, default
	// "%d").
	DayFormat string
	// Ordering orders the objects by these columns, "-" first for descending
	// (ordering, default the date field descending).
	Ordering []string
	// PaginateBy is the page size (paginate_by). Zero shows the whole list.
	PaginateBy int
	// PaginateOrphans is the number of items the last page holds on top of
	// PaginateBy (paginate_orphans).
	PaginateOrphans int
	// PageKwarg names the path value or query parameter with the page number
	// (page_kwarg, default "page").
	PageKwarg string
	// GetPaginator replaces overriding get_paginator.
	GetPaginator func(list ObjectList[T], perPage, orphans int, allowEmptyFirstPage bool) *Paginator[T]
	// ContextObjectName is the context key of the list next to "object_list"
	// (context_object_name, default "<model>_list").
	ContextObjectName string
	// TemplateName is the template to render (template_name). The default
	// name stays a second candidate.
	TemplateName string
	// TemplateNameSuffix is the suffix of the default template name
	// (template_name_suffix, default "_archive_day").
	TemplateNameSuffix string
	// ContentType overrides the Content-Type header (content_type).
	ContentType string
	// ExtraContext is added to the context (extra_context).
	ExtraContext map[string]any
	// GetContextData replaces overriding get_context_data.
	GetContextData ContextFunc
	// GetTemplateNames replaces overriding get_template_names.
	GetTemplateNames func(r *http.Request) ([]string, error)
}

// ServeHTTP renders the day for GET and HEAD.
func (v DayArchiveView[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dispatch(w, r, v.Engine, methodHandlers{get: v.get})
}

// core maps the exported fields to the shared date list machinery.
func (v DayArchiveView[T]) core() *dateListCore[T] {
	return &dateListCore[T]{
		name: "DayArchiveView", self: v, db: v.DB, engine: v.Engine,
		queryset: v.Queryset, getQueryset: v.GetQueryset, dateField: v.DateField,
		allowFuture: v.AllowFuture, allowEmpty: v.AllowEmpty, ordering: v.Ordering,
		templateName: v.TemplateName, templateNameSuffix: orDefault(v.TemplateNameSuffix, "_archive_day"),
		contentType: v.ContentType, extraContext: v.ExtraContext,
		getContextData: v.GetContextData, getTemplateNames: v.GetTemplateNames,
		list: ListView[T]{
			DB: v.DB, PaginateBy: v.PaginateBy, PaginateOrphans: v.PaginateOrphans,
			PageKwarg: v.PageKwarg, GetPaginator: v.GetPaginator, ContextObjectName: v.ContextObjectName,
		},
	}
}

// get renders the day, Django's BaseDayArchiveView.get_dated_items.
func (v DayArchiveView[T]) get(w http.ResponseWriter, r *http.Request) error {
	c := v.core()
	year, err := periodValue(r, periodYear, v.Year)
	if err != nil {
		return err
	}
	month, err := periodValue(r, periodMonth, v.Month)
	if err != nil {
		return err
	}
	day, err := periodValue(r, periodDay, v.Day)
	if err != nil {
		return err
	}
	q, err := c.query(r)
	if err != nil {
		return err
	}
	date, err := dateFromString(year, orDefault(v.YearFormat, "%Y"), month, orDefault(v.MonthFormat, "%b"),
		day, orDefault(v.DayFormat, "%d"))
	if err != nil {
		return err
	}
	return c.renderDay(w, r, q, date)
}

// TodayArchiveView renders the objects of model T dated today, Django's
// TodayArchiveView: a DayArchiveView for the current date. It answers GET
// and HEAD. The template is "<app>/<model>_archive_day.html", as for
// DayArchiveView.
//
// Today is the date in the current time zone of the request with
// timezone.Config.UseTZ, and in the default time zone without it. Django
// takes the date of the server's clock here, which can differ from the date
// the other date views compare with.
type TodayArchiveView[T any] struct {
	// DB is the database of the model (model).
	DB *orm.DB
	// Engine renders the template and the error templates.
	Engine *templates.Engine
	// Queryset is the list to filter (queryset). Nil uses all objects of T.
	Queryset *orm.QuerySet[T]
	// GetQueryset replaces overriding get_queryset.
	GetQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	// DateField is the date or datetime field the view filters by
	// (date_field). It is required.
	DateField string
	// AllowFuture shows objects dated after now (allow_future).
	AllowFuture bool
	// AllowEmpty renders a day without objects instead of the 404 page
	// (allow_empty).
	AllowEmpty bool
	// Ordering orders the objects by these columns, "-" first for descending
	// (ordering, default the date field descending).
	Ordering []string
	// PaginateBy is the page size (paginate_by). Zero shows the whole list.
	PaginateBy int
	// PaginateOrphans is the number of items the last page holds on top of
	// PaginateBy (paginate_orphans).
	PaginateOrphans int
	// PageKwarg names the path value or query parameter with the page number
	// (page_kwarg, default "page").
	PageKwarg string
	// GetPaginator replaces overriding get_paginator.
	GetPaginator func(list ObjectList[T], perPage, orphans int, allowEmptyFirstPage bool) *Paginator[T]
	// ContextObjectName is the context key of the list next to "object_list"
	// (context_object_name, default "<model>_list").
	ContextObjectName string
	// TemplateName is the template to render (template_name). The default
	// name stays a second candidate.
	TemplateName string
	// TemplateNameSuffix is the suffix of the default template name
	// (template_name_suffix, default "_archive_day").
	TemplateNameSuffix string
	// ContentType overrides the Content-Type header (content_type).
	ContentType string
	// ExtraContext is added to the context (extra_context).
	ExtraContext map[string]any
	// GetContextData replaces overriding get_context_data.
	GetContextData ContextFunc
	// GetTemplateNames replaces overriding get_template_names.
	GetTemplateNames func(r *http.Request) ([]string, error)
}

// ServeHTTP renders today for GET and HEAD.
func (v TodayArchiveView[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dispatch(w, r, v.Engine, methodHandlers{get: v.get})
}

// core maps the exported fields to the shared date list machinery.
func (v TodayArchiveView[T]) core() *dateListCore[T] {
	return &dateListCore[T]{
		name: "TodayArchiveView", self: v, db: v.DB, engine: v.Engine,
		queryset: v.Queryset, getQueryset: v.GetQueryset, dateField: v.DateField,
		allowFuture: v.AllowFuture, allowEmpty: v.AllowEmpty, ordering: v.Ordering,
		templateName: v.TemplateName, templateNameSuffix: orDefault(v.TemplateNameSuffix, "_archive_day"),
		contentType: v.ContentType, extraContext: v.ExtraContext,
		getContextData: v.GetContextData, getTemplateNames: v.GetTemplateNames,
		list: ListView[T]{
			DB: v.DB, PaginateBy: v.PaginateBy, PaginateOrphans: v.PaginateOrphans,
			PageKwarg: v.PageKwarg, GetPaginator: v.GetPaginator, ContextObjectName: v.ContextObjectName,
		},
	}
}

// get renders today, Django's BaseTodayArchiveView.get_dated_items.
func (v TodayArchiveView[T]) get(w http.ResponseWriter, r *http.Request) error {
	c := v.core()
	q, err := c.query(r)
	if err != nil {
		return err
	}
	return c.renderDay(w, r, q, q.today)
}

// DateDetailView renders one object of model T that is dated on the day of
// the request, Django's DateDetailView. It answers GET and HEAD:
//
//	mux.Handle("/posts/{year}/{month}/{day}/{pk}/", views.DateDetailView[Post]{DB: db, Engine: engine, DateField: "pub_date"})
//
// The day is read as by DayArchiveView, and the object is looked up as by
// DetailView among the objects dated on that day. A day after today is
// answered with the 404 page unless AllowFuture is set. The template is
// "<app>/<model>_detail.html" and the context is that of DetailView. The
// fields shared with DetailView work as there.
//
// Today is the date in the current time zone of the request with
// timezone.Config.UseTZ, and in the default time zone without it. Django
// takes the date of the server's clock here.
type DateDetailView[T any] struct {
	// DB is the database of the model (model).
	DB *orm.DB
	// Engine renders the template and the error templates.
	Engine *templates.Engine
	// Queryset restricts the lookup (queryset). Nil looks in all objects.
	Queryset *orm.QuerySet[T]
	// GetQueryset replaces overriding get_queryset. The date of the request
	// filters the queryset it returns.
	GetQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	// GetObject replaces overriding get_object. It takes the place of the
	// whole lookup, the check of the date included.
	GetObject func(r *http.Request) (T, error)
	// DateField is the date or datetime field the view filters by
	// (date_field). It is required.
	DateField string
	// AllowFuture shows objects dated after today (allow_future).
	AllowFuture bool
	// Year is the year of the object (year). Empty reads the request.
	Year string
	// YearFormat is the strptime format of the year (year_format, default
	// "%Y").
	YearFormat string
	// Month is the month of the object (month). Empty reads the request.
	Month string
	// MonthFormat is the strptime format of the month (month_format, default
	// "%b").
	MonthFormat string
	// Day is the day of the object (day). Empty reads the request.
	Day string
	// DayFormat is the strptime format of the day (day_format, default
	// "%d").
	DayFormat string
	// PKURLKwarg names the path value with the primary key (pk_url_kwarg,
	// default "pk").
	PKURLKwarg string
	// SlugURLKwarg names the path value with the slug (slug_url_kwarg, default
	// "slug").
	SlugURLKwarg string
	// SlugField is the column the slug is compared with (slug_field, default
	// "slug").
	SlugField string
	// QueryPKAndSlug filters by pk and slug when the route has both
	// (query_pk_and_slug).
	QueryPKAndSlug bool
	// ContextObjectName is the context key of the object next to "object"
	// (context_object_name, default the lowercased model name).
	ContextObjectName string
	// TemplateName is the template to render (template_name). It replaces the
	// default name.
	TemplateName string
	// TemplateNameField is a column of the object that holds a template name,
	// tried before the default name (template_name_field).
	TemplateNameField string
	// TemplateNameSuffix is the suffix of the default template name
	// (template_name_suffix, default "_detail").
	TemplateNameSuffix string
	// ContentType overrides the Content-Type header (content_type).
	ContentType string
	// ExtraContext is added to the context (extra_context).
	ExtraContext map[string]any
	// GetContextData replaces overriding get_context_data.
	GetContextData ContextFunc
	// GetTemplateNames replaces overriding get_template_names.
	GetTemplateNames func(r *http.Request, obj T) ([]string, error)
}

// ServeHTTP renders the object for GET and HEAD.
func (v DateDetailView[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dispatch(w, r, v.Engine, methodHandlers{get: v.get})
}

// core maps the exported fields to the shared single-object machinery.
func (v DateDetailView[T]) core() objectView[T] {
	return objectView[T]{
		name:               "DateDetailView",
		self:               v,
		db:                 v.DB,
		engine:             v.Engine,
		queryset:           v.Queryset,
		getQueryset:        v.GetQueryset,
		getObject:          v.GetObject,
		pkURLKwarg:         v.PKURLKwarg,
		slugURLKwarg:       v.SlugURLKwarg,
		slugField:          v.SlugField,
		queryPKAndSlug:     v.QueryPKAndSlug,
		contextObjectName:  v.ContextObjectName,
		templateName:       v.TemplateName,
		templateNameField:  v.TemplateNameField,
		templateNameSuffix: orDefault(v.TemplateNameSuffix, "_detail"),
		contentType:        v.ContentType,
		extraContext:       v.ExtraContext,
		getContextData:     v.GetContextData,
		getTemplateNames:   v.GetTemplateNames,
	}
}

// get looks the object up among the objects of the day and renders it,
// Django's BaseDateDetailView.get_object followed by DetailView.get.
func (v DateDetailView[T]) get(w http.ResponseWriter, r *http.Request) error {
	core := v.core()
	if v.GetObject == nil {
		qs, err := v.dayQueryset(r, core)
		if err != nil {
			return err
		}
		core.queryset, core.getQueryset = qs, nil
	}
	obj, err := core.object(r)
	if err != nil {
		return err
	}
	return core.render(w, r, obj, core.context(obj))
}

// dayQueryset returns the queryset of the objects dated on the day of the
// request, the part of Django's BaseDateDetailView.get_object before the
// lookup by pk or slug.
func (v DateDetailView[T]) dayQueryset(r *http.Request, core objectView[T]) (*orm.QuerySet[T], error) {
	year, err := periodValue(r, periodYear, v.Year)
	if err != nil {
		return nil, err
	}
	month, err := periodValue(r, periodMonth, v.Month)
	if err != nil {
		return nil, err
	}
	day, err := periodValue(r, periodDay, v.Day)
	if err != nil {
		return nil, err
	}
	date, err := dateFromString(year, orDefault(v.YearFormat, "%Y"), month, orDefault(v.MonthFormat, "%b"),
		day, orDefault(v.DayFormat, "%d"))
	if err != nil {
		return nil, err
	}
	if modelFor[T](v.DB) == nil {
		return nil, improperlyConfigured(
			"%s needs DB and a registered model %s to look up its object, or an implementation of GetObject",
			core.name, modelTypeName[T]())
	}
	qs, err := core.baseQueryset(r)
	if err != nil {
		return nil, err
	}
	l, err := newDateLookup(r.Context(), core.name, qs.Model(), v.DateField)
	if err != nil {
		return nil, err
	}
	if !v.AllowFuture && date.Compare(l.today) > 0 {
		return nil, NotFound(fmt.Sprintf("Future %s not available because %s.allow_future is False.",
			qs.Model().VerboseNamePlural(), core.name))
	}
	lookup, err := l.single(date)
	if err != nil {
		return nil, err
	}
	return qs.Filter(lookup...), nil
}

// dateListCore is the machinery shared by the date list views: Django's
// BaseDateListView with DateMixin and the year, month, week and day mixins.
// Each view fills it from its exported fields.
type dateListCore[T any] struct {
	// name is the exported type name of the view, for configuration errors.
	name string
	// self is the view value, the "view" entry of the context.
	self any

	db     *orm.DB
	engine *templates.Engine

	queryset    *orm.QuerySet[T]
	getQueryset func(r *http.Request) (*orm.QuerySet[T], error)
	dateField   string
	allowFuture bool
	allowEmpty  bool
	ordering    []string
	// weekFormat decides the first day of a week, for WeekArchiveView.
	weekFormat string

	templateName       string
	templateNameSuffix string
	contentType        string
	extraContext       map[string]any
	getContextData     ContextFunc
	getTemplateNames   func(r *http.Request) ([]string, error)

	// list builds the list part of the context: the pagination and the
	// context object name.
	list ListView[T]
}

// dateQuery is the ordered base queryset of a request to a date list view,
// with its date field.
type dateQuery[T any] struct {
	dateLookup
	qs *orm.QuerySet[T]
}

// query returns the base queryset of the request, ordered by Ordering or by
// the date field descending, Django's get_queryset with get_ordering. The
// ordering replaces the ordering of the queryset, as Django's order_by does.
func (c *dateListCore[T]) query(r *http.Request) (*dateQuery[T], error) {
	qs, err := c.baseQueryset(r)
	if err != nil {
		return nil, err
	}
	l, err := newDateLookup(r.Context(), c.name, qs.Model(), c.dateField)
	if err != nil {
		return nil, err
	}
	ordering := c.ordering
	if len(ordering) == 0 {
		ordering = []string{"-" + c.dateField}
	}
	terms := make([]any, len(ordering))
	for i, key := range ordering {
		terms[i] = key
	}
	return &dateQuery[T]{dateLookup: l, qs: qs.OrderBy().OrderBy(terms...)}, nil
}

// baseQueryset returns the queryset of the view, Django's
// MultipleObjectMixin.get_queryset: without a queryset, the rows of the
// default manager of T.
func (c *dateListCore[T]) baseQueryset(r *http.Request) (*orm.QuerySet[T], error) {
	switch {
	case c.getQueryset != nil:
		qs, err := c.getQueryset(r)
		if err != nil {
			return nil, err
		}
		if qs == nil {
			return nil, improperlyConfigured("%s.GetQueryset returned no queryset", c.name)
		}
		return qs, nil
	case c.queryset != nil:
		return c.queryset, nil
	case modelFor[T](c.db) != nil:
		return orm.DefaultQuery[T](c.db), nil
	default:
		return nil, improperlyConfigured(
			"%[1]s is missing a QuerySet. Define %[1]s.DB with a registered model %[2]s, "+
				"%[1]s.Queryset, or implement %[1]s.GetQueryset", c.name, modelTypeName[T]())
	}
}

// dated returns the queryset of the request filtered by lookup and, without
// allowFuture, to the dates up to now, Django's get_dated_queryset. Without
// allowEmpty an empty result is a 404. The check of an unpaginated list loads
// the rows when load is set and returns them, so the list is read once, as
// Django's "not qs" fills the result cache. Otherwise it runs EXISTS.
func (c *dateListCore[T]) dated(
	ctx context.Context, q *dateQuery[T], load bool, lookup ...any,
) (*orm.QuerySet[T], []T, error) {
	qs := q.qs
	if len(lookup) > 0 {
		qs = qs.Filter(lookup...)
	}
	if !c.allowFuture {
		qs = qs.Filter(q.key+"__lte", q.upToNow())
	}
	if c.allowEmpty {
		return qs, nil, nil
	}
	var (
		rows  []T
		empty bool
	)
	if load && c.list.PaginateBy <= 0 {
		var err error
		if rows, err = qs.All(ctx); err != nil {
			return nil, nil, err
		}
		empty = len(rows) == 0
	} else {
		exists, err := qs.Exists(ctx)
		if err != nil {
			return nil, nil, err
		}
		empty = !exists
	}
	if empty {
		return nil, nil, NotFound(fmt.Sprintf("No %s available", qs.Model().VerboseNamePlural()))
	}
	return qs, rows, nil
}

// objects returns the object list of qs, read from rows when dated loaded
// them.
func (c *dateListCore[T]) objects(qs *orm.QuerySet[T], rows []T) ObjectList[T] {
	if rows != nil {
		return SliceList(rows)
	}
	return QuerySetList(qs)
}

// dateList returns the distinct dates of qs truncated to kind and their
// number, Django's get_date_list: a []orm.Date for a date field and a
// []time.Time for a datetime field. Without allowEmpty no dates is a 404.
func (c *dateListCore[T]) dateList(
	ctx context.Context, q *dateQuery[T], qs *orm.QuerySet[T], kind, order string,
) (any, int, error) {
	var (
		list any
		n    int
	)
	if q.datetime {
		times, err := qs.DateTimes(ctx, q.key, kind, order)
		if err != nil {
			return nil, 0, err
		}
		list, n = times, len(times)
	} else {
		dates, err := qs.Dates(ctx, q.key, kind, order)
		if err != nil {
			return nil, 0, err
		}
		list, n = dates, len(dates)
	}
	if n == 0 && !c.allowEmpty {
		return nil, 0, NotFound(fmt.Sprintf("No %s available", qs.Model().VerboseNamePlural()))
	}
	return list, n, nil
}

// renderDay renders the objects of date, Django's
// BaseDayArchiveView._get_dated_items, which TodayArchiveView shares.
func (c *dateListCore[T]) renderDay(w http.ResponseWriter, r *http.Request, q *dateQuery[T], date orm.Date) error {
	lookup, err := q.single(date)
	if err != nil {
		return err
	}
	ctx := r.Context()
	qs, rows, err := c.dated(ctx, q, true, lookup...)
	if err != nil {
		return err
	}
	extra, err := c.adjacentPeriods(ctx, q, date, periodDay, "next_day", "previous_day")
	if err != nil {
		return err
	}
	months, err := c.adjacentPeriods(ctx, q, date, periodMonth, "next_month", "previous_month")
	if err != nil {
		return err
	}
	maps.Copy(extra, months)
	extra["day"] = date
	return c.render(w, r, c.objects(qs, rows), nil, extra)
}

// render writes the page of a date list view, Django's BaseDateListView.get:
// the list context with "date_list" and the extra entries of the period,
// then the "view" entry, the extra context and the GetContextData hook.
// dateList is nil for the week and the day views, as in Django.
func (c *dateListCore[T]) render(
	w http.ResponseWriter, r *http.Request, list ObjectList[T], dateList any, extra map[string]any,
) error {
	// The views check for an empty period before they build the list, so
	// the list context does not check again. The paginator still gets
	// allowEmpty as its allow_empty_first_page, as in Django.
	base, err := c.list.pageContext(r, list, c.allowEmpty, false)
	if err != nil {
		return err
	}
	base["date_list"] = dateList
	maps.Copy(base, extra)
	data, err := viewContext(r, c.self, base, c.extraContext, c.getContextData)
	if err != nil {
		return err
	}
	names, err := c.templateNames(r)
	if err != nil {
		return err
	}
	return renderResponse(w, r, c.engine, names, modelContext[T](c.db, data), contentTypeOption(c.contentType))
}

// templateNames returns the template candidates, Django's
// MultipleObjectTemplateResponseMixin.get_template_names: TemplateName, then
// "<app>/<model><suffix>.html" for a model.
func (c *dateListCore[T]) templateNames(r *http.Request) ([]string, error) {
	if c.getTemplateNames != nil {
		return c.getTemplateNames(r)
	}
	var names []string
	if c.templateName != "" {
		names = append(names, c.templateName)
	}
	if m := modelFor[T](c.db); m != nil {
		names = append(names, modelTemplateName(m, c.templateNameSuffix))
	}
	if len(names) == 0 {
		return nil, improperlyConfigured(
			"%s requires either a definition of TemplateName or DB with a registered model %s",
			c.name, modelTypeName[T]())
	}
	return names, nil
}

// adjacentPeriods returns the start of the next and of the previous period
// of kind around date under the keys next and previous, Django's
// get_next_<period> and get_previous_<period>.
func (c *dateListCore[T]) adjacentPeriods(
	ctx context.Context, q *dateQuery[T], date orm.Date, kind, next, previous string,
) (map[string]any, error) {
	after, err := c.adjacent(ctx, q, date, kind, false)
	if err != nil {
		return nil, err
	}
	before, err := c.adjacent(ctx, q, date, kind, true)
	if err != nil {
		return nil, err
	}
	return map[string]any{next: after, previous: before}, nil
}

// adjacent returns the start of the next or the previous period of kind as an
// orm.Date, or nil when there is none, Django's _get_next_prev. With
// allowEmpty it is the neighboring period, nil when that starts after today
// and allowFuture is unset. Without allowEmpty it is the period of the
// nearest object, which one query finds, and nil when there is no such
// object or it is dated after now and allowFuture is unset. Links built from
// the result so never lead to a 404.
func (c *dateListCore[T]) adjacent(
	ctx context.Context, q *dateQuery[T], date orm.Date, kind string, previous bool,
) (any, error) {
	start := c.periodStart(kind, date)
	end, err := c.periodEnd(kind, date)
	if err != nil {
		return nil, err
	}
	if c.allowEmpty {
		result := end
		if previous {
			// Go: Django raises OverflowError before the first day of year
			// 1, here there is no previous period.
			if start.Compare(orm.NewDate(1, time.January, 1)) <= 0 {
				return nil, nil
			}
			result = c.periodStart(kind, addDays(start, -1))
		}
		if c.allowFuture || result.Compare(q.today) <= 0 {
			return result, nil
		}
		return nil, nil
	}
	qs, ordering := q.qs.Filter(q.key+"__gte", q.arg(end)), q.key
	if previous {
		qs, ordering = q.qs.Filter(q.key+"__lt", q.arg(start)), "-"+q.key
	}
	if !c.allowFuture {
		qs = qs.Filter(q.key+"__lte", q.upToNow())
	}
	obj, err := qs.OrderBy().OrderBy(ordering).First(ctx)
	if errors.Is(err, orm.ErrDoesNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	value, _ := fieldValue(qs.Model(), obj, q.field.Column)
	d, ok := q.dateOf(value)
	if !ok {
		return nil, nil
	}
	return c.periodStart(kind, d), nil
}

// periodStart returns the first day of the period of kind that holds d,
// Django's _get_current_<period>.
func (c *dateListCore[T]) periodStart(kind string, d orm.Date) orm.Date {
	switch kind {
	case periodYear:
		return orm.NewDate(d.Year, time.January, 1)
	case periodMonth:
		return orm.NewDate(d.Year, d.Month, 1)
	case periodWeek:
		return addDays(d, -c.weekday(d))
	default:
		return d
	}
}

// periodEnd returns the first day of the period of kind after the one that
// holds d, Django's _get_next_<period>. A day after the year 9999 is a 404
// with Django's "Date out of range".
func (c *dateListCore[T]) periodEnd(kind string, d orm.Date) (orm.Date, error) {
	var end orm.Date
	switch kind {
	case periodYear:
		end = orm.NewDate(d.Year+1, time.January, 1)
	case periodMonth:
		end = addMonths(orm.NewDate(d.Year, d.Month, 1), 1)
	case periodWeek:
		end = addDays(d, 7-c.weekday(d))
	default:
		end = addDays(d, 1)
	}
	if end.Year > 9999 {
		return orm.Date{}, NotFound("Date out of range")
	}
	return end, nil
}

// weekday returns the position of d in its week, 0 for the first day:
// Sunday for the week format "%U", Monday for "%W" and "%V". It is Django's
// WeekMixin._get_weekday.
func (c *dateListCore[T]) weekday(d orm.Date) int {
	wd := int(d.Time().Weekday())
	if c.weekFormat == "%U" {
		return wd
	}
	return (wd + 6) % 7
}

// addDays returns d moved by n days.
func addDays(d orm.Date, n int) orm.Date {
	y, m, day := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n).Date()
	return orm.NewDate(y, m, day)
}

// addMonths returns the first day of a month moved by n months.
func addMonths(first orm.Date, n int) orm.Date {
	y, m, day := time.Date(first.Year, first.Month+time.Month(n), 1, 0, 0, 0, 0, time.UTC).Date()
	return orm.NewDate(y, m, day)
}

// dateLookup is the date field of a request to a date view, with what
// Django's DateMixin derives from it: whether it holds datetimes and how a
// date becomes a lookup value. It also holds the current time of the
// request, read once.
type dateLookup struct {
	// key is the DateField of the view, the stem of the lookups.
	key   string
	field *orm.Field
	// datetime reports a datetime field, Django's uses_datetime_field.
	datetime bool
	// zone is the time zone a date of a datetime field starts in.
	zone *time.Location
	// today is the current date, Django's timezone_today.
	today orm.Date
	// now is the current time, Django's timezone.now.
	now time.Time
}

// newDateLookup resolves key, the DateField of view, in m, Django's
// get_date_field and uses_datetime_field. key is a field attribute or a
// column. A key that names no date or datetime field is a configuration
// error.
func newDateLookup(ctx context.Context, view string, m *orm.Model, key string) (dateLookup, error) {
	if key == "" {
		return dateLookup{}, improperlyConfigured("%s.DateField is required.", view)
	}
	if m == nil {
		return dateLookup{}, improperlyConfigured("%s needs a queryset of a registered model", view)
	}
	f, ok := m.FieldByAttr(key)
	if !ok {
		f, ok = m.FieldByColumn(key)
	}
	if !ok || (f.Kind != orm.KindDate && f.Kind != orm.KindDateTime) {
		return dateLookup{}, improperlyConfigured("%s.DateField %q is not a date or datetime field of %s",
			view, key, m.Name())
	}
	now := timezone.Now()
	zone := time.UTC
	if timezone.CurrentConfig().UseTZ {
		zone = timezone.Current(ctx)
		now = now.In(zone)
	}
	return dateLookup{
		key: key, field: f, datetime: f.Kind == orm.KindDateTime, zone: zone,
		today: orm.DateFromTime(now), now: now,
	}, nil
}

// arg returns the lookup value of date, Django's _make_date_lookup_arg: the
// date for a date field, and the start of the day in zone for a datetime
// field. With USE_TZ that is the current time zone, so the objects of a day
// match the date in the URL. Without it the ORM reads datetimes in UTC.
func (l dateLookup) arg(date orm.Date) any {
	if !l.datetime {
		return date
	}
	return timezone.MakeAware(date.Time(), l.zone)
}

// upToNow returns the value that a date may not exceed without AllowFuture:
// now for a datetime field, today for a date field.
func (l dateLookup) upToNow() any {
	if l.datetime {
		return l.now
	}
	return l.today
}

// between returns the lookups of the dates from since up to until,
// exclusive.
func (l dateLookup) between(since, until orm.Date) []any {
	return []any{l.key + "__gte", l.arg(since), l.key + "__lt", l.arg(until)}
}

// single returns the lookups of the objects of one day, Django's
// _make_single_date_lookup: an exact match for a date field and the range of
// the day for a datetime field.
func (l dateLookup) single(date orm.Date) ([]any, error) {
	if !l.datetime {
		return []any{l.key, date}, nil
	}
	next := addDays(date, 1)
	if next.Year > 9999 {
		return nil, NotFound("Date out of range")
	}
	return l.between(date, next), nil
}

// dateOf returns the date of a value of the date field: the date itself, or
// the date of a datetime in zone. It reports false for a zero or nil value.
func (l dateLookup) dateOf(value any) (orm.Date, bool) {
	switch v := value.(type) {
	case orm.Date:
		return v, !v.IsZero()
	case *orm.Date:
		if v != nil {
			return *v, !v.IsZero()
		}
	case time.Time:
		return l.dateOfTime(v), !v.IsZero()
	case *time.Time:
		if v != nil {
			return l.dateOfTime(*v), !v.IsZero()
		}
	}
	return orm.Date{}, false
}

// dateOfTime returns the date of t: the date in zone for a datetime field,
// Django's localtime(result).date(), and the date t holds for a date field
// of type time.Time.
func (l dateLookup) dateOfTime(t time.Time) orm.Date {
	if l.datetime {
		t = t.In(l.zone)
	}
	y, m, d := t.Date()
	return orm.NewDate(y, m, d)
}

// periodValue returns the text of a period of the request, Django's get_year,
// get_month, get_week and get_day: the field value of the view, then the
// path value, then the query parameter (the last one when it repeats). A
// request without it is a 404.
func periodValue(r *http.Request, name, value string) (string, error) {
	if value != "" {
		return value, nil
	}
	if v := r.PathValue(name); v != "" {
		return v, nil
	}
	if values := r.URL.Query()[name]; len(values) > 0 {
		return values[len(values)-1], nil
	}
	return "", NotFound(fmt.Sprintf("No %s specified", name))
}

// dateFromString parses the year, the month and the day with their strptime
// formats, Django's _date_from_string. Only the year is required: the month
// and the day may be empty with an empty format. Text that does not match is
// a 404.
func dateFromString(year, yearFormat, month, monthFormat, day, dayFormat string) (orm.Date, error) {
	const delim = "__"
	format := yearFormat + delim + monthFormat + delim + dayFormat
	text := year + delim + month + delim + day
	date, err := strptimeDate(text, format)
	if err != nil {
		return orm.Date{}, NotFound(fmt.Sprintf("Invalid date string “%s” given format “%s”", text, format))
	}
	return date, nil
}

// strptimePatterns are the regular expressions of the strptime directives
// the date views parse, those of Python's _strptime. %b and %B take English
// month names.
var strptimePatterns = map[rune]string{
	'Y': `\d\d\d\d`,
	'G': `\d\d\d\d`,
	'y': `\d\d`,
	'm': `1[0-2]|0[1-9]|[1-9]`,
	'b': strings.Join(monthAbbrs, "|"),
	'B': strings.Join(longestFirst(monthNames), "|"),
	'd': `3[01]|[12]\d|0[1-9]|[1-9]| [1-9]`,
	'j': `36[0-6]|3[0-5]\d|[12]\d\d|0[1-9]\d|00[1-9]|[1-9]\d|0[1-9]|[1-9]`,
	'U': `5[0-3]|[0-4]\d|\d`,
	'W': `5[0-3]|[0-4]\d|\d`,
	'V': `5[0-3]|0[1-9]|[1-4]\d|\d`,
	'w': `[0-6]`,
	'u': `[1-7]`,
}

// monthNames and monthAbbrs are the English month names of %B and %b, in
// lower case.
var (
	monthNames = []string{
		"january", "february", "march", "april", "may", "june", "july",
		"august", "september", "october", "november", "december",
	}
	monthAbbrs = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}
)

// longestFirst returns names sorted by length, longest first, so an
// alternation of them tries the longer of two names with a common start
// first, as Python's _strptime does.
func longestFirst(names []string) []string {
	out := slices.Clone(names)
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// strptimeLayout is a compiled strptime format: the regular expression and
// the directive of each of its groups.
type strptimeLayout struct {
	re         *regexp.Regexp
	directives []rune
}

// strptimeLayouts caches the compiled formats. The formats come from the
// fields of the views, so the cache stays small.
var strptimeLayouts sync.Map

// compileStrptime compiles format as Python's _strptime does: whitespace
// matches any run of whitespace, other text matches itself without regard to
// case, and each directive becomes a group.
func compileStrptime(format string) (*strptimeLayout, error) {
	if cached, ok := strptimeLayouts.Load(format); ok {
		return cached.(*strptimeLayout), nil
	}
	var b strings.Builder
	b.WriteString(`(?i)^`)
	var directives []rune
	runes := []rune(format)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == '%':
			if i+1 == len(runes) {
				return nil, fmt.Errorf("views: stray %% in format %q", format)
			}
			i++
			if runes[i] == '%' {
				b.WriteByte('%')
				continue
			}
			pattern, ok := strptimePatterns[runes[i]]
			if !ok {
				return nil, fmt.Errorf("views: bad directive %%%c in format %q", runes[i], format)
			}
			b.WriteString("(" + pattern + ")")
			directives = append(directives, runes[i])
		case unicode.IsSpace(c):
			for i+1 < len(runes) && unicode.IsSpace(runes[i+1]) {
				i++
			}
			b.WriteString(`\s+`)
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, err
	}
	layout := &strptimeLayout{re: re, directives: directives}
	strptimeLayouts.Store(format, layout)
	return layout, nil
}

// strptimeDate parses text with format and returns the date, the date part
// of Python's datetime.strptime for the directives of strptimePatterns. A
// week number (%U or %W) with a weekday (%w or %u) gives the day of that
// week, an ISO year (%G) with an ISO week (%V) and a weekday the day of that
// ISO week. As in Python, the match starts at the beginning of text and the
// whole text must be used, a missing year is 1900, and a date before the
// year 1 or after 9999 is an error.
func strptimeDate(text, format string) (orm.Date, error) {
	layout, err := compileStrptime(format)
	if err != nil {
		return orm.Date{}, err
	}
	// Go's regexp prefers the alternatives a backtracking engine prefers,
	// so without an end anchor it picks the groups Python picks.
	match := layout.re.FindStringSubmatchIndex(text)
	if match == nil {
		return orm.Date{}, fmt.Errorf("views: time data %q does not match format %q", text, format)
	}
	if match[1] != len(text) {
		return orm.Date{}, fmt.Errorf("views: unconverted data remains: %s", text[match[1]:])
	}
	p := strptimeParts{year: 1900, month: 1, day: 1}
	for i, directive := range layout.directives {
		p.set(directive, strings.TrimSpace(text[match[2+2*i]:match[3+2*i]]))
	}
	return p.date()
}

// strptimeParts are the values strptimeDate has read, with flags for those
// that have no default.
type strptimeParts struct {
	year, month, day                     int
	isoYear, isoWeek, julian, weekday    int
	weekOfYear                           int
	hasISOYear, hasISOWeek               bool
	hasJulian, hasWeekday, hasWeekOfYear bool
	// weekStartsMonday tells %W (true) from %U.
	weekStartsMonday bool
}

// set stores the text that matched directive. The patterns admit only
// digits, a leading space and the month names, so the conversions do not
// fail.
func (p *strptimeParts) set(directive rune, text string) {
	n, _ := strconv.Atoi(text)
	switch directive {
	case 'Y':
		p.year = n
	case 'y':
		// Python's %y: 69 to 99 are the years 1969 to 1999.
		p.year = n + 2000
		if n > 68 {
			p.year = n + 1900
		}
	case 'G':
		p.isoYear, p.hasISOYear = n, true
	case 'm':
		p.month = n
	case 'b':
		p.month = slices.Index(monthAbbrs, strings.ToLower(text)) + 1
	case 'B':
		p.month = slices.Index(monthNames, strings.ToLower(text)) + 1
	case 'd':
		p.day = n
	case 'j':
		p.julian, p.hasJulian = n, true
	case 'w':
		// Python counts weekdays from Monday as 0, %w from Sunday as 0.
		p.weekday, p.hasWeekday = (n+6)%7, true
	case 'u':
		p.weekday, p.hasWeekday = n-1, true
	case 'U', 'W':
		p.weekOfYear, p.hasWeekOfYear, p.weekStartsMonday = n, true, directive == 'W'
	case 'V':
		p.isoWeek, p.hasISOWeek = n, true
	}
}

// date combines the parts to a date, the second half of Python's _strptime.
func (p *strptimeParts) date() (orm.Date, error) {
	switch {
	case p.hasISOYear && p.hasJulian:
		return orm.Date{}, errors.New("views: %j is not compatible with the ISO year %G")
	case p.hasISOYear && (!p.hasISOWeek || !p.hasWeekday):
		return orm.Date{}, errors.New("views: the ISO year %G needs the ISO week %V and a weekday")
	case !p.hasISOYear && p.hasISOWeek:
		return orm.Date{}, errors.New("views: the ISO week %V needs the ISO year %G")
	}
	year, month, day := p.year, p.month, p.day
	julian, hasJulian := p.julian, p.hasJulian
	if !hasJulian && p.hasWeekday {
		switch {
		case p.hasWeekOfYear:
			if !validYear(year) {
				return orm.Date{}, fmt.Errorf("views: year %d is out of range", year)
			}
			julian, hasJulian = julianFromWeek(year, p.weekOfYear, p.weekday, p.weekStartsMonday), true
		case p.hasISOYear:
			t, err := fromISOCalendar(p.isoYear, p.isoWeek, p.weekday+1)
			if err != nil {
				return orm.Date{}, err
			}
			var m time.Month
			year, m, day = t.Date()
			month = int(m)
		}
		if hasJulian && julian <= 0 {
			year--
			julian += daysInYear(year)
		}
	}
	if !validYear(year) {
		return orm.Date{}, fmt.Errorf("views: year %d is out of range", year)
	}
	if hasJulian {
		y, m, d := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, julian-1).Date()
		if !validYear(y) {
			return orm.Date{}, fmt.Errorf("views: year %d is out of range", y)
		}
		return orm.NewDate(y, m, d), nil
	}
	if month < 1 || month > 12 || day < 1 || day > daysInMonth(year, time.Month(month)) {
		return orm.Date{}, errors.New("views: day is out of range for month")
	}
	return orm.NewDate(year, time.Month(month), day), nil
}

// validYear reports whether year is in the range of Python's date, 1 to
// 9999.
func validYear(year int) bool { return year >= 1 && year <= 9999 }

// daysInYear returns the number of days of year.
func daysInYear(year int) int {
	return time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC).YearDay()
}

// daysInMonth returns the number of days of the month.
func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// julianFromWeek returns the day of the year of a weekday (Monday 0) in a
// week of the year, Python's _calc_julian_from_U_or_W. Week 0 holds the days
// before the first Monday (%W) or Sunday (%U). The result is 0 or less for a
// day of week 0 in the year before.
func julianFromWeek(year, week, weekday int, weekStartsMonday bool) int {
	first := (int(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).Weekday()) + 6) % 7
	if !weekStartsMonday {
		first = (first + 1) % 7
		weekday = (weekday + 1) % 7
	}
	if week == 0 {
		return 1 + weekday - first
	}
	week0 := (7 - first) % 7
	return 1 + week0 + 7*(week-1) + weekday
}

// fromISOCalendar returns the day of an ISO year, week and weekday (Monday
// 1), Python's date.fromisocalendar. Week 53 exists in a year that starts on
// a Thursday, or on a Wednesday in a leap year.
func fromISOCalendar(year, week, weekday int) (time.Time, error) {
	if !validYear(year) {
		return time.Time{}, fmt.Errorf("views: year %d is out of range", year)
	}
	if week < 1 || week > 52 {
		jan1 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).Weekday()
		if week != 53 || (jan1 != time.Thursday && (jan1 != time.Wednesday || daysInYear(year) != 366)) {
			return time.Time{}, fmt.Errorf("views: invalid week: %d", week)
		}
	}
	if weekday < 1 || weekday > 7 {
		return time.Time{}, fmt.Errorf("views: invalid weekday: %d", weekday)
	}
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
	monday := jan4.AddDate(0, 0, -((int(jan4.Weekday()) + 6) % 7))
	return monday.AddDate(0, 0, 7*(week-1)+weekday-1), nil
}
