# Browser Library Implementation Plan (step 2a)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `findbooks web` відкриває локальну сторінку з сіткою обкладинок, пошуком і панеллю книги з анотацією.

**Architecture:** `index` віддає плоский список файлів; новий `catalog` складає з них записи (формати, автори, жанри, ключі, версії). Новий `web` — HTTP-сервер на `127.0.0.1` із захистом і JSON API та вбудованою сторінкою на чистому JS, де логіка (`logic.js`) відокремлена від малювання (`app.js`). `cli` додає команду.

**Tech Stack:** Go 1.27 (`net/http`, `embed`, `crypto/rand`), modernc.org/sqlite, чистий JS (ES modules), `node --test` для тестів логіки.

**Spec:** `docs/superpowers/specs/2026-11-29-findbooks-web-library-design.md`

## Global Constraints

- Без нових залежностей, без cgo, без Node у збиранні. `CGO_ENABLED=0` для linux і windows компілюється.
- Індекс після відкриття лише читається; `books.id` не потрапляє у відповіді API.
- Слухати лише `127.0.0.1`; `Host` лише `127.0.0.1:<port>` або `localhost:<port>`; усе без cookie — 403; дії — лише `POST` з `Origin`, що дорівнює `http://` + `Host`, і приймають лише ключ файлу.
- CSP `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` — на кожній відповіді.
- У JS заборонено `innerHTML`, `outerHTML`, `insertAdjacentHTML`, `document.write`, `eval`, інлайнові обробники й атрибут `style` у розмітці.
- Тексти сторінки — з `i18n`, в обох каталогах; `TestCatalogComplete` зелений. Поведінка й вивід CLI та TUI не змінюються, крім нової команди.
- Тести й приймання ніколи не відкривають `~/.local/share/findbooks`, теку Calibre чи `/Volumes` на запис; програма запускається лише з `HOME=<scratch>` і `--db <копія>`.
- Коміт закінчується рядком `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Адреса з ключем, відкрита за посиланням з іншого сайту чи месенджера** (cookie `Strict` не піде за редиректом): сторінка все одно відкривається. Task 3 `TestKeyPageThenCookie`.
2. **Два `findbooks web` одночасно** на різних портах: cookie не перетирають одна одну. Task 3 `TestCookieNamePerPort`.
3. **Назви з лапками, `<`, `#`, `%`, емодзі та NFD** у шляху й пошуку: ключ, обкладинка й адреса після `#` працюють. Task 2 `TestKeyRoundTrip`, Task 5 `hash round trip`.
4. **`update` переписав книгу, поки сторінка відкрита:** ключ знаходить нову версію, стара обкладинка не застрягає в кеші. Task 4 `TestCoverVersions`.
5. **Символьне посилання, що виводить за межі бібліотеки:** не відкривається. Task 4 `TestActionsStayInLibrary`.

## Структура файлів

```
internal/index/list.go, list_test.go     BookFile, BookFiles, BookFileByPath, Works
internal/index/search.go                 Query.All, Hit.LibraryID
internal/rank/rank.go, rank_test.go      перенесено з tui/rank.go
internal/catalog/{key,catalog,genres}.go записи, ключі, назви жанрів
internal/web/server.go, security.go      життєвий цикл, захист
internal/web/api.go, actions.go, text.go API, дії, тексти сторінки
internal/web/static/{index.html,style.css,logic.js,app.js}, embed.go
internal/web/jstest/logic.test.mjs       тести логіки
internal/cli/web.go                      команда
```

---

### Task 1: Дані для списку й спільне ранжування

**Files:** Create `internal/index/list.go`, `list_test.go`, `internal/rank/rank.go`, `rank_test.go`; Modify `internal/index/search.go`, `search_test.go`, `internal/tui/model.go`; Delete `internal/tui/rank.go`

