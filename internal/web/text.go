package web

import "findbooks/internal/i18n"

// texts are the page's own texts by the id that app.js and index.html use.
var texts = map[string]i18n.Key{}

func pageText() map[string]string {
	out := make(map[string]string, len(texts))
	for id, k := range texts {
		out[id] = i18n.T(k)
	}
	return out
}
