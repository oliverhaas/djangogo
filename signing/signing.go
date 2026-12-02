// Package signing signs values and checks their signatures, Django's
// django.core.signing. A signed value is the value, a separator and a
// URL-safe base64 HMAC of the value:
//
//	signer, _ := signing.NewSigner()
//	signed := signer.Sign("hello") // "hello:<signature>"
//	value, err := signer.Unsign(signed)
//
// Signatures equal Django's for the same key, salt and algorithm, so a value
// that Django signs passes Unsign and the other way round. Dumps and Loads
// sign a JSON value with a timestamp, Django's signing.dumps and
// signing.loads.
package signing

import (
	"bytes"
	"compress/zlib"
	"crypto/hmac"
	"crypto/md5"  //nolint:gosec // Django's salted_hmac accepts any hashlib algorithm.
	"crypto/sha1" //nolint:gosec // Django's salted_hmac accepts any hashlib algorithm.
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"
	"time"

	"golang.org/x/crypto/blake2b"
	"golang.org/x/crypto/blake2s"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/internal/pyjson"
)

// ErrBadSignature matches the error of a value whose signature does not
// match, Django's BadSignature.
var ErrBadSignature = errors.New("signing: bad signature")

// ErrSignatureExpired matches the error of a value signed longer ago than
// the maximum age, Django's SignatureExpired. Such an error matches
// ErrBadSignature as well.
var ErrSignatureExpired = errors.New("signing: signature expired")

// BadSignatureError is the error of a value whose signature does not match.
// It matches ErrBadSignature.
type BadSignatureError struct {
	// Message is Django's message, such as `Signature "abc" does not match`.
	Message string
}

// Error returns the message.
func (e *BadSignatureError) Error() string { return e.Message }

// Is reports whether target is ErrBadSignature.
func (e *BadSignatureError) Is(target error) bool { return target == ErrBadSignature }

// SignatureExpiredError is the error of a value signed longer ago than the
// maximum age. It matches ErrSignatureExpired and ErrBadSignature.
type SignatureExpiredError struct {
	// Message is Django's message, such as "Signature age 11 > 10 seconds".
	Message string
}

// Error returns the message.
func (e *SignatureExpiredError) Error() string { return e.Message }

// Is reports whether target is ErrSignatureExpired or ErrBadSignature.
func (e *SignatureExpiredError) Is(target error) bool {
	return target == ErrSignatureExpired || target == ErrBadSignature
}

// InvalidAlgorithmError is the error of an algorithm name that Django's
// salted_hmac does not accept, Django's InvalidAlgorithm.
type InvalidAlgorithmError struct {
	// Algorithm is the rejected name.
	Algorithm string
}

// Error returns Django's message.
func (e *InvalidAlgorithmError) Error() string {
	return fmt.Sprintf("'%s' is not an algorithm accepted by the hashlib module.", e.Algorithm)
}

// algorithms maps the hashlib names that Django's salted_hmac accepts to
// their hash functions.
var algorithms = map[string]func() hash.Hash{
	"md5":      md5.New,
	"sha1":     sha1.New,
	"sha224":   sha256.New224,
	"sha256":   sha256.New,
	"sha384":   sha512.New384,
	"sha512":   sha512.New,
	"sha3_224": func() hash.Hash { return sha3.New224() },
	"sha3_256": func() hash.Hash { return sha3.New256() },
	"sha3_384": func() hash.Hash { return sha3.New384() },
	"sha3_512": func() hash.Hash { return sha3.New512() },
	"blake2b":  func() hash.Hash { h, _ := blake2b.New512(nil); return h },
	"blake2s":  func() hash.Hash { h, _ := blake2s.New256(nil); return h },
}

// SaltedHMAC returns the HMAC of value under a key derived from keySalt and
// secret, Django's salted_hmac: the key is the digest of keySalt + secret.
// algorithm is a hashlib name such as "sha256".
func SaltedHMAC(keySalt, value string, secret []byte, algorithm string) ([]byte, error) {
	newHash, ok := algorithms[algorithm]
	if !ok {
		return nil, &InvalidAlgorithmError{Algorithm: algorithm}
	}
	h := newHash()
	h.Write([]byte(keySalt))
	h.Write(secret)
	mac := hmac.New(newHash, h.Sum(nil))
	mac.Write([]byte(value))
	return mac.Sum(nil), nil
}

