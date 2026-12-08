package auth

import (
	"context"
	"errors"
	"slices"

	"github.com/oliverhaas/djangogo/orm"
)

// The interfaces and functions in this file are Django's object permissions:
// has_perm and the get_*_permissions methods with an obj argument. Django
// keeps one method for both cases and lets obj be None; djangogo splits them,
// so that the model-wide functions in permissions.go stay as they are. The
// built-in backends grant nothing on single objects, as in Django: object
// permissions come from a backend of the project.

// UserObjectPermissionsBackend is implemented by a backend that knows the
// permissions granted to a user directly on the object obj (Django's
// get_user_permissions(user_obj, obj)).
type UserObjectPermissionsBackend interface {
	GetUserObjectPermissions(ctx context.Context, db *orm.DB, u BaseUser, obj any) ([]string, error)
}

// GroupObjectPermissionsBackend is implemented by a backend that knows the
// permissions a user has on the object obj through groups (Django's
// get_group_permissions(user_obj, obj)).
type GroupObjectPermissionsBackend interface {
	GetGroupObjectPermissions(ctx context.Context, db *orm.DB, u BaseUser, obj any) ([]string, error)
}

// AllObjectPermissionsBackend is implemented by a backend that lists all the
// permissions of a user on the object obj itself (Django's
// get_all_permissions(user_obj, obj)). A backend without it holds the union
// of its user and group object permissions.
type AllObjectPermissionsBackend interface {
	GetAllObjectPermissions(ctx context.Context, db *orm.DB, u BaseUser, obj any) ([]string, error)
}

// ObjectPermissionChecker is implemented by a backend that decides a single
// permission on the object obj itself (Django's has_perm(user_obj, perm,
// obj)). A backend without it holds the permission when it is among its
// object permissions. Returning ErrPermissionDenied denies the permission
// without asking later backends.
type ObjectPermissionChecker interface {
	HasObjectPerm(ctx context.Context, db *orm.DB, u BaseUser, perm string, obj any) (bool, error)
}

// backendUserObjectPerms returns the user permissions on obj of a backend, or
// none when it has no notion of them.
func backendUserObjectPerms(ctx context.Context, db *orm.DB, b Backend, u BaseUser, obj any) ([]string, error) {
	if pb, ok := b.(UserObjectPermissionsBackend); ok {
		return pb.GetUserObjectPermissions(ctx, db, u, obj)
	}
	return nil, nil
}

// backendGroupObjectPerms returns the group permissions on obj of a backend,
// or none when it has no notion of them.
func backendGroupObjectPerms(ctx context.Context, db *orm.DB, b Backend, u BaseUser, obj any) ([]string, error) {
	if pb, ok := b.(GroupObjectPermissionsBackend); ok {
		return pb.GetGroupObjectPermissions(ctx, db, u, obj)
	}
	return nil, nil
}

// backendAllObjectPerms returns all the permissions on obj of a backend
// (Django's BaseBackend.get_all_permissions with obj).
func backendAllObjectPerms(ctx context.Context, db *orm.DB, b Backend, u BaseUser, obj any) ([]string, error) {
	if pb, ok := b.(AllObjectPermissionsBackend); ok {
		return pb.GetAllObjectPermissions(ctx, db, u, obj)
	}
	user, err := backendUserObjectPerms(ctx, db, b, u, obj)
	if err != nil {
		return nil, err
	}
	group, err := backendGroupObjectPerms(ctx, db, b, u, obj)
	if err != nil {
		return nil, err
	}
	return append(user, group...), nil
}

// GetUserObjectPermissions returns the permissions granted to u directly on
// obj, from every backend, sorted (Django's user.get_user_permissions(obj)).
// Without backends the result is ErrNoBackends.
func GetUserObjectPermissions(ctx context.Context, db *orm.DB, u BaseUser, obj any) ([]string, error) {
	return collectPerms(func(b Backend) ([]string, error) { return backendUserObjectPerms(ctx, db, b, u, obj) })
}

// GetGroupObjectPermissions returns the permissions u has on obj through its
// groups, from every backend, sorted (Django's
// user.get_group_permissions(obj)). Without backends the result is
// ErrNoBackends.
func GetGroupObjectPermissions(ctx context.Context, db *orm.DB, u BaseUser, obj any) ([]string, error) {
	return collectPerms(func(b Backend) ([]string, error) { return backendGroupObjectPerms(ctx, db, b, u, obj) })
}

// GetAllObjectPermissions returns all the permissions u has on obj, from
// every backend, sorted (Django's user.get_all_permissions(obj)). Unlike
// HasObjectPerm it does not list every permission for a superuser, as in
// Django. Without backends the result is ErrNoBackends.
func GetAllObjectPermissions(ctx context.Context, db *orm.DB, u BaseUser, obj any) ([]string, error) {
	return collectPerms(func(b Backend) ([]string, error) { return backendAllObjectPerms(ctx, db, b, u, obj) })
}

// HasObjectPerm reports whether u holds the permission perm on obj (Django's
// user.has_perm(perm, obj)). An active superuser holds every permission;
// otherwise the backends are asked in order until one grants it. The
// backends decide for inactive and anonymous users. UserPermissionChecker is
// not asked, since it decides model-wide permissions only. Without backends
// the result is ErrNoBackends.
func HasObjectPerm(ctx context.Context, db *orm.DB, u BaseUser, perm string, obj any) (bool, error) {
	if isNilUser(u) {
		return false, nil
	}
	if IsActive(u) && IsSuperuser(u) {
		return true, nil
	}
	all, err := configuredBackends()
	if err != nil {
		return false, err
	}
	for _, b := range all {
		ok, err := backendHasObjectPerm(ctx, db, b, u, perm, obj)
		if errors.Is(err, ErrPermissionDenied) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// backendHasObjectPerm asks one backend for a permission on obj. A backend
// that does not decide it itself holds the permission when it lists it.
func backendHasObjectPerm(ctx context.Context, db *orm.DB, b Backend, u BaseUser, perm string, obj any) (bool, error) {
	if pc, ok := b.(ObjectPermissionChecker); ok {
		return pc.HasObjectPerm(ctx, db, u, perm, obj)
	}
	perms, err := backendAllObjectPerms(ctx, db, b, u, obj)
	if err != nil {
		return false, err
	}
	return slices.Contains(perms, perm), nil
}

// HasObjectPerms reports whether u holds every one of perms on obj (Django's
// user.has_perms(perm_list, obj)).
func HasObjectPerms(ctx context.Context, db *orm.DB, u BaseUser, obj any, perms ...string) (bool, error) {
	for _, perm := range perms {
		ok, err := HasObjectPerm(ctx, db, u, perm, obj)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}
