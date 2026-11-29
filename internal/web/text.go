package web

import "findbooks/internal/i18n"

// texts are the page's own texts by the id that app.js and index.html use.
var texts = map[string]i18n.Key{
	"search":       i18n.KeyPageSearch,
	"sort":         i18n.KeyPageSort,
	"sortAuthor":   i18n.KeyPageSortAuthor,
	"sortTitle":    i18n.KeyPageSortTitle,
	"sortSeries":   i18n.KeyPageSortSeries,
	"sortYear":     i18n.KeyPageSortYear,
	"viewGrid":     i18n.KeyPageViewGrid,
	"viewTable":    i18n.KeyPageViewTable,
	"libraries":    i18n.KeyPageLibraries,
	"allBooks":     i18n.KeyPageAllBooks,
	"authors":      i18n.KeyPageAuthors,
	"series":       i18n.KeyPageSeries,
	"noAuthor":     i18n.KeyPageNoAuthor,
	"filterNames":  i18n.KeyPageFilterNames,
	"clearFilter":  i18n.KeyPageClearFilter,
	"books":        i18n.KeyPageBooks,
	"book":         i18n.KeyPageBook,
	"colTitle":     i18n.KeyPageColTitle,
	"colAuthor":    i18n.KeyPageColAuthor,
	"colSeries":    i18n.KeyPageColSeries,
	"colYear":      i18n.KeyPageColYear,
	"colFormats":   i18n.KeyPageColFormats,
	"formats":      i18n.KeyPageFormats,
	"open":         i18n.KeyPageOpen,
	"reveal":       i18n.KeyPageReveal,
	"offline":      i18n.KeyPageOffline,
	"noAnnotation": i18n.KeyPageNoAnnotation,
	"works":        i18n.KeyPageWorks,
	"pickBook":     i18n.KeyPagePickBook,
	"emptyIndex":   i18n.KeyPageEmptyIndex,
	"nothing":      i18n.KeyPageNothing,
	"stopped":      i18n.KeyPageStopped,
}

func pageText() map[string]string {
	out := make(map[string]string, len(texts))
	for id, k := range texts {
		out[id] = i18n.T(k)
	}
	return out
}
