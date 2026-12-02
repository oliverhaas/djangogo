package signing

import (
	"net/http"
	"slices"
	"time"

	"github.com/oliverhaas/djangogo/conf"
)

// cookieKeyPrefix is the prefix of the keys of the cookie signer, Django's
// _cookie_signer_key.
const cookieKeyPrefix = "django.http.cookies"

// CookieSigner returns the signer of signed cookies, Django's
// get_cookie_signer: a timestamp signer whose key and fallback keys are the
// SecretKey and SecretKeyFallbacks of conf.Active, each prefixed with
// "django.http.cookies". An empty salt means Django's
// "django.core.signing.get_cookie_signer". opts come after these settings,
// so WithNow sets the clock.
func CookieSigner(salt string, opts ...Option) (*Signer, error) {
	if salt == "" {
		salt = "django.core.signing.get_cookie_signer"
	}
	s := conf.Active()
	fallbacks := make([][]byte, 0, len(s.SecretKeyFallbacks))
	for _, k := range s.SecretKeyFallbacks {
		fallbacks = append(fallbacks, []byte(cookieKeyPrefix+k))
	}
	return NewTimestampSigner(slices.Concat([]Option{
		WithKey([]byte(cookieKeyPrefix + s.SecretKey)), WithFallbackKeys(fallbacks...), WithSalt(salt),
	}, opts)...)
}

// SetSignedCookie sets cookie with its value signed, Django's
// HttpResponse.set_signed_cookie. The signer salt is the cookie name and salt,
// so GetSignedCookie needs the same salt.
func SetSignedCookie(w http.ResponseWriter, cookie *http.Cookie, salt string, opts ...Option) error {
	signer, err := CookieSigner(cookie.Name+salt, opts...)
	if err != nil {
		return err
	}
	signed := *cookie
	signed.Value = signer.Sign(cookie.Value)
	http.SetCookie(w, &signed)
	return nil
}

// GetSignedCookie returns the value of the cookie name that SetSignedCookie
// set with salt, Django's HttpRequest.get_signed_cookie. The error is
// http.ErrNoCookie without the cookie, and matches ErrBadSignature when the
// signature does not match.
func GetSignedCookie(r *http.Request, name, salt string, opts ...Option) (string, error) {
	return getSignedCookie(r, name, salt, -1, opts)
}

// GetSignedCookieMaxAge is GetSignedCookie that fails with an error matching
// ErrSignatureExpired when the cookie was signed longer than maxAge ago.
func GetSignedCookieMaxAge(r *http.Request, name, salt string, maxAge time.Duration, opts ...Option) (string, error) {
	return getSignedCookie(r, name, salt, maxAge, opts)
}

// getSignedCookie returns the checked value of the cookie name; a negative
// maxAge skips the age check.
func getSignedCookie(r *http.Request, name, salt string, maxAge time.Duration, opts []Option) (string, error) {
	c, err := r.Cookie(name)
	if err != nil {
		return "", err
	}
	signer, err := CookieSigner(name+salt, opts...)
	if err != nil {
		return "", err
	}
	if maxAge < 0 {
		return signer.Unsign(c.Value)
	}
	return signer.UnsignMaxAge(c.Value, maxAge)
}
