# Genesis

[English](README.md) · **Polski** · **[Pobierz binarki](https://github.com/nestai-tools/genesis/releases)**

**Genesis to Programmable Knowledge Framework** – środowisko do zaawansowanej analizy dużych zbiorów dokumentów z pomocą AI. Genesis tworzy z dokumentów uporządkowaną przestrzeń roboczą, w której agent AI może śledzić wątki rozproszone na tysiącach stron, porównywać źródła i sprawdzać, z jakich fragmentów wynikają poszczególne ustalenia.

<p align="center">
  <img src="Genesis.png" width="330" alt="Sowa w logo Genesis">
</p>

## Jak Genesis dobiera kontekst dla AI

Nawet jeśli cały zbiór liczy tysiące stron, do odpowiedzi na pytanie może wystarczyć kilka akapitów z różnych dokumentów. Genesis indeksuje materiały i zapisuje powiązania między nimi w **lokalnym projekcie z historią zmian** (`workspace`). Dzięki temu agent może wrócić do wątku w kolejnej sesji, nawet gdy cały zbiór nie mieści się w oknie kontekstowym modelu.

1. **Porządkowanie źródeł.** AI dzieli dokumenty na sekcje, rozpoznaje osoby, pojęcia i zdarzenia oraz wskazuje relacje między nimi. Genesis zapisuje wyniki w plikach Markdown i JSON obok oryginałów. Git przechowuje historię kolejnych wydań.
2. **Śledzenie powiązań.** Agent może przejść od tematu przez powiązane dokumenty do fragmentów, na których opiera się twierdzenie. Opcjonalny graf Neo4j pozwala przeglądać relacje według nazwy, aliasu lub identyfikatora.
3. **Dobór kontekstu do pytania.** Genesis zbiera istotne fragmenty i cytaty w ramach ustalonego przez Ciebie limitu tokenów. W miarę postępów analizy agent może wracać do indeksu po kolejne materiały.

## Co można programować w Genesis?

Za pomocą **profili** określasz, czego AI ma szukać w dokumentach. **Projekcje** pozwalają przedstawić tę samą wiedzę na różne sposoby. Z kilku tomów powieści możesz zbudować chronologię wydarzeń i mapę relacji między postaciami. Z regulaminu naboru i jego kolejnych wersji możesz przygotować tabelę wymagań oraz zestawienie zmian.

Genesis działa w terminalu. Własną aplikację możesz podłączyć przez lokalne API, a nowe projekcje tworzyć za pomocą SDK w Go.

[Instalacja](#instalacja) · [Szybki start](#szybki-start) · [Analiza AI](#analiza-ai) · [Wyszukiwanie](#wyszukiwanie) · [Indeksy](#indeksy) · [Projekcje](#projekcje) · [Lokalne API](#lokalne-api) · [Budowanie ze źródeł](#budowanie-ze-źródeł)

## Instalacja

Otwórz **[GitHub Releases](https://github.com/nestai-tools/genesis/releases)** i rozwiń **Assets** przy wybranej wersji. Pobierz jedno archiwum oraz `SHA256SUMS`. Jeśli lista wydań jest pusta, [zbuduj program ze źródeł](#budowanie-ze-źródeł).

| System | Intel / AMD x64 | ARM64 | Plik wykonywalny |
| --- | --- | --- | --- |
| Windows | `genesis-windows-amd64.zip` | `genesis-windows-arm64.zip` | `genesis.exe` |
| Linux / WSL | `genesis-linux-amd64.tar.gz` | `genesis-linux-arm64.tar.gz` | `genesis` |
| macOS (od v0.2.9) | `genesis-darwin-amd64.tar.gz` | `genesis-darwin-arm64.tar.gz` | `genesis` |

Do tworzenia projektów zainstaluj **Git**. Przykłady dla Windowsa i Linuxa dotyczą x64. Na ARM zamień `amd64` na `arm64`. **Przed rozpakowaniem** porównaj sumę kontrolną archiwum z odpowiednim wpisem w `SHA256SUMS`. Każda paczka zawiera instalator i instrukcję `INSTALL.md`.

### Windows · PowerShell

```powershell
Get-FileHash .\genesis-windows-amd64.zip -Algorithm SHA256
```

```powershell
Expand-Archive .\genesis-windows-amd64.zip -DestinationPath .\genesis-release
.\genesis-release\install.ps1
genesis version
```

Instalator dodaje `%LOCALAPPDATA%\Programs\Genesis` do zmiennej PATH użytkownika. Jeśli system blokuje skrypty, uruchom bezpośrednio `.\genesis-release\genesis.exe`.

### Linux / WSL · Bash

```bash
sha256sum genesis-linux-amd64.tar.gz
```

```bash
mkdir -p genesis-release
tar -xzf genesis-linux-amd64.tar.gz -C genesis-release
./genesis-release/install.sh
export PATH="$HOME/.local/bin:$PATH"
genesis version
```

Instalator zapisuje program `genesis` w `~/.local/bin`. Windows i WSL mają osobne ustawienia oraz rejestry projektów.

### macOS · Terminal

Na Macu z Apple Silicon (seria M) wybierz `arm64`. Na Macu z procesorem Intel zamień w poleceniach `arm64` na `amd64`.

```bash
shasum -a 256 genesis-darwin-arm64.tar.gz
```

```bash
mkdir -p genesis-release
tar -xzf genesis-darwin-arm64.tar.gz -C genesis-release
./genesis-release/install.sh
export PATH="$HOME/.local/bin:$PATH"
genesis version
```

Wydania nie mają podpisu Apple Developer ID ani poświadczenia Apple. Jeśli macOS zablokuje uruchomienie, sprawdź źródło pobrania i [zalecenia Apple](https://support.apple.com/pl-pl/102445).

## Szybki start

**Pięć PDF-ów, jeden zbiór, jedno pytanie.** W bibliotece zepsuła się drukarka. Zgłoszenie, instrukcja, katalog części, stan magazynu i przydział serwisantów są w osobnych plikach. Sprawdź, jak Genesis łączy te informacje.

**[Pobierz pięć PDF-ów (ZIP)](docs/examples/library-pl.zip?raw=true)**, rozpakuj archiwum i otwórz terminal w katalogu z PDF-ami. Do importu PDF-ów potrzebujesz Gita i Popplera. [Dostawca AI](#analiza-ai) będzie potrzebny od kroku 2. Konfigurację sprawdzisz przez `genesis doctor`. Docker jest opcjonalny.

### 1. Utwórz zbiór i dodaj dokumenty

```bash
genesis init library
genesis add ticket.pdf --id ticket --workspace library
genesis add manual.pdf --id manual --workspace library
genesis add parts.pdf --id parts --workspace library
genesis add stock.pdf --id stock --workspace library
genesis add team.pdf --id team --workspace library
genesis list --workspace library
```

Ostatnie polecenie pokaże pięć dokumentów w zbiorze `library`. Wszystkie swoje zbiory wyświetlisz przez `genesis list --workspaces`.

**Możesz tu zakończyć pracę bez użycia AI.** Każde `add` zachowuje oryginał, a wydobyty tekst zapisuje w `sources/<id>/content.md`. [Wybierz zakres dalszej pracy](#dodawanie-plików-do-istniejącego-projektu) w dogodnym momencie.

### 2. Uruchom analizę całego zbioru

Polecenia `process` i `ask` wysyłają wybrane fragmenty do dostawcy AI i mogą zużyć limit konta. Pełny przebieg `process` automatycznie zatwierdza propozycje wiedzy.

```bash
genesis process --workspace library --language pl
```

W trakcie analizy możesz śledzić postęp w drugim terminalu przez `genesis status --workspace library --watch`.

**Efekt analizy** to jeden indeks wiedzy dla pięciu dokumentów. Otwórz `library/knowledge/index.md`. Genesis dzieli dokumenty na sekcje i łączy wzmianki o tych samych obiektach. Na karcie drukarki Orion P4 możesz przejść do cytatów ze zgłoszenia, instrukcji i katalogu części.

### 3. Zadaj pytanie do zbioru

```bash
genesis ask "Zgłoszenie 204. Co trzeba wymienić, gdzie jest ta część i kto ma się tym zająć?" --workspace library --language pl
```

**Oczekiwany wynik z przykładowych dokumentów**

> Drukarka Orion P4 w czytelni zgłasza błąd E17. Trzeba wymienić filtr powietrza F-08. W magazynie są trzy sztuki na półce B3. Zgłoszenie należy przekazać Marcie Lis.

Sprawdź cytaty w odpowiedzi. Samo zgłoszenie podaje tylko miejsce, model i kod błędu. Pozostałe informacje pochodzą z czterech innych PDF-ów.

## Projekty i wersje

- `--workspace library` wybiera zarejestrowany katalog z dowolnego miejsca. W projekcie i jego podkatalogach możesz pominąć tę flagę. Ścieżki do dodawanych plików są względne wobec miejsca wywołania.
- `--id` wskazuje dokument we wszystkich jego wydaniach. Każdemu osobnemu dokumentowi nadaj własny identyfikator. Ponowny import tej samej treści zachowuje numer wydania.
- `--tag` przyjmuje listę po przecinkach. Możesz też powtarzać flagę. `list` wymaga wszystkich podanych tagów. Opcja `--json` w obsługujących ją poleceniach zwraca dane dla aplikacji.
- Nowy samodzielny projekt automatycznie zapisuje zmiany w Git. Projekt założony w istniejącym repozytorium zaczyna w trybie ręcznym. Historię sprawdzisz przez `git -C library log --oneline`. Genesis nie wysyła projektu na serwer Git. Przed udostępnieniem historii sprawdź, czy zawiera oryginały i cytaty.

Gdy dodasz kolejne wydanie instrukcji z tym samym `--id manual`, zobaczysz historię przez `genesis history manual --workspace library`. Polecenia `show` i `diff` opisuje [przewodnik po historii dokumentów](docs/git.md).

Rejestr sprawdzisz przez `genesis list --workspaces --all`. Po przeniesieniu, skopiowaniu lub aktualizacji projektu wykonaj w nim `genesis init`. Kopia zachowuje UUID projektu w `genesis.init.json`, dostaje osobny identyfikator lokalny i może współdzielić zgodne indeksy do czasu zmiany danych. `genesis workspace register .` rejestruje katalog, `genesis workspace unregister <alias>` usuwa alias, a `genesis gc` pokazuje nieużywane projekcje.

### Dodawanie plików do istniejącego projektu

Gdy do pięciu dokumentów dochodzi protokół naprawy, dodaj go pod nowym ID. Dla kolejnego wydania tego samego protokołu zachowaj ID.

```bash
genesis add protokol.pdf --id naprawa --workspace library
genesis plan --workspace library
```

Oba polecenia działają lokalnie. Plan pokazuje oczekujące kroki w całym projekcie i przybliżoną liczbę tokenów wejściowych. Możesz dodać więcej plików, zanim uruchomisz analizę.

| Cel | Co zrobić po imporcie | Wynik |
| --- | --- | --- |
| Lekki import bez AI | Zakończ po `add` | Oryginał, metadane, tekst w Markdown i dostępne obrazy. Wspólne karty pozostają bez zmian. |
| Przeszukiwać tekst sekcji | `genesis process --workspace library --until structure` | AI dzieli tekst na sekcje. Po publikacji można je znaleźć przez `retrieve --markdown`. Dokument nadal czeka na integrację. |
| Połączyć wiedzę z całym projektem | `genesis process --workspace library` | Genesis wykonuje brakujące etapy, automatycznie zatwierdza bieżące propozycje, również z wcześniejszych uruchomień, i odświeża powiązania oraz widoki. |

**Pełny przebieg jest przyrostowy.** Jeśli pięć wcześniejszych dokumentów ma aktualną strukturę i zatwierdzoną wiedzę, Genesis przygotuje strukturę i wyodrębni wiedzę tylko z protokołu. Po potwierdzeniu tożsamości drukarki jej karta będzie zawierać cytaty także z protokołu. Uzgadnianie relacji i chronologii może objąć starsze źródła, a rozszerzenie schematu może wymagać uzupełnienia wybranych sekcji. Koszt AI zależy więc również od powiązań w zbiorze.

Krok z `--until structure` jest opcjonalny. Jeśli chcesz najpierw [przejrzeć propozycje](#praca-etapami), użyj `--until knowledge`. [Opis etapów, kosztu i wznowienia](docs/process.md#dodawanie-dokumentów).

### Obsługiwane pliki

| Format | Co warto wiedzieć |
| --- | --- |
| MD, TXT, CSV, HTML, JSON, XML | Genesis zachowuje oryginał i przygotowuje tekst do analizy. |
| EPUB, DOCX, ODT, DOC | Starszy format DOC wymaga `wvWare`. |
| XLSX, XLSM, ODS | Import obejmuje adresy komórek, zapisane wartości i formuły. |
| PDF | Zainstaluj Poppler z `pdftotext` i `pdfimages`. Do [OCR](docs/ocr.md) skanów potrzebujesz również `pdftoppm`. |
| PNG, JPG, JPEG | [Opcjonalny OCR](docs/ocr.md) odczytuje tekst przy imporcie lub budowie struktury. |
| TeX, PDF + TeX | Połącz PDF ze źródłem TeX z tego samego wydania, aby zachować wzory. |

```bash
genesis add book.pdf --tex book.tex --id book --workspace library
```

Obrazy osadzone w dokumencie trafiają do `documents/<id>/media/`. Opcjonalna analiza mediów dopasowuje podpisy i nagłówki na podstawie tekstu. Nie wykonuje OCR ani rozpoznawania treści obrazów.

## Analiza AI

Uruchom `genesis setup`, aby ustawić domyślną konfigurację użytkownika. Sprawdzisz ją przez `genesis setup --show`. Nowe projekty dziedziczą dostawcę i język. W istniejącym projekcie możesz podać `--provider` i `--language` przy uruchamianiu analizy.

| Tryb | Zastosowanie | Przykład |
| --- | --- | --- |
| Core | Pliki lokalne i Git. Wywołanie AI wymaga wskazania dostawcy lub użycia zewnętrznego agenta. | `genesis setup --mode core` |
| AI | Analiza przez Codex CLI, Claude Code lub własny serwer API. | `genesis setup --mode ai --provider codex --language pl` |
| Full | AI i konfiguracja opcjonalnych usług zewnętrznych. | `genesis setup --mode full --provider claude --language pl` |

Aby użyć [własnego serwera API](docs/models.md#własny-serwer-api) skonfigurowanego
w Grantozie, uruchom `genesis ai connect --grantoza /sciezka/do/grantoza`, a następnie
`genesis ai test --provider api`. Do analizy dodaj `--provider api`.
Połączenie zachowuje dotychczasowego domyślnego dostawcę.

Dla klientów CLI zaloguj się przez `codex login` lub `claude auth login`. Sprawdź lokalnie stan logowania, wybór modeli i plan pracy. W pliku `genesis.models.json` możesz zmienić model i poziom rozumowania dla każdego etapu.

```bash
genesis ai status
genesis ai models --workspace library
genesis process --workspace library --dry-run
```

> **Dane i limity konta.** Polecenia korzystające z AI mogą przesyłać fragmenty dokumentów, pytania i rekordy wiedzy do wybranego dostawcy oraz zużywać limit konta. Pełny przebieg `process` **automatycznie zatwierdza propozycje**, również te z wcześniejszych uruchomień. Użyj `--until knowledge`, jeśli chcesz je najpierw przejrzeć.

### Praca etapami

Pierwsze polecenie buduje strukturę. Otwórz `library/documents/manual/index.md` i przejdź do wybranej sekcji źródłowej. Drugie polecenie tworzy propozycje wiedzy. Aby skorzystać z Claude Code, zamień `codex` na `claude`.

```bash
genesis process --workspace library --until structure --provider codex --language pl
genesis process --workspace library --until knowledge --provider codex --language pl
```

Otwórz `knowledge/index.md` w projekcie. Każda propozycja ma identyfikator SHA-256. Podstaw go w `genesis knowledge review <sha> --workspace library`, aby sprawdzić proponowane dopasowania. `knowledge accept` zapisuje akceptację, `knowledge review --auto` powierza decyzję AI, a `knowledge review --override` zapisuje korektę wraz z uzasadnieniem.

Poniższe polecenie uruchamia lub wznawia **pełny przebieg**. Po przerwaniu powtórz je z tym samym modelem i ustawieniami partii. Aby wykonać jeden krok z planu, dodaj `--next`.

```bash
genesis process --workspace library --provider codex --language pl --workers 4
```

| Etap | Co się dzieje | Gdzie sprawdzić wynik w projekcie |
| --- | --- | --- |
| 1. Struktura | AI dzieli tekst na sekcje i może od razu zaproponować rozszerzenia profilu. Genesis sprawdza pokrycie tekstu i odwołania. | `documents/<id>/index.md`, `documents/<id>/validation.gfb` |
| 2. Schemat | Przy aktywnym profilu Genesis zbiera propozycje, zleca analizę pozostałych bloków i ocenę dowodów oraz całego katalogu. Mała recenzja mieści się w jednym zadaniu. | `schemas/index.md` |
| 3. Ekstrakcja | AI proponuje artefakty, wzmianki, twierdzenia i relacje z odwołaniami do cytatów. | `knowledge/changes/`, `knowledge/reviews/` |
| 4. Przegląd | Genesis uzgadnia tożsamości i aliasy. Każdy zatwierdzony obiekt dostaje kartę z UUID. | `knowledge/artifacts/<uuid>.md` |
| 5. Relacje i czas | Relation Discovery szuka powiązań między dokumentami, w których występują te same obiekty. Structural Discovery uzupełnia hierarchię. Temporal porządkuje zdarzenia. Relacje wywnioskowane mają oznaczenie `inferred`. | `projections/index.md`, `projections/chronology/index.md` |
| 6. Wydania i widoki | Genesis porównuje wydania z zatwierdzoną wiedzą i odświeża aktywne widoki w miarę zmian danych. | `knowledge/deltas/`, `projections/manifest.gfb` |

Genesis pomija etapy, dla których nie ma pracy. Poniższe polecenia uruchamiają wybrane analizy z katalogu projektu. Każde może wywołać dostawcę AI.

| Zadanie | Polecenie |
| --- | --- |
| Analiza jednego dokumentu | `genesis analyze manual --stage structure` lub `genesis analyze manual --stage knowledge` |
| Wykrywanie i przegląd rozszerzeń schematu | `genesis schema discover`, następnie `genesis schema review` |
| Wyszukiwanie powiązań między dokumentami | `genesis knowledge discover --workers 4` |
| Budowa chronologii | `genesis knowledge temporal --workers 4` |
| Porównanie dwóch wydań z zatwierdzoną wiedzą | `genesis knowledge delta manual --from 1 --to 2` |

### Podgląd i sterowanie

```bash
genesis status --workspace library --watch
```

Otwórz pulpit w drugim terminalu. Zobaczysz postęp, czas pracy, przewidywany czas zakończenia, liczbę równoległych zadań, partie i liczniki wiedzy. Sam podgląd nie uruchamia analizy. Naciśnięcie `Enter` na etapie **Review** rozpoczyna automatyczne zatwierdzanie całej wyświetlonej serii.

| Klawisze | Działanie |
| --- | --- |
| `←` `→`, `Enter` | Wybierz i uruchom dostępny krok w wierszu **FLOW**. |
| `↑` `↓`, `Enter`, `b` | Wybierz dokument, rozwiń szczegóły lub otwórz mapę partii. |
| `-` `+` | Zmień liczbę równoległych zadań. |
| `p`, `r`, `q` | Wstrzymaj pracę, wznów ją lub zamknij pulpit bez przerywania analizy. |

### Profile i dodatkowe kontrole

- **Profile** podpowiadają AI, czego szukać. Użyj `genesis init call --profile grants` dla naboru lub `genesis schema use technical --workspace library` dla instrukcji. Dostępne są też `auto`, `generic`, `legal`, `literature` i `scientific`. Wynik sprawdzisz przez `genesis schema show --workspace library`.
- **Reconcile** porównuje twierdzenia o tym samym obiekcie w różnych źródłach. Dodaj `--reconcile` do `plan`, aby oszacować zakres, lub do `process`, aby włączyć porównanie. Domyślnie ta opcja jest wyłączona.
- **Temporal Discovery** uruchamiasz osobno po Temporal. Sprawdź zakres przez `genesis knowledge temporal-discovery --workspace library --plan`. Usuń `--plan`, aby AI połączyło opisy zdarzeń, zawęziło daty oraz wskazało sprzeczności i wątki. Wyniki znajdziesz w `projections/chronology/discovery.md`.

## Wyszukiwanie

[SQLite FTS5](docs/markdown.md) udostępnia dokument do wyszukiwania od chwili publikacji sekcji Markdown. Lokalna baza zawiera adresy bloków, nagłówki i odsyłacze. Analiza czyta oryginalne bloki i zatwierdzone rekordy.

```bash
genesis project sqlite --workspace library --status
genesis rg --workspace library --engine rg -- "filtr"
genesis rg --workspace library --engine sqlite -- "filtr"
genesis outline documents/manual/index.md --workspace library
genesis retrieve "filtr" --markdown --workspace library
genesis ask "Kiedy wymienić filtr?" --markdown --workspace library --prepare
genesis ask "Kto odpowiada za wymianę i jakie terminy obowiązują?" --hybrid --workspace library --prepare
```

W trybie [`--hybrid`](docs/ask.md) pierwsze zadanie planuje zapytania w językach źródeł. Genesis łączy wyniki SQLite FTS5, odsyłacze z aktualnego grafu Neo4j i oryginalny Markdown. Drugie zadanie tworzy odpowiedź z cytatami. Skonfigurowany model może wykonać oba zadania automatycznie. [Porównanie 20 pytań](benchmarks/hybrid/README.md) pokazuje koszt planowania i udział grafu.

`--markdown` obejmuje też materiały robocze. `--prepare` przygotowuje zadanie bez wywołania AI. Po ręcznej edycji plików wykonaj `genesis project sqlite`. Do wymiany danych z aplikacjami służą [FlatBuffers](docs/flatbuffers.md). Zobacz [pomiary na czterostronicowym PDF-ie i 39 dokumentach](benchmarks/markdown/README.md).

Po zatwierdzeniu wiedzy zacznij od słowa kluczowego lub tematu. Te polecenia działają lokalnie, również bez Dockera.

```bash
genesis search "filtr" --workspace library
genesis retrieve "części zamienne do drukarki" --workspace library
genesis context "filtr" --workspace library --budget 1200
```

`search` znajduje nazwy, aliasy i sekcje. `retrieve` porządkuje potencjalne źródła według trafności. `context` zbiera fragmenty i cytaty w przybliżonym limicie tokenów. Aby zweryfikować twierdzenie, otwórz wskazany fragment Markdown.

Użyj UUID z wyników, aby otworzyć kartę i sprawdzić jej powiązania. Wykonaj te polecenia wewnątrz projektu, wstawiając właściwą wartość w miejsce `<uuid>`.

```text
genesis artifact <uuid>
genesis relations <uuid> --depth 2
genesis timeline <uuid> --chronological
```

Aby uzyskać **odpowiedź AI z cytatami**, użyj `ask`. Do porównań wymagających kilku rund wyszukiwania oraz osobnej weryfikacji twierdzeń służy `research`. Oba polecenia pozostawiają zatwierdzoną wiedzę bez zmian.

```bash
genesis ask "Co oznacza błąd E17 w drukarce Orion P4?" --workspace library --language pl
genesis research "Porównaj filtry do drukarek Orion P4 i P2. Ile sztuk każdego z nich jest w magazynie?" --workspace library --language pl --trace
```

## Indeksy

[SQLite FTS5 i ripgrep](docs/markdown.md) działają lokalnie. Aby przeglądać drzewo relacji z cytatami, opublikuj graf w [Neo4j](docs/indexes.md). Jedna usługa Docker Compose przechowuje osobne generacje grafów dla wielu projektów.

Najpierw zbuduj strukturę dokumentów. Do opublikowania grafu potrzebujesz działającego Dockera z Compose. Na Windowsie wybierz kontenery linuksowe w Docker Desktop.

```bash
genesis services start
genesis services status
genesis project indexes --workspace library
genesis project indexes --workspace library --status
```

Gdy graf jest aktualny, podstaw poniżej nazwę karty z wyników `search`.

```bash
genesis graph "Orion P4" --workspace library --depth 2 --quotes
```

- Przy skonfigurowanym Neo4j pełny `genesis process` aktualizuje graf po ukończeniu pracy nad dokumentami i projekcjami. Dodanie źródła i przebiegi częściowe pozostawiają poprzedni graf. Użyj `--no-graph`, aby pominąć publikację w jednym przebiegu, albo `project indexes --after-analysis`, aby ponowić samą publikację.
- `genesis services stop` zatrzymuje wspólny kontener Neo4j i zachowuje jego dane. `genesis project indexes --workspace library --disable` odłącza graf wybranego projektu. Lokalne wyszukiwanie Markdown pozostaje dostępne.
- Przechowuj prywatny plik `indexes.env` z hasłem do Neo4j poza Git. Zrób jego kopię zapasową przed przeniesieniem istniejącego wolumenu Dockera.

## Projekcje

**Projekcja** to widok danych projektu przygotowany dla czytelnika lub aplikacji. Przykładowo aplikacja do obsługi naborów może z tych samych zatwierdzonych wymagań przygotować listę kontrolną w Markdown i tabelę pól w JSON.

[Przewodnik krok po kroku](docs/projections.md) pokazuje, jak z zatwierdzonych zdarzeń opublikować [chronologię z cytatami](docs/examples/projections/case.timeline.json). Możesz dodatkowo [wyodrębnić godziny przez AI](docs/examples/projections/case.clock.json) lub zlecić asystentowi porównanie źródeł przy konkretnym pytaniu.

### Odbudowa i publikacja

Aby odtworzyć standardowy Markdown z zapisanych danych, wykonaj `genesis project markdown manual --workspace library` dla dokumentu z gotową strukturą lub `genesis project knowledge --workspace library` dla całego projektu. `genesis project media manual --workspace library` wyodrębnia obrazy z bieżącego wydania.

Do publikacji wersjonowanego zestawu dla aplikacji służy m.in. wbudowana projekcja `knowledge`. Środowisko uruchomieniowe sprawdza katalog i relacje, a następnie publikuje razem `catalog.gfb`, `relations.gfb` i `index.md`. Jeśli budowa się nie powiedzie, aplikacja nadal może odczytać poprzednią publikację.

```bash
genesis project list --workspace library
genesis project build knowledge --workspace library --plan
genesis project build knowledge --workspace library
genesis project status knowledge --workspace library
genesis project read knowledge index.md --workspace library
```

Po zatwierdzeniu artefaktów użyj `genesis project validate --workspace library`, aby porównać wynik odtworzenia historii Git z budową od zera. Dodaj `--indexes`, aby uwzględnić lokalne bazy.

### Własne definicje i agenci

1. Zacznij od [przykładowej definicji JSON](docs/GenesisSchemas/projection-definition/projection.json), napisz definicję przy użyciu [SDK w Go](projection/sdk.go) lub opisz oczekiwany wynik AI przez `genesis project design <id> --prompt "…"`.
2. Sprawdź definicję JSON przez `genesis project import <plik> --plan`. Usuń `--plan`, aby ją zainstalować, a następnie użyj `project build` i `project read`. Polecenia `project review` i `project enhance` zlecają AI ocenę wyników i propozycję ulepszeń.
3. Udostępniaj definicje przez `project export` i bibliotekę `.genesis/projections/` w katalogu nadrzędnym. Dostępne wersje sprawdzisz przez `project registry`, a konkretną wersję przypniesz przez `project use`. Standardowy przebieg odświeża przypięte projekcje `auto` po zmianie ich danych wejściowych.

`genesis init` instaluje skille projektu w `.agents/skills/` i `.claude/skills/`. Polecenie `genesis skills --json` pokazuje akcje i parametry. W sesji otwartej w katalogu projektu poproś agenta o użycie `genesis-structure`, `genesis-knowledge` lub `genesis-projection-designer`. Aplikacje w Go mogą wywoływać akcje przez [`genesis.Invoke`](actions.go).

[Połączenia workspace](docs/workspaces.md#połączenia-workspace) pozwalają wykorzystać wspólną wiedzę w kilku projektach. Po `genesis workspace link prawo --workspace nabor` dodaj `--with-links` do `search` lub `ask`, aby rozszerzyć odczyt.

### Instancje projekcji

[Od dokumentu do własnej instancji](docs/korzystanie-z-wiedzy.md) wyjaśnia, jak oddzielić wspólną wiedzę od własnych danych, sprawdzić pochodzenie odpowiedzi i ocenić skutki zmiany źródeł.

Instancja może przechowywać wniosek grantowy, wybory czytelnika albo odpowiedzi ucznia. Każda ma własny stan, historię i przypiętą wersję publikacji. Po edycji pola Genesis sprawdza reguły lokalne i wskazuje inne pola, na które wpływa zmiana. Opcjonalna recenzja AI porównuje odpowiedzi ze sobą i z opublikowanymi źródłami.

[Przewodnik po grafie instancji](docs/instances.md#pytania-do-grafu-instancji) pokazuje pytania z cytatami, generowanie prywatnych dodatków i ocenę konsekwencji nowej publikacji. Propozycję z `instance generate` zapisuje się po sprawdzeniu przez `--apply`.

`genesis instance --help` pokazuje dostępne polecenia. [Opis instancji](docs/instances.md) obejmuje reguły formularzy, historię i migracje. [Projekcje](docs/projection-sdk.md#projekcje-w-repozytorium-workspace) należą do repozytorium workspace. CLI tworzy osobny Git w `instances/<id>/`. Zapisuj i zabezpieczaj te repozytoria osobno. Token API pozwala odczytać instancje w `.genesis/instances/`, w tym prywatne pola i historię.

### Doskonalenie wiedzy podczas pracy

Opcja `--refine` przy `ask` lub `research` zapisuje adresy cytowanych bloków w kolejce. Treść pytania i odpowiedzi pozostaje poza kolejką. Sprawdź ją przez `genesis refine list`. Polecenie `genesis refine run --mode auto-review --limit 4 --ai` uruchamia wykrywanie i recenzję odkryć u skonfigurowanego dostawcy. Publikacja jest osobnym krokiem. Automatyczna publikacja wymaga lokalnej oceny jakości modelu i obejmuje wyłącznie zweryfikowane odsyłacze nawigacyjne.

[Przebieg i uprawnienia](docs/refinement.md) · [Decision Model SDK](evolution/guard.go)

## Lokalne API

Uruchom serwer z dostępem do odczytu jednego projektu. Nasłuchuje na `127.0.0.1` i wypisuje adres oraz ścieżkę do tymczasowego pliku z tokenem. Każde żądanie wymaga tokenu Bearer.

```bash
genesis serve --workspace library --port 7890
```

W drugim terminalu Bash wstaw ścieżkę wyświetloną przez serwer.

```bash
TOKEN_FILE="/path/to/serve-123.token"
API="http://127.0.0.1:7890/v1"
auth="Authorization: Bearer $(cat "$TOKEN_FILE")"
curl -fsS -H "$auth" "$API/health"
curl -fsS -H "$auth" "$API/workspaces/library/status"
```

| Adres | Zastosowanie |
| --- | --- |
| `GET /v1/workspaces`, `GET /v1/actions` | Lista dostępnych projektów i operacji. |
| `GET /v1/workspaces/{ws}/events` | Bieżący stan projektu przez Server-Sent Events, również dla przebiegów z CLI. |
| `POST /v1/workspaces/{ws}/actions` | Synchroniczne wykonanie akcji. |
| `POST /v1/workspaces/{ws}/runs` | Uruchomienie zadania w tle. Z jego identyfikatorem sprawdzisz postęp przez `GET /v1/runs/{id}/events` i wynik przez `GET /v1/runs/{id}`. |

Dla wielu projektów użyj `--root ./calls` zamiast `--workspace`, aby ograniczyć dostęp do zarejestrowanych projektów bezpośrednio w istniejącym katalogu. Zapis wymaga `--write`. Operacje AI wymagają dodatkowo `--allow-ai` oraz `"ai":true` w żądaniu. Przechowuj token po stronie serwera aplikacji. Jeden token daje te same uprawnienia do wszystkich wybranych projektów.

## Budowanie ze źródeł

Potrzebujesz **Go 1.25** i Gita. W głównym katalogu repozytorium wykonaj `go test ./...`, aby uruchomić testy. Lokalna kompilacja zwraca `dev` po wywołaniu `genesis version`.

**Linux / WSL / macOS** · `make build` instaluje program w `~/.local/bin`.

```bash
make build
export PATH="$HOME/.local/bin:$PATH"
genesis version
```

**Windows** · Zbuduj i uruchom program w PowerShell.

```powershell
go build -o .\genesis.exe .\cmd\genesis
.\genesis.exe version
```

**Paczki wydania** · Zainstaluj Make i Python 3, a następnie wykonaj `make release`. W katalogu `dist/` powstanie sześć archiwów i plik `SHA256SUMS`. Git pomija ten katalog. Ręczne uruchomienie [procesu wydawniczego](.github/workflows/release.yml) w GitHub Actions wykonuje testy i buduje paczki bez publikacji. Wysłanie nowego tagu `vX.Y.Z` uruchamia testy i publikację w [GitHub Releases](https://github.com/nestai-tools/genesis/releases).

## Dokumentacja techniczna

Polecenie `genesis help` pokazuje listę komend, a `genesis <polecenie> --help` opisuje opcje. Poniżej znajdziesz szczegółowe instrukcje i opis implementacji.

- [Indeks dokumentacji](docs/README.md) · [Pełna lista komend CLI](docs/cli.md) · [Instalacja](docs/installation.md) · [Wydania](docs/releases.md)
- [Przewodnik funkcjonalny](docs/features.md) · [Rejestr projektów](docs/workspaces.md) · [Historia Git](docs/git.md) · [Obrazy](docs/media.md) · [TeX](docs/tex.md)
- [Przebieg i terminal](docs/process.md) · [Modele AI](docs/models.md) · [Profile](docs/profiles.md) · [Decyzje i korekty](docs/knowledge.md) · [Knowledge Schema v1](docs/GenesisSchemas/README.md)
- [Relation Discovery](docs/GenesisSchemas/discovery/README.md) · [Temporal](docs/GenesisSchemas/temporal/README.md) · [Temporal Discovery](docs/GenesisSchemas/temporal-discovery/README.md)
- [Indeksy](docs/indexes.md) · [Graf](docs/graph.md) · [Kontekst](docs/navigation.md) · [Odpowiedzi z cytatami](docs/ask.md) · [Badanie źródeł](docs/research.md)
- [Agenci](docs/agents.md) · [Projektowanie projekcji](docs/projection-designer.md) · [Projection SDK i Runtime](docs/projection-sdk.md) · [Walidacja](docs/validation.md) · [HTTP i SSE](docs/serve.md)
- [Pytania z cytatami](docs/ask.md) · [Badanie źródeł](docs/research.md) · [Przykład naboru grantowego](docs/grantoza.md)
- [Plan i stan realizacji](docs/roadmap.md) · [Otwarte zadania](docs/TODO.md) · [Historia zmian](CHANGELOG.md)

## Licencja

Kod Genesis, w tym CLI i SDK w Go, jest dostępny na [licencji Apache 2.0](LICENSE). Zewnętrzne zależności zachowują własne licencje.
