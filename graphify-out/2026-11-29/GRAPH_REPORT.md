# Graph Report - find-books  (2026-11-29)

## Corpus Check
- 116 files · ~96,827 words
- Verdict: corpus is large enough that graph structure adds value.

## Summary
- 1056 nodes · 2395 edges · 66 communities (45 shown, 21 thin omitted)
- Extraction: 84% EXTRACTED · 16% INFERRED · 0% AMBIGUOUS · INFERRED: 393 edges (avg confidence: 0.8)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `097e9d4b`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- [[_COMMUNITY_NewRootCmd|NewRootCmd]]
- [[_COMMUNITY_Parse|Parse]]
- [[_COMMUNITY_Hit|Hit]]
- [[_COMMUNITY_model_test.go|model_test.go]]
- [[_COMMUNITY_Task 7 Incremental Parallel Library Scanning|Task 7: Incremental Parallel Library Scanning]]
- [[_COMMUNITY_scan.go|scan.go]]
- [[_COMMUNITY_Library|Library]]
- [[_COMMUNITY_Task 4 Extract Works from FB2 Section Tree - Report|Task 4: Extract Works from FB2 Section Tree - Report]]
- [[_COMMUNITY_Task 5 Implementation Report SQLite FTS5 Store|Task 5 Implementation Report: SQLite FTS5 Store]]
- [[_COMMUNITY_mustHits|mustHits]]
- [[_COMMUNITY_Task 1 Report Module Scaffold and Platform Package|Task 1 Report: Module Scaffold and Platform Package]]
- [[_COMMUNITY_Task 6 Report Прив'язка бібліотеки до тому|Task 6 Report: Прив'язка бібліотеки до тому]]
- [[_COMMUNITY_Task 2 textnorm Package Implementation Report|Task 2: textnorm Package Implementation Report]]
- [[_COMMUNITY_Task 3 FB2 Parser — Report|Task 3: FB2 Parser — Report]]
- [[_COMMUNITY_Структура файлів|Структура файлів]]
- [[_COMMUNITY_findbooks — дизайн|findbooks — дизайн]]
- [[_COMMUNITY_Works|Works]]
- [[_COMMUNITY_platform_darwin.go|platform_darwin.go]]
- [[_COMMUNITY_Task 8 Report internaltui|Task 8 Report: internal/tui]]
- [[_COMMUNITY_Task 9 Report Cobra CLI (`internalcli`, `cmdfindbooksmain.go`)|Task 9 Report: Cobra CLI (`internal/cli`, `cmd/findbooks/main.go`)]]
- [[_COMMUNITY_cli_test.go|cli_test.go]]
- [[_COMMUNITY_putBook|putBook]]
- [[_COMMUNITY_Model|Model]]
- [[_COMMUNITY_findbooks|findbooks]]
- [[_COMMUNITY_SDD ledger — plan docssuperpowersplans2026-09-29-findbooks|SDD ledger — plan: docs/superpowers/plans/2026-09-29-findbooks.md]]
- [[_COMMUNITY_task-10-brief|task-10-brief.md]]
- [[_COMMUNITY_task-1-brief|task-1-brief.md]]
- [[_COMMUNITY_task-2-brief|task-2-brief.md]]
- [[_COMMUNITY_DataDir|DataDir]]
- [[_COMMUNITY_SDD ledger — plan docssuperpowersplans2026-09-29-i18n|SDD ledger — plan: docs/superpowers/plans/2026-09-29-i18n.md]]
- [[_COMMUNITY_TestMain|TestMain]]
- [[_COMMUNITY_TestMain|TestMain]]
- [[_COMMUNITY_TestMain|TestMain]]
- [[_COMMUNITY_TestMain|TestMain]]
- [[_COMMUNITY_findbooks|findbooks]]
- [[_COMMUNITY_task-1-brief|task-1-brief.md]]
- [[_COMMUNITY_task-2-brief|task-2-brief.md]]
- [[_COMMUNITY_runScan|runScan]]
- [[_COMMUNITY_task-3-brief|task-3-brief.md]]
- [[_COMMUNITY_TestMain|TestMain]]
- [[_COMMUNITY_TestMain|TestMain]]
- [[_COMMUNITY_task-4-brief|task-4-brief.md]]
- [[_COMMUNITY_Task 2 & 3 Implementation Report|Task 2 & 3 Implementation Report]]
- [[_COMMUNITY_NewRootCmd|NewRootCmd]]
- [[_COMMUNITY_newAddCmd|newAddCmd]]
- [[_COMMUNITY_mustHits|mustHits]]
- [[_COMMUNITY_fb2_test.go|fb2_test.go]]
- [[_COMMUNITY_Task 7 документація, перевірка, граф — Report|Task 7: документація, перевірка, граф — Report]]
- [[_COMMUNITY_extract_test.go|extract_test.go]]
- [[_COMMUNITY_Block|Block]]
- [[_COMMUNITY_ParseText|ParseText]]
- [[_COMMUNITY_rank|rank]]
- [[_COMMUNITY_TestNormalize|TestNormalize]]
- [[_COMMUNITY_task-3-brief|task-3-brief.md]]
- [[_COMMUNITY_task-4-brief|task-4-brief.md]]
- [[_COMMUNITY_task-5-brief|task-5-brief.md]]
- [[_COMMUNITY_task-5-report|task-5-report.md]]
- [[_COMMUNITY_task-6-brief|task-6-brief.md]]
- [[_COMMUNITY_task-7-brief|task-7-brief.md]]

