package admin

import (
	"fmt"
	"reflect"
	"strconv"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// LogLibrary returns the template library "log" of the admin, Django's
// django.contrib.admin.templatetags.log. Register it with
// templates.Register. Its tag
//
//	{% get_admin_log limit as varname [for_user user_id_or_varname] %}
//
// stores under varname the first limit entries of the context variable
// log_entries, the *orm.QuerySet[LogEntry] that AdminSite.EachContext sets,
// as they print in a template: "Added “jondoe”." for {{ entry }}. With
// for_user it keeps the entries of one user, given by its id or by a
// variable that holds the user.
func LogLibrary() *templates.Library {
	lib := templates.NewLibrary()
	lib.Tag("get_admin_log", parseGetAdminLog)
	return lib
}

// parseGetAdminLog compiles {% get_admin_log %}, with the checks and the
// messages of Django's get_admin_log.
func parseGetAdminLog(p *templates.TagParser) (templates.TagFunc, error) {
	n := p.Remaining()
	if n < 3 {
		return nil, p.Errorf("'get_admin_log' statements require two arguments")
	}
	limitWord, ok := p.Digits()
	if !ok {
		return nil, p.Errorf("First argument to 'get_admin_log' must be an integer")
	}
	limit, err := strconv.Atoi(limitWord)
	if err != nil {
		return nil, p.Errorf("First argument to 'get_admin_log' must be an integer")
	}
	if !p.Word("as") {
		return nil, p.Errorf("Second argument to 'get_admin_log' must be 'as'")
	}
	varname, ok := p.Name()
	if !ok {
		return nil, p.Errorf("'get_admin_log' statements require two arguments")
	}
	var userID string
	var user *templates.Expr
	if n > 3 {
		if !p.Word("for_user") {
			return nil, p.Errorf("Fourth argument to 'get_admin_log' must be 'for_user'")
		}
		if digits, isID := p.Digits(); isID {
			userID = digits
		} else if p.Remaining() > 0 {
			if user, err = p.Expr(); err != nil {
				return nil, err
			}
		}
	}
	return func(c *templates.TagContext) (string, error) {
		entries, err := adminLog(c, limit, userID, user)
		if err != nil {
			return "", err
		}
		c.Set(varname, entries)
		return "", nil
	}, nil
}

// adminLog returns the entries that {% get_admin_log %} stores, Django's
// AdminLogNode.render.
func adminLog(c *templates.TagContext, limit int, userID string, user *templates.Expr) ([]templates.ModelMap, error) {
	v, _ := c.Get("log_entries")
	qs, ok := v.(*orm.QuerySet[LogEntry])
	if !ok {
		return nil, fmt.Errorf("admin: get_admin_log: the context variable log_entries is %T, not a *orm.QuerySet[admin.LogEntry]", v)
	}
	if userID != "" || user != nil {
		pk, ok, err := logUser(c, qs.Model(), userID, user)
		if err != nil || !ok {
			return nil, err
		}
		qs = qs.Filter("user", pk)
	}
	rows, err := qs.Limit(limit).All(c.Context())
	if err != nil {
		return nil, fmt.Errorf("admin: get_admin_log: %w", err)
	}
	entries := make([]templates.ModelMap, len(rows))
	for i := range rows {
		entries[i] = templates.ModelContext(qs.Model(), &rows[i])
	}
	return entries, nil
}

// logUser returns the primary key of the user of for_user: the id written
// in the tag, or the key of the user in the variable user, Django's
// context[user].pk. That user is a template map with "pk", such as
// auth.TemplateUser, or an instance of the user model. ok is false for a
// user without a key, such as an unsaved one, which has no entries.
func logUser(c *templates.TagContext, logEntry *orm.Model, userID string, user *templates.Expr) (pk any, ok bool, err error) {
	f, found := logEntry.FieldByAttr("user")
	if !found || f.Rel == nil || f.Rel.Target == nil {
		return nil, false, fmt.Errorf("admin: get_admin_log: %s has no user", logEntry.Name())
	}
	if userID != "" {
		pk, err = f.Rel.Target.ParsePK(userID)
		return pk, err == nil, err
	}
	u, err := c.Eval(user)
	if err != nil {
		return nil, false, err
	}
	rv := reflect.ValueOf(u)
	if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
		v := rv.MapIndex(reflect.ValueOf("pk").Convert(rv.Type().Key()))
		if !v.IsValid() || v.Kind() == reflect.Interface && v.IsNil() {
			return nil, false, nil
		}
		return v.Interface(), true, nil
	}
	pk, ok = f.Rel.Target.PKOf(u)
	return pk, ok, nil
}
