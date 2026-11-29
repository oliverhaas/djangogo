package auth

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// Checks returns the system checks of the auth app (Django's
// django.contrib.auth.checks).
func (App) Checks() []checks.Check {
	return []checks.Check{
		{Run: CheckUserModel, Tags: []string{checks.TagModels}},
		{Run: CheckModelsPermissions, Tags: []string{checks.TagModels}},
	}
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

// The max_length of Permission.Name and Permission.Codename.
const (
	permissionNameMaxLength     = 255
	permissionCodenameMaxLength = 100
)

// CheckModelsPermissions checks the permissions of every model (Django's
// check_models_permissions): the builtin permission names and codenames fit
// the columns of Permission, and so do the declared ones, which neither
// repeat a builtin codename nor each other. A run limited to apps checks the
// models of those apps.
func CheckModelsPermissions(ctx *checks.Context) []checks.Message {
	if ctx.Models == nil {
		return nil
	}
	var out []checks.Message
	for _, m := range ctx.Models.Models() {
		if len(ctx.Apps) > 0 && !slices.Contains(ctx.Apps, m.App()) {
			continue
		}
		out = append(out, checkModelPermissions(m)...)
	}
	return out
}

// checkModelPermissions returns the messages of CheckModelsPermissions for m.
func checkModelPermissions(m *orm.Model) []checks.Message {
	var out []checks.Message
	builtin := builtinPermissionsOf(m)
	builtinCodenames := make(map[string]bool, len(builtin))
	maxName, maxCodename := 0, 0
	for _, p := range builtin {
		builtinCodenames[p.Codename] = true
		maxName = max(maxName, utf8.RuneCountInString(p.Name))
		maxCodename = max(maxCodename, utf8.RuneCountInString(p.Codename))
	}
	if maxName > permissionNameMaxLength {
		verboseNameMax := permissionNameMaxLength - (maxName - utf8.RuneCountInString(m.VerboseName()))
		out = append(out, checks.Error(
			fmt.Sprintf("The verbose_name of model '%s' must be at most %d characters for its builtin permission names to be at most %d characters.", //nolint:revive,staticcheck // Django's message
				m.Label(), verboseNameMax, permissionNameMaxLength),
			checks.Obj(m),
			checks.ID("auth.E007"),
		))
	}
	if maxCodename > permissionCodenameMaxLength {
		modelNameMax := permissionCodenameMaxLength - (maxCodename - utf8.RuneCountInString(strings.ToLower(m.Name())))
		out = append(out, checks.Error(
			fmt.Sprintf("The name of model '%s' must be at most %d characters for its builtin permission codenames to be at most %d characters.", //nolint:revive,staticcheck // Django's message
				m.Label(), modelNameMax, permissionCodenameMaxLength),
			checks.Obj(m),
			checks.ID("auth.E011"),
		))
	}
	seen := map[string]bool{}
	for _, p := range customPermissionsOf(m) {
		if utf8.RuneCountInString(p.Name) > permissionNameMaxLength {
			out = append(out, checks.Error(
				fmt.Sprintf("The permission named '%s' of model '%s' is longer than %d characters.",
					p.Name, m.Label(), permissionNameMaxLength),
				checks.Obj(m),
				checks.ID("auth.E008"),
			))
		}
		if utf8.RuneCountInString(p.Codename) > permissionCodenameMaxLength {
			out = append(out, checks.Error(
				fmt.Sprintf("The permission codenamed '%s' of model '%s' is longer than %d characters.",
					p.Codename, m.Label(), permissionCodenameMaxLength),
				checks.Obj(m),
				checks.ID("auth.E012"),
			))
		}
		switch {
		case builtinCodenames[p.Codename]:
			out = append(out, checks.Error(
				fmt.Sprintf("The permission codenamed '%s' clashes with a builtin permission for model '%s'.",
					p.Codename, m.Label()),
				checks.Obj(m),
				checks.ID("auth.E005"),
			))
		case seen[p.Codename]:
			out = append(out, checks.Error(
				fmt.Sprintf("The permission codenamed '%s' is duplicated for model '%s'.", p.Codename, m.Label()),
				checks.Obj(m),
				checks.ID("auth.E006"),
			))
		}
		seen[p.Codename] = true
	}
	return out
}
