package middleware

import (
	"context"
	"net/http"
	"net/url"
	"slices"
)

// sensitiveKey is the context key of the mark of SensitivePostParameters.
type sensitiveKey struct{}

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
// reports show the values, as in Django. The values of the parameters whose
// names hint at a secret, as "password", are hidden in any case.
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
	if state, ok := r.Context().Value(technicalKey{}).(*technicalState); ok {
		// Recover reports a panic with the request it passed on, as Django's
		// decorator sets an attribute of the one request object.
		state.sensitivePost = mark
	}
	return r.WithContext(context.WithValue(r.Context(), sensitiveKey{}, mark))
}

// sensitivePostOf returns the mark of SensitivePostParameters for r, or nil:
// the mark of r, or else the one a view inside Recover set.
func sensitivePostOf(r *http.Request) *sensitivePost {
	if mark, ok := r.Context().Value(sensitiveKey{}).(*sensitivePost); ok {
		return mark
	}
	if state, ok := r.Context().Value(technicalKey{}).(*technicalState); ok {
		return state.sensitivePost
	}
	return nil
}

// postVars returns the rows of the POST data, with the values that the mark
// of SensitivePostParameters names hidden
// (SafeExceptionReporterFilter.get_post_parameters).
func (rep *debugReport) postVars(values url.Values) []debugVar {
	vars := rep.formVars(values)
	if mark := rep.sensitivePost; mark != nil {
		for i := range vars {
			if mark.all || slices.Contains(mark.names, vars[i].name) {
				vars[i].value = pyRepr(rep.filter.substitute())
			}
		}
	}
	return vars
}
