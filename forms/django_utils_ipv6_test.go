package forms

import "testing"

// checkCleanIPv6 checks cleanIPv6Address with Django's default maximum
// length.
func checkCleanIPv6(t *testing.T, unpackIPv4 bool, in, want string) {
	t.Helper()
	got, err := cleanIPv6Address(in, unpackIPv4, MaxIPv6AddressLength)
	if err != nil || got != want {
		t.Errorf("clean_ipv6_address(%q, unpack_ipv4=%v) = (%q, %v), want %q", in, unpackIPv4, got, err, want)
	}
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_cleans_plain_address
func TestUtilsIPv6CleansPlainAddress(t *testing.T) {
	checkCleanIPv6(t, false, "DEAD::0:BEEF", "dead::beef")
	checkCleanIPv6(t, false, "2001:000:a:0000:0:fe:fe:beef", "2001:0:a::fe:fe:beef")
	checkCleanIPv6(t, false, "2001::a:0000:0:fe:fe:beef", "2001:0:a::fe:fe:beef")
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_cleans_with_v4_mapping
func TestUtilsIPv6CleansWithV4Mapping(t *testing.T) {
	checkCleanIPv6(t, false, "::ffff:0a0a:0a0a", "::ffff:10.10.10.10")
	checkCleanIPv6(t, false, "::ffff:1234:1234", "::ffff:18.52.18.52")
	checkCleanIPv6(t, false, "::ffff:18.52.18.52", "::ffff:18.52.18.52")
	checkCleanIPv6(t, false, "::ffff:0.52.18.52", "::ffff:0.52.18.52")
	checkCleanIPv6(t, false, "::ffff:0.0.0.0", "::ffff:0.0.0.0")
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_unpacks_ipv4
func TestUtilsIPv6UnpacksIPv4(t *testing.T) {
	checkCleanIPv6(t, true, "::ffff:0a0a:0a0a", "10.10.10.10")
	checkCleanIPv6(t, true, "::ffff:1234:1234", "18.52.18.52")
	checkCleanIPv6(t, true, "::ffff:18.52.18.52", "18.52.18.52")
}

// TestUtilsIPv6AddressTooLongClean is the clean_ipv6_address half of Django's
// test_address_too_long, which validators.TestUtilsIPv6AddressTooLong cites.
// cleanIPv6Address has no error_message argument, so the error has Django's
// default message.
func TestUtilsIPv6AddressTooLongClean(t *testing.T) {
	for _, addr := range []string{
		"0000:0000:0000:0000:0000:ffff:192.168.100.228",
		"0000:0000:0000:0000:0000:ffff:192.168.100.228%123456",
		"fe80::223:6cff:fe8a:2e8a:1234:5678:00000",
	} {
		if len(addr) <= MaxIPv6AddressLength {
			t.Fatalf("len(%q) = %d, want more than %d", addr, len(addr), MaxIPv6AddressLength)
		}
		_, err := cleanIPv6Address(addr, false, MaxIPv6AddressLength)
		if err == nil || err.Error() != "This is not a valid IPv6 address." {
			t.Errorf("clean_ipv6_address(%q) error = %v, want This is not a valid IPv6 address.", addr, err)
		}
	}
}
