# Genesis CLI · dokumentacja poleceń

[Dokumentacja projektu](README.md) · [Instalacja i pierwszy import](features.md#dwa-wydania-bez-ai) · [Akcje Go i skille](features.md#katalog-akcji) · [Kod CLI](../internal/adapters/cli/cli.go)

| Chcę… | Polecenia |
| --- | --- |
| Sprawdzić składnię i format wyników | [Pomoc i oznaczenia](#pomoc-i-oznaczenia) |
| Przygotować komputer i uruchomić bazy | [doctor · setup · services](#instalacja-i-usługi) |
| Podłączyć aplikację i sprawdzić wersję | [serve · version](#serwer-lokalny-i-wersja) |
| Wybrać katalog lub przenieść projekt | [init · workspace · list · gc](#projekty-i-rejestr) |
| Wczytać plik i porównać wydania | [add · history · show · diff · source page](#dokumenty-i-wydania) |
| Sprawdzić model i logowanie | [ai · skills](#modele-i-skille) |
| Zaplanować pracę lub wykonać kolejny krok | [plan · process](#plan-i-przetwarzanie) |
| Śledzić pracę, zmienić liczbę workerów lub zrobić pauzę | [status · watch · A2UI](#stan-i-sterowanie) |
| Opracować jeden dokument | [analyze](#analiza-dokumentu) |
| Ustawić profil i poprawić typy | [schema](#profile-i-schemat) |
| Rozstrzygnąć tożsamość lub przeprowadzić audyt | [knowledge review · accept · crosscheck · revise](#decyzje-i-audyt) |
| Powiązać dokumenty, zdarzenia i wydania | [knowledge discover · structural-discovery · temporal · temporal-discovery · reconcile · delta](#relacje-czas-i-zmiany) |
| Szukać w Markdown i przeglądać odsyłacze | [project sqlite · rg · outline](#genesis-project-sqlite-genesis-rg-i-genesis-outline) |
| Rozbudować graf instancji, wypełnić formularz lub zapisać sesję użytkownika | [instance](#instancje-projekcji) |
| Zaprojektować projekcję i przenieść ją do nowego naboru | [design · registry · use · import · export · review · enhance](#definicje-i-biblioteki) |
| Sprawdzić wynik aktualizacji po kolejnych dokumentach | [project validate](#genesis-project-validate) |
| Znaleźć kartę, cytat lub kontekst | [search · retrieve · graph · artifact · relations · timeline · context](#wyszukiwanie-i-nawigacja) |
| Uzyskać odpowiedź z dowodami | [ask · research](#pytania-do-ai) |
| Wrócić do cytowanych bloków i poprawić nawigację | [refine](#doskonalenie-wiedzy) |
| Wykorzystać bieżącą sesję agenta | [prepare · submit · ticket · state](#tryb-agentowy) |
| Wyjaśnić problem z wynikiem | [Diagnostyka](#diagnostyka) |

## Pomoc i oznaczenia

```bash
genesis
genesis help
genesis --help
genesis list
genesis process --help
genesis knowledge temporal-discovery --help
```

Samo `genesis`, `genesis help`, `genesis -h` i `genesis --help` wyświetlają listę poleceń. Po nazwie polecenia lub podpolecenia dodaj `--help` albo `-h`. Część poleceń pokazuje wspólną pomoc całej grupy. Samo `genesis list` wyświetla warianty listowania.

W blokach składni `<…>` oznacza wartość do podstawienia, `[…]` element opcjonalny, `|` wybór jednej możliwości, a `...` możliwość powtórzenia. Te znaki pomija się przy wpisywaniu komendy. Wielowyrazowe pytania, ścieżki i uzasadnienia ujmuj w cudzysłów. Nazwa podpolecenia zawsze poprzedza opcje, np. `genesis project indexes --workspace biblioteka`.

**Wspólne opcje** pominięto w większości bloków składni. Podawaj je po komendzie, np. `genesis status --workspace biblioteka --json`.

| Opcja | Znaczenie i dostępność |
| --- | --- |
| `--workspace <nazwa>` | Wybiera alias z rejestru. W katalogu projektu lub jego podkatalogu zwykle zbędna. Dotyczy operacji na projekcie i `ai models`. Wyjątki to `init`, `workspace register`, `workspace unregister`, `list --workspaces`, `gc`, `skills`, `ai status`, `ai test` i pomoc. |
| `--json` | Zwraca dane na standardowym wyjściu. Obejmuje również `version`, `init` i grupę `workspace`. Polecenie `show` zwraca bajty wybranego pliku. Domyślny tekstowy format `schema export` i zadań agenta to JSON. `status --watch --json` zwraca strumień JSON Lines. |
| `--flatbuffers` | [Binarna ramka GNS1](flatbuffers.md). Dostępna w poleceniach obsługujących `--json`. `watch` zwraca strumień ramek. |

**Identyfikatory** rozróżniają dokument, jego wydanie, propozycję i obiekt wiedzy.

| Wartość | Skąd ją wziąć |
| --- | --- |
| `<id>` | Stały identyfikator dokumentu nadany przez `add --id`. Odczyt przez `list --documents`. |
| `<n>` przy `--revision` | Numer wydania dokumentu, np. `2` dla `r2`. Historię odczytasz przez `history`. |
| `<sha>` w `knowledge` | Pełny SHA-256 propozycji z nazwy `knowledge/changes/<sha>.gfb`. Otwartych propozycji szukaj też w `plan --json` przy `knowledge.review`. |
| `<uuid>` | Identyfikator artefaktu z `search`. Przy korekcie raportu użyj UUID konkretnej decyzji, zdarzenia lub wniosku z tego raportu. |
| `<ticket>` | Token bieżącego zadania agenta. Zmiana danych lub opcji może unieważnić token. |

**Kody zakończenia** — `0` oznacza poprawne wykonanie polecenia lub wyświetlenie pomocy, `1` błąd wykonania, `2` zwykle błąd składni lub kombinacji opcji. Walidacja danych przez silnik może zwrócić `1`. W automatyzacji sprawdzaj też pola wyniku, np. `status`, `reason` lub `index_warning`. Brak dowodów może dać `insufficient` przy kodzie `0`. Komunikaty o błędach, postęp i ślad `--trace` trafiają do `stderr`.

## Serwer lokalny i wersja

```text
genesis version
genesis --version [--flatbuffers | --json]
genesis serve [--port 7890] [--root DIR | --workspace ALIAS ...] [--write [--allow-ai]]
```

`version` pokazuje numer [wydania](releases.md), a przy zwykłej kompilacji lokalnej `dev`. `serve` nasłuchuje na `127.0.0.1`. Port 0 wybiera wolny port. Serwer wymaga tokenu Bearer ze zmiennej `GENESIS_SERVE_TOKEN` lub z automatycznie utworzonego pliku. Domyślnie udostępnia odczyt wszystkich dostępnych projektów.

Powtarzane `--workspace` ogranicza dostęp do wybranych aliasów. Alternatywnie `--root` wskazuje istniejący katalog nadrzędny. `--write` zezwala na modyfikacje, a z `--root` także na tworzenie projektów. `--allow-ai` pozwala obsłużyć wyraźne żądanie wywołania dostawcy. [Pełny opis API](serve.md) obejmuje format JSON, import plików, strumienie SSE i sterowanie zadaniami.

## Instalacja i usługi

Te polecenia dotyczą bieżącego użytkownika i działają poza workspace. [Instrukcja instalacji](installation.md) opisuje wymagania, ścieżki, hasła i warianty uruchomienia.

### `genesis doctor`

```bash
genesis doctor
genesis doctor --json
```

Raport podaje dostępność programów, logowania, Docker Engine, Compose i usług. W `checks` sprawdź `rg` oraz `sqlite_fts5_trigram`. Test SQLite tworzy tymczasową tabelę w pamięci, dodaje tekst i sprawdza wynik zapytania. W `capabilities` znajdziesz m.in. `ripgrep`, `sqlite` i opcjonalne `graph`. `suggestions` zawiera podpowiedzi. Brak opcjonalnego narzędzia jest wynikiem pomiaru. Kod 0 oznacza pomyślne wykonanie diagnostyki. Sprawdzenie logowania nie generuje odpowiedzi AI.

### `genesis setup`

```text
genesis setup
genesis setup --show [--json]
genesis setup --mode core|ai|full [--provider codex|claude] [--language pl]
              [--start] [--auto-start=true|false] [--json]
```

Bez parametrów otwiera konfigurator terminalowy. Poza terminalem użyj `--mode` albo `--show`. Tryb `core` wymaga jawnego wyboru dostawcy przy wywołaniu AI. Domyślny `ai` pozwala użyć konfiguracji modelu projektu. Tryb `full` pozwala skonfigurować dodatkowe usługi. Publikację indeksów w tych usługach uruchamia się osobno. Dostawca i język ustawiają wartości początkowe dla kolejnych projektów.

`--start` uruchamia Neo4j po zapisaniu ustawień. `--auto-start` zapisuje zgodę na uruchamianie grafu na żądanie. Obie opcje dotyczą Full. Domyślnie autostart jest wyłączony. `--auto-start=false` wyłącza go ponownie. `status`, `plan` i `process --dry-run` nie uruchamiają kontenera.

### `genesis services`

```text
genesis services start [--json]
genesis services status [--json]
genesis services logs [neo4j] [--tail N] [--json]
genesis services sync [--json]
genesis services restart [--json]
genesis services stop [--json]
```

| Operacja | Efekt |
| --- | --- |
| `start` | Uruchamia Neo4j we wspólnym projekcie `genesis-indexes`, czeka na gotowość kontenera i ponawia zaległe aktualizacje. Pierwsze uruchomienie pobiera obraz. |
| `status` | Odczytuje stan kontenera. Przy braku silnika zwraca `unavailable` i przyczynę w `reason`. |
| `logs` | Pokazuje ostatnie wiersze z Neo4j. `--tail` przyjmuje 1–5000, domyślnie 100. |
| `sync` | Ponawia zaległe publikacje w dostępnych projektach bez uruchamiania Neo4j. Sprawdź `synced` i `pending` w wyniku. |
| `restart` | Odtwarza kontener, zachowuje wolumen i ponawia synchronizację. |
| `stop` | Zatrzymuje Neo4j z zachowaniem danych. Przy aktywnym autostarcie następna operacja korzystająca z grafu może ponownie uruchomić usługę. |

## Projekty i rejestr

### `genesis init`

```text
genesis init [katalog] [--name <alias>] [--profile <profile>]... [--flatbuffers | --json]
```

Domyślny katalog to `.`. Tworzy lub odświeża workspace, inicjalizuje obsługę Git, rejestruje lokalizację i instaluje skille w projekcie. Domyślna nazwa pochodzi z katalogu. `--name` nadaje lokalny alias. `--profile` przyjmuje nazwy po przecinkach i może się powtarzać. Bez profilu w nowym projekcie krok odkrywania schematu pozostaje wyłączony.

```bash
genesis init ./biblioteka
genesis init ./dokumenty-naboru --name nabor --profile grants,legal
```

Po aktualizacji programu ponów `init` w istniejącym katalogu. Zachowuje UUID projektu i ustawienia, odświeża zarządzane pliki oraz może wykonać [migrację starszych wydań do Git](git.md#automatyczny-zapis-i-migracja). Sprawdź `git status` przed migracją.

### `genesis workspace register` i `genesis workspace unregister`

```text
genesis workspace register [katalog] [--name <alias>] [--move | --copy] [--flatbuffers | --json]
genesis workspace unregister <alias> [--flatbuffers | --json]
genesis workspace link <alias> [--workspace <projekt>]
genesis workspace links [--workspace <projekt>]
genesis workspace unlink <alias> [--workspace <projekt>]
```

`register` wiąże istniejący katalog z rejestrem użytkownika. Przy przeniesieniu lub skopiowaniu folderu zwykle wystarczy `genesis init` w docelowym katalogu. Gdy poprzedniej lokalizacji brakuje i rejestr nie może rozpoznać operacji, wybierz jeden wariant.

- `--move` przypisuje nową ścieżkę do zaginionej instancji. W razie potrzeby wskaż dotychczasowy alias przez `--name`.
- `--copy` zgłasza osobną lokalną kopię. Zachowuje UUID projektu i pozwala użyć innego aliasu.

Obie opcje dotyczą **już przeniesionych lub skopiowanych** plików. `unregister` usuwa alias z listy. Katalog, historia i ochrona używanych indeksów pozostają. [Reguły współdzielenia indeksu i konfliktów](workspaces.md).

### `genesis list`

```text
genesis list [--documents] [--workspace <alias>] [--tag <tagi>]... [--json]
genesis list --workspaces [--all] [--json]
```

```bash
genesis list --workspaces --all
genesis list workspaces --all --flatbuffers
genesis list --documents
genesis list --workspace biblioteka --tag drukarka-x,serwis --json
```

`--documents` wybiera dokumenty bieżącego projektu. Podanie `--workspace`, `--tag` lub samego `--json` także wybiera dokumenty. Filtr wymaga **wszystkich** tagów. `--workspaces` sprawdza zarejestrowane katalogi. `--all` uwzględnia niedostępne wpisy i wymaga `--workspaces`. Lista projektów nie przyjmuje filtrów dokumentów. Kolumna `SQLITE` informuje o obecności lokalnej bazy. `project sqlite --status` sprawdza zgodność wydań i podaje liczniki. Kolumna `GRAPH` podaje liczbę węzłów przypisanej generacji Neo4j. Kreska oznacza brak publikacji. Jej stan sprawdzisz przez `project indexes --status`. Dostępny jest też skrót `genesis list workspaces`.

### `genesis gc`

```text
genesis gc [--apply] [--json]
```

Zakres obejmuje lokalną instalację. `genesis gc` sprawdza generacje w Neo4j i odnotowuje pierwsze wykrycie nieużywanych danych. **`--apply` usuwa kwalifikujące się dane projekcji** po ponownym sprawdzeniu. Nie usuwa źródeł, historii Git ani lokalnej pamięci odpowiedzi AI. Najpierw przeczytaj [raport i zasady retencji](workspaces.md#sprzątanie).

## Dokumenty i wydania

### `genesis add`

```text
genesis add <plik> --id <id> [--tag <tagi>]... [--tex <plik.tex>]
```

Wczytuje jeden plik. Ścieżki są liczone od miejsca wywołania. Import zapisuje oryginał, metadane, tekst i dostępne osadzone obrazy. Działa lokalnie. Po zmianie źródła Genesis wycofuje poprzednie bloki z indeksu SQLite. Nowe bloki trafiają do niego przy publikacji Markdown.

| Opcja | Reguła |
| --- | --- |
| `--id` | Wymagany identyfikator o długości 1–128 znaków. Pierwszy znak to litera ASCII lub cyfra, dalej dopuszczalne są też `.`, `_` i `-`. UUID również pasuje. Kolejne wydanie dodawaj pod tym samym ID. |
| `--tag` | Dodaje tagi dokumentu do istniejących. Genesis usuwa skrajne spacje i powtórzenia, zamienia litery na małe. Możesz użyć `--tag drukarka-x,drukarka-y --tag serwis`. |
| `--tex` | Przy PDF-ie dołącza źródło TeX tego samego wydania. Analiza korzysta z TeX-a, PDF i jego obrazy pozostają dostępne. Samodzielny plik `.tex` podaj jako zwykłe wejście. |

```bash
genesis add ./serwis.md --id serwis --tag drukarka-x,serwis --workspace biblioteka --json
genesis add ./tom.pdf --tex ./tom.tex --id tom --workspace biblioteka
```

Wynik `imported` oznacza nowe wydanie. `existing` zwraca numer rozpoznanego wydania. Ponowne dodanie treści z historii nie przestawia aktywnego wydania na wcześniejsze. Jeśli chcesz tylko dodać tagi, ponów import tego samego pliku z `--tag`.

Obsługiwane formaty to PDF, TeX, DOC, DOCX, ODT, XLSX, XLSM, ODS, EPUB, TXT, MD, CSV, HTML/HTM, JSON i XML. PDF wymaga `pdftotext` i `pdfimages`, a DOC programu `wvWare`. Dla skanu bez tekstu stan `no_text` oznacza potrzebę dostarczenia warstwy tekstowej. [Formaty](features.md#jakie-pliki-można-dodać) · [Obrazy](media.md) · [Wzory](tex.md).

### `genesis history`, `genesis show` i `genesis diff`

```text
genesis history <id>
genesis show <id> --revision <n> [--sha256 <hex>] [--part markdown|original|tex|metadata|extraction]
genesis diff <id> --from <n> --to <m>
genesis diff <id> --knowledge [--from <n>] [--to <m>]
```

- `history` pokazuje commity dokumentu i jego analiz. Historię całego projektu zobaczysz w jego katalogu przez `git log --oneline`.
- `show` czyta wskazaną rewizję bez zmiany gałęzi. `--sha256` doprecyzowuje skrót źródła. Domyślnie dostajesz Markdown. Pozostałe części to oryginał, dołączony TeX, metadane i ekstrakcja. Wynik to surowa zawartość, także dla pliku binarnego.
- `diff` potrzebuje dwóch dodatnich numerów wydań. W JSON zwraca m.in. `patch` i identyfikatory commitów. **`--knowledge` przełącza na [porównanie wiedzy](#genesis-knowledge-delta)** z jego opcjami, wymaganiami i możliwością wywołania AI.

```bash
genesis history serwis --workspace biblioteka
genesis show serwis --revision 1 --workspace biblioteka
genesis show tom --revision 1 --part original --workspace biblioteka > kopia-r1.pdf
genesis diff serwis --from 1 --to 2 --workspace biblioteka --json
```

[Próba z dwoma wydaniami](features.md#dwa-wydania-bez-ai) · [Historia i przywracanie](git.md).

### Oryginalna strona PDF

```sh
genesis source page ID --workspace NAZWA --page 19
genesis source page ID --workspace NAZWA --page 19 --json
```

Podaj ID dokumentu oraz fizyczny numer strony od 1, łącznie z okładką. Genesis sprawdza aktualny oryginał PDF i wypisuje bezwzględną ścieżkę lokalnego PNG. `--json` zwraca też dokument, wydanie, numer strony, skróty SHA-256 i `cached`. Samo polecenie działa lokalnie i nie wywołuje AI. Do renderowania potrzebujesz `pdftoppm` z pakietu Poppler w `PATH`, także na Windows. Stan sprawdzisz przez `genesis doctor --json` w `capabilities.pdf_pages`.

[Akcja](../skills/genesis-source-page/SKILL.md) `source.page` przyjmuje `root`, `id` i `page`. Zwraca ścieżkę względną i bajty PNG (`png_base64` w JSON). Serwer wymaga `--write`, bo operacja może zapisać lokalny obraz. Pliki w `.genesis/pages/v1/<sha256-pdf>/` możesz odtworzyć z PDF. [Zasady wyboru stron przez AI](GenesisSchemas/structure/README.md#oryginalne-strony-i-układ) dotyczą uruchomienia analizy z dostawcą.

## Modele i skille

```text
genesis ai models [--workspace <alias>] [--provider codex|claude] [--json]
genesis ai status [--provider codex|claude] [--json]
genesis ai test --provider codex|claude [--model <model>] [--effort <poziom>] [--json]
genesis skills [--json]
```

| Polecenie | Wynik i koszt |
| --- | --- |
| `ai models` | Lokalne ustawienia dla poszczególnych etapów. Poza projektem pokazuje domyślne wartości. Dostępność modelu na koncie może się różnić. |
| `ai status` | Lokalny stan instalacji i logowania. Domyślnie sprawdza obu dostawców. |
| `ai test` | Jedno syntetyczne zadanie dla wskazanego dostawcy. Domyślnie używa jego modelu domyślnego. Może zużyć limit konta. |
| `skills` | Lista wbudowanych skilli, w tym instrukcji dotyczących Git. `--json` zwraca katalog akcji z parametrami i przypisanymi skillami. Instalację w projekcie odświeża `init`. |

### Wspólne opcje AI

Poniższe cztery opcje dotyczą `process`, `analyze`, `schema discover/review/enrich`, `knowledge review --auto`, `knowledge crosscheck --auto`, `knowledge discover/structural-discovery/temporal/temporal-discovery/reconcile/delta`, `diff --knowledge`, `ask` oraz `research`. W blokach składni przy tych poleceniach podano tylko dodatkowe opcje. Osobne zasady dotyczą `ai test` i układu `status --watch --ai`.

| Flaga | Działanie |
| --- | --- |
| `--provider codex\|claude` | Uruchamia lokalny klient wybranego dostawcy. Zwykle wynika z `ai.provider` w `genesis.init.json`, początkowo `codex`. |
| `--model <model>` | Nazwa lub identyfikator modelu. Jeśli pominiesz flagę, Genesis dobiera model dla etapu i dostawcy. |
| `--effort <poziom>` | `low`, `medium`, `high` lub `xhigh` zależnie od modelu. Profile etapów obsługują też `default`, które pozostawia wybór klientowi. |
| `--language <język>` | Język opisów i odpowiedzi, np. `pl` lub `en`. Cytaty zachowują brzmienie źródła. |

Jawne ustawienia `process` obejmują cały przebieg. Jeśli chcesz przypisać różne modele poszczególnym etapom, użyj [genesis.models.json](models.md). Przed uruchomieniem sprawdź ustawienia przez `genesis ai models --workspace biblioteka`.

**Przekazywanie danych.** W trybie dostawcy odpowiednie fragmenty, cytaty, pytania i opisy obiektów mogą trafić przez Codex CLI lub Claude Code do wybranej usługi. Koszt zależy od liczby wywołań, ponowień i modelu. `--json` zmienia format wyniku. Do zaplanowania pracy służy `plan`, do wymiany z bieżącym agentem [tryb agentowy](#tryb-agentowy).

## Plan i przetwarzanie

### `genesis plan`

```text
genesis plan [--until structure|knowledge] [--crosscheck off|strict|adaptive]
             [--group-size <n>] [--reconcile]
```

Pokazuje stan, przewidywane kroki i przybliżony rozmiar wejścia bez wywoływania dostawcy. Kolejka zmienia się po publikacji wyników. Szacunek nie uwzględnia wszystkich przyszłych grup, recenzji ani ponowień. `genesis process --dry-run` korzysta z tego samego planera.

### `genesis process`

```text
genesis process [--until structure|knowledge] [--crosscheck off|strict|adaptive] [--no-graph]
                [--group-size <n>] [--reconcile] [--workers <n>]
                [--batch-sections <n>] [--batch-bytes <n>] [--adaptive-batching]
                [--discovery-fallback] [--dry-run | --next [--review-series] [--expect-step <token>]]
```

Bez ograniczeń uruchamia albo wznawia pełny przebieg. **Automatycznie zatwierdza propozycje wiedzy**, także przygotowane wcześniej. Żeby przejrzeć je samodzielnie, zatrzymaj się na `--until knowledge`. Zwykła kolejność to struktura → przygotowanie schematu przy aktywnym profilu → ekstrakcja → uzgodnienie tożsamości i akceptacja → odkrywanie relacji → chronologia → porównanie wydań. Genesis pomija zbędne kroki i odświeża aktywne projekcje w miarę zmian.

| Opcje wspólne z `plan` | Zakres |
| --- | --- |
| `--until structure` | Struktura, walidacja i Markdown dokumentów z tekstem. |
| `--until knowledge` | Dodatkowo wymagane przygotowanie schematu i propozycje artefaktów w `knowledge/changes/`. Kończy przed przeglądem tożsamości. |
| `--crosscheck off\|strict\|adaptive` | Audyt przed przeglądem. Domyślnie `off`. `strict` sprawdza pełny zakres. `adaptive` dobiera fragmenty na podstawie tekstu i lokalnych powiązań. |
| `--group-size <n>` | Artefakty w grupie audytu, 1–100. Domyślnie 12 dla `strict`, 80 dla `adaptive`. |
| `--reconcile` | Dodaje pełne porównanie źródeł po Temporal. Domyślnie wyłączone. Temporal Discovery jest odrębnym poleceniem. |

| Tylko `process` | Jak używać |
| --- | --- |
| `--dry-run` | Podgląd bez uruchamiania analizy. |
| `--no-graph` | Pomija automatyczną publikację grafu na końcu tego przebiegu. |
| `--next` | Wykonuje pierwszy dostępny krok i kończy pracę. Jeden krok struktury lub ekstrakcji może objąć wiele dokumentów. Po strukturze automatycznie zbiera kompletne wyniki lokalnego wykrywania schematu (`local: true`). Krok `knowledge.review` może zatwierdzić propozycję. Opcja wyklucza `--dry-run`, `--until` i tryb agentowy. |
| `--expect-step <token>` | Tylko z `--next`. Sprawdza token wybranego kroku z pulpitu i odmawia startu po zmianie kolejki. Dla integracji Go token wylicza `WorkspaceStatus.NextToken()`. |
| `--review-series` | Tylko z `--next`, gdy plan zaczyna się od `knowledge.review`. Ocenia i automatycznie zatwierdza serię kolejnych propozycji ze startowego planu. Po każdej akceptacji aktualizuje odpowiednie strony Markdown i wpisy SQLite. Zatrzymuje się przed innym etapem. |
| `--workers <n>` | Limit jednoczesnych wywołań AI, 1–32, domyślnie 1. Obejmuje wszystkie dokumenty w tym przebiegu. |
| `--batch-sections <n>` | Limit sąsiednich sekcji na partię ekstrakcji, od 1 do 16. Domyślnie 4. |
| `--batch-bytes <n>` | Cel 1–64 000 bajtów na partię ekstrakcji, domyślnie 16 000. Cały blok może przekroczyć cel. |
| `--adaptive-batching` | Rozszerza obsługę partii podczas kontroli krzyżowej i porównywania wydań. Samo użycie tej flagi nie włącza audytu. Ekstrakcja wiedzy i [przegląd tożsamości](knowledge.md#równoległa-kontrola-scaleń) korzystają z partii domyślnie. |
| `--discovery-fallback` | W razie wyczerpania prób Relation Discovery pozwala na dodatkową próbę modelem `knowledge.verify` tego samego dostawcy. Tylko w trybie dostawcy. |
| `--parallel` | Podział pracy dla koordynatora w [trybie agentowym](#tryb-agentowy). |

W trybie dostawcy `process` automatycznie grupuje sekcje, dobiera model, rozpoznaje wartości i sprawdza wyniki wcześniejszych wersji. Trudne partie dzieli na mniejsze. Opcja `--workers` określa, ile niezależnych zadań może wykonywać równolegle. [Szczegóły partii i napraw](process.md#równoległe-partie-jednego-dokumentu).

**Przykład pracy etapami** — po każdej komendzie możesz sprawdzić wynik. Dwie ostatnie komendy uruchamiają AI, gdy w danym zakresie pozostała praca.

```bash
genesis plan --workspace biblioteka
genesis process --workspace biblioteka --until structure --workers 8
genesis process --workspace biblioteka --until knowledge --workers 8
```

Po sprawdzeniu propozycji wybierz `genesis process --workspace biblioteka --next` dla jednego kroku lub `genesis process --workspace biblioteka --workers 8` dla pełnego przebiegu. Po przerwaniu powtórz właściwe polecenie z tymi samymi ustawieniami modelu i partii. Możesz zmienić limit workerów.

## Stan i sterowanie

### `genesis status`

```text
genesis status [--json]
genesis status --watch [--workers <n>] [--ai [--provider codex|claude]]
genesis status --watch --json
genesis status --watch --a2ui [--ai [--provider codex|claude]]
```

`status` pokazuje stan dokumentów, kolejkę, postęp i liczniki. Samo otwarcie `--watch` nie uruchamia analizy. Uruchom podgląd w drugim terminalu.

```bash
genesis status --watch --workspace biblioteka --workers 8
```

| Klawisz | Efekt |
| --- | --- |
| `←`, `→`, `Tab` | Wybór etapu na pasku `FLOW` lub powrót do dokumentów. |
| `↑`, `↓` i `Enter` | Wybór dokumentu i jego szczegółów. Na dostępnym kroku `FLOW` klawisz `Enter` uruchamia ten krok w tle. Przy `Review` uruchamia AI i automatyczne zatwierdzanie [całej wyświetlonej serii](process.md#sterowanie-przebiegiem) wraz z aktualizacją stron Markdown. |
| `-`, `+` | Zmiana limitu w `WORKERS`. `LIVE` dotyczy aktywnego przebiegu, `NEXT` kolejnego startu z pulpitu. Zmniejszenie limitu pozwala dokończyć aktywne wywołania. |
| `p`, `r`, spacja | Pauza, wznowienie lub przełączenie. Pauza wstrzymuje pobieranie nowych partii. Przy zablokowanym Temporal Discovery użyj `r`, następnie `Enter`. |
| `b` | Mapa partii i szczegóły blokad. |
| `a`, `l` | Jednorazowe zlecenie układu AI lub powrót do układu lokalnego. |
| `q`, `Esc`, `Ctrl+C` | Zamyka podgląd. Proces analizujący dokumenty działa dalej. |

`--workers` przy `status` ustawia początkowy limit dla nowych kroków z interaktywnego pulpitu, 1–32, domyślnie 1. Podłączenie do działającego procesu zachowuje jego limit. `--ai` zleca raz rozmieszczenie paneli na podstawie zbiorczych metryk i wymiarów ekranu. `--provider` dotyczy tu jedynie układu.

`--watch --json` wysyła migawki stanu, `--watch --a2ui` komunikaty A2UI 1.0. Oba strumienie używają JSON Lines i nie mają sterowania klawiszami. Wybierz jeden format i pomiń `--workers`. `--json` wyklucza `--ai`. W potoku lub przy `TERM=dumb` zwykłe `--watch` wypisuje tekst. [Pełna instrukcja pulpitu](process.md#podgląd-w-terminalu).

## Analiza dokumentu

### `genesis analyze`

```text
genesis analyze <id> [--stage structure|knowledge|media]
genesis analyze <id> [--stage structure] --validate-only
genesis analyze <id> [--stage structure|knowledge] --parallel --prepare
genesis analyze <id> [--stage structure|knowledge] --parallel --submit <plik> --ticket <token> [--validate-only]
```

Pracuje na bieżącym wydaniu jednego dokumentu. Przyjmuje [opcje AI](#wspólne-opcje-ai) albo [wymianę z agentem](#tryb-agentowy). Dla wielu dokumentów i limitu `--workers` użyj `process`.

| Etap | Warunek i wynik |
| --- | --- |
| `structure`, domyślny | Tekst dokumentu. Tworzy strukturę w `projection-inputs/`, sprawdza pokrycie bloków, publikuje `documents/<id>/index.md` i sekcje. |
| `knowledge` | Bieżąca struktura. Zapisuje propozycję artefaktów, wzmianek, twierdzeń, relacji i dowodów w `knowledge/changes/`. Zatwierdzenie jest osobnym krokiem. |
| `media` | Osadzone obrazy i kontekst dokumentu. AI dopasowuje obrazy do sekcji na podstawie tekstu, podpisów i metadanych. Bez rozpoznawania pikseli i OCR. |

Samo `--validate-only` sprawdza zapisaną strukturę lokalnie. Z `--parallel --submit` sprawdza tablicę odpowiedzi bez publikacji. Pomiń `--validate-only` przy właściwym zapisie. `media` nie obsługuje `--parallel`. [Podział na części](agents.md#podział-pracy-i-kontrola-struktury) · [Kontekst obrazów](media.md).

```bash
genesis analyze serwis --workspace biblioteka --stage structure --provider codex
genesis analyze serwis --workspace biblioteka --validate-only
```

## Profile i schemat

### `genesis schema use` i `genesis schema show`

```text
genesis schema use <profile>
genesis schema show
```

`use` dodaje profile do konfiguracji bez uruchamiania AI. Dostępne są `generic`, `grants`, `legal`, `technical`, `literature`, `scientific` i automatyczny dobór `auto`. Nazwy oddziel przecinkami. `show` zwraca wersję, typy, identyfikatory propozycji i stan oceny. Pole `global_pending` w JSON może być prawdziwe nawet po ukończeniu wszystkich recenzji cząstkowych.

```bash
genesis schema use grants,legal --workspace nabor
genesis schema show --workspace nabor --json
```

Gdy rozmiar katalogu zablokował dodanie definicji, `genesis status` i `genesis schema show` pokazują osobne ostrzeżenie. Pole `schema_size_warning` w JSON podaje bieżący rozmiar aktywnego katalogu w bajtach, limit 96 000 bajtów, liczbę zablokowanych propozycji oraz liczbę różnych nazw typów i dokumentów, których dotyczą. Liczy się ostatnia decyzja dla każdej propozycji. W historii ma ona status `ambiguous` i autora `genesis`. Takie propozycje zakończyły już ocenę, więc liczba oczekujących może wynosić zero. Wiele propozycji może opisywać ten sam fakt. Wyszukaj `size limit` na liście w `genesis schema show`, aby sprawdzić ich identyfikatory.

### `genesis schema discover`, `genesis schema review` i `genesis schema enrich`

```text
genesis schema discover [--workers <n>]
genesis schema review [--workers <n>]
genesis schema enrich [--workers <n>]
```

Dostępne są [opcje AI](#wspólne-opcje-ai) lub [tryb agentowy](#tryb-agentowy). Limit `--workers` wynosi 1–32, domyślnie 1. Sprawdź najbliższy etap przez `genesis plan`.

1. `discover` zbiera propozycje z analizy struktury. AI sprawdza brakujące zakresy i nowe pojęcia ze szkiców. [Warunki wspólnego odczytu](profiles.md#kiedy-powstaje-nowa-wersja).
2. `review` ocenia partie do 20 propozycji, a następnie [cały katalog](profiles.md#globalny-przegląd-w-schema-review). Przy małym katalogu i jednej partii Codex lub Claude może wykonać obie oceny w jednym zadaniu. Wyniki znajdują się w `schemas/index.md` i `schemas/global-reviews/`.
3. `enrich` po rozszerzeniu schematu wyszukuje istotne sekcje wcześniejszych dokumentów. Uzupełnienia przechodzą przegląd wiedzy.

### `genesis schema override`, `genesis schema export` i `genesis schema import`

```text
genesis schema override <sha-propozycji>=<decyzja> --reason <tekst>
genesis schema export
genesis schema import <plik.json>
```

`override` przyjmuje pełny SHA-256 z `schema show` oraz `accept`, `reject` lub `ambiguous`. Uzasadnienie jest wymagane. Zmiana dotyczy definicji schematu. Fakty i tożsamości poprawiaj w przeglądzie wiedzy.

`export` wypisuje przenośny profil JSON bez historii i dowodów. `import` wczytuje i sprawdza plik, maksymalnie 1 MiB. Przykład zakłada dwa istniejące projekty i wolną nazwę pliku.

```bash
genesis schema export --workspace nabor > profil.json
genesis schema import profil.json --workspace nabor-kopia
```

[Próba z naborem](profiles.md) · [Kontrakt profilu](GenesisSchemas/profile/README.md).

## Decyzje i audyt

### `genesis knowledge review` i `genesis knowledge accept`

```text
genesis knowledge review <sha>
genesis knowledge review <sha> --auto
genesis knowledge review <sha> --override <przychodzący-uuid>=<cel> ... --reason <tekst>
genesis knowledge accept <sha> [--decisions <plik.json>]
```

| Wariant | Kiedy go użyć |
| --- | --- |
| `review` | Przegląd źródeł i kandydatów do scalenia. Po zatwierdzeniu zwraca historię decyzji. |
| `review --auto` | AI rozstrzyga kolizje tożsamości i **publikuje zaakceptowaną wiedzę**. Przyjmuje opcje AI lub wymianę z agentem. W obu krokach wymiany zachowaj `--auto`. |
| `review --override` | Korekta po akceptacji. Celem jest UUID dostępnego kandydata lub `separate`. Powtórz `--override` dla różnych przychodzących UUID i podaj wspólne `--reason`. Użyj osobno od `--auto`. |
| `accept` | Publikacja po ręcznym rozstrzygnięciu. Przy kolizjach `--decisions` wskazuje obiekt JSON mapujący każdy sporny przychodzący UUID na docelowy UUID. Wskazanie własnego UUID zachowuje odrębny obiekt. |

Te polecenia zwracają JSON. Zmienna `change` zawiera pełny skrót propozycji, a `incoming` przychodzący UUID z jej przeglądu. Drugie polecenie służy wyłącznie do korekty już zatwierdzonej propozycji i zmienia opublikowane karty.

```bash
genesis knowledge review "$change" --workspace biblioteka
genesis knowledge review "$change" --workspace biblioteka \
  --override "$incoming=separate" --reason "To inne urządzenie z tej samej serii."
```

[Historia decyzji i korekty](knowledge.md#sprawdzenie-i-zmiana-decyzji) · [Format przeglądu](GenesisSchemas/review/README.md).

### `genesis knowledge crosscheck`

```text
genesis knowledge crosscheck [--mode strict|adaptive] [--group-size <n>] [--workers <n>]
    (--plan | --auto [--reuse-from <model:effort,...>] | --prepare | --submit <plik> --ticket <token>)
```

Wybierz dokładnie jeden tryb. Osobny audyt kończy się raportem. Włączenie poprawek wymaga odrębnej decyzji.

| Tryb | Działanie |
| --- | --- |
| `--plan` | Lokalnie oblicza zakres, liczbę partii i pokrycie par artefakt–blok. |
| `--auto` | Wywołuje dostawcę z opcjami AI, sprawdza wyniki i publikuje raport w `knowledge/crosschecks/`. `--workers` od 1 do 32, domyślnie 4. |
| `--prepare` lub `--submit … --ticket …` | Wymiana planu i wyników z agentem. Zachowaj parametry grupowania. W tym trybie `--workers` steruje pracą lokalną. |

`--mode strict` obejmuje pełny materiał, domyślnie po 12 artefaktów. `--mode adaptive` selekcjonuje fragmenty lokalnie, domyślnie po 80 artefaktów. `--group-size` zmienia rozmiar grupy w zakresie 1–100. Tylko przy `--auto` opcja `--reuse-from` pozwala ponownie walidować zapisane partie z listy ustawień, np. `--reuse-from default:medium`. [Wznowienie z innym modelem](models.md) · [Koszty i pokrycie](crosscheck-cost.md).

```bash
genesis knowledge crosscheck --workspace biblioteka --mode strict --plan
genesis knowledge crosscheck --workspace biblioteka --mode adaptive --plan
```

### `genesis knowledge revise`

```text
genesis knowledge revise <sha> --patch <plik.json>
```

Tworzy poprawioną propozycję na podstawie zweryfikowanego raportu. W pliku `report` oznacza nazwę katalogu raportu, `include` zawiera numery wybranych uwag od 1. Wynikiem jest JSON z nową propozycją. Do kolejnego `review` i `accept` użyj **nowego** skrótu. [Dopuszczalne poprawki i przebieg](knowledge.md).

## Relacje, czas i zmiany

### `genesis knowledge discover`, `genesis knowledge structural-discovery`, `genesis knowledge temporal` i `genesis knowledge reconcile`

```text
genesis knowledge discover [--plan] [--workers <n>] [--discovery-fallback]
genesis knowledge structural-discovery [--plan] [--workers <n>]
genesis knowledge temporal [--workers <n>]
genesis knowledge reconcile [--workers <n>]
```

Te polecenia, `knowledge temporal-discovery` i `knowledge delta` obsługują [opcje AI](#wspólne-opcje-ai), [tryb agentowy](#tryb-agentowy) oraz `--workers` w zakresie 1–32, domyślnie 1.

| Polecenie | Wynik |
| --- | --- |
| [discover](GenesisSchemas/discovery/README.md) | Relacje między dokumentami. Podgląd pokazuje liczbę porównań i zadań po ich połączeniu. Braki w hierarchii wykrywa lokalnie, a przypisania uzupełnia `structural-discovery`. Przyjęte wyniki są oznaczone `inferred`. `--plan --json` pokazuje lokalnie liczbę grup, braki i UUID kandydatów na rodziców. `--discovery-fallback` pozwala ponowić najtrudniejsze grupy modelem weryfikującym. |
| [structural-discovery](GenesisSchemas/structural-discovery/README.md) | Analizuje karty bez rodzica na podstawie układu dokumentu, proponuje brakujące sekcje i grupy oraz poddaje ścieżki niezależnej recenzji. [Globalna recenzja](GenesisSchemas/structural-global-review/README.md) porównuje wynik wszystkich partii i sprawdza proponowane korekty. `--plan` rozróżnia brak pracy i globalną ocenę wcześniejszego raportu bez ponawiania partii. |
| [temporal](GenesisSchemas/temporal/README.md) | Zdarzenia, przedziały i kolejność z dowodami. Po zmianie zbioru Genesis wykorzystuje ponownie poprawne wyniki niezmienionych partii. Odczyt przez `timeline` i `projections/chronology/index.md`. |
| [reconcile](GenesisSchemas/reconcile/README.md) | Opcjonalne porównanie twierdzeń, relacji i dat dotyczących wspólnego obiektu w różnych źródłach. Zakres oszacujesz przez `genesis plan --reconcile`. |

**Ręczna korekta** jest dostępna dla czterech powyższych poleceń oraz `knowledge temporal-discovery`. Dodaj `--override <uuid>=<decyzja> --reason <tekst>`. Możesz powtórzyć `--override` dla różnych UUID. Użyj identyfikatorów z właściwego raportu, bez dostawcy, zadania agenta i opcji naprawy.

- Dla `discover`, `structural-discovery`, `temporal` i `temporal-discovery` wybierz `accept`, `reject` lub `ambiguous`.
- Dla `reconcile` wybierz `conflict`, `changed`, `compatible`, `equivalent`, `ambiguous` lub `unrelated`.

### `genesis knowledge temporal-discovery`

```text
genesis knowledge temporal-discovery [--plan] [--workers <n>]
genesis knowledge temporal-discovery --retry-blocked [--expect-run <run-id>] [--plan] [--workers <n>]
```

Uruchamiaj po Temporal. To opcjonalna analiza podobnych opisów zdarzeń, kolejności, granic czasowych, konfliktów i wątków. `--plan` liczy grupy lokalnie. Bez `--plan` Genesis może zlecić AI odkrywanie i recenzję. Przyjęte wyniki pojawiają się w `timeline` i `projections/chronology/discovery.md`.

Przy `BLOCKED` sprawdź ostatni przebieg, potem zdecyduj o ponowieniu. Ostatnie polecenie może przekazać dane poprzedniemu dostawcy.

```bash
genesis status --workspace biblioteka --json
genesis knowledge temporal-discovery --workspace biblioteka --retry-blocked --plan
genesis knowledge temporal-discovery --workspace biblioteka --retry-blocked --workers 8
```

`--retry-blocked` wymaga zgodności ostatniego przebiegu, wejść i zachowanych odpowiedzi. Odtwarza dotychczasowe ustawienia AI. Pomiń flagi modelu, języka, dostawcy, agenta i korekty. Opcjonalne `--expect-run` porównuje `progress.run_id` z oczekiwanym ID przed ponowieniem. [Zasady naprawy](GenesisSchemas/temporal-discovery/README.md#ponowienie-zablokowanych-partii).

### `genesis knowledge delta`

```text
genesis knowledge delta <id> [--from <n>] [--to <m>] [--workers <n>]
```

Odpowiednik `genesis diff <id> --knowledge`. Porównuje zatwierdzoną wiedzę tego samego dokumentu. `--to` domyślnie wskazuje bieżące wydanie, `--from` poprzednie zatwierdzone przed wybranym `--to`. Numery muszą rosnąć. Przy pierwszym zatwierdzeniu bez poprzednika możliwy jest wynik `no_previous_revision`. [Operacje raportu](GenesisSchemas/knowledge-delta/README.md).

## Projekcje i indeksy

[Przewodnik po projekcjach](projections.md) pokazuje na przykładzie chronologii, jak zainstalować definicję, zbudować pliki, opcjonalnie dodać adnotacje AI i odczytać spójny wynik w aplikacji.

### Definicje i biblioteki

[Projektowanie, dziedziczenie i wdrożenie](projection-designer.md) · [Format i przykład JSON](GenesisSchemas/projection-definition/README.md)

```text
genesis project registry
genesis project use <id[@wersja]> [--plan] [--migrate] [--allow-ai | --disable-ai]
genesis project import <plik> [--plan] [--migrate] [--allow-ai | --disable-ai]
genesis project import <id> --from <workspace> [--plan] [--migrate] [--allow-ai | --disable-ai]
genesis project export <id[@wersja]> [--out <plik>]
genesis project design <id> --prompt <cel> [--version x.y.z] [--base <id@wersja>] [--profile <profile>] [--auto] [--apply]
genesis project review <id> [--prompt <cel>] [--workers <n>]
genesis project enhance <id> --version x.y.z [--prompt <cel>]
```

Wszystkie przyjmują `--workspace` i `--json`. `registry` wskazuje pochodzenie, wybraną wersję, tryb automatyczny i użycie AI. `use` instaluje wybraną definicję ze wszystkimi zależnościami. `import` wczytuje definicję lub kompletny pakiet. Przy `--from` nazwę źródła podaj w rejestrze workspace, a `--workspace` wskazuje cel. `export` bez `--out` wypisuje JSON. Przy `--out` tworzy nowy plik. `--plan` dla importu i wyboru wersji jest podglądem zmian. `--migrate` pozwala zastąpić istniejące przypięcie inną wersją. `--allow-ai` i `--disable-ai` zarządzają lokalną zgodą na modele w automatycznej budowie danego pakietu.

`design` przygotowuje propozycję, domyślnie `1.0.0`. `--base` wybiera rodzica, `--profile` przyjmuje nazwy profili rozdzielone przecinkiem, `--auto` włącza aktualizację po zatwierdzeniu wiedzy. `--apply` instaluje propozycję bez wymuszania migracji. `review` sprawdza aktualny opublikowany zestaw w 1–32 wątkach, domyślnie 4. `enhance` korzysta z recenzji bieżącej generacji lub dodatkowego celu i zapisuje propozycję o wyższym numerze wersji.

Te trzy polecenia domyślnie korzystają z AI. Wspólne opcje dostawcy to `--provider codex|claude`, `--model`, `--effort` i `--language`. Do obsługi we własnym agencie użyj `--prepare`, a następnie zastąp tę opcję przez `--submit <plik> --ticket <hash>` z tymi samymi pozostałymi argumentami. Odpowiedź `task` zawiera kolejne zadanie. Wyniki `proposed` i `reviewed` zawierają `path`. Wynik `installed` lub `current` po `--apply` potwierdza przypięcie.

### Publikowanie zestawów projekcji

```text
genesis project init NAZWA_LUB_KATALOG [--workspace NAZWA] [--from PLIK] [--no-git]
genesis project publish KATALOG [--workspace <nazwa>] [--plan] [--rebuild]
genesis project list [--workspace <nazwa>] [--json]
genesis project build <nazwa> [--workers <n>] [--backend none|neo4j] [--plan] [--rebuild] [--ai]
genesis project status <nazwa>
genesis project read <nazwa> <plik>
genesis project read <nazwa> --query <fraza> [--limit <n>]
```

[Projection SDK i Runtime](projection-sdk.md) publikują razem pliki oraz wybrane indeksy. `project list` wyświetla wbudowane definicje i wybrane definicje bibliotek. Przy pierwszej budowie wspólnego wzoru przypnij go przez `project use`. Polecenie `project init NAZWA` tworzy [projekcję workspace](projection-sdk.md#projekcje-w-repozytorium-workspace) w `projections/NAZWA/`. Dla [samodzielnych projekcji](projection-sdk.md#samodzielna-projekcja) użyj `project init` i `project publish`. Cele `catalog` i `relations` produkują odpowiednio `catalog.gfb` i `relations.gfb`. Cel `knowledge` buduje oba i dodaje `index.md`.

```bash
genesis project list
genesis project build knowledge --plan
genesis project build knowledge --workers 2
genesis project status knowledge --json
genesis project read knowledge index.md
genesis project build knowledge --backend neo4j
genesis project read knowledge --query "raport" --limit 5 --json
```

| Opcja | Znaczenie |
| --- | --- |
| `--plan` | Pokazuje kolejność, zakres ponownego użycia i zależności bez publikacji. |
| `--workers` | Od 1 do 32 jednoczesnych definicji, domyślnie 4. |
| `--backend` | Przy pierwszym uruchomieniu domyślnie `none`, później ostatni wybór dla tego celu. `neo4j` dołącza publikację grafu. Ustawienie dotyczy tylko tej publikacji. |
| `--rebuild` | Wymusza ponowne zbudowanie całego zestawu. Wznawiając przerwany rebuild, powtórz tę opcję. |
| `--ai` | Włącza pojedynczą budowę semantyczną z opcjami `--provider`, `--model`, `--effort` i `--language`. Dane do adnotacji trafiają do dostawcy. |
| `--query` i `--limit` | Wyszukiwanie w opublikowanych indeksach zamiast odczytu pliku. Od 1 do 200 trafień na bazę, domyślnie 12. |

`project status` pokazuje `unpublished`, `current` lub `stale` oraz porównanie HEAD i opublikowanego commita. `project read` czyta wskazany plik z ostatniego opublikowanego zestawu, także po zmianie HEAD. Z `--json` sprawdzaj `generation`, `published_commit` i `origin`. Po błędzie powtórz tę samą komendę budowy. Sprawdzone kroki mogą zostać wznowione z dysku. Wbudowane definicje działają bez wysyłania treści do dostawcy AI.

### `genesis project markdown` i `genesis project media`

```text
genesis project markdown <id>
genesis project media <id>
```

`markdown` odtwarza widok dokumentu z zapisanej struktury, np. po aktualizacji formatu. `media` ponownie wydobywa obrazy z bieżącego wydania do `documents/<id>/media/`. Oba działają lokalnie. Dopasowanie obrazów do tekstu zlecisz osobno przez `analyze <id> --stage media`.

### `genesis project knowledge`

```text
genesis project knowledge [--plan] [--rebuild]
```

Buduje widoki zatwierdzonej wiedzy w `projections/`. Domyślnie wykorzystuje niezmienione strony. `--rebuild` przelicza wszystkie strony, `--plan` pokazuje zakres zmian bez publikacji. [Budowa i aktualizacja widoków](navigation.md#budowa-i-aktualizacja).

### `genesis project sqlite`, `genesis rg` i `genesis outline`

```bash
genesis project sqlite [--status | --rebuild] [--workspace <nazwa>]
genesis rg <tekst> [--engine auto|rg|sqlite|go] [--limit 1..1000]
genesis outline <ścieżka-w-projekcie.md>
```

[SQLite FTS5](markdown.md) przechowuje lokalną projekcję plików Markdown. Bez opcji `project sqlite` synchronizuje zmiany. `--status` sprawdza pokrycie, a `--rebuild` odtwarza bazę. `rg` znajduje dosłowną frazę w wierszach, domyślnie do 50 wyników. `auto` używa ripgrep, a gdy go brakuje, skanuje pliki w Go. `outline` pokazuje nagłówki z numerami wierszy oraz odsyłacze w obu kierunkach.

### `genesis project indexes`

```text
genesis project indexes [--backend neo4j] [--rebuild]
genesis project indexes --after-analysis [--expect-sources <sha256>]
genesis project indexes --status
genesis project indexes --disable
```

Po uruchomieniu [lokalnej usługi Neo4j](indexes.md) wywołanie bez opcji publikuje lub odświeża graf bieżącego projektu.

| Opcja | Działanie |
| --- | --- |
| `--backend` | Jedyna dostępna wartość `neo4j` jest domyślna. Graf odwzorowuje strukturę dokumentów, karty, twierdzenia, relacje i odsyłacze do źródeł. |
| `--rebuild` | Buduje nową generację grafu od początku. |
| `--after-analysis` | Wymaga gotowej analizy, zatwierdzonych rewizji i spójnego zapisu Git. Opcjonalne `--expect-sources` przypina paczkę. Przerwa w działaniu usługi odracza publikację. |
| `--status` | `current` oznacza zgodność, `stale` wymaga odświeżenia, `offline` oznacza niedostępność Neo4j, `deferred` oczekiwanie na synchronizację, `disabled` brak aktywnej generacji. Przy problemie z połączeniem możliwy jest błąd wykonania. |
| `--disable` | Wyłącza automatyczną publikację do następnej ręcznej budowy. Usuwa lokalne wskazanie generacji i oczekujące zlecenie dla projektu. Graf pozostaje w bazie do czasu sprzątania. SQLite działa dalej. |

`--status` i `--disable` to odrębne operacje. Każdą wykonuj bez `--backend` i `--rebuild`. Żeby potwierdzić aktualność grafu po analizie, sprawdź status, wybrany backend i fazę. Faza `source` oznacza źródła, `draft` otwarte propozycje, `accepted` zatwierdzoną wiedzę. `current` może dotyczyć również fazy roboczej.

```bash
genesis project indexes --status --json
genesis project knowledge --plan
```

### `genesis project validate`

```text
genesis project validate [--workspace <alias>] [--commit <SHA|HEAD>]... [--indexes] [--query <tekst>]... [--limit N] [--json]
```

[Walidator](validation.md) porównuje wynik przyrostowej publikacji z pełną odbudową z końcowego commita. Sprawdza też opublikowane widoki, kolejność trafień i ponowienie bez zmian. Czyta zapisane w Git dane zatwierdzonej wiedzy. Pomija lokalne zmiany i nie uruchamia dostawcy AI.

| Opcja | Działanie |
| --- | --- |
| `--commit` | Domyślnie przechodzi przez zmiany zatwierdzonej wiedzy i syntez do `HEAD`. Własne punkty podaj od najstarszego do najnowszego. `--commit HEAD` ogranicza próbę do jednego stanu. |
| `--indexes` | Buduje dwie niezależne projekcje w przygotowanym Neo4j. Porównuje węzły, relacje oraz odpowiedzi na zapytania. Usuwa dane próby przy wyjściu. |
| `--query` | Jedno zapytanie na wystąpienie opcji. Domyślnie używa nazwy pierwszego zatwierdzonego artefaktu. |
| `--limit` | Porównuje do 12 trafień na zapytanie i tryb. Zakres 1–200. |
| `--json` | Zwraca pomiary, skróty i różnice na standardowym wyjściu. Postęp trafia do stderr. |

Kod wyjścia `0` oznacza zgodność. Przy różnicach polecenie zwraca raport `failed` i kod `1`. Błąd wykonania również kończy się kodem `1`, z komunikatem na stderr.

## Instancje projekcji

[Przykład od początku do końca, typy pól, statusy i migracje](instances.md). Wszystkie poniższe polecenia przyjmują `--workspace nazwa` i domyślnie zwracają JSON. `genesis instance <polecenie> --help` wyświetla dostępne opcje.

```text
genesis instance list
genesis instance create ID --projection NAME [--schema FILE] [--actor NAME]
genesis instance read ID [--path FIELD]
genesis instance update ID --revision N [--values FILE | --set JSON] [--complete] [--actor NAME]
genesis instance record ID --revision N --event TYPE [--note TEXT] [--actor NAME]
genesis instance history ID [--limit N] [--offset N]
genesis instance impact ID --path FIELD
genesis instance impact ID [--schema FILE] [--semantic] [--ai | --prepare]
genesis instance impact --projection NAME [--schema FILE]
genesis instance graph-context ID [--view base|extension|merged] [--target NODE ...] [--query TEXT] [--budget N]
genesis instance ask ID --query TEXT [--view base|extension|merged] [--target NODE ...] [--ai | --prepare]
genesis instance generate ID --intent TEXT [--target NODE ... | --target-type TYPE [--limit N] [--offset N] | --path FIELD] [--ai | --prepare]
genesis instance generate ID --plan FILE [--submit REVIEW --ticket TOKEN | --apply --revision N]
genesis instance context ID --path FIELD [--mode static|hybrid|agentic] [--intent TEXT] [--include-history]
genesis instance extract ID [--path FIELD] [--pending-only] [--limit N] [--watch --ai] [--actor NAME]
genesis instance validate ID [--path FIELD] [--semantic] [--mode static|hybrid] [--intent TEXT] [--include-history] [--actor NAME]
genesis instance migrate ID [--schema FILE] [--apply --revision N --migration TOKEN] [--actor NAME]
genesis instance graph read ID [--view base|extension|merged]
genesis instance graph add-node ID --revision N --type TYPE --label LABEL [--description TEXT] [--id ID]
genesis instance graph add-edge ID --revision N --from NODE --to NODE --predicate TEXT [--id ID]
genesis instance graph annotate ID --revision N --target NODE --key KEY --value TEXT [--id ID]
genesis instance graph remove ID --revision N --id ELEMENT
genesis instance graph export ID [--view base|extension|merged] [--format json|html] [--out FILE]
genesis instance graph sync ID
```

[Generowanie i ocena zmian](instances.md#generowanie-dodatków-i-odpowiedzi) działają w dwóch etapach. Zapis wymaga osobnego `--apply`. Polecenia `instance ask`, `instance generate` i `instance impact ID --semantic` przyjmują `--budget` i opcje agenta. Samo `instance impact ID` porównuje publikacje lokalnie.

CLI domyślnie tworzy [osobne repozytorium instancji](instances.md#osobne-repozytorium-instancji) w `instances/ID/`. Aby wskazać inne ścieżki, użyj `--project-dir KATALOG` oraz `--instance-dir KATALOG`. Przy tworzeniu instancji można wyłączyć inicjalizację Git przez `--no-git`.

[Graf rozszerzeń instancji](instances.md#graf-rozszerzeń-instancji) korzysta z tej samej rewizji co formularz. Zmiany grafu przyjmują `--actor NAME` i `--neo4j`. Przy dodawaniu obiektu lub relacji można kilka razy podać `--property klucz=wartość`. Odczyt i eksport domyślnie łączą obie warstwy. Eksport wypisuje wynik na standardowe wyjście albo tworzy nowy plik.

`context`, `extract` i `validate` przyjmują również `--budget N`, wielokrotne `--exclude FIELD`, `--revision N` i opcje agenta. Wybierz `--prepare`, `--submit FILE --ticket TOKEN` albo `--ai` z opcjonalnymi `--provider`, `--model`, `--effort` i `--language`. `context` używa AI wyłącznie w trybie `agentic`. Przy `validate` wybór agenta lub dostawcy włącza analizę semantyczną. Samo `validate` wykonuje lokalne kontrole. Wynik `issues` to poprawnie wykonana kontrola z uwagami.

`--limit` wynosi domyślnie 100 zdarzeń lub 32 pola, maksymalnie 1000. `--watch` przetwarza tylko kolejkę w bieżącym procesie, do przerwania przez Ctrl+C. Wymaga `--ai` i każdorazowo pobiera aktualną rewizję.

## Wyszukiwanie i nawigacja

### `genesis search` i `genesis retrieve`

```text
genesis search <fraza> [--with-links] [--type <typ>] [--limit <n>] [--offset <n>]
genesis retrieve <fraza> [--limit <n>] [--draft] [--markdown]
```

`search` wyszukuje tekstowo w zatwierdzonych kartach i sekcjach. `--type` filtruje artefakty po typie, np. `Character`. `retrieve` wykorzystuje nazwy, aliasy, tekst i połączenia w aktualnym grafie. Trafienie w twierdzenie prowadzi do bloku źródłowego i może zawierać `assertion_id`. Bez aktualnego indeksu korzysta z plików. Domyślny limit to 12 trafień, `--limit` przyjmuje wartości 1–200. `--draft` dołącza materiały robocze. W `retrieve` i `context` opcja [`--markdown`](markdown.md) wyszukuje lokalnie bloki źródłowe, także przed zatwierdzeniem. W JSON sprawdź `via`, `draft`, `path`, `revision` i `block`.

### `genesis graph`

```text
genesis graph <nazwa-lub-alias-lub-uuid> [--depth <n>] [--branches <n>] [--limit <n>]
              [--kind all|relation|inferred] [--direction both|in|out]
              [--relation <tekst>] [--document <id>] [--quotes] [--workspace <nazwa>] [--json]
```

```bash
genesis graph UUID --depth 2
genesis graph UUID --relation zawiera --quotes
```

[Drzewo powiązań w Neo4j](graph.md) pokazuje zatwierdzone relacje między kartami. Komenda wymaga aktualnego grafu. Dopasowuje całą nazwę, alias lub UUID. Przy kilku pasujących kartach wypisuje UUID do wyboru. Dla luźnego hasła zacznij od `genesis search` lub `genesis retrieve`.

| Opcja | Działanie |
| --- | --- |
| `--depth` | Maksymalna liczba przejść od korzenia. Domyślnie 1, zakres 1–5. |
| `--branches` | Liczba relacji na kartę. Domyślnie do 5, zakres 1–200. |
| `--limit` | Łączny limit relacji. Domyślnie 30, zakres 1–200. |
| `--kind` | `relation` oznacza relacje bezpośrednie, `inferred` zatwierdzone wnioski. Domyślnie `all`. |
| `--direction` | `in` oznacza relacje przychodzące, `out` wychodzące. Domyślnie `both`. Kierunek jest liczony względem rodzica na każdym poziomie. |
| `--relation` | Fragment nazwy relacji, bez rozróżniania wielkości liter. |
| `--document` | Co najmniej jeden dowód relacji musi pochodzić ze wskazanego dokumentu. W wyniku pozostają wszystkie przesłanki. |
| `--quotes` | Dodaje cytaty zweryfikowane w Markdown, wydania, numery bloków oraz ścieżki sekcji. |

W JSON pole `root.children` zawiera gałęzie, `sources` wskazuje dowody, a `truncated` sygnalizuje ograniczenie wyniku. `reference: true` oznacza powrót do odwiedzonej karty. Do stronicowania lub odczytu bez Neo4j służy `genesis relations`.

### `genesis artifact`, `genesis relations` i `genesis timeline`

```text
genesis artifact <uuid> [--limit <n>] [--offset <n>]
genesis relations <uuid> [--depth <n>] [--limit <n>] [--offset <n>]
genesis timeline [uuid] [--chronological] [--from <rok>] [--to <rok>] [--limit <n>] [--offset <n>]
```

Dla `search`, `artifact`, `relations` i `timeline` domyślny `--limit` to 20, minimum 1. `--offset` pomija wyniki od początku, domyślnie 0. Przy kolejnych stronach zwiększaj przesunięcie o limit.

- `artifact` otwiera kartę, aliasy, historię decyzji i twierdzenia.
- `relations` przechodzi przez powiązania w obu kierunkach. `--depth` ma minimum 1 i domyślnie wynosi 1.
- `timeline <uuid>` porządkuje wystąpienia według miejsca w tekście. Bez UUID, z `--chronological` lub po wskazaniu granicy roku pokazuje zdarzenia z Temporal. `--from` i `--to` ograniczają lata włącznie, w zakresie 1–9999. Chronologia może zawierać przyjęte wnioski Temporal Discovery.

### `genesis context`

```text
genesis context <fraza-lub-uuid> [--type <typ> | --markdown] [--budget <tokeny>]
```

Zwraca Markdown z dowodami dla agenta. Dodatni `--budget` domyślnie wynosi 4000 szacowanych tokenów, po cztery znaki Unicode na token. Przy wyjściu tekstowym statystyki trafiają do `stderr`. Filtr typu wybiera artefakty określonej klasy. [Nawigacja po wiedzy](navigation.md).

Podczas pracy w katalogu workspace wyszukaj hasło z własnych materiałów. W kolejnych poleceniach zastąp `UUID` identyfikatorem wybranej karty.

```bash
genesis search "filtr"
genesis retrieve "kiedy wymienić filtr" --limit 5
genesis artifact UUID
genesis relations UUID --depth 2 --limit 10
genesis timeline UUID --chronological
genesis context "filtr" --budget 1200
```

## Pytania do AI

### `genesis ask` i `genesis research`

```text
genesis ask <pytanie> [--budget <tokeny>] [--with-links | --markdown [--expect-sources <sha256>]]
genesis ask <pytanie> --hybrid [--budget <tokeny>] [--expect-sources <sha256>]
genesis ask <pytanie> --instance ID [--view base|extension|merged] [--target NODE ...] [--budget N]
genesis research <pytanie> [--budget <tokeny>] [--rounds <n>] [--timeout <czas>] [--trace]
```

Opcja `--with-links` rozszerza `ask` o [bezpośrednie zależności](workspaces.md#połączenia-workspace). Wariant `ask --instance` przekazuje wybrany widok grafu dostawcy, domyślnie z prywatnymi dodatkami. Opcja `--prepare` przygotowuje zadanie lokalnie. Oba warianty wykluczają `--refine`.

Wariant [`ask --hybrid`](ask.md#pytanie-z-planem-i-grafem) najpierw planuje zapytania w językach źródeł. Łączy FTS5 i dostępny graf z odczytem Markdown. W ostatnim wywołaniu z `--submit` powtórz przez `--queries` pełny obiekt planu.

Wariant `ask --markdown` wybiera bloki lokalnie, wraz z materiałami przed zatwierdzeniem. `--prepare` zwraca jedno zadanie. Przy odpowiedzi podaj `--ticket` i `--submit`. W tym wariancie pomiń `--queries` i `--refine`. Flaga `--expect-sources` pozwala ograniczyć pytanie do [określonej paczki](markdown.md#kontrola-wydania).

Oba polecenia przyjmują [opcje AI](#wspólne-opcje-ai) lub [tryb agentowy](#tryb-agentowy). Domyślnie korzystają z zatwierdzonych źródeł bieżących wydań i pozostawiają wiedzę bez zmian. W trybie dostawcy pytanie, wybrane dane katalogu i fragmenty trafiają do modelu.

| Opcja lub tryb | Kiedy użyć |
| --- | --- |
| [ask](ask.md) | Konkretne pytanie. Model układa plan wyszukiwania i odpowiada z cytatami, a Genesis sprawdza ich adresy i treść. |
| [research](research.md) | Porównanie lub hipoteza wymagająca kolejnych odczytów. Osobny krok weryfikuje poparcie każdego twierdzenia. |
| `--budget` | `ask` dla dokumentów [dobiera budżet](ask.md#ile-tekstu-trafia-do-odpowiedzi) do planu i źródeł, maksymalnie 12 000 szacowanych tokenów. `research` i `ask --instance` domyślnie mają limit 12 000. Dodatnia wartość ustawia stały limit. Łączne zużycie uwzględnia też instrukcje, planowanie, odpowiedzi i recenzję. |
| `--rounds` | Tylko `research`. Od 1 do 6 rund wyszukiwania, domyślnie 3. Odpowiedź i weryfikacja są osobnymi krokami. |
| `--timeout` | Tylko `research`. Dodatni czas pojedynczego uruchomienia, np. `90s`, domyślnie `5m`. |
| `--trace` | Tylko `research`. Wypisuje na `stderr` etapy, hasła, sposób wyszukiwania i liczbę bloków. |

```bash
genesis ask "Jak często trzeba wymieniać filtr?" --language pl
genesis research "Porównaj zalecenia konserwacji w obu instrukcjach." --rounds 3 --trace
```

W JSON sprawdź `status` (`answered`, `partial` lub `insufficient`), `sources` i `omitted_blocks`. W `research` dodatkowo `verified` i `rejected_claims`. Przy zadaniu twórczym najpierw ustal przebieg wydarzeń ze źródeł, potem oddziel dopisane dialogi od cytatów.

## Doskonalenie wiedzy

[Pełny przebieg i model uprawnień](refinement.md). Każde polecenie `refine` przyjmuje `--workspace nazwa` i zwraca JSON. `ask` i `research` przyjmują opcję `--refine`, która kolejkuje adresy cytowanych bloków. W trybie agentowym podaj ją przy ostatnim wywołaniu.

```text
genesis refine list [ID]
genesis refine registry
genesis refine propose --file change.json
genesis refine discover [--document DOC --block N] [--focus UUID]
genesis refine discover --instance INSTANCE --path FIELD
genesis refine review ID
genesis refine run --mode off
genesis refine run [--mode propose-only|auto-review|auto-apply|autonomous] --ai [--limit N] [--budget N]
genesis refine accept ID --reason TEXT
genesis refine reject ID --reason TEXT
genesis refine reopen ID --reason TEXT
genesis refine withdraw ID --reason TEXT
```

`discover` i `review` bez dostawcy zwracają zadanie (`--prepare`). Odpowiedź przekaż przez `--ticket TOKEN --submit FILE`. Opcja `--ai` wybiera dostawcę. Te dwa polecenia i `run` przyjmują `--budget`, `--provider`, `--model`, `--effort` i `--language`. W `run` nadpisanie modelu i wysiłku dotyczy wykrywania. Recenzent ma oddzielną konfigurację `refine.review`. Domyślne limity wynoszą 8000 szacowanych tokenów wejścia i 4 wywołania. Uruchomienie `run` bez trybu wybiera `propose-only`. `registry` działa też poza workspace.

## Tryb agentowy

Pozwala wykorzystać bieżącego agenta bez uruchamiania dodatkowego klienta AI przez Genesis. Agent może otrzymać pełną treść dokumentów. Pliki zadań i odpowiedzi przechowuj prywatnie. **`--prepare` może zapisać gotowe etapy lokalne**, a przyjęcie odpowiedzi może opublikować wynik. Do samego podglądu służą `plan` i opcje `--plan` właściwych poleceń.

### Zwykła wymiana

1. Wykonaj polecenie z `--prepare`. Jeśli wynik zawiera `task`, przekaż agentowi `task.prompt` i `task.schema`.
2. Zapisz samą odpowiedź agenta jako JSON zgodny ze schematem. Powtórz polecenie z `--submit <plik> --ticket <token>`, używając pełnego `task.ticket`. Pomiń `--prepare`.
3. Jeżeli otrzymasz następne zadanie, użyj jego nowego tokenu. Zachowaj workspace, identyfikatory, język, zakres i pozostałe ustawienia. Pomiń `--provider` i `--effort`. Po zmianie danych przygotuj zadanie ponownie.

Dotyczy `analyze`, `process`, `schema discover`, `schema review`, `schema enrich`, `knowledge review --auto`, `knowledge discover`, `knowledge temporal`, `knowledge temporal-discovery`, `knowledge reconcile` i `knowledge delta`. Dla `process` pomiń opcje grupowania dostawcy, `--discovery-fallback`, `--dry-run` i `--next`. Przy `process` i `analyze` koordynator może dodać `--parallel` do obu wywołań i obsłużyć `task.parts` w kolejności źródłowej.

```bash
genesis analyze serwis --workspace biblioteka --stage structure --prepare
# Po utworzeniu odpowiedzi ustaw ticket na wartość task.ticket z poprzedniego wyniku.
genesis analyze serwis --workspace biblioteka --stage structure --submit answer.json --ticket "$ticket"
```

### Różnice przy audycie i pytaniach

| Polecenie | Wymiana |
| --- | --- |
| [knowledge crosscheck](knowledge.md#kontrola-przez-zewnętrznego-agenta) | `--prepare` zwraca `plan` i `ticket` na najwyższym poziomie. Prześlij komplet ocen przez `--submit checks.json --ticket "$ticket"`. Pomiń `--auto` i ustawienia dostawcy. |
| [ask](ask.md#praca-w-bieżącej-sesji) | Po `--prepare` odeślij plan przez `--submit plan.json --ticket "$ticket1"`. Przy odpowiedzi użyj `--queries plan.json --submit answer.json --ticket "$ticket2"`. |
| [research](research.md#obsługa-bez-osobnego-dostawcy) | Po `--prepare` zachowaj cały wynik `pending`. Podawaj `--state pending.json --submit reply.json`, opcjonalnie `--ticket <token>`. W każdej rundzie zastąp stan ostatnim pełnym wynikiem. Pomiń też `--model`. |

[Integracja z aplikacją i akcje Go](agents.md) · [Schematy JSON](GenesisSchemas/README.md).

## Diagnostyka

| Objaw | Co sprawdzić |
| --- | --- |
| Nie znaleziono workspace | `genesis list --workspaces --all`, alias, obecność `genesis.init.json` i [stan rejestru](workspaces.md#diagnostyka). |
| `no_text` lub `skipped` | Sprawdź ekstrakcję i `documents/<id>/media/`. Skan może wymagać nowego wydania z tekstem. |
| `STOPPED` przy `Last run` | To historia ostatniego przebiegu. Odczytaj aktualną kolejkę w `status` i `plan`. `PAUSED` oznacza działający proces czekający na wznowienie. |
| `BLOCKED` i pusta kolejka | Sprawdź nazwę etapu oraz mapę `b`. Opcjonalne Temporal Discovery można [ponowić osobno](#genesis-knowledge-temporal-discovery). |
| `index_warning` po imporcie | Import jest zapisany. Sprawdź komunikat i odśwież lokalną bazę przez `genesis project sqlite`. |
| `stale` w grafie | Wykonaj `genesis project indexes` i ponów `genesis project indexes --status`. |
| `insufficient` w odpowiedzi | Odczytaj `reason` w JSON. Sprawdź akceptację bieżącego wydania, hasło i budżet źródeł. |
| Nieaktualny token zadania | Przygotuj bieżące zadanie od nowa i użyj jego tokenu z właściwą odpowiedzią. |