## God Nodes (most connected - your core abstractions)
1. `Errorf()` - 43 edges
2. `libModel()` - 37 edges
3. `T()` - 36 edges
4. `New()` - 34 edges
5. `press()` - 33 edges
6. `drain()` - 32 edges
7. `Library` - 29 edges
8. `Hit` - 23 edges
9. `searched()` - 22 edges
10. `Run()` - 20 edges

## Surprising Connections (you probably didn't know these)
- `main()` --calls--> `Execute()`  [INFERRED]
  cmd/findbooks/main.go → internal/cli/root.go
- `ChooseFolder()` --calls--> `Errorf()`  [INFERRED]
  internal/platform/platform_darwin.go → internal/i18n/i18n.go
- `newAddCmd()` --calls--> `runScan()`  [INFERRED]
  internal/cli/add.go → internal/cli/progress.go
- `newAddCmd()` --calls--> `T()`  [INFERRED]
  internal/cli/add.go → internal/i18n/i18n.go
- `newAddCmd()` --calls--> `Register()`  [INFERRED]
  internal/cli/add.go → internal/libman/libman.go

## Import Cycles
- None detected.

## Communities (66 total, 21 thin omitted)

### Community 0 - "NewRootCmd"
Cohesion: 0.11
Nodes (25): tw, Work, allKnown(), containsAll(), Book, hasGivenName(), isNoise(), matchAuthor() (+17 more)

### Community 1 - "Parse"
Cohesion: 0.06
Nodes (48): Decoder, annotation, Author, Book, options, Section, attr(), charsetReader() (+40 more)

### Community 2 - "Hit"
Cohesion: 0.05
Nodes (46): jsonHit, Hit, Command, Writer, newSearchCmd(), writeJSON(), writeTable(), T() (+38 more)

### Community 3 - "model_test.go"
Cohesion: 0.15
Nodes (41): New(), Cmd, KeyPressMsg, Model, T, key(), newModel(), searched() (+33 more)

### Community 4 - "Task 7: Incremental Parallel Library Scanning"
Cohesion: 0.07
Nodes (44): CancelFunc, Library, Context, Store, Register(), Scan(), Store, T (+36 more)

### Community 5 - "scan.go"
Cohesion: 0.07
Nodes (80): BookMeta, BookRecord, CoverRecord, FileStamp, WorkRecord, folderOf(), Store, putBook() (+72 more)

