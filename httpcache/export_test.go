package httpcache

import "time"

// SetNow replaces the clock of the package with f and returns the function
// that restores it.
func SetNow(f func() time.Time) (restore func()) {
	old := now
	now = f
	return func() { now = old }
}
