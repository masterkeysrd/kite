package htmlsanitize_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/htmlsanitize"
)

func TestSanitizeString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "plain text", input: "hello & bye", want: "hello & bye"},
		{name: "stray less-than", input: "1 < 2", want: "1 &lt; 2"},
		{
			name:  "safe markup",
			input: "<b>a</b><i>b</i><strong>c</strong><em>d</em><br><div>e</div>",
			want:  "<b>a</b><i>b</i><strong>c</strong><em>d</em><br><div>e</div>",
		},
		{
			name:  "uppercase tags",
			input: "<B>a</B><DIV>b</DIV>",
			want:  "<b>a</b><div>b</div>",
		},
		{
			name:  "link",
			input: `<a href="https://example.com">x</a>`,
			want:  `<a href="https://example.com">x</a>`,
		},
		{
			name:  "table",
			input: `<table><tr><td colspan="2">x</td></tr></table>`,
			want:  `<table><tr><td colspan="2">x</td></tr></table>`,
		},
		{
			name:  "safe style",
			input: `<span style="font-weight:700;font-style:italic">x</span>`,
			want:  `<span style="font-weight:700;font-style:italic">x</span>`,
		},
		{
			name:  "image",
			input: `<img src="https://example.com/a.png" alt="a" onerror="x()">`,
			want:  `<img src="https://example.com/a.png" alt="a">`,
		},
		{
			name:  "raster data image",
			input: `<img src="data:image/png;base64,AAAA">`,
			want:  `<img src="data:image/png;base64,AAAA">`,
		},
		{name: "svg data image", input: `<img src="data:image/svg+xml,<svg/>">`, want: "<img>"},
		{name: "script", input: "a<script>alert(1)</script>b", want: "ab"},
		{name: "script upper", input: "a<SCRIPT >alert(1)</SCRIPT>b", want: "ab"},
		{name: "unterminated script", input: "a<script>alert(1)", want: "a"},
		{name: "nested script tricks", input: "<scr<script>ipt>alert(1)", want: "ipt>alert(1)"},
		{name: "style element", input: "<style>p{}</style>x", want: "x"},
		{name: "iframe", input: `<iframe src="https://evil"></iframe>x`, want: "x"},
		{name: "object", input: "<object data=x>fallback</object>y", want: "y"},
		{name: "embed", input: `<embed src="x">y`, want: "y"},
		{name: "svg", input: "<svg onload=alert(1)><circle/></svg>z", want: "z"},
		{name: "form tags dropped", input: `<form action="x">a</form>`, want: "a"},
		{name: "hidden input", input: `a<input type="hidden" name="x">b`, want: "ab"},
		{name: "meta and base", input: `<meta http-equiv="refresh"><base href="x">a`, want: "a"},
		{name: "head", input: "<head><title>t</title></head>a", want: "a"},
		{name: "comment", input: "a<!-- <b>x</b> -->b", want: "ab"},
		{name: "unterminated comment", input: "a<!-- b", want: "a"},
		{name: "doctype and pi", input: "<!DOCTYPE html><?xml x?>a", want: "a"},
		{name: "cdata", input: "<![CDATA[x]]>a", want: "a"},
		{name: "onload", input: `<div onload="x()">a</div>`, want: "<div>a</div>"},
		{
			name:  "mixed case handler",
			input: `<div ONERROR=x() OnClick='y'>a</div>`,
			want:  "<div>a</div>",
		},
		{name: "unknown attr", input: `<div data-x="1" id="a">a</div>`, want: "<div>a</div>"},
		{name: "javascript href", input: `<a href="javascript:alert(1)">x</a>`, want: "<a>x</a>"},
		{name: "mixed case scheme", input: `<a href="JaVaScRiPt:x">x</a>`, want: "<a>x</a>"},
		{name: "entity scheme", input: `<a href="&#106;avascript:x">x</a>`, want: "<a>x</a>"},
		{name: "hex entity tab", input: `<a href="java&#x09;script:x">x</a>`, want: "<a>x</a>"},
		{name: "leading space scheme", input: `<a href="  javascript:x">x</a>`, want: "<a>x</a>"},
		{name: "vbscript", input: `<a href='vbscript:x'>x</a>`, want: "<a>x</a>"},
		{name: "data html", input: `<a href=data:text/html,x>x</a>`, want: "<a>x</a>"},
		{
			name:  "relative and fragment",
			input: `<a href="#top">x</a><a href="/a?b:c">y</a>`,
			want:  `<a href="#top">x</a><a href="/a?b:c">y</a>`,
		},
		{
			name:  "mailto",
			input: `<a href="mailto:a@b.c">x</a>`,
			want:  `<a href="mailto:a@b.c">x</a>`,
		},
		{
			name:  "srcdoc and formaction",
			input: `<div srcdoc="x" formaction="y">a</div>`,
			want:  "<div>a</div>",
		},
		{
			name:  "style url",
			input: `<span style="background:url(https://evil/t.png);color:red">x</span>`,
			want:  `<span style="color:red">x</span>`,
		},
		{
			name:  "style only url",
			input: `<span style="background:url(x)">x</span>`,
			want:  "<span>x</span>",
		},
		{
			name:  "style expression",
			input: `<div style="width:expression(alert(1))">x</div>`,
			want:  "<div>x</div>",
		},
		{
			name:  "style comment split",
			input: `<div style="background:ur/**/l(x)">x</div>`,
			want:  "<div>x</div>",
		},
		{
			name:  "style escape",
			input: `<div style="background:u\72l(x)">x</div>`,
			want:  "<div>x</div>",
		},
		{name: "style import", input: `<div style="@import 'x'">x</div>`, want: "<div>x</div>"},
		{
			name:  "style binding",
			input: `<div style="-moz-binding:x;color:red">x</div>`,
			want:  `<div style="color:red">x</div>`,
		},
		{
			name:  "style behavior",
			input: `<div style="behavior:url(x)">x</div>`,
			want:  "<div>x</div>",
		},
		{name: "unterminated tag", input: "a<div class=", want: "a"},
		{name: "unterminated quote", input: `a<a href="x`, want: "a"},
		{
			name:  "duplicate attr",
			input: `<a href="/a" href="javascript:x">x</a>`,
			want:  `<a href="/a">x</a>`,
		},
		{name: "value escaped", input: `<a href='/a"b'>x</a>`, want: `<a href="/a&#34;b">x</a>`},
		{name: "end tag of unknown", input: "a</foo>b", want: "ab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := htmlsanitize.SanitizeString(tt.input); got != tt.want {
				t.Errorf("SanitizeString(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestSanitizeBytes(t *testing.T) {
	got := htmlsanitize.Sanitize([]byte("<b>x</b><script>y</script>"))
	if want := "<b>x</b>"; string(got) != want {
		t.Errorf("Sanitize() = %q, want %q", got, want)
	}
}

func TestSanitizeIsIdempotent(t *testing.T) {
	inputs := []string{
		`<b onclick="x">a</b><script>b</script>`,
		`<a href="&#106;avascript:x">y</a>1 < 2`,
		`<span style="color:red;background:url(x)">z</span>`,
	}

	for _, input := range inputs {
		once := htmlsanitize.SanitizeString(input)
		if twice := htmlsanitize.SanitizeString(once); twice != once {
			t.Errorf("second pass changed %q to %q", once, twice)
		}
	}
}

func BenchmarkSanitize(b *testing.B) {
	input := []byte(`<div><b onclick="x">a</b><a href="https://e.com">l</a>` +
		`<span style="color:red">s</span><script>x</script></div>`)

	b.ReportAllocs()

	for range b.N {
		htmlsanitize.Sanitize(input)
	}
}