### Community 6 - "Library"
Cohesion: 0.12
Nodes (25): Attr, attr(), CharsetReader(), collapse(), Builder, Reader, StartElement, Parse() (+17 more)

### Community 7 - "Task 4: Extract Works from FB2 Section Tree - Report"
Cohesion: 0.15
Nodes (52): Current(), ansiStrip(), ctrlG(), Cmd, Model, T, TestCtrlGClearsStatus(), TestCtrlGIgnoredWhileChoosing() (+44 more)

### Community 8 - "Task 5 Implementation Report: SQLite FTS5 Store"
Cohesion: 0.08
Nodes (25): Conn, Key, Lang, localizedError, Errorf(), Parse(), Set(), T (+17 more)

### Community 9 - "mustHits"
Cohesion: 0.18
Nodes (15): closeEnd(), Builder, hasPrefixFold(), isLetter(), isNameChar(), isSpace(), lowerASCII(), parseTag() (+7 more)

### Community 10 - "Task 1 Report: Module Scaffold and Platform Package"
Cohesion: 0.24
Nodes (22): changed(), Load(), Supported(), chuzhieHit(), T, TestLoadChangedFileIsStale(), TestLoadEmptyBookTitleUsesFileStem(), TestLoadNotCollectionShowsWholeBook() (+14 more)

### Community 11 - "Task 6 Report: Прив'язка бібліотеки до тому"
Cohesion: 0.40
Nodes (14): copyFixture(), T, newLibrary(), run(), skipUnlessDarwin(), TestAddArgCountError(), TestAddDuplicateName(), TestAddScanFailureHintsUpdate() (+6 more)

### Community 12 - "Task 2: textnorm Package Implementation Report"
Cohesion: 0.39
Nodes (10): Config, TestExecuteBadConfigLang(), Load(), Path(), Save(), T, reset(), TestLoadCorrupt() (+2 more)

### Community 13 - "Task 3: FB2 Parser — Report"
Cohesion: 0.18
Nodes (10): findbooks — екран «Бібліотеки» в TUI, libman, platform, TUI, Компоненти, Мета, Обробка помилок, Поза межами (+2 more)

### Community 14 - "Структура файлів"
Cohesion: 0.12
Nodes (15): findbooks Implementation Plan, Global Constraints, Review Focus, Task 10: Перевірка на реальній бібліотеці, Task 1: Каркас модуля і пакет platform, Task 2: Нормалізація тексту, Task 3: Парсер FB2, Task 4: Евристика вибору творів (+7 more)

### Community 15 - "findbooks — дизайн"
Cohesion: 0.13
Nodes (14): findbooks — дизайн, TUI, Архітектура, Евристика вибору творів (FB2), Команди, Мета, Модель даних, Нормалізація тексту (+6 more)

### Community 16 - "Works"
Cohesion: 0.14
Nodes (13): CLI, config, findbooks — вибір мови інтерфейсу (EN/UK), i18n, README, TUI, Вибір мови (cli), Глибші пакети (+5 more)

### Community 17 - "platform_darwin.go"
Cohesion: 0.11
Nodes (36): Int64, ChooseFolder(), diskutilInfo(), fingerprint(), fingerprintOf(), loadVolumesLocked(), mountOf(), MountPoint() (+28 more)

### Community 18 - "Task 8 Report: internal/tui"
Cohesion: 0.20
Nodes (9): Global Constraints, Libraries Screen Implementation Plan, Review Focus, Task 1: `platform.ChooseFolder`, Task 2: Пакет `libman` і перехід CLI `add`, Task 3: Екран «Бібліотеки» в TUI, Task 4: Порожній індекс відкриває TUI; README, Структура файлів (+1 more)

### Community 19 - "Task 9 Report: Cobra CLI (`internal/cli`, `cmd/findbooks/main.go`)"
Cohesion: 0.14
Nodes (13): extract, fb2, findbooks — перегляд тексту твору в TUI, i18n, index, preview (новий пакет), tui, Компоненти (+5 more)

