package web

import "findbooks/internal/i18n"

// texts are the page's own texts by the id that app.js and index.html use.
var texts = map[string]i18n.Key{
	"search":          i18n.KeyPageSearch,
	"sort":            i18n.KeyPageSort,
	"sortAuthor":      i18n.KeyPageSortAuthor,
	"sortTitle":       i18n.KeyPageSortTitle,
	"sortSeries":      i18n.KeyPageSortSeries,
	"sortYear":        i18n.KeyPageSortYear,
	"viewGrid":        i18n.KeyPageViewGrid,
	"viewTable":       i18n.KeyPageViewTable,
	"libraries":       i18n.KeyPageLibraries,
	"allBooks":        i18n.KeyPageAllBooks,
	"authors":         i18n.KeyPageAuthors,
	"series":          i18n.KeyPageSeries,
	"noAuthor":        i18n.KeyPageNoAuthor,
	"filterNames":     i18n.KeyPageFilterNames,
	"clearFilter":     i18n.KeyPageClearFilter,
	"books":           i18n.KeyPageBooks,
	"book":            i18n.KeyPageBook,
	"colTitle":        i18n.KeyPageColTitle,
	"colAuthor":       i18n.KeyPageColAuthor,
	"colSeries":       i18n.KeyPageColSeries,
	"colYear":         i18n.KeyPageColYear,
	"colFormats":      i18n.KeyPageColFormats,
	"formats":         i18n.KeyPageFormats,
	"open":            i18n.KeyPageOpen,
	"reveal":          i18n.KeyPageReveal,
	"offline":         i18n.KeyPageOffline,
	"noAnnotation":    i18n.KeyPageNoAnnotation,
	"works":           i18n.KeyPageWorks,
	"pickBook":        i18n.KeyPagePickBook,
	"emptyIndex":      i18n.KeyPageEmptyIndex,
	"nothing":         i18n.KeyPageNothing,
	"stopped":         i18n.KeyPageStopped,
	"add":             i18n.KeyPageAdd,
	"rescan":          i18n.KeyPageRescan,
	"chooseFiles":     i18n.KeyPageChooseFiles,
	"toFolder":        i18n.KeyPageToFolder,
	"changeFolder":    i18n.KeyPageChangeFolder,
	"close":           i18n.KeyPageClose,
	"cancel":          i18n.KeyPageCancel,
	"downloads":       i18n.KeyPageDownloads,
	"downloadsHidden": i18n.KeyPageDownloadsHidden,
	"downloadsEmpty":  i18n.KeyPageDownloadsEmpty,
	"checking":        i18n.KeyPageChecking,
	"selectNew":       i18n.KeyPageSelectNew,
	"addSelected":     i18n.KeyPageAddSelected,
	"copyMark":        i18n.KeyPageCopyMark,
	"uploading":       i18n.KeyPageUploading,
	"addingJob":       i18n.KeyPageAddingJob,
	"scanningJob":     i18n.KeyPageScanningJob,
	"jobWaiting":      i18n.KeyPageJobWaiting,
	"sumAdded":        i18n.KeyPageSumAdded,
	"sumSkipped":      i18n.KeyPageSumSkipped,
	"sumError":        i18n.KeyPageSumError,
	"sumBroken":       i18n.KeyPageSumBroken,
	"sumCopy":         i18n.KeyPageSumCopy,
	"scanDone":        i18n.KeyPageScanDone,
	"noFolders":       i18n.KeyPageNoFolders,
	"fileTooBig":      i18n.KeyPageFileTooBig,
	"unreachable":     i18n.KeyPageUnreachable,
	"justAdded":       i18n.KeyPageJustAdded,
	"dropHere":        i18n.KeyPageDropHere,
	"staleLibrary":    i18n.KeyPageStaleLibrary,
	"reread":          i18n.KeyPageReread,
}

func pageText() map[string]string {
	out := make(map[string]string, len(texts))
	for id, k := range texts {
		out[id] = i18n.T(k)
	}
	return out
}
