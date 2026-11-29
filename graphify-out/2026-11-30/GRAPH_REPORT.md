# Graph Report - find-books  (2026-11-29)

## Corpus Check
- 160 files · ~360,561 words
- Verdict: corpus is large enough that graph structure adds value.

## Summary
- 1690 nodes · 4179 edges · 79 communities (59 shown, 20 thin omitted)
- Extraction: 84% EXTRACTED · 16% INFERRED · 0% AMBIGUOUS · INFERRED: 689 edges (avg confidence: 0.79)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `c3c18414`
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
- [[_COMMUNITY_rank|rank]]
- [[_COMMUNITY_TestNormalize|TestNormalize]]
- [[_COMMUNITY_task-3-brief|task-3-brief.md]]
- [[_COMMUNITY_task-4-brief|task-4-brief.md]]
- [[_COMMUNITY_task-5-brief|task-5-brief.md]]
- [[_COMMUNITY_Normalize|Normalize]]
- [[_COMMUNITY_.protect|.protect]]
- [[_COMMUNITY_findbooks — бібліотека в браузері (крок 2а)|findbooks — бібліотека в браузері (крок 2а)]]
- [[_COMMUNITY_Dataless|Dataless]]
- [[_COMMUNITY_Dataless|Dataless]]
- [[_COMMUNITY_SDD ledger — plan docssuperpowersplans2026-11-29-add-books|SDD ledger — plan: docs/superpowers/plans/2026-11-29-add-books.md]]
- [[_COMMUNITY_task-1-brief|task-1-brief.md]]
- [[_COMMUNITY_js_test.go|js_test.go]]
- [[_COMMUNITY_SDD ledger — plan docssuperpowersplans2026-11-29-web-library|SDD ledger — plan: docs/superpowers/plans/2026-11-29-web-library.md]]
- [[_COMMUNITY_task-1-brief|task-1-brief.md]]
- [[_COMMUNITY_task-2-brief|task-2-brief.md]]
- [[_COMMUNITY_task-3-brief|task-3-brief.md]]
- [[_COMMUNITY_task-4-brief|task-4-brief.md]]
- [[_COMMUNITY_task-5-brief|task-5-brief.md]]
- [[_COMMUNITY_task-6-brief|task-6-brief.md]]
- [[_COMMUNITY_task-7-brief|task-7-brief.md]]

## God Nodes (most connected - your core abstractions)
1. `T()` - 51 edges
2. `Errorf()` - 48 edges
3. `Library` - 44 edges
4. `libModel()` - 37 edges
5. `press()` - 33 edges
6. `drain()` - 32 edges
7. `Hit` - 26 edges
8. `Run()` - 23 edges
9. `BookFile` - 22 edges
10. `searched()` - 22 edges

## Surprising Connections (you probably didn't know these)
- `main()` --calls--> `Execute()`  [INFERRED]
  cmd/findbooks/main.go → internal/cli/root.go
- `ChooseFolder()` --calls--> `Errorf()`  [INFERRED]
  internal/platform/platform_darwin.go → internal/i18n/i18n.go
- `TestGenres()` --calls--> `GenreName()`  [INFERRED]
  internal/catalog/catalog_test.go → internal/catalog/genres.go
- `TestAddEndToEnd()` --calls--> `MakeKey()`  [INFERRED]
  internal/web/add_test.go → internal/catalog/key.go
- `newAddCmd()` --calls--> `runScan()`  [INFERRED]
  internal/cli/add.go → internal/cli/progress.go

## Import Cycles
- None detected.

## Communities (79 total, 20 thin omitted)

### Community 0 - "NewRootCmd"
Cohesion: 0.13
Nodes (15): CancelFunc, Context, Mutex, Request, ResponseWriter, Server, jobError(), job (+7 more)

### Community 1 - "Parse"
Cohesion: 0.06
Nodes (49): Decoder, annotation, Author, Book, options, Section, attr(), charsetReader() (+41 more)

### Community 2 - "Hit"
Cohesion: 0.05
Nodes (42): tw, Work, BookRecord, WorkRecord, allKnown(), containsAll(), Book, hasGivenName() (+34 more)

### Community 3 - "model_test.go"
Cohesion: 0.16
Nodes (40): New(), Cmd, KeyPressMsg, Model, T, key(), newModel(), searched() (+32 more)

