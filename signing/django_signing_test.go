package signing_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/signing"
)

// testSecret is the SecretKey of the tests that do not override it.
const testSecret = "django-tests-secret-key"

// TestMain configures the settings that the default keys come from.
func TestMain(m *testing.M) {
	conf.Configure(conf.Settings{SecretKey: testSecret})
	os.Exit(m.Run())
}

// overrideSettings configures s for the rest of t, Django's override_settings.
func overrideSettings(t *testing.T, s conf.Settings) {
	t.Helper()
	conf.Configure(s)
	t.Cleanup(func() { conf.Configure(conf.Settings{SecretKey: testSecret}) })
}

// mustSigner returns NewSigner(opts...) and fails t on an error.
func mustSigner(t *testing.T, opts ...signing.Option) *signing.Signer {
	t.Helper()
	s, err := signing.NewSigner(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// key returns the option of the string key k.
func key(k string) signing.Option { return signing.WithKey([]byte(k)) }

// tamperings are the changes to a signed value of the tampering tests.
var tamperings = []func(string) string{
	strings.ToUpper,
	func(s string) string { return s + "a" },
	func(s string) string { return "a" + s[1:] },
	func(s string) string { return strings.ReplaceAll(s, ":", "") },
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_signature
func TestSignature(t *testing.T) {
	signer := mustSigner(t, key("predictable-secret"))
	signer2 := mustSigner(t, key("predictable-secret2"))
	for _, s := range []string{"hello", "3098247:529:087:", "’"} {
		want, err := signing.Base64HMAC(signer.Salt()+"signer", s, []byte("predictable-secret"), signer.Algorithm())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, signer.Signature(s), want)
		if signer.Signature(s) == signer2.Signature(s) {
			t.Errorf("signatures of %q under two keys are equal", s)
		}
	}
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_signature_with_salt
func TestSignatureWithSalt(t *testing.T) {
	signer := mustSigner(t, key("predictable-secret"), signing.WithSalt("extra-salt"))
	want, err := signing.Base64HMAC("extra-salt"+"signer", "hello", []byte("predictable-secret"), signer.Algorithm())
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, signer.Signature("hello"), want)
	one := mustSigner(t, key("predictable-secret"), signing.WithSalt("one")).Signature("hello")
	two := mustSigner(t, key("predictable-secret"), signing.WithSalt("two")).Signature("hello")
	if one == two {
		t.Error("signatures under two salts are equal")
	}
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_custom_algorithm
func TestCustomAlgorithm(t *testing.T) {
	signer := mustSigner(t, key("predictable-secret"), signing.WithAlgorithm("sha512"))
	djangotest.AssertEqual(t, signer.Signature("hello"),
		"Usf3uVQOZ9m6uPfVonKR-EBXjPe7bjMbp3_Fq8MfsptgkkM1ojidN0BxYaT5HAEN1"+
			"VzO9_jVu7R-VkqknHYNvw")
}

// Go: NewSigner rejects the algorithm, where Django's Signer.sign raises.
//
// Ported from Django: tests/signing/tests.py::TestSigner.test_invalid_algorithm
func TestInvalidAlgorithm(t *testing.T) {
	_, err := signing.NewSigner(key("predictable-secret"), signing.WithAlgorithm("whatever"))
	var invalid *signing.InvalidAlgorithmError
	djangotest.AssertEqual(t, errors.As(err, &invalid), true)
	djangotest.AssertEqual(t, err.Error(), "'whatever' is not an algorithm accepted by the hashlib module.")
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_sign_unsign
func TestSignUnsign(t *testing.T) {
	signer := mustSigner(t, key("predictable-secret"))
	for _, example := range []string{
		"q;wjmbk;wkmb",
		"3098247529087",
		"3098247:529:087:",
		"jkw osanteuh ,rcuh nthu aou oauh ,ud du",
		"’",
	} {
		signed := signer.Sign(example)
		if signed == example {
			t.Errorf("Sign(%q) returned the value", example)
		}
		got, err := signer.Unsign(signed)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, example)
	}
}

// No Go counterpart: tests/signing/tests.py::TestSigner.test_sign_unsign_non_string
// signs an int, a float, a bool and a date as their str(). Sign takes a
// string; a caller formats other values first.

// Ported from Django: tests/signing/tests.py::TestSigner.test_unsign_detects_tampering
func TestUnsignDetectsTampering(t *testing.T) {
	signer := mustSigner(t, key("predictable-secret"))
	value := "Another string"
	signed := signer.Sign(value)
	got, err := signer.Unsign(signed)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, value)
	for _, transform := range tamperings {
		_, err := signer.Unsign(transform(signed))
		djangotest.AssertEqual(t, errors.Is(err, signing.ErrBadSignature), true)
	}
}

// objects are the JSON values of the object signing tests, as encoding/json
// decodes them into an any.
var objects = []any{
	[]any{"a", "list"},
	"a string ’",
	map[string]any{"a": "dictionary"},
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_sign_unsign_object
func TestSignUnsignObject(t *testing.T) {
	signer := mustSigner(t, key("predictable-secret"))
	for _, obj := range objects {
		for _, compress := range []bool{false, true} {
			signed, err := signer.SignObject(obj, compress)
			djangotest.AssertEqual(t, err, nil)
			var got any
			djangotest.AssertEqual(t, signer.UnsignObject(signed, &got), nil)
			djangotest.AssertEqual(t, got, obj)
		}
	}
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_dumps_loads
func TestDumpsLoads(t *testing.T) {
	for _, obj := range objects {
		for _, compress := range []bool{false, true} {
			signed, err := signing.Dumps(obj, compress)
			djangotest.AssertEqual(t, err, nil)
			var got any
			djangotest.AssertEqual(t, signing.Loads(signed, &got), nil)
			djangotest.AssertEqual(t, got, obj)
		}
	}
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_decode_detects_tampering
func TestDecodeDetectsTampering(t *testing.T) {
	value := map[string]any{"foo": "bar", "baz": 1.0}
	encoded, err := signing.Dumps(value, false)
	djangotest.AssertEqual(t, err, nil)
	var got any
	djangotest.AssertEqual(t, signing.Loads(encoded, &got), nil)
	djangotest.AssertEqual(t, got, any(value))
	for _, transform := range tamperings {
		err := signing.Loads(transform(encoded), &got)
		djangotest.AssertEqual(t, errors.Is(err, signing.ErrBadSignature), true)
	}
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_works_with_non_ascii_keys
func TestWorksWithNonASCIIKeys(t *testing.T) {
	s := mustSigner(t, signing.WithKey([]byte{0xe7}))
	djangotest.AssertEqual(t, s.Sign("foo"), "foo:EE4qGC5MEKyQG5msxYA0sBohAxLC0BJf8uRhemh0BGU")
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_valid_sep
func TestValidSep(t *testing.T) {
	for _, sep := range []string{"/", "*sep*", ","} {
		signer := mustSigner(t, key("predictable-secret"), signing.WithSep(sep))
		djangotest.AssertEqual(t, signer.Sign("foo"), "foo"+sep+"jZQoX_FtSO70jX9HLRGg2A_2s4kdDBxz1QoO_OpEQb0")
	}
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_invalid_sep
func TestInvalidSep(t *testing.T) {
	for _, sep := range []string{"", "-", "abc"} {
		_, err := signing.NewSigner(signing.WithSep(sep))
		if err == nil {
			t.Fatalf("NewSigner accepted the separator %q", sep)
		}
		djangotest.AssertEqual(t, err.Error(),
			"Unsafe Signer separator: '"+sep+"' (cannot be empty or consist of only A-z0-9-_=)")
	}
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_verify_with_non_default_key
func TestVerifyWithNonDefaultKey(t *testing.T) {
	oldSigner := mustSigner(t, key("secret"))
	newSigner := mustSigner(t, key("newsecret"), signing.WithFallbackKeys([]byte("othersecret"), []byte("secret")))
	got, err := newSigner.Unsign(oldSigner.Sign("abc"))
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, "abc")
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_sign_unsign_multiple_keys
func TestSignUnsignMultipleKeys(t *testing.T) {
	signer := mustSigner(t, key("secret"), signing.WithFallbackKeys([]byte("oldsecret")))
	got, err := signer.Unsign(signer.Sign("abc"))
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, "abc")
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_sign_unsign_ignore_secret_key_fallbacks
func TestSignUnsignIgnoreSecretKeyFallbacks(t *testing.T) {
	overrideSettings(t, conf.Settings{SecretKey: "secret", SecretKeyFallbacks: []string{"oldsecret"}})
	signed := mustSigner(t, key("oldsecret")).Sign("abc")
	signer := mustSigner(t, signing.WithFallbackKeys())
	_, err := signer.Unsign(signed)
	djangotest.AssertEqual(t, errors.Is(err, signing.ErrBadSignature), true)
}

// Ported from Django: tests/signing/tests.py::TestSigner.test_default_keys_verification
func TestDefaultKeysVerification(t *testing.T) {
	overrideSettings(t, conf.Settings{SecretKey: "secret", SecretKeyFallbacks: []string{"oldsecret"}})
	signed := mustSigner(t, key("oldsecret")).Sign("abc")
	got, err := mustSigner(t).Unsign(signed)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, "abc")
}

// Go: WithNow sets the clock that Django's freeze_time replaces, and the
// maximum age is a time.Duration.
//
// Ported from Django: tests/signing/tests.py::TestTimestampSigner.test_timestamp_signer
func TestTimestampSigner(t *testing.T) {
	value := "hello"
	now := time.Unix(123456789, 0)
	signer, err := signing.NewTimestampSigner(key("predictable-key"), signing.WithNow(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	ts := signer.Sign(value)
	if ts == mustSigner(t, key("predictable-key")).Sign(value) {
		t.Error("the timestamp signer signed like the plain signer")
	}
	got, err := signer.Unsign(ts)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, value)

	now = time.Unix(123456800, 0)
	for _, maxAge := range []time.Duration{12 * time.Second, 11 * time.Second} {
		got, err := signer.UnsignMaxAge(ts, maxAge)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, value)
	}
	_, err = signer.UnsignMaxAge(ts, 10*time.Second)
	djangotest.AssertEqual(t, errors.Is(err, signing.ErrSignatureExpired), true)
	djangotest.AssertEqual(t, errors.Is(err, signing.ErrBadSignature), true)
	djangotest.AssertEqual(t, err.Error(), "Signature age 11 > 10 seconds")
}

// Ported from Django: tests/signing/tests.py::TestBase62.test_base62
func TestBase62(t *testing.T) {
	tests := []int64{-10_000_000_000, 10_000_000_000, 1620378259}
	for i := int64(-100); i < 100; i++ {
		tests = append(tests, i)
	}
	for _, i := range tests {
		got, err := signing.B62Decode(signing.B62Encode(i))
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, i)
	}
}
