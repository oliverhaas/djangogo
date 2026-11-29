package auth

import "errors"

// ErrAnonymousUser is returned by the methods of AnonymousUser that change a
// stored user.
var ErrAnonymousUser = errors.New("auth: the anonymous user is not stored")

// AnonymousUser is the user of a request that nobody is logged in to
// (Django's AnonymousUser). RequestUser returns it. It is not stored: it has
// no primary key and no password, it is neither active nor staff, and
// SetPassword and SetUnusablePassword return ErrAnonymousUser.
type AnonymousUser struct{}

// base addresses no fields.
func (AnonymousUser) base() baseFields { return baseFields{} }

// IsAuthenticated returns false.
func (AnonymousUser) IsAuthenticated() bool { return false }

// IsAnonymous returns true.
func (AnonymousUser) IsAnonymous() bool { return true }

// SetPassword returns ErrAnonymousUser.
func (AnonymousUser) SetPassword(string) error { return ErrAnonymousUser }

// CheckPassword returns false.
func (AnonymousUser) CheckPassword(string) bool { return false }

// SetUnusablePassword returns ErrAnonymousUser.
func (AnonymousUser) SetUnusablePassword() error { return ErrAnonymousUser }

// HasUsablePassword returns false.
func (AnonymousUser) HasUsablePassword() bool { return false }

// SessionAuthHash returns "".
func (AnonymousUser) SessionAuthHash() string { return "" }

// Backend returns "".
func (AnonymousUser) Backend() string { return "" }

// SetBackend does nothing.
func (AnonymousUser) SetBackend(string) {}

// GetUsername returns "" (Django's AnonymousUser.username).
func (AnonymousUser) GetUsername() string { return "" }

// IsActive returns false.
func (AnonymousUser) IsActive() bool { return false }

// IsStaff returns false.
func (AnonymousUser) IsStaff() bool { return false }

// IsSuperuser returns false.
func (AnonymousUser) IsSuperuser() bool { return false }

// String returns "AnonymousUser".
func (AnonymousUser) String() string { return "AnonymousUser" }