### Community 4 - "Task 7: Incremental Parallel Library Scanning"
Cohesion: 0.05
Nodes (42): progressBar, Library, Command, Model, Store, Time, Writer, newProgressBar() (+34 more)

### Community 5 - "scan.go"
Cohesion: 0.06
Nodes (104): BookMeta, CoverRecord, FileStamp, Store, AddFiles(), bookStems(), Context, FileInfo (+96 more)

### Community 6 - "Library"
Cohesion: 0.08
Nodes (44): Attr, attr(), CharsetReader(), collapse(), Builder, Reader, StartElement, Parse() (+36 more)

### Community 7 - "Task 4: Extract Works from FB2 Section Tree - Report"
Cohesion: 0.15
Nodes (52): Current(), ansiStrip(), ctrlG(), Cmd, Model, T, TestCtrlGClearsStatus(), TestCtrlGIgnoredWhileChoosing() (+44 more)

### Community 8 - "Task 5 Implementation Report: SQLite FTS5 Store"
Cohesion: 0.07
Nodes (44): Conn, Key, Lang, localizedError, GenreName(), Errorf(), Key, Parse() (+36 more)

### Community 9 - "mustHits"
Cohesion: 0.18
Nodes (15): closeEnd(), Builder, hasPrefixFold(), isLetter(), isNameChar(), isSpace(), lowerASCII(), parseTag() (+7 more)

### Community 10 - "Task 1 Report: Module Scaffold and Platform Package"
Cohesion: 0.06
Nodes (56): Block, BlockKind, Hit, Query, blockKind(), Book, parser, Reader (+48 more)

### Community 11 - "Task 6 Report: Прив'язка бібліотеки до тому"
Cohesion: 0.08
Nodes (56): adding, env, Store, T, jpg(), keysOf(), newLib(), results() (+48 more)

### Community 12 - "Task 2: textnorm Package Implementation Report"
Cohesion: 0.09
Nodes (72): base, e(), order(), titles(), setupAdding(), act(), adding, api() (+64 more)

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
Cohesion: 0.28
Nodes (18): Book, ParseFile(), readCover(), readEntry(), rootfile(), epubWith(), T, makeEPUB() (+10 more)

### Community 22 - "Model"
Cohesion: 0.15
Nodes (12): Global Constraints, Review Focus, Task 1: fb2 — розбір з текстом секцій, Task 2: extract — секція кожного твору, Task 3: index — позиція твору і відбиток файлу в Hit, Task 4: preview — завантаження тексту твору, Task 5: tui — рендер тексту і тексти i18n, Task 6: tui — екран перегляду (+4 more)

### Community 25 - "findbooks"
Cohesion: 0.12
Nodes (14): findbooks, Install, Language, Libraries in the TUI, The library in the browser, findbooks, Бібліотека в браузері, Бібліотеки в TUI (+6 more)

### Community 26 - "SDD ledger — plan: docs/superpowers/plans/2026-09-29-findbooks.md"
Cohesion: 0.12
Nodes (47): fb2Book(), Duration, env, Mutex, Store, T, newHouse(), TestAddCanceled() (+39 more)

### Community 27 - "task-10-brief.md"
Cohesion: 0.20
Nodes (9): Global Constraints, i18n (EN/UK) Implementation Plan, Review Focus, Task 1: Пакет `i18n` з повним каталогом, Task 2: Пакет `config`, Task 3: Локалізовані помилки в `index`, `library`, `libman`, `scan`, Task 4: CLI — вибір мови, `config lang`, тексти, Task 5: TUI — тексти і `ctrl+g` (+1 more)

### Community 28 - "task-1-brief.md"
Cohesion: 0.21
Nodes (22): Color, blockingImage, Thumb, Image, fit(), encodePNG(), T, gradient() (+14 more)

### Community 29 - "task-2-brief.md"
Cohesion: 0.15
Nodes (12): findbooks — дані про книги та обкладинки, Дані, Звідки беруться дані, Лишається розробникові, Мета і навіщо, Міграції, Мініатюри, Не цілі (+4 more)

