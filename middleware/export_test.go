package middleware

import (
	"net/http"

	"github.com/oliverhaas/djangogo/internal/reqlog"
)

// GZipWithRandBelow is GZip with randBelow as the source of the length of the
// random file name in the gzip header. The ported Django tests patch
// secrets.randbelow the same way.
func GZipWithRandBelow(randBelow func(n int) int) func(http.Handler) http.Handler {
	return newGZip(randBelow)
}

// LogRequestError logs msg as an error of r, as the views log a suspicious
// operation.
func LogRequestError(r *http.Request, msg string, attrs ...any) {
	reqlog.Error(r, msg, attrs...)
}