**Interfaces — Produces:**
```go
package index
type BookFile struct {
	ID, LibraryID, Size, MTime int64
	RelPath, Format, Title, Authors, Year, Series, SeriesNum, Genres, Sidecar string
	IsCollection, HasCover, HasAnnotation bool
}
func (s *Store) BookFiles() ([]BookFile, error)                                     // без читання covers.data й annotation
func (s *Store) BookFileByPath(libraryID int64, relPath string) (BookFile, error)   // ErrBookNotFound
func (s *Store) Works(bookID int64) ([]WorkRecord, error)                           // за ord
// Query += All bool (без обмеження кількості); Hit += LibraryID int64
package rank
func Hits(query string, hits []index.Hit) []index.Hit // тіло нинішньої tui.rank
```

- [ ] **Step 1: Тести.** `TestBookFiles`: дві бібліотеки, книга з обкладинкою й анотацією та без них — усі поля й прапорці; `TestBookFileByPath` і невідомий шлях; `TestWorksOrder`; `TestSearchAll`: 60 творів з одним словом — `Limit: 0` дає 50, `All` дає 60; `LibraryID` заповнено. Тест ранжування перенести або додати: точніша назва йде першою, відкинуті кандидати зберігають порядок.
- [ ] **Step 2:** `go test ./internal/index ./internal/rank` — FAIL.
- [ ] **Step 3:** Реалізувати; `HasAnnotation` — `annotation <> ''`, `HasCover` — `EXISTS`. TUI викликає `rank.Hits`.
- [ ] **Step 4:** `go test -race ./internal/index ./internal/rank ./internal/tui ./internal/cli` — PASS.
- [ ] **Step 5: Commit** `feat(index): book file list; share result ranking`

### Task 2: Каталог записів

**Files:** Create `internal/catalog/{key,catalog,genres}.go` і тести

**Interfaces — Consumes:** `index.BookFile`, `index.Hit`. **Produces:**
```go
type Key string                                      // base64url без доповнення від "<libID>\x00<relPath>"
func MakeKey(libraryID int64, relPath string) Key
func (k Key) Split() (libraryID int64, relPath string, ok bool)
func Version(f index.BookFile) string                // 16 hex sha256 від size, mtime, sidecar
type File struct { Key Key; Format, Version string }
type Entry struct {
	Key Key; LibraryID int64; Version string           // відбиток версій усіх файлів
	Title, Year, Series, SeriesNum string
	Authors, Genres []string
	Collection bool; Cover *File                       // файл, чия обкладинка показана; nil — немає
	Files []File                                       // порядок fb2, epub, mobi, решта за абеткою
	AnnotationFrom Key                                 // "" — немає
}
func Build(files []index.BookFile) []Entry
func EntryOf(files []index.BookFile, k Key) (Entry, bool) // запис, що містить файл
func Fold(s string) string                                // NFC, обрізання, нижній регістр — порівняння авторів
func SplitAuthors(s string) []string
func GenreName(code string, lang i18n.Lang) string        // невідоме — як є
```

