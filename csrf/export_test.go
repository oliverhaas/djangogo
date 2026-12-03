package csrf

import "net/http"

// Internals that the tests ported from Django's CsrfFunctionTests exercise.
var (
	UnmaskToken  = unmaskToken
	MaskSecret   = maskSecret
	CheckFormat  = checkFormat
	TokenMatches = tokenMatches
)

// ProcessingDone reports whether a CSRF middleware or decorator accepted r,
// Django's request.csrf_processing_done.
func ProcessingDone(r *http.Request) bool {
	st := stateFrom(r.Context())
	return st != nil && st.done
}

// Sizes of secrets and tokens for the ported tests.
const (
	SecretLength = secretLength
	TokenLength  = tokenLength
	AllowedChars = allowedChars
)
