# findbooks

English | [Українська](README.uk.md)

Find works in e-book libraries — including inside collections, almanacs and anthologies.

## Install

```bash
go build -o findbooks ./cmd/findbooks
```

## Usage

```bash
findbooks add '/Volumes/dsvDev/Library/Soviet Sci-Fi'   # register and index
findbooks                                               # interactive search and library management
findbooks web                                           # browse the library in the browser
findbooks search чужие дети                             # search from the command line ("Other People's Children")
findbooks search --author pidorenko --json
findbooks update --all                                  # re-index changed files
findbooks list
findbooks remove 'Soviet Sci-Fi'
```

The index lives at `~/.local/share/findbooks/index.db` (`volumes.json` and `config.json` live alongside it; use `--db <file>` for a different index). Search still works when the library's disk is not mounted: such results are marked `○`.

## Language

The interface is English by default. Ukrainian can be selected:

- permanently: `findbooks config lang uk` (back to English — `findbooks config lang en`);
- for one run: `findbooks --lang uk …` or the `FINDBOOKS_LANG=uk` environment variable;
- in the TUI: `ctrl+g` toggles EN ↔ UK and remembers the choice.

Precedence: `--lang` > `FINDBOOKS_LANG` > saved setting > English.

In the TUI: `enter` — open, `ctrl+r` — preview the work's text (FB2, TXT), `ctrl+l` — libraries, `ctrl+o` — show in Finder, `ctrl+y` — copy path, `tab` — search by author, `ctrl+g` — language, `↑`/`↓` — select, `esc` — quit.

The preview opens a collection right at the found work; `↑`/`↓`, `pgup`/`pgdn`/`space`, `home`/`end` scroll, `enter` opens the book in an app, `esc` returns to the results. The library's disk must be mounted.

### Libraries in the TUI

If the index is empty, `findbooks` opens the "Libraries" screen; `ctrl+l` leads to it from search.

- `a` — pick a folder in the Finder dialog and index it (progress is shown on screen, `esc` cancels);
- `u` — update the selected library;
- `d` — remove a library from the index (files are not touched; confirm with `y`);
- `esc` — back to search (quits if the index is empty).

The keys also work on a Ukrainian keyboard layout (`ф`, `г`, `в`, `н`).

FB2 (and `.fb2.zip`) files are indexed along with the table of contents of collections, plus annotation, series, genres, language and a cover thumbnail. EPUB gives title, authors, the same metadata and cover, but is not split into works. Calibre folders (`metadata.opf`, `cover.jpg` next to a book) supply the same data for any format, including MOBI, DJVU and PDF; `cover.jpg` counts only next to `metadata.opf`, and only when all book files in the folder share one name. Other files (DOC, DOCX, RTF, TXT, and MOBI/DJVU/PDF outside Calibre) are indexed by file name and folder.

### The library in the browser

`findbooks web` opens a page with the covers of your books, search (also inside collections) and, for the chosen book, its annotation, formats and contents. "Open" and "Show in Finder" work while the library's disk is mounted (macOS); everything else is visible without it. The page is reachable only from this computer and only by the printed address, which holds a random key, new for every run; it works until `ctrl+c`. `--port N` fixes the port, `--no-open` does not start the browser.

At start the page updates the libraries on mounted disks in the background: new, changed and deleted files show up by themselves (`--no-scan` turns this off, `⟳` repeats it). A library indexed by an older findbooks is read anew only when you ask for it.

**Adding books.** Drop files on the page, or press "+ Add" to choose files or to pick from what is in Downloads ("Select all new" takes e-books only, never PDF and office documents). A book is copied to the main folder as `Author/Title.fb2`; the original stays, and an existing file is never replaced. The main folder is `~/Книги` until you change it; it may not be a Calibre folder. Exact copies of indexed books are skipped, likely ones are marked. A `.zip` with one book inside is unpacked. Up to 500 MB per file.

**To the phone.** "Send to phone" shows a QR code: a phone in the same Wi-Fi network scans it, sees a page with this book and downloads it. FB2 is packed into `.fb2.zip`, because Android does not know the `.fb2` type (a checkbox in the window turns this off). Only that one book is visible, at a random address, while the window is open and for 10 minutes at most; the rest of findbooks cannot be reached from the network. The transfer is not encrypted, so someone in the same network could intercept that book. "Copy file" puts the book on the clipboard, to paste (⌘V) into a Telegram or Viber chat (macOS); for books that are not packed the disk must stay connected when pasting too.

Keys: `/` — search, arrows — select, `enter` — open, `esc` — close the adding box, clear the search or filters.

### Upgrading

The index upgrades itself the first time a new version opens it (schema 1 → 2). Metadata appears only for books that are re-read, so run `findbooks update --all` once with the library disks mounted. The index grows because it now stores cover thumbnails (up to 300×450 JPEG). Close running findbooks windows before upgrading. An index upgraded to schema 2 can no longer be opened by older versions: they advise deleting it — do not delete it, update findbooks instead. Keep a copy of `index.db` if you may go back.