- [ ] **Step 1: Тести.** `TestKeyRoundTrip`: шляхи з `"`, `<`, `#`, `%`, пробілами, емодзі, NFD, `..`; биті ключі → `ok == false`. `TestBuildGroups`: fb2+epub+mobi з непорожнім sidecar, назви NFC/NFD — один запис, порядок форматів, дані від fb2, обкладинка й анотація від наступного, якщо у fb2 їх немає; той самий набір без sidecar — окремі записи; різні бібліотеки й теки не зливаються; `.fb2.zip` має ту саму назву, що `.fb2`. `TestVersionChanges`: зміна size, mtime, sidecar кожного файлу міняє версію запису. `TestSplitAuthors`: порядок, порожні відкинуто, повтори без урахування регістру відкинуто. `TestEntryOf` за ключем кожного з форматів. `TestGenreNames`: `sf_action` в обох мовах, `popadancy`, невідомий код.
- [ ] **Step 2:** `go test ./internal/catalog` — FAIL.
- [ ] **Step 3:** Реалізувати. Словник жанрів — коди зі списку нижче, EN і UK: `sf sf_action sf_fantasy sf_space sf_social sf_heroic sf_humor child_sf network_literature prose_classic sf_history nonf_publicism popadancy popadanec adventure sf_cyberpunk sf_etc sf_detective prose_contemporary fantasy_fight prose_rus_classic sf_epic sf_horror foreign_sf child_adv sf_litrpg litrpg humor_prose humor det_action adv_history sci_history prose_history sf_fantasy_city city_fantasy detective prose_su_classics child_prose dramaturgy science nonf_biography foreign_fantasy fantasy_action nonf_criticism fantasy romance_sf love_sf child_tale adv_geo thriller sf_realrpg realrpg children sf_technofantasy child_det poetry novel det_crime child_education adv_maritime other boyar_anime det_history sci_tech sci_politics humor_verse sf_mystic sci_phys det_espionage adv_animal sf_postapocalyptic religion_esoterics prose_military humor_fantasy det_classic sci_math ref_ref ref_encyc prose nonfiction historical_fantasy fanfiction antique sci_popular sci_philosophy samizdat`.
- [ ] **Step 4:** `go test -race ./internal/catalog` — PASS.
- [ ] **Step 5: Commit** `feat(catalog): entries with formats, keys and versions`

### Task 3: Сервер і захист

**Files:** Create `internal/web/{server,security}.go`, `embed.go`, `static/index.html` (заготовка), тести

**Interfaces — Produces:**
```go
type Deps struct {
	Store  *index.Store
	Root   func(volumeID, rootRel string) (string, bool) // library.Root
	Open, Reveal func(path string) error                 // platform.Open, platform.Reveal
}
func New(d Deps) (*Server, error)                      // генерує ключ 256 біт
func (s *Server) Listen(port int) (url string, err error) // 127.0.0.1; 0 — випадковий; url з ?key=
func (s *Server) Serve(ctx context.Context) error      // до скасування ctx, потім Shutdown ≤ 2 с; nil
```
`Server` має внутрішній `http.Handler` для тестів.

- [ ] **Step 1: Тести.** `TestKeyPageThenCookie`: `/?key=<правильний>` → 200, HTML з `<meta http-equiv="refresh" content="0;url=/">`, `Set-Cookie` `HttpOnly; SameSite=Strict; Path=/`, `Cache-Control: no-store`; далі `/` з cookie → 200; хибний ключ → 403 без cookie. `TestForbiddenWithoutCookie` для `/`, статики, кожного шляху API. `TestHostCheck`: чужий хост, чужий порт, порожній — 403; `localhost:<port>` — 200. `TestCookieNamePerPort`. `TestHeaders` — усі заголовки з Global Constraints і на 403/404. `TestMethods`: `POST /` → 405. `TestListenLoopback`: адреса слухача 127.0.0.1; зайнятий порт — помилка. `TestServeStops`: скасування ctx завершує ≤3 с, зокрема коли триває запит.
- [ ] **Step 2:** `go test ./internal/web` — FAIL.
- [ ] **Step 3:** Реалізувати. Порівняння ключа й cookie — `subtle.ConstantTimeCompare`; cookie `findbooks_<port>` з окремим випадковим значенням; `ReadHeaderTimeout` 5 с; тіло POST ≤ 64 КБ.
- [ ] **Step 4:** `go test -race ./internal/web` — PASS.
- [ ] **Step 5: Commit** `feat(web): local server with key, cookie and host checks`

### Task 4: API

**Files:** Create `internal/web/{api,actions,text}.go`, тести; Modify `internal/i18n/*`

