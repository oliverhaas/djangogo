package auth

import (
	"errors"
	"strings"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/orm"
)

// ErrPermissionName is returned by UsersWithPerm for a permission name that
// is not "<app_label>.<codename>".
var ErrPermissionName = errors.New("auth: permission name should be in the form app_label.permission_codename")

// ErrPermissionType is returned by UsersWithPerm for a permission that is
// neither a string nor a Permission.
var ErrPermissionType = errors.New("auth: the perm argument must be a string or a permission")

// ActiveFilter selects the users of UsersWithPerm by their is_active field.
type ActiveFilter int

// The values of ActiveFilter. The zero value is Django's is_active=True.
const (
	// ActiveUsers selects the active users.
	ActiveUsers ActiveFilter = iota
	// InactiveUsers selects the inactive users.
	InactiveUsers
	// AnyActive selects every user (Django's is_active=None).
	AnyActive
)

// UsersWithPermOptions are the options of UsersWithPerm. The zero value is
// Django's default for every option.
type UsersWithPermOptions struct {
	// Active selects the users by is_active.
	Active ActiveFilter
	// ExcludeSuperusers leaves out the superusers that do not hold the
	// permission themselves (Django's include_superusers=False).
	ExcludeSuperusers bool
	// Backend is the backend to ask. Nil means the configured backend, and
	// fails with ErrMultipleBackends when more than one is configured and
	// with ErrNoBackends when none is.
	Backend Backend
	// Obj is the object to check the permission for. Nil checks the
	// permission itself.
	Obj any
}

// UsersWithPermFinder is implemented by a backend that finds the users who
// hold a permission (Django's with_perm of a backend). perm is a
// "<app_label>.<codename>" string or a *Permission.
type UsersWithPermFinder interface {
	UsersWithPerm(db *orm.DB, perm any, opts UsersWithPermOptions) (*orm.ModelQuerySet, error)
}

// UsersWithPerm returns the users of the user model who hold perm, a
// "<app_label>.<codename>" string, a Permission or a *Permission, as found
// by the backend of opts (Django's UserManager.with_perm). A backend that
// does not implement UsersWithPermFinder finds no users.
func UsersWithPerm(db *orm.DB, perm any, opts UsersWithPermOptions) (*orm.ModelQuerySet, error) {
	switch p := perm.(type) {
	case string, *Permission:
	case Permission:
		perm = &p
	default:
		return nil, ErrPermissionType
	}
	backend := opts.Backend
	if backend == nil {
		configured, err := configuredBackends()
		if err != nil {
			return nil, err
		}
		if len(configured) != 1 {
			return nil, ErrMultipleBackends
		}
		backend = configured[0]
	}
	if finder, ok := backend.(UsersWithPermFinder); ok {
		return finder.UsersWithPerm(db, perm, opts)
	}
	m, err := GetUserModel(db.Registry())
	if err != nil {
		return nil, err
	}
	return orm.DefaultQueryModel(db, m).None(), nil
}

// UsersWithPerm returns the users who hold perm directly or through a group,
// and the superusers unless opts excludes them. It finds no users for an
// object.
func (ModelBackend) UsersWithPerm(db *orm.DB, perm any, opts UsersWithPermOptions) (*orm.ModelQuerySet, error) {
	var permCond orm.Cond
	switch p := perm.(type) {
	case string:
		if strings.Count(p, ".") != 1 {
			return nil, ErrPermissionName
		}
		appLabel, codename, _ := strings.Cut(p, ".")
		types := orm.Query[contenttypes.ContentType](db).Filter("app_label", appLabel)
		permCond = orm.Q("codename", codename, "content_type_id__in", types)
	case *Permission:
		permCond = orm.Q("pk", p.ID)
	default:
		return nil, ErrPermissionType
	}
	m, err := GetUserModel(db.Registry())
	if err != nil {
		return nil, err
	}
	users := orm.DefaultQueryModel(db, m)
	if opts.Obj != nil {
		return users.None(), nil
	}
	holders := orm.Query[Permission](db).Filter(
		orm.Q("group__user", orm.OuterRef("pk")).Or(orm.Q("user", orm.OuterRef("pk"))),
		permCond,
	)
	cond := orm.Q(orm.Exists(holders))
	if !opts.ExcludeSuperusers {
		cond = cond.Or(orm.Q("is_superuser", true))
	}
	switch opts.Active {
	case ActiveUsers:
		cond = cond.And(orm.Q("is_active", true))
	case InactiveUsers:
		cond = cond.And(orm.Q("is_active", false))
	case AnyActive:
	}
	return users.Filter(cond), nil
}
