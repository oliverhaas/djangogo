package scaffold_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/scaffold"
)

// Ported from Django: tests/user_commands/tests.py::UtilsTests.test_get_random_secret_key
// Go: SecretKey is Django's get_random_secret_key with the prefix
// "django-insecure-" that startproject writes in front of the key.
func TestGetRandomSecretKey(t *testing.T) {
	key, err := scaffold.SecretKey()
	if err != nil {
		t.Fatalf("SecretKey: %v", err)
	}
	key, ok := strings.CutPrefix(key, "django-insecure-")
	if !ok {
		t.Fatalf("SecretKey() = %q, want the prefix django-insecure-", key)
	}
	if len(key) != 50 {
		t.Errorf("len(key) = %d, want 50", len(key))
	}
	for _, char := range key {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789!@#$%^&*(-_=+)", char) {
			t.Errorf("key %q has the character %q", key, char)
		}
	}
}
