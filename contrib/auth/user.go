package auth

import (
	"context"
	"fmt"

	"github.com/oliverhaas/djangogo/orm"
)

// SetPassword hashes raw with the preferred hasher and stores the result in
// u.Password (Django's set_password). It does not save the user.
func (u *User) SetPassword(raw string) error { return setPassword(u.base(), raw) }

// AfterSave calls PasswordChanged when SetPassword set a password since the
// last save (Django's AbstractBaseUser.save).
func (u *User) AfterSave(context.Context, any) error {
	passwordSaved(u.base(), u)
	return nil
}

// ChangePassword hashes raw, makes it the password of u and stores it
// (Django's set_password followed by save). u can be of any user model; db
// finds its model. Sessions of u that were logged in with the old password
// end; UpdateSessionAuthHash keeps the current one.
func ChangePassword(ctx context.Context, db *orm.DB, u BaseUser, raw string) error {
	if _, _, err := userKey(db, u); err != nil {
		return err
	}
	if err := u.SetPassword(raw); err != nil {
		return err
	}
	return storePassword(ctx, db, u)
}

// storePassword writes the password field of u to its row and then calls
// PasswordChanged when SetPassword set the password, as a save of the user
// does.
func storePassword(ctx context.Context, db *orm.DB, u BaseUser) error {
	m, pk, err := userKey(db, u)
	if err != nil {
		return err
	}
	if _, err := orm.BaseQueryModel(db, m).Filter("pk", pk).Update(ctx, "password", passwordOf(u)); err != nil {
		return fmt.Errorf("auth: store password: %w", err)
	}
	passwordSaved(u.base(), u)
	return nil
}

// CheckPassword reports whether raw matches the stored password hash of u
// (Django's check_password). It never matches an unusable password.
func (u *User) CheckPassword(raw string) bool {
	return CheckPassword(raw, u.Password)
}

// SetUnusablePassword marks u as having no password: CheckPassword fails for
// every input (Django's set_unusable_password). It does not save the user.
func (u *User) SetUnusablePassword() error { return setUnusablePassword(u.base()) }

// HasUsablePassword reports whether a password was set for u, as opposed to
// SetUnusablePassword (Django's has_usable_password).
func (u *User) HasUsablePassword() bool {
	return IsPasswordUsable(u.Password)
}