// Base64HMAC returns SaltedHMAC as unpadded URL-safe base64, Django's
// base64_hmac.
func Base64HMAC(salt, value string, key []byte, algorithm string) (string, error) {
	sum, err := SaltedHMAC(salt, value, key, algorithm)
	if err != nil {
		return "", err
	}
	return b64Encode(sum), nil
}

// b64Encode returns unpadded URL-safe base64, Django's b64_encode.
func b64Encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// b64Decode decodes URL-safe base64 with or without padding, Django's
// b64_decode.
func b64Decode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// base62Alphabet is Django's BASE62_ALPHABET.
const base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// B62Encode returns n in base 62, Django's b62_encode.
func B62Encode(n int64) string {
	if n == 0 {
		return "0"
	}
	sign := ""
	u := uint64(n)
	if n < 0 {
		sign, u = "-", uint64(-n)
	}
	var b []byte
	for u > 0 {
		b = append(b, base62Alphabet[u%62])
		u /= 62
	}
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return sign + string(b)
}

// B62Decode returns the number s encodes in base 62, Django's b62_decode.
func B62Decode(s string) (int64, error) {
	if s == "0" {
		return 0, nil
	}
	sign := int64(1)
	if strings.HasPrefix(s, "-") {
		s, sign = s[1:], -1
	}
	if s == "" {
		return 0, fmt.Errorf("signing: invalid base62 number %q", s)
	}
	var n int64
	for _, r := range s {
		d := strings.IndexRune(base62Alphabet, r)
		if d < 0 {
			return 0, fmt.Errorf("signing: invalid base62 digit %q", r)
		}
		n = n*62 + int64(d)
	}
	return sign * n, nil
}

// Signer signs values, Django's Signer, or with NewTimestampSigner Django's
// TimestampSigner, which adds the time of signing to the value.
type Signer struct {
	key          []byte
	fallbackKeys [][]byte
	sep          string
	salt         string
	algorithm    string
	timestamped  bool
	now          func() time.Time
}

// Option configures a Signer.
type Option func(*options)

// options holds the configuration of a Signer.
type options struct {
	key          []byte
	fallbackKeys [][]byte
	hasFallbacks bool
	sep          string
	salt         string
	algorithm    string
	now          func() time.Time
}

// WithKey sets the key, Django's key. Without it, or with an empty key, the
// key is the SecretKey of conf.Active.
func WithKey(key []byte) Option { return func(o *options) { o.key = key } }

// WithFallbackKeys sets the former keys that Unsign accepts as well, Django's
// fallback_keys. Without it, they are the SecretKeyFallbacks of
// conf.Active; WithFallbackKeys() with no keys accepts none.
func WithFallbackKeys(keys ...[]byte) Option {
	return func(o *options) { o.fallbackKeys, o.hasFallbacks = keys, true }
}

// WithSep sets the separator between a value and its signature, ":" by
// default. A separator that is empty or has only the characters of URL-safe
// base64 is rejected.
func WithSep(sep string) Option { return func(o *options) { o.sep = sep } }

// WithSalt sets the salt, which namespaces the signatures: a value signed with
// one salt does not pass Unsign with another.
func WithSalt(salt string) Option { return func(o *options) { o.salt = salt } }

// WithAlgorithm sets the hashlib name of the HMAC algorithm, "sha256" by
// default.
func WithAlgorithm(algorithm string) Option { return func(o *options) { o.algorithm = algorithm } }

// WithNow sets the clock of a timestamp signer, time.Now by default.
func WithNow(now func() time.Time) Option { return func(o *options) { o.now = now } }

// NewSigner returns a Signer with Django's default salt
// "django.core.signing.Signer". It fails on an unsafe separator or an
// unknown algorithm. Without WithKey or WithFallbackKeys it reads
// conf.Active, which panics before conf.Configure.
func NewSigner(opts ...Option) (*Signer, error) {
	return newSigner("django.core.signing.Signer", false, opts)
}

// NewTimestampSigner returns a Signer that adds the time of signing to the
// value, Django's TimestampSigner, with its default salt
// "django.core.signing.TimestampSigner". UnsignMaxAge checks the age.
func NewTimestampSigner(opts ...Option) (*Signer, error) {
	return newSigner("django.core.signing.TimestampSigner", true, opts)
}

