package opf

import (
	"strings"
	"testing"
	"time"
)

func TestPlainText(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"html", `<div><p>А&nbsp;б</p><p>в<br/>г</p></div>`, "А б\n\nв\nг"},
		{"plain paragraphs", "Перший\nрядок\n\nДругий абзац", "Перший рядок\n\nДругий абзац"},
		{"bare symbols", "1 < 2 & 3", "1 < 2 & 3"},
		{"unknown tag kept", "x<y and z>w", "x<y and z>w"},
		{"inline", "<p>a <b>b</b> <i>c</i></p>", "a b c"},
		{"entities", "<p>&lt;tag&gt; &amp; &#1081;</p>", "<tag> & й"},
		{"script", "<p>a</p><script>var x = 1;</script><style>p{}</style><p>b</p>", "a\n\nb"},
		{"comment", "a<!-- hidden -->b", "ab"},
		{"unterminated tag", "a <p b", "a <p b"},
		{"empty", "  \n ", ""},
		{"list", "<ul><li>one</li><li>two</li></ul>", "one\n\ntwo"},
	} {
		if got := PlainText(c.in); got != c.want {
			t.Errorf("%s: PlainText(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestPlainTextRegressions(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"script with folding rune", "<script>" + strings.Repeat("Ⱥ", 20) + "</script>x", "x"},
		{"upper script", "a<SCRIPT>zz</Script>b", "ab"},
		{"literal b", "if a <b and c> d then", "if a <b and c> d then"},
		{"literal p", "a <p или q > r", "a <p или q > r"},
		{"unclosed script", "use <script> tag here", "use tag here"},
		{"unclosed style", "x <style> y", "x y"},
		{"unclosed comment", "a <!-- b", "a b"},
		{"head dropped", "<html><head><title>T</title></head><body><p>x</p></body></html>", "x"},
		{"unclosed head", "<head>t<p>x", "t\n\nx"},
		{"doctype", "<!DOCTYPE html><p>x</p>", "x"},
		{"office", "<p><o:p></o:p>a <q>b</q> <del>c</del></p>", "a b c"},
		{"attrs", `<p class="a b" id=x style='c>d'>t</p>`, "t"},
		{"self closing", "a<br />b<hr/>c", "a\nb\n\nc"},
		{"attr without value", "<input disabled> x", "<input disabled> x"},
		{"pi literal", "what <? 5 and c> d", "what <? 5 and c> d"},
		{"php literal", "Learn <?php and why. Para\n\nsecond $a->b end", "Learn <?php and why. Para\n\nsecond $a->b end"},
		{"malformed script close", "<script>a </script b keep this", "a </script b keep this"},
		{"malformed script close distant", "use <script> then </script and\n\nmore > end", "use then </script and\n\nmore > end"},
		{"malformed style close", "x <style> y </style z w", "x y </style z w"},
		{"malformed head close", "<head>t </head q r", "t </head q r"},
		{"script close with space", "a<script>x</script >b", "ab"},
		{"closing with attrs", "a </b c=d> e", "a </b c=d> e"},
	} {
		if got := PlainText(c.in); got != c.want {
			t.Errorf("%s: PlainText(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestPlainTextLinear(t *testing.T) {
	const mb = 1 << 20
	for name, unit := range map[string]string{
		"comment":       "<!--",
		"script":        "<script></script>",
		"open tag":      "<p ",
		"open script":   "<script>",
		"doctype":       "<!DOCTYPE ",
		"quoted attrs":  "<p a='",
		"close ws":      "<script></script" + strings.Repeat(" ", 1000),
		"open close ws": "<script></script" + strings.Repeat("\n", 1000),
	} {
		in := strings.Repeat(unit, mb/len(unit))
		start := time.Now()
		PlainText(in)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: %v for 1 MB", name, d)
		}
	}
}
