package views

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ErrExpiresWithMaxAge is the error of SetCookie for a cookie with both
// Expires and MaxAge.
var ErrExpiresWithMaxAge = errors.New("'expires' and 'max_age' can't be used together.") //nolint:revive,staticcheck // Django's message

// SetCookie adds the Set-Cookie header of c to w as Django's
// HttpResponse.set_cookie does:
//
//   - A cookie with Expires gets the Max-Age of the whole seconds until then,
//     and Expires is set from Max-Age, so the two agree. An Expires in the
//     past is Max-Age=0.
//   - A cookie with MaxAge gets the Expires of that time from now, for
//     browsers that ignore Max-Age.
//   - An empty Path is "/".
//   - The header replaces an earlier Set-Cookie header of w for the same
//     name, as a Django response holds one cookie per name.
//
// It returns ErrExpiresWithMaxAge for a cookie with Expires and MaxAge, and
// an error for a cookie that http.Cookie.Valid rejects, such as a value with
// a character outside ASCII. http.SetCookie drops such a cookie, or the
// invalid bytes of its value, without an error. SetCookie does not change c.
func SetCookie(w http.ResponseWriter, c *http.Cookie) error {
	cookie := *c
	if !cookie.Expires.IsZero() {
		if cookie.MaxAge != 0 {
			return ErrExpiresWithMaxAge
		}
		// One second more, so that Expires matches the date that was given:
		// the fraction of a second is lost in Max-Age.
		cookie.MaxAge = maxAgeCookie(int(max(0, time.Until(cookie.Expires)+time.Second) / time.Second))
		cookie.Expires = time.Time{}
	}
	if cookie.MaxAge != 0 {
		cookie.Expires = time.Now().Add(time.Duration(max(0, cookie.MaxAge)) * time.Second)
	}
	return setCookie(w, &cookie)
}

// DeleteCookie adds the Set-Cookie header that deletes the cookie named
// c.Name to w, as Django's HttpResponse.delete_cookie does: an empty value,
// Max-Age=0 and an Expires in 1970, with the Path, the Domain and the
// SameSite of c. An empty Path is "/". The cookie is Secure when its name
// starts with "__Secure-" or "__Host-", or with SameSite=None, because a
// browser ignores the header otherwise. The other fields of c are ignored.
func DeleteCookie(w http.ResponseWriter, c *http.Cookie) error {
	return setCookie(w, &http.Cookie{
		Name:     c.Name,
		Path:     c.Path,
		Domain:   c.Domain,
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		Secure:   strings.HasPrefix(c.Name, "__Secure-") || strings.HasPrefix(c.Name, "__Host-") || c.SameSite == http.SameSiteNoneMode,
		SameSite: c.SameSite,
	})
}

// maxAgeCookie returns the MaxAge field of http.Cookie for a Max-Age of
// seconds: -1 stands for Max-Age=0.
func maxAgeCookie(seconds int) int {
	if seconds == 0 {
		return -1
	}
	return seconds
}

// setCookie checks c, fills in the default Path and replaces the Set-Cookie
// header of the same name.
func setCookie(w http.ResponseWriter, c *http.Cookie) error {
	if c.Path == "" {
		c.Path = "/"
	}
	if err := c.Valid(); err != nil {
		return fmt.Errorf("views: cookie %q: %w", c.Name, err)
	}
	h := w.Header()
	var kept []string
	for _, v := range h.Values("Set-Cookie") {
		if name, _, _ := strings.Cut(v, "="); name != c.Name {
			kept = append(kept, v)
		}
	}
	h["Set-Cookie"] = append(kept, c.String())
	return nil
}