// newSigner returns a Signer with the default salt and opts.
func newSigner(defaultSalt string, timestamped bool, opts []Option) (*Signer, error) {
	o := options{sep: ":", algorithm: "sha256", now: time.Now}
	for _, opt := range opts {
		opt(&o)
	}
	if len(o.key) == 0 || !o.hasFallbacks {
		s := conf.Active()
		if len(o.key) == 0 {
			o.key = []byte(s.SecretKey)
		}
		if !o.hasFallbacks {
			for _, k := range s.SecretKeyFallbacks {
				o.fallbackKeys = append(o.fallbackKeys, []byte(k))
			}
		}
	}
	if unsafeSep(o.sep) {
		//nolint:staticcheck // Django's message
		return nil, fmt.Errorf("Unsafe Signer separator: '%s' (cannot be empty or consist of only A-z0-9-_=)", o.sep)
	}
	if _, ok := algorithms[o.algorithm]; !ok {
		return nil, &InvalidAlgorithmError{Algorithm: o.algorithm}
	}
	salt := o.salt
	if salt == "" {
		salt = defaultSalt
	}
	return &Signer{
		key: o.key, fallbackKeys: o.fallbackKeys, sep: o.sep, salt: salt,
		algorithm: o.algorithm, timestamped: timestamped, now: o.now,
	}, nil
}

// unsafeSep reports whether sep matches Django's ^[A-z0-9-_=]*$: empty, or
// only characters of URL-safe base64 and the characters between Z and a.
func unsafeSep(sep string) bool {
	for _, r := range sep {
		if (r < 'A' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' && r != '=' {
			return false
		}
	}
	return true
}

// Salt returns the salt of s.
func (s *Signer) Salt() string { return s.salt }

// Algorithm returns the hashlib name of the HMAC algorithm of s.
func (s *Signer) Algorithm() string { return s.algorithm }

// Signature returns the signature of value under the key of s, Django's
// Signer.signature.
func (s *Signer) Signature(value string) string { return s.signature(value, s.key) }

// signature returns the signature of value under key.
func (s *Signer) signature(value string, key []byte) string {
	sig, err := Base64HMAC(s.salt+"signer", value, key, s.algorithm)
	if err != nil {
		panic(err) // newSigner checked the algorithm.
	}
	return sig
}

// Sign returns value, the separator and the signature; a timestamp signer
// puts the separator and the base 62 time of signing before the signature.
func (s *Signer) Sign(value string) string {
	if s.timestamped {
		value += s.sep + B62Encode(s.now().Unix())
	}
	return value + s.sep + s.signature(value, s.key)
}

// Unsign returns the value that signed carries when its signature matches the
// key or one of the fallback keys of s. The error matches ErrBadSignature
// otherwise.
func (s *Signer) Unsign(signed string) (string, error) {
	value, _, err := s.unsign(signed)
	return value, err
}

// UnsignMaxAge returns what Unsign returns, and for a timestamp signer fails
// with an error that matches ErrSignatureExpired when signed is older than
// maxAge.
func (s *Signer) UnsignMaxAge(signed string, maxAge time.Duration) (string, error) {
	value, ts, err := s.unsign(signed)
	if err != nil || !s.timestamped {
		return value, err
	}
	if age := s.now().Sub(ts); age > maxAge {
		return "", &SignatureExpiredError{Message: fmt.Sprintf("Signature age %v > %v seconds",
			age.Seconds(), maxAge.Seconds())}
	}
	return value, nil
}

// unsign checks the signature of signed and returns its value and, for a
// timestamp signer, the time of signing.
func (s *Signer) unsign(signed string) (string, time.Time, error) {
	i := strings.LastIndex(signed, s.sep)
	if i < 0 {
		return "", time.Time{}, &BadSignatureError{Message: fmt.Sprintf(`No "%s" found in value`, s.sep)}
	}
	value, sig := signed[:i], signed[i+len(s.sep):]
	matched := false
	for _, key := range append([][]byte{s.key}, s.fallbackKeys...) {
		if hmac.Equal([]byte(sig), []byte(s.signature(value, key))) {
			matched = true
			break
		}
	}
	if !matched {
		return "", time.Time{}, &BadSignatureError{Message: fmt.Sprintf(`Signature "%s" does not match`, sig)}
	}
	if !s.timestamped {
		return value, time.Time{}, nil
	}
	j := strings.LastIndex(value, s.sep)
	if j < 0 {
		return "", time.Time{}, &BadSignatureError{Message: fmt.Sprintf(`No "%s" found in value`, s.sep)}
	}
	ts, err := B62Decode(value[j+len(s.sep):])
	if err != nil {
		return "", time.Time{}, &BadSignatureError{Message: err.Error()}
	}
	return value[:j], time.Unix(ts, 0), nil
}

