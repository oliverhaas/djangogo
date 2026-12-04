package signing_test

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/signing"
)

// No Go counterpart: tests/utils_tests/test_crypto.py::TestUtilsCryptoMisc.test_constant_time_compare: djangogo compares with hmac.Equal and crypto/subtle of the standard library.
// No Go counterpart: tests/utils_tests/test_crypto.py::TestUtilsCryptoPBKDF2.test_public_vectors: the password hashers call crypto/pbkdf2 of the standard library.
// No Go counterpart: tests/utils_tests/test_crypto.py::TestUtilsCryptoPBKDF2.test_regression_vectors: the password hashers call crypto/pbkdf2 of the standard library.
// No Go counterpart: tests/utils_tests/test_crypto.py::TestUtilsCryptoPBKDF2.test_default_hmac_alg: crypto/pbkdf2.Key has no default digest.

// Ported from Django: tests/utils_tests/test_crypto.py::TestUtilsCryptoMisc.test_salted_hmac
// Go: SaltedHMAC takes the secret and the algorithm as arguments. Django's
// defaults are settings.SECRET_KEY, "django_tests_secret_key" in its test
// settings, and "sha1". Bytes and str arguments are the same Go string.
func TestUtilsSaltedHMAC(t *testing.T) {
	const djangoTestsSecret = "django_tests_secret_key"
	tests := []struct {
		secret, algorithm, digest string
	}{
		{djangoTestsSecret, "sha1", "b51a2e619c43b1ca4f91d15c57455521d71d61eb"},
		{"abcdefg", "sha1", "8bbee04ccddfa24772d1423a0ba43bd0c0e24b76"},
		// The block size of SHA-1 is 64 bytes.
		{strings.Repeat("x", 64), "sha1", "bd3749347b412b1b0a9ea65220e55767ac8e96b0"},
		{djangoTestsSecret, "sha256", "ee0bf789e4e009371a5372c90f73fcf17695a8439c9108b0480f14e347b3f9ec"},
		// The block size of BLAKE2b is 128 bytes.
		{strings.Repeat("x", 128), "blake2b", "fc6b9800a584d40732a07fa33fb69c35211269441823bca431a143853c32f" +
			"e836cf19ab881689528ede647dac412170cd5d3407b44c6d0f44630690c54" +
			"ad3d58"},
	}
	for _, tc := range tests {
		sum, err := signing.SaltedHMAC("salt", "value", []byte(tc.secret), tc.algorithm)
		if err != nil {
			t.Fatalf("SaltedHMAC(%s) = %v", tc.algorithm, err)
		}
		djangotest.AssertEqual(t, hex.EncodeToString(sum), tc.digest)
	}
}

// Ported from Django: tests/utils_tests/test_crypto.py::TestUtilsCryptoMisc.test_invalid_algorithm
func TestUtilsSaltedHMACInvalidAlgorithm(t *testing.T) {
	_, err := signing.SaltedHMAC("salt", "value", []byte(testSecret), "whatever")
	var invalid *signing.InvalidAlgorithmError
	djangotest.AssertEqual(t, errors.As(err, &invalid), true)
	djangotest.AssertEqual(t, err.Error(), "'whatever' is not an algorithm accepted by the hashlib module.")
}
