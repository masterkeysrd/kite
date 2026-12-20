package blob

import "testing"

func TestParseMIME(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		essence    string
		normalized string
		wantErr    bool
	}{
		{name: "plain", raw: "text/plain", essence: "text/plain", normalized: "text/plain"},
		{name: "uppercase", raw: "Text/HTML", essence: "text/html", normalized: "text/html"},
		{
			name:       "parameters",
			raw:        "Text/Plain; Charset=UTF-8",
			essence:    "text/plain",
			normalized: "text/plain; charset=UTF-8",
		},
		{name: "structured suffix", raw: "application/ld+json", essence: "application/ld+json",
			normalized: "application/ld+json"},
		{name: "empty", raw: "", wantErr: true},
		{name: "no slash", raw: "text", wantErr: true},
		{name: "two slashes", raw: "text/plain/x", wantErr: true},
		{name: "empty subtype", raw: "text/", wantErr: true},
		{name: "empty type", raw: "/plain", wantErr: true},
		{name: "space in token", raw: "te xt/plain", wantErr: true},
		{name: "bad token char", raw: "text/pl(ain", wantErr: true},
		{name: "non ASCII", raw: "text/pläin", wantErr: true},
		{name: "control char", raw: "text/plain\n", wantErr: true},
		{name: "leading control", raw: "\ttext/plain", wantErr: true},
		{name: "DEL", raw: "text/plain\x7f", wantErr: true},
		{name: "trailing semicolon", raw: "text/plain;", essence: "text/plain",
			normalized: "text/plain"},
		{name: "parameter without value", raw: "text/plain; a", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			essence, normalized, err := ParseMIME(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseMIME(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}

			if essence != tt.essence || normalized != tt.normalized {
				t.Errorf("ParseMIME(%q) = %q, %q; want %q, %q",
					tt.raw, essence, normalized, tt.essence, tt.normalized)
			}
		})
	}
}

func TestNormalizeType(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "lowercase", raw: "text/plain", want: "text/plain"},
		{name: "uppercase", raw: "TEXT/Plain", want: "text/plain"},
		{name: "parameters", raw: "Text/Plain; Charset=UTF-8", want: "text/plain; charset=utf-8"},
		{name: "no slash is kept", raw: "Foo", want: "foo"},
		{name: "non ASCII", raw: "text/plaïn", want: ""},
		{name: "control char", raw: "text/plain\r\n", want: ""},
		{name: "tab", raw: "text/\tplain", want: ""},
		{name: "DEL", raw: "text/plain\x7f", want: ""},
		{name: "space allowed", raw: " Text ", want: " text "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeType(tt.raw); got != tt.want {
				t.Errorf("NormalizeType(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
