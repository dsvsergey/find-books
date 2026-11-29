package share

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"path"
	"strings"

	"findbooks/internal/i18n"
)

const style = `:root{color-scheme:light dark}` +
	`body{margin:0;padding:24px 16px;font:17px/1.45 system-ui,sans-serif;text-align:center;overflow-wrap:anywhere}` +
	`img{max-width:60%;max-height:45vh;border-radius:6px;box-shadow:0 1px 6px #0005}` +
	`h1{font-size:22px;line-height:1.25;margin:20px 0 4px}p{margin:0 0 8px;opacity:.75}` +
	`a{display:block;max-width:420px;margin:24px auto;padding:16px;border-radius:10px;background:#2360c8;color:#fff;font-size:19px;text-decoration:none}`

var csp = func() string {
	sum := sha256.Sum256([]byte(style))
	return "default-src 'none'; img-src 'self'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) +
		"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}()

var page = template.Must(template.New("").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>{{.Style}}</style>
</head>
<body>
{{if .Cover}}<img src="{{.Cover}}" alt="">
{{end}}<h1>{{.Title}}</h1>
{{if .Author}}<p>{{.Author}}</p>
{{end}}<a href="{{.File}}">{{.Download}} · {{.Size}}</a>
<p>{{.Hint}}</p>
</body>
</html>
`))

func (s *Share) writePage(w io.Writer) error {
	v := struct {
		Lang                                             i18n.Lang
		Title, Author, Cover, File, Download, Size, Hint string
		Style                                            template.CSS
	}{
		Lang: i18n.Current(), Title: s.b.Title, Author: s.b.Author,
		File: "/" + s.key + "/file/" + url.PathEscape(s.it.Name), Download: i18n.T(i18n.KeyPhoneDownload),
		Size: size(s.it.Size), Hint: i18n.T(i18n.KeyPhoneHint), Style: style,
	}
	if len(s.b.Cover) > 0 {
		v.Cover = "/" + s.key + "/cover"
	}
	return page.Execute(w, v)
}

func size(n int64) string {
	if n < 1e6 {
		return i18n.T(i18n.KeyPhoneKB, (n+999)/1000)
	}
	mb := strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1e6), ".0")
	if i18n.Current() == i18n.UK {
		mb = strings.Replace(mb, ".", ",", 1)
	}
	return i18n.T(i18n.KeyPhoneMB, mb)
}

func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".epub":
		return "application/epub+zip"
	case ".zip":
		return "application/zip"
	case ".pdf":
		return "application/pdf"
	}
	return "application/octet-stream"
}

// disposition names the download: for programs that know RFC 5987, and in
// ASCII for the rest.
func disposition(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' || strings.ContainsRune(`"\%`, r) {
			return '_'
		}
		return r
	}, name)
	var enc strings.Builder
	for _, c := range []byte(name) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~!$&+^`|#", c) >= 0 {
			enc.WriteByte(c)
		} else {
			fmt.Fprintf(&enc, "%%%02X", c)
		}
	}
	return `attachment; filename="` + ascii + `"; filename*=UTF-8''` + enc.String()
}
