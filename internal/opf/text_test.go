package opf

import "testing"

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
