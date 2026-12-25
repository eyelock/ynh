package vendor

import "testing"

// \u and \U in a TOML basic string take a Unicode scalar value. A surrogate, a
// value above U+10FFFF or one too wide for a rune is malformed, not replaced.
func TestReadTOMLStringUnicodeEscapeRange(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   string
		wantOK bool
	}{
		{name: "two-byte scalar", in: `"é"`, want: "é", wantOK: true},
		{name: "astral scalar", in: `"\U0001F600"`, want: "😀", wantOK: true},
		{name: "highest scalar", in: `"\U0010FFFF"`, want: "\U0010FFFF", wantOK: true},
		{name: "surrogate", in: `"\uD800"`},
		{name: "above U+10FFFF", in: `"\U00110000"`},
		{name: "wraps negative as int32", in: `"\U80000000"`},
		{name: "all bits set", in: `"\UFFFFFFFF"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, ok := readTOMLString(tt.in)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("readTOMLString(%s) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