### Community 31 - "DataDir"
Cohesion: 0.17
Nodes (11): Book Metadata and Covers Implementation Plan, Global Constraints, Review Focus, Task 1: Міграції, схема 2, читання й запис даних, Task 2: Мініатюри, Task 3: FB2 — метадані й обкладинка, Task 4: OPF та EPUB, Task 5: Супровід Calibre (+3 more)

### Community 32 - "SDD ledger — plan: docs/superpowers/plans/2026-09-29-i18n.md"
Cohesion: 0.06
Nodes (64): Entry, File, groupKey, Key, BookFile, Candidate, closers, Copies (+56 more)

### Community 40 - "task-1-brief.md"
Cohesion: 0.19
Nodes (15): Key, Request, ResponseWriter, Server, reply(), replyError(), replyFailure(), ServeMux (+7 more)

### Community 41 - "task-2-brief.md"
Cohesion: 0.10
Nodes (49): Config, Store, Register(), Store, T, newLibraryDir(), newStore(), skipUnlessDarwin() (+41 more)

### Community 42 - "runScan"
Cohesion: 0.37
Nodes (4): Request, ResponseWriter, Server, why()

### Community 43 - "task-3-brief.md"
Cohesion: 0.24
Nodes (10): jsonHit, Command, newListCmd(), onlineMark(), noLibraries(), Command, Writer, newSearchCmd() (+2 more)

### Community 46 - "task-4-brief.md"
Cohesion: 0.13
Nodes (30): F, FileMode, Labels, Name(), part(), checkName(), FuzzName(), T (+22 more)

### Community 47 - "Task 2 & 3 Implementation Report"
Cohesion: 0.20
Nodes (6): T(), Model, Model, Model, pageText(), View

### Community 48 - "NewRootCmd"
Cohesion: 0.09
Nodes (26): app, scanIncomplete, main(), Command, newAddCmd(), Command, newConfigCmd(), Command (+18 more)

### Community 51 - "newAddCmd"
Cohesion: 0.34
Nodes (6): folderID(), Context, FileInfo, Main, addJob, progress

### Community 52 - "mustHits"
Cohesion: 0.15
Nodes (32): T, TestBookFiles(), TestSearchWhere(), countRows(), Store, T, TestBookMetaAndCover(), Store (+24 more)

### Community 53 - "fb2_test.go"
Cohesion: 0.23
Nodes (14): captureStdout(), T, TestExecuteBadConfigLang(), TestExecuteBadEnvLang(), TestExecuteBadLangFlag(), TestExecuteLangFlagWithConfigLangShow(), Load(), Path() (+6 more)

### Community 54 - "Task 7: документація, перевірка, граф — Report"
Cohesion: 0.13
Nodes (17): TempFile(), CancelFunc, Key, Mutex, Reader, Time, Writer, newAdding() (+9 more)

### Community 55 - "extract_test.go"
Cohesion: 0.29
Nodes (4): DataDir(), DownloadsDir(), T, TestDataDirHonorsXDG()

### Community 56 - "Block"
Cohesion: 0.27
Nodes (15): Buffer, syncBuffer, fakeOpen(), get(), Mutex, T, runWeb(), runWebDB() (+7 more)

### Community 58 - "rank"
Cohesion: 0.13
Nodes (14): findbooks — додавання книг (крок 2б), Безпека, Вигляд, Завантаження, Запис файлу, Копії, Лишається розробникові, Мета і навіщо (+6 more)

### Community 59 - "TestNormalize"
Cohesion: 0.37
Nodes (15): scanIncompleteError(), copyFixture(), T, newLibrary(), run(), skipUnlessDarwin(), TestAddArgCountError(), TestAddDuplicateName() (+7 more)

### Community 60 - "task-3-brief.md"
Cohesion: 0.23
Nodes (11): langSource, resolveLang(), T, TestConfigLang(), TestConfigLangEnvOverrideNote(), TestConfigLangEnvOverrideNoteSuppressedWhenMatching(), TestConfigNoSubcommandShowsHelp(), TestConfigUnknownSubcommandFails() (+3 more)

### Community 61 - "task-4-brief.md"
Cohesion: 0.14
Nodes (13): Adding Books Implementation Plan (step 2b), Global Constraints, Review Focus, Task 1: Індексування окремих файлів, Task 2: Ім'я й розміщення, Task 3: Кандидат і копії, Task 4: «Завантаження», Task 5: Основна тека (+5 more)

