package validators_test

import (
	"net/netip"
	"testing"

	"github.com/oliverhaas/djangogo/validators"
)

// isValidIPv6Address reports whether ValidateIPv6Address accepts v, Django's
// is_valid_ipv6_address.
func isValidIPv6Address(v any) bool { return validators.ValidateIPv6Address(v) == nil }

// checkIPv6Addresses checks isValidIPv6Address for each address.
func checkIPv6Addresses(t *testing.T, want bool, addrs ...any) {
	t.Helper()
	for _, addr := range addrs {
		if got := isValidIPv6Address(addr); got != want {
			t.Errorf("is_valid_ipv6_address(%#v) = %v, want %v", addr, got, want)
		}
	}
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_validates_correct_plain_address
func TestUtilsIPv6ValidatesCorrectPlainAddress(t *testing.T) {
	checkIPv6Addresses(t, true,
		"fe80::223:6cff:fe8a:2e8a",
		"2a02::223:6cff:fe8a:2e8a",
		"1::2:3:4:5:6:7",
		"::",
		"::a",
		"2::",
	)
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_validates_correct_with_v4mapping
func TestUtilsIPv6ValidatesCorrectWithV4Mapping(t *testing.T) {
	checkIPv6Addresses(t, true, "::ffff:254.42.16.14", "::ffff:0a0a:0a0a")
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_validates_correct_with_ipv6_instance
// Go: a netip.Addr takes the place of Python's IPv6Address.
func TestUtilsIPv6ValidatesCorrectWithIPv6Instance(t *testing.T) {
	checkIPv6Addresses(t, true,
		netip.MustParseAddr("::ffff:2.125.160.216"),
		netip.MustParseAddr("fe80::1"),
		netip.MustParseAddr("::"),
	)
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_validates_incorrect_plain_address
func TestUtilsIPv6ValidatesIncorrectPlainAddress(t *testing.T) {
	checkIPv6Addresses(t, false,
		"foo",
		"127.0.0.1",
		"12345::",
		"1::2:3::4",
		"1::zzz",
		"1::2:3:4:5:6:7:8",
		"1:2",
		"1:::2",
		"fe80::223: 6cff:fe8a:2e8a",
		"2a02::223:6cff :fe8a:2e8a",
	)
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_validates_incorrect_with_v4mapping
func TestUtilsIPv6ValidatesIncorrectWithV4Mapping(t *testing.T) {
	checkIPv6Addresses(t, false, "::ffff:999.42.16.14", "::ffff:zzzz:0a0a")
	// The ::1.2.3.4 format used to be valid but was deprecated in RFC 4291
	// section 2.5.5.1.
	checkIPv6Addresses(t, true, "::254.42.16.14", "::0a0a:0a0a")
	checkIPv6Addresses(t, false, "::999.42.16.14", "::zzzz:0a0a")
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_validates_incorrect_with_non_string
// Go: Python's Decimal("2.46") is left out; the other values are their Go
// counterparts, and an IPv4 netip.Addr is not an IPv6 address either.
func TestUtilsIPv6ValidatesIncorrectWithNonString(t *testing.T) {
	checkIPv6Addresses(t, false, nil, []any{}, map[string]any{}, [0]any{}, 192.168, 42,
		netip.Addr{}, netip.MustParseAddr("127.0.0.1"))
}

// Ported from Django: tests/utils_tests/test_ipv6.py::TestUtilsIPv6.test_address_too_long
// Go: the clean_ipv6_address half is TestUtilsIPv6AddressTooLongClean in the
// forms package, which holds cleanIPv6Address.
func TestUtilsIPv6AddressTooLong(t *testing.T) {
	checkIPv6Addresses(t, false,
		// An IPv4-mapped IPv6 address.
		"0000:0000:0000:0000:0000:ffff:192.168.100.228",
		// A scope or zone.
		"0000:0000:0000:0000:0000:ffff:192.168.100.228%123456",
		// MAX_IPV6_ADDRESS_LENGTH + 1.
		"fe80::223:6cff:fe8a:2e8a:1234:5678:00000",
	)
}