**Interfaces — Produces (JSON, імена полів точно такі):**
```
GET  /api/list      → {lang, text:{<id>:<рядок>}, libraries:[{id,name,volume,online,count}], entries:[
                       {key,lib,ver,title,authors,series,num,year,genres,collection,cover:{key,ver}|null,files:[{key,format,ver}]}]}
GET  /api/libraries → {libraries:[…]}
GET  /api/book?key= → {key,ver,annotation,works:[{title,author}]}         404 {error}
GET  /api/cover?key=&v= → зображення; v збігається — "private, max-age=31536000, immutable", інакше no-store; немає — 404
GET  /api/search?q=&lib=&author=&series= → {results:[{key,works:[{ord,title}]}]}
POST /api/open, /api/reveal  {"key":…} → {} або {error}: 404 немає в індексі/файлу, 409 диск не підключено, 500 збій, 501 не підтримується
```
`works` непорожні лише для збірок. `genres` уже перекладені. `count` — записів. Порядок `entries` довільний.

- [ ] **Step 1: Тести.** Для кожного шляху форма відповіді; `TestListHasNoIDs` (немає `id` книги, немає `annotation`); `TestSearchCollapses`: два твори однієї збірки — один результат із двома `works`, порядок найкращого збігу; `TestSearchFiltersBeforeCut`: 1200 творів зі спільним словом, один за автором X останній за bm25 — фільтр `author` його знаходить; порожній `q` → порожньо; ворожий `q` (`"`, `*`, `AND (`) не помилка; `TestCoverVersions`: після `WriteBatch` з новим mtime і обкладинкою старий `v` дає `no-store` і нові дані, новий — `immutable`; `TestActionsByKey`: відкриває саме вибраний формат; невідомий, битий ключ і ключ із `..` — 404, `Open` не викликано; без `Origin`, з чужим `Origin`, `GET` — відмова; `TestActionsStayInLibrary`: символьне посилання назовні — 404; `TestActionsOffline`; `TestErrorsHideRoots`: тексти помилок не містять кореня бібліотеки; `TestNoWrites`: `PRAGMA data_version` з іншого з'єднання не змінюється після всіх запитів; `TestRequestsDuringUpdate`: запити паралельно з `WriteBatch` — без помилок.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Реалізація.** Пошук: `Query{All: true}` → фільтри за `catalog` → перші 1000 → `rank.Hits` → згортання. Дія: ключ → `BookFileByPath` → бібліотека → `Root` → `library.FilePath`; `filepath.EvalSymlinks` кореня й файлу, файл звичайний і всередині кореня. `platform.ErrUnsupported` → 501. Список записів кешувати між запитами за `PRAGMA data_version`/часом не треба, якщо `/api/list` ≤ 300 мс на 7000 книг (бенчмарк у тесті-приймальні, Task 8).
- [ ] **Step 4:** `go test -race ./internal/web ./internal/i18n` — PASS.
- [ ] **Step 5: Commit** `feat(web): list, book, cover, search and open API`

### Task 5: Логіка сторінки

**Files:** Create `internal/web/static/logic.js`, `internal/web/jstest/logic.test.mjs`, `internal/web/js_test.go`

**Interfaces — Produces (ES module, без DOM):**
```js
export function sortEntries(entries, by, desc, lang)      // by: author|title|series|year
export function filterEntries(entries, {lib, author, series})
export function authorList(entries), seriesList(entries)  // [{name, count}], відсортовані; author "" — без автора
export function fold(s)
export function parseHash(hash), formatHash(state)        // {lib,author,series,q,sort,desc,view,key}; author: null — не вибрано, "" — без автора
export function tileColor(key)                            // номер 0..11
export function moveIndex(i, key, cols, count)            // стрілки, Home, End
export function pickFile(entry, fileKey)
```

- [ ] **Step 1: Тести** (`node:test`): сортування авторів за останнім словом (`Кир Булычев` перед `Василий Головачев`), серія → номер як число (`2` < `10`, `1.5`, порожній останній), Ґ/Є/І за `uk`; без автора останні; фільтри поєднуються; автор без урахування регістру й NFD; `hash round trip` з `"<#%&=` та емодзі, битий hash → типовий стан; `moveIndex` на краях неповного рядка. `js_test.go`: `TestLogicJS` запускає `node --test`, пропускає, якщо `node` немає; `TestStaticHasNoUnsafeDOM` шукає заборонене з Global Constraints у `static/`.
- [ ] **Step 2:** FAIL. **Step 3:** Реалізувати.
- [ ] **Step 4:** `go test ./internal/web -run 'JS|Static'` — PASS.
- [ ] **Step 5: Commit** `feat(web): page logic`

