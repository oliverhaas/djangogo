package auth

import (
	"fmt"
	"slices"

	"github.com/oliverhaas/djangogo/checks"
)

// Checks returns the system checks of the auth app (Django's
// django.contrib.auth.checks).
func (App) Checks() []checks.Check {
	return []checks.Check{{Run: CheckUserModel, Tags: []string{checks.TagModels}}}
}

// CheckUserModel checks the user model (Django's check_user_model): the
// username field is not one of the required fields, and it is unique by
// itself: as a field, through a unique constraint on it alone without a
// condition, or through a unique_together set of it alone, which Django does
// not count. A username that is not unique is an error while ModelBackend is
// the only backend, and a warning otherwise. A run limited to apps that do
// not contain the user model checks nothing.
func CheckUserModel(ctx *checks.Context) []checks.Message {
	if ctx.Models == nil {
		return nil
	}
	m, err := GetUserModel(ctx.Models)
	if err != nil || len(ctx.Apps) > 0 && !slices.Contains(ctx.Apps, m.App()) {
		return nil
	}
	var out []checks.Message
	username := UsernameFieldName(m)
	if slices.Contains(RequiredFields(m), username) {
		out = append(out, checks.Error(
			"The field named as the 'USERNAME_FIELD' for a custom user model must not be included in 'REQUIRED_FIELDS'.",
			checks.Hint(fmt.Sprintf(
				"The 'USERNAME_FIELD' is currently set to '%s', you should remove '%s' from the 'REQUIRED_FIELDS'.",
				username, username)),
			checks.Obj(m),
			checks.ID("auth.E002"),
		))
	}
	if f, ok := m.FieldByAttr(username); ok && !f.Unique && !uniqueByConstraint(m.UniqueChecksWithConstraints(), username) {
		if onlyModelBackend() {
			out = append(out, checks.Error(
				fmt.Sprintf("'%s.%s' must be unique because it is named as the 'USERNAME_FIELD'.", m.Name(), username),
				checks.Obj(m),
				checks.ID("auth.E003"),
			))
		} else {
			out = append(out, checks.Warning(
				fmt.Sprintf("'%s.%s' is named as the 'USERNAME_FIELD', but it is not unique.", m.Name(), username),
				checks.Hint("Ensure that your authentication backend(s) can handle non-unique usernames."),
				checks.Obj(m),
				checks.ID("auth.W004"),
			))
		}
	}
	return out
}

// uniqueByConstraint reports whether one of sets is the single attribute
// attr.
func uniqueByConstraint(sets [][]string, attr string) bool {
	for _, set := range sets {
		if len(set) == 1 && set[0] == attr {
			return true
		}
	}
	return false
}

// onlyModelBackend reports whether ModelBackend is the only configured
// backend, Django's default AUTHENTICATION_BACKENDS.
func onlyModelBackend() bool {
	all := backends()
	if len(all) != 1 {
		return false
	}
	_, ok := all[0].(ModelBackend)
	return ok
}