### Community 62 - "task-5-brief.md"
Cohesion: 0.21
Nodes (10): Item, Context, Time, ListDownloads(), skipFolder(), T, TestDataless(), TestListDownloads() (+2 more)

### Community 66 - "Normalize"
Cohesion: 0.15
Nodes (12): Browser Library Implementation Plan (step 2a), Global Constraints, Review Focus, Task 1: Дані для списку й спільне ранжування, Task 2: Каталог записів, Task 3: Сервер і захист, Task 4: API, Task 5: Логіка сторінки (+4 more)

### Community 70 - ".protect"
Cohesion: 0.16
Nodes (9): HandlerFunc, Server, insideLibrary(), forbid(), Handler, ResponseWriter, Server, same() (+1 more)

### Community 74 - "findbooks — бібліотека в браузері (крок 2а)"
Cohesion: 0.17
Nodes (11): findbooks — бібліотека в браузері (крок 2а), Вигляд (власник обрав макет А), Записи, Лишається розробникові, Мета і навіщо, Не цілі, Помилки, Пошук (+3 more)

### Community 80 - "js_test.go"
Cohesion: 0.67
Nodes (3): T, TestLogicJS(), TestStaticHasNoUnsafeDOM()

## Knowledge Gaps
- **183 isolated node(s):** `findbooks`, `jsonHit`, `quitTimeoutMsg`, `folderMsg`, `removedMsg` (+178 more)
  These have ≤1 connection - possible missing edges or undocumented components.
- **20 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Errorf()` connect `Task 5 Implementation Report: SQLite FTS5 Store` to `Parse`, `Hit`, `Task 7: Incremental Parallel Library Scanning`, `scan.go`, `Library`, `Task 4: Extract Works from FB2 Section Tree - Report`, `task-2-brief.md`, `Task 1 Report: Module Scaffold and Platform Package`, `task-3-brief.md`, `Task 2 & 3 Implementation Report`, `NewRootCmd`, `platform_darwin.go`, `cli_test.go`, `TestNormalize`, `task-1-brief.md`?**
  _High betweenness centrality (0.233) - this node is a cross-community bridge._
- **Why does `T()` connect `Task 2 & 3 Implementation Report` to `NewRootCmd`, `Hit`, `model_test.go`, `Task 7: Incremental Parallel Library Scanning`, `scan.go`, `.protect`, `Task 4: Extract Works from FB2 Section Tree - Report`, `Task 5 Implementation Report: SQLite FTS5 Store`, `task-2-brief.md`, `Task 1 Report: Module Scaffold and Platform Package`, `task-3-brief.md`, `runScan`, `task-1-brief.md`, `NewRootCmd`, `newAddCmd`?**
  _High betweenness centrality (0.176) - this node is a cross-community bridge._
- **Why does `Library` connect `Task 7: Incremental Parallel Library Scanning` to `NewRootCmd`, `Hit`, `scan.go`, `.protect`, `Task 5 Implementation Report: SQLite FTS5 Store`, `task-2-brief.md`, `Task 6 Report: Прив'язка бібліотеки до тому`, `newAddCmd`, `mustHits`, `SDD ledger — plan: docs/superpowers/plans/2026-09-29-findbooks.md`?**
  _High betweenness centrality (0.095) - this node is a cross-community bridge._
- **Are the 47 inferred relationships involving `T()` (e.g. with `.Error()` and `newAddCmd()`) actually correct?**
  _`T()` has 47 INFERRED edges - model-reasoned connections that need verification._
- **Are the 44 inferred relationships involving `Errorf()` (e.g. with `.AddLibrary()` and `.ExtractVersion()`) actually correct?**
  _`Errorf()` has 44 INFERRED edges - model-reasoned connections that need verification._
- **Are the 6 inferred relationships involving `libModel()` (e.g. with `TestCtrlGIgnoredWhileChoosing()` and `TestCtrlGIgnoredWhileJobRunning()`) actually correct?**
  _`libModel()` has 6 INFERRED edges - model-reasoned connections that need verification._
- **Are the 3 inferred relationships involving `press()` (e.g. with `TestCtrlGIgnoredWhileChoosing()` and `TestCtrlGIgnoredWhileJobRunning()`) actually correct?**
  _`press()` has 3 INFERRED edges - model-reasoned connections that need verification._