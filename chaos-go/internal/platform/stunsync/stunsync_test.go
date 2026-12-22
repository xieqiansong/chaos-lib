package stunsync

import "testing"

func TestSplitHostPort(t *testing.T) {
	cases := []struct {
		in, host, port string
	}{
		{"192.168.1.10:8080", "192.168.1.10", "8080"},
		{"example.com:443", "example.com", "443"},
		{"no-port", "no-port", ""},
		{"", "", ""},
		{"[::1]:9000", "::1", "9000"},
	}
	for _, tc := range cases {
		h, p := splitHostPort(tc.in)
		if h != tc.host || p != tc.port {
			t.Fatalf("splitHostPort(%q) = (%q,%q), want (%q,%q)", tc.in, h, p, tc.host, tc.port)
		}
	}
}
