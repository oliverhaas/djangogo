package middleware

import (
	"net/http"
	"net/url"
	"slices"
)

// sensitivePost is the mark of SensitivePostParameters: the POST parameters
// whose values the error reports hide.
type sensitivePost struct {
	// all hides every value (sensitive_post_parameters without names).
	all bool
	// names are the parameters whose values are hidden.
	names []string
}

// SensitivePostParameters marks the POST parameters of the requests of the
// view whose values the error reports hide without Debug, Django's
// sensitive_post_parameters decorator: the technical 500 report that
// AdminEmailHandler mails, and the page of TechnicalErrorPage. Without names
// it hides every value. The names of the parameters stay. With Debug the
// reports show the values, as in Django, and so do they with a filter whose
// IsActive reports false (see ExceptionReporterFilter). The values of the
// parameters whose names hint at a secret, as "password", are hidden in any
// case.
//
// The auth views that read a password (LoginView, PasswordChangeView and
// PasswordResetConfirmView) and the admin's login, add user and change
// password pages hide every value.
func SensitivePostParameters(names ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return &decorated{view: next, serve: func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, MarkSensitivePost(r, names...))
		}}
	}
}

// MarkSensitivePost returns r with the mark of SensitivePostParameters, for a
// view that applies it in its ServeHTTP method, as Django's views apply the
// decorator to dispatch.
func MarkSensitivePost(r *http.Request, names ...string) *http.Request {
	mark := &sensitivePost{all: len(names) == 0, names: slices.Clone(names)}
	return setRequestReport(r, func(rr *requestReport) { rr.sensitivePost = mark })
}

// postVars returns the rows of the POST data, with the values that the mark
// of SensitivePostParameters names hidden while the filter is active
// (SafeExceptionReporterFilter.get_post_parameters).
func (rep *debugReport) postVars(values url.Values) []debugVar {
	vars := rep.formVars(values)
	if mark := rep.sensitivePost; mark != nil && rep.filterActive() {
		for i := range vars {
			if mark.all || slices.Contains(mark.names, vars[i].name) {
				vars[i].value = pyRepr(rep.filter.substitute())
			}
		}
	}
	return vars
}