### Task 6: Сторінка

**Files:** Create `static/{app.js,style.css}`; Modify `static/index.html`, `text.go`, `internal/i18n/*`

Вигляд — розділ «Вигляд» специфікації та макет А: `.superpowers/brainstorm/85059-1795971786/content/layout.html` (блок «А»).

- [ ] **Step 1: Тести.** `TestPageTextKeys`: кожен ідентифікатор тексту, який використовує `app.js` (`t("…")`) чи `data-t` в HTML, є в `text.go`, і навпаки. `TestStaticServed`: усі файли з правильним `Content-Type`.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Реалізація.** Плитки додаються порціями по 120 через `IntersectionObserver`; `img loading="lazy" decoding="async"`, помилка зображення → кольорова плитка. Пошук: затримка 150 мс, `AbortController`. Колір плиток — 12 класів CSS. Сітка — `role="listbox"`, плитка — `role="option"` з `aria-selected`; таблиця — справжня `table` із кнопками в заголовках; тексти панелі в `aria-live` лише для помилок. Клавіші й стан `#` — за специфікацією. Панель: `AbortController` на зміну вибору; інша `ver` → перезавантаження списку. Обрив зв'язку → смуга. Вузьке вікно (<900 px): панель під сіткою.
- [ ] **Step 4:** `go test -race ./internal/web ./internal/i18n` — PASS; вручну з копією індексу сторінка відкривається без помилок у консолі.
- [ ] **Step 5: Commit** `feat(web): library page`

### Task 7: Команда

**Files:** Create `internal/cli/web.go`, `web_test.go`; Modify `internal/cli/root.go`, `internal/i18n/*`, `README.md`, `README.uk.md`

- [ ] **Step 1: Тести.** Прапорці `--port`, `--no-open`; друкує адресу; викликає відкривання рівно раз, з `--no-open` — ніколи; помилка відкривання — попередження, сервер працює; скасування контексту → код 0 і повідомлення «findbooks зупинено» (EN «findbooks stopped»); порт поза 0–65535 і зайнятий порт — помилка; `openURL` — змінна пакета для тестів (типово `platform.Open`).
- [ ] **Step 2:** FAIL. **Step 3:** Реалізувати. **Step 4:** `go test -race ./...`, `go vet`, `gofmt -l .`, обидві збірки.
- [ ] **Step 5: Commit** `feat(cli): findbooks web`

### Task 8: Приймання

- [ ] **Step 1:** Копія справжнього індексу через `sqlite3 -readonly … ".backup"`, `HOME=<scratch>`, окремий порт, `--no-open`. Хеш справжнього індексу до й після.
- [ ] **Step 2:** У headless Chrome (DevTools Protocol з `node`, без нових залежностей): час до першої сітки ≤1 с, 20 запитів пошуку — найдовший ≤200 мс, `/api/list` ≤300 мс; прокрутити до кінця списку — без пропусків, кількість плиток дорівнює кількості записів; помилок консолі й порушень CSP немає.
- [ ] **Step 3:** Книги з кількома форматами, збірка з пошуку, автор, серія, таблиця, сортування, клавіатура, оновлення сторінки зберігає вибір, порожній результат, EN і UK, світла й темна теми, 1400 px і 800 px, бібліотека без диска (у копії змінити `volume_id`), анотація `<script>alert(1)</script>` (у копії), зупинений сервер. «Відкрити» й «Показати» перевірити з підміненими `Open`/`Reveal` (тест), на справжній книзі не натискати.
- [ ] **Step 4:** Знімки: сітка, таблиця, збірка з пошуку, темна тема, диск не підключено — у `.superpowers/` (не комітити).
- [ ] **Step 5:** `graphify update .`; **Commit** `chore(graphify): refresh knowledge graph`