### Community 20 - "cli_test.go"
Cohesion: 0.26
Nodes (19): Book, File, ParseFile(), readCover(), readEntry(), rootfile(), epubWith(), T (+11 more)

### Community 22 - "Model"
Cohesion: 0.15
Nodes (12): Global Constraints, Review Focus, Task 1: fb2 — розбір з текстом секцій, Task 2: extract — секція кожного твору, Task 3: index — позиція твору і відбиток файлу в Hit, Task 4: preview — завантаження тексту твору, Task 5: tui — рендер тексту і тексти i18n, Task 6: tui — екран перегляду (+4 more)

### Community 25 - "findbooks"
Cohesion: 0.14
Nodes (12): findbooks, Install, Language, Libraries in the TUI, findbooks, Бібліотеки в TUI, Використання, Встановлення (+4 more)

### Community 26 - "SDD ledger — plan: docs/superpowers/plans/2026-09-29-findbooks.md"
Cohesion: 0.26
Nodes (18): readSidecar(), Find(), Load(), loadCover(), loadOPF(), stat(), T, TestFind() (+10 more)

### Community 27 - "task-10-brief.md"
Cohesion: 0.20
Nodes (9): Global Constraints, i18n (EN/UK) Implementation Plan, Review Focus, Task 1: Пакет `i18n` з повним каталогом, Task 2: Пакет `config`, Task 3: Локалізовані помилки в `index`, `library`, `libman`, `scan`, Task 4: CLI — вибір мови, `config lang`, тексти, Task 5: TUI — тексти і `ctrl+g` (+1 more)

### Community 28 - "task-1-brief.md"
Cohesion: 0.28
Nodes (16): Thumb, Image, fit(), encodePNG(), T, gradient(), pngHeader(), TestThumbnailFits() (+8 more)

### Community 29 - "task-2-brief.md"
Cohesion: 0.15
Nodes (12): findbooks — дані про книги та обкладинки, Дані, Звідки беруться дані, Лишається розробникові, Мета і навіщо, Міграції, Мініатюри, Не цілі (+4 more)

### Community 31 - "DataDir"
Cohesion: 0.17
Nodes (11): Book Metadata and Covers Implementation Plan, Global Constraints, Review Focus, Task 1: Міграції, схема 2, читання й запис даних, Task 2: Мініатюри, Task 3: FB2 — метадані й обкладинка, Task 4: OPF та EPUB, Task 5: Супровід Calibre (+3 more)

### Community 32 - "SDD ledger — plan: docs/superpowers/plans/2026-09-29-i18n.md"
Cohesion: 0.36
Nodes (9): T, TestConfigLang(), TestConfigLangEnvOverrideNote(), TestConfigLangEnvOverrideNoteSuppressedWhenMatching(), TestConfigNoSubcommandShowsHelp(), TestConfigUnknownSubcommandFails(), TestEnglishByDefault(), TestLangFlagSwitchesOutput() (+1 more)

### Community 40 - "task-1-brief.md"
Cohesion: 0.20
Nodes (9): Decisions to confirm, Files, GREEN: `go test -race -count=1 ./...`, vet, gofmt -l, linux/windows CGO_ENABLED=0 builds, then `go test -race -count=5 ./internal/scan`, Implemented, RED 1: `go test ./internal/scan` (tests only), RED 2: same command, with a stub record.go that calls the old parse (lines cut at 220 bytes), RED 3: `go test ./internal/i18n` with the old catalogs, Self-review (+1 more)

### Community 41 - "task-2-brief.md"
Cohesion: 0.28
Nodes (6): langSource, main(), resolveLang(), Execute(), exitCode(), Writer

### Community 42 - "runScan"
Cohesion: 0.25
Nodes (8): progressBar, Command, Model, Store, Time, Writer, newProgressBar(), runScan()

### Community 43 - "task-3-brief.md"
Cohesion: 0.48
Nodes (5): captureStdout(), T, TestExecuteBadEnvLang(), TestExecuteBadLangFlag(), TestExecuteLangFlagWithConfigLangShow()

