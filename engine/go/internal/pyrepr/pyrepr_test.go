// SPDX-License-Identifier: Apache-2.0

package pyrepr

import "testing"

func TestString(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"plain", `'plain'`},
		{"it's", `"it's"`},
		{`both ' and "`, `'both \' and "'`},
		{"a\\b\nc\rd\te", `'a\\b\nc\rd\te'`},
		{"\x00\x1f\x7f\u0080", `'\x00\x1f\x7f\x80'`},
		{"\u0600\U000e0001", `'\u0600\U000e0001'`},
		{"café", `'café'`},
	}
	for _, tc := range cases {
		if got := String(tc.in); got != tc.want {
			t.Errorf("String(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
