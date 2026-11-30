package templates

import (
	"testing"
	"time"
)

// SetTimeNow makes the tags and filters read the current time from now until
// the test ends.
func SetTimeNow(t testing.TB, now func() time.Time) {
	saved := timeNow
	t.Cleanup(func() { timeNow = saved })
	timeNow = now
}