### Community 46 - "task-4-brief.md"
Cohesion: 0.29
Nodes (6): Files, Fix round 1: concurrent Open, Implemented, Self-review, Task 1 report, TDD evidence

### Community 48 - "NewRootCmd"
Cohesion: 0.11
Nodes (22): app, Command, newAddCmd(), Command, newConfigCmd(), Command, newListCmd(), onlineMark() (+14 more)

### Community 51 - "newAddCmd"
Cohesion: 0.50
Nodes (3): Fix round 1, Fix round 2, Task 4 report: OPF and EPUB

### Community 52 - "mustHits"
Cohesion: 0.10
Nodes (43): Query, countRows(), Store, T, TestBookMetaAndCover(), DB, T, makeV1() (+35 more)

### Community 56 - "Block"
Cohesion: 0.18
Nodes (13): Block, BlockKind, blockKind(), Book, parser, Reader, ParseText(), ParseTextFile() (+5 more)

## Knowledge Gaps
- **141 isolated node(s):** `findbooks`, `jsonHit`, `quitTimeoutMsg`, `folderMsg`, `removedMsg` (+136 more)
  These have ≤1 connection - possible missing edges or undocumented components.
- **21 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Errorf()` connect `Task 5 Implementation Report: SQLite FTS5 Store` to `Parse`, `Hit`, `Task 7: Incremental Parallel Library Scanning`, `scan.go`, `Library`, `Task 4: Extract Works from FB2 Section Tree - Report`, `Task 1 Report: Module Scaffold and Platform Package`, `Task 6 Report: Прив'язка бібліотеки до тому`, `NewRootCmd`, `platform_darwin.go`, `cli_test.go`, `SDD ledger — plan: docs/superpowers/plans/2026-09-29-findbooks.md`, `task-1-brief.md`?**
  _High betweenness centrality (0.216) - this node is a cross-community bridge._
- **Why does `New()` connect `model_test.go` to `Parse`, `Hit`, `Task 7: Incremental Parallel Library Scanning`, `Library`, `Task 4: Extract Works from FB2 Section Tree - Report`, `Task 5 Implementation Report: SQLite FTS5 Store`, `runScan`, `Task 6 Report: Прив'язка бібліотеки до тому`, `NewRootCmd`, `platform_darwin.go`, `cli_test.go`, `mustHits`, `task-1-brief.md`?**
  _High betweenness centrality (0.215) - this node is a cross-community bridge._
- **Why does `T()` connect `Hit` to `model_test.go`, `Task 7: Incremental Parallel Library Scanning`, `scan.go`, `Task 4: Extract Works from FB2 Section Tree - Report`, `Task 5 Implementation Report: SQLite FTS5 Store`, `task-2-brief.md`, `runScan`, `Task 2 & 3 Implementation Report`, `NewRootCmd`?**
  _High betweenness centrality (0.110) - this node is a cross-community bridge._
- **Are the 39 inferred relationships involving `Errorf()` (e.g. with `.AddLibrary()` and `.ExtractVersion()`) actually correct?**
  _`Errorf()` has 39 INFERRED edges - model-reasoned connections that need verification._
- **Are the 6 inferred relationships involving `libModel()` (e.g. with `TestCtrlGIgnoredWhileChoosing()` and `TestCtrlGIgnoredWhileJobRunning()`) actually correct?**
  _`libModel()` has 6 INFERRED edges - model-reasoned connections that need verification._
- **Are the 32 inferred relationships involving `T()` (e.g. with `.Error()` and `newAddCmd()`) actually correct?**
  _`T()` has 32 INFERRED edges - model-reasoned connections that need verification._
- **Are the 30 inferred relationships involving `New()` (e.g. with `TestExitCode()` and `TestScanIncompleteErrorMessage()`) actually correct?**
  _`New()` has 30 INFERRED edges - model-reasoned connections that need verification._