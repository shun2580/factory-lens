package timeutil

import "testing"

func TestUTC(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"},
		{"2026-01-01T09:00:00+09:00", "2026-01-01T00:00:00Z"},
		{"2026-01-01T00:00:00+00:00", "2026-01-01T00:00:00Z"},
		{"2025-12-31T23:30:00-02:00", "2026-01-01T01:30:00Z"},
	} {
		got, err := UTC(c.in)
		if err != nil || got != c.want {
			t.Errorf("UTC(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestTimesThatAreRefused(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"2026-01-01T00:00:00.5Z", "a time has no fraction of a second"},
		{"2026-01-01T00:00:00.000Z", "a time has no fraction of a second"},
		{"2026-01-01", "not a time in RFC 3339"},
		{"2026-01-01 00:00:00Z", "not a time in RFC 3339"},
		{"2026-01-01T00:00:00", "not a time in RFC 3339"},
		{"2026-02-30T00:00:00Z", "not a time in RFC 3339"},
		{"", "not a time in RFC 3339"},
	} {
		if _, err := UTC(c.in); err == nil || err.Error() != c.want {
			t.Errorf("UTC(%q) gave %v, want the error %q", c.in, err, c.want)
		}
	}
}

func TestJST(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"2026-01-01T00:00:00Z", "2026-01-01 09:00:00 +09:00"},
		{"2026-01-01T15:30:00Z", "2026-01-02 00:30:00 +09:00"}, // the date moves on
		{"2026-12-31T14:59:59Z", "2026-12-31 23:59:59 +09:00"},
		{"2026-07-01T00:00:00Z", "2026-07-01 09:00:00 +09:00"}, // Japan has no daylight saving time
	} {
		got, err := JST(c.in)
		if err != nil || got != c.want {
			t.Errorf("JST(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}