// SignObject returns v as compact JSON in URL-safe base64, signed, Django's
// Signer.sign_object. The JSON is the one Python writes, with non-ASCII
// characters escaped. With compress, the JSON is zlib compressed when that
// makes it shorter, which a leading "." marks.
func (s *Signer) SignObject(v any, compress bool) (string, error) {
	data, err := marshalJSON(v)
	if err != nil {
		return "", err
	}
	compressed := false
	if compress {
		var buf bytes.Buffer
		w := zlib.NewWriter(&buf)
		if _, err := w.Write(data); err != nil {
			return "", err
		}
		if err := w.Close(); err != nil {
			return "", err
		}
		if buf.Len() < len(data)-1 {
			data, compressed = buf.Bytes(), true
		}
	}
	encoded := b64Encode(data)
	if compressed {
		encoded = "." + encoded
	}
	return s.Sign(encoded), nil
}

// UnsignObject checks the signature of signed and decodes its JSON into v,
// Django's Signer.unsign_object.
func (s *Signer) UnsignObject(signed string, v any) error {
	encoded, err := s.Unsign(signed)
	if err != nil {
		return err
	}
	return decodeObject(encoded, v)
}

// UnsignObjectMaxAge is UnsignObject with the age check of UnsignMaxAge.
func (s *Signer) UnsignObjectMaxAge(signed string, maxAge time.Duration, v any) error {
	encoded, err := s.UnsignMaxAge(signed, maxAge)
	if err != nil {
		return err
	}
	return decodeObject(encoded, v)
}

// decodeObject decodes the base64 JSON of SignObject into v.
func decodeObject(encoded string, v any) error {
	compressed := strings.HasPrefix(encoded, ".")
	data, err := b64Decode(strings.TrimPrefix(encoded, "."))
	if err != nil {
		return err
	}
	if compressed {
		r, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return err
		}
		if data, err = io.ReadAll(r); err != nil {
			return err
		}
	}
	return json.Unmarshal(data, v)
}

// marshalJSON returns v as Python's json.dumps(v, separators=(",", ":"))
// writes it: Go's encoding of v, rewritten with ASCII escapes.
func marshalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	decoded, err := pyjson.Decode(raw)
	if err != nil {
		return nil, err
	}
	out, err := pyjson.Marshal(decoded, pyjson.Options{Indent: -1, ItemSep: ",", KeySep: ":", EnsureASCII: true})
	if err != nil {
		return nil, err
	}
	return []byte(out), nil
}

// DefaultSalt is the salt of Dumps and Loads without WithSalt, Django's
// "django.core.signing".
const DefaultSalt = "django.core.signing"

// Dumps returns v signed by a timestamp signer, Django's signing.dumps, with
// the salt DefaultSalt unless opts set one.
func Dumps(v any, compress bool, opts ...Option) (string, error) {
	s, err := NewTimestampSigner(append([]Option{WithSalt(DefaultSalt)}, opts...)...)
	if err != nil {
		return "", err
	}
	return s.SignObject(v, compress)
}

// Loads checks a value of Dumps and decodes it into v, Django's
// signing.loads.
func Loads(signed string, v any, opts ...Option) error {
	s, err := NewTimestampSigner(append([]Option{WithSalt(DefaultSalt)}, opts...)...)
	if err != nil {
		return err
	}
	return s.UnsignObject(signed, v)
}

// LoadsMaxAge is Loads that fails with an error matching ErrSignatureExpired
// when signed is older than maxAge.
func LoadsMaxAge(signed string, maxAge time.Duration, v any, opts ...Option) error {
	s, err := NewTimestampSigner(append([]Option{WithSalt(DefaultSalt)}, opts...)...)
	if err != nil {
		return err
	}
	return s.UnsignObjectMaxAge(signed, maxAge, v)
}
