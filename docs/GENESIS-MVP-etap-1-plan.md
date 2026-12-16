# Genesis MVP — plan etapu 1

[Stan sześciu kryteriów odbioru](roadmap.md#odbiór-etapu-1) i [lista pozostałych prób](TODO.md#najbliższe-próby-odbiorowe) są aktualizowane oddzielnie. [Przewodnik funkcjonalny](features.md) opisuje aktualną składnię i przebieg. [Genesis Knowledge Schema v1](GenesisSchemas/README.md) opisuje format danych oraz oba etapy analizy. [Historia Git](git.md) obejmuje także porównywanie i przywracanie wydań.

## Cel

Zbudować w Go lokalny silnik, który importuje dokumenty, zachowuje adresowalne fragmenty i wersje źródła, wzbogaca indeks za pomocą Codex CLI lub Claude Code i generuje nawigowalny Markdown. Drugie wydanie dokumentu pozwala sprawdzić, co zmieniło się w tekście, i przejść do odpowiednich fragmentów obu wersji.

Genesis pozostaje silnikiem ogólnym. Instrukcja techniczna i dokument z drugiej domeny korzystają z tych samych komend, kontraktów i formatu wyników. Regulamin naboru może być takim dokumentem testowym przed przyszłą integracją z Grantozą.

Plan uszczegóławia pierwszy działający przebieg z [RFC Genesis v0.3](GENESIS-architecture-v0.3.md#173-zakres-mvp). Składnia poniżej jest kontraktem prototypu.

## Kontrakt CLI

```bash
genesis init demo
# Równoważny wariant dla istniejącego katalogu demo
(cd demo && genesis init)

cd demo
genesis add ../manual-v1.pdf --id manual --tag printer-x,service --json
genesis list --tag printer-x,service --json
genesis analyze manual --provider codex
genesis project markdown manual
genesis analyze manual --stage knowledge --provider codex

# Ten sam import można przeanalizować drugim dostawcą
genesis analyze manual --provider claude
genesis project markdown manual

genesis add ../manual-v2.pdf --id manual --json
genesis diff manual --from 1 --to 2 --json
```

| Komenda | Zachowanie |
| --- | --- |
| `init [directory] [--name <name>]` | Domyślnie używa bieżącego katalogu. Tworzy `genesis.init.json` i strukturę workspace oraz rejestruje katalog dla bieżącego użytkownika. Ponowienie zachowuje istniejącą konfigurację i zawartość katalogu. |
| `add <file> --id <id> [--workspace <name>] [--tag <tag>[,<tag>...]]...` | Zapisuje oryginał, SHA-256, wersję odczytu i znormalizowane fragmenty. Ta sama zawartość pod tym samym ID zwraca istniejącą rewizję. Zmiana zawartości tworzy nową rewizję. `--tag` dodaje podane tagi do dokumentu, także przy powtórnym imporcie. `--json` zwraca ID, rewizję, status importu i tagi. |
| `list [--documents] [--workspace <name>] [--tag <tag>[,<tag>...]]...` | Wyświetla dokumenty, najnowszą rewizję i tagi. Przy kilku filtrach dokument musi mieć wszystkie wskazane tagi. `--json` zwraca listę w formacie JSON. Samo `list` pokazuje pomoc z opcjami i przykładami. |
| `list --workspaces [--all]` | Sprawdza konfigurację każdego zarejestrowanego workspace’u. `--all` pokazuje także niedostępne katalogi, a `--json` zwraca nazwę, ścieżkę i dostępność. |
| `workspace register [directory] [--name <name>]` | Rejestruje istniejący workspace. Domyślna nazwa pochodzi z katalogu. Użycie `--name` dla zarejestrowanego katalogu zmienia nazwę wpisu. |
| `workspace unregister <name>` | Usuwa lokalny alias. Szczegóły zachowania tożsamości i indeksów opisuje [rejestr projektów](workspaces.md). |
| `analyze <id> --provider codex\|claude` | Analizuje aktualną rewizję w partiach. Zapisuje krótkie opisy sekcji ze wskazaniami do fragmentów i metadanymi przebiegu. |
| `project markdown <id>` | Odtwarza `index.md`, sekcje i manifest JSON z zapisanej struktury bieżącej rewizji. Gotowe linki działają po otwarciu plików w zwykłym edytorze. |
| `analyze <id> --stage knowledge` | Na podstawie struktury i tekstów źródłowych proponuje deltę do przeglądu w `knowledge/changes/`. |
| `diff <id> --from <revision> --to <revision>` | Pokazuje tekstową różnicę między wydaniami. `--json` zwraca też identyfikatory commitów Git. |

CLI przyjmuje flagi po argumentach pozycyjnych, tak jak w przykładach. Tryb `--json` zapisuje wynik na `stdout`, komunikaty diagnostyczne trafiają na `stderr`, a błędy kończą się niezerowym kodem wyjścia.

W `add` i `list` można podać tagi po przecinkach, powtarzać flagę `--tag` lub łączyć oba zapisy. Jeśli pojedynczy tag zawiera przecinek, użyj podwójnego cudzysłowu w wartości flagi, np. `--tag '"serwis, naprawy"'`.

Rejestr znajduje się w `~/.local/share/genesis/workspaces.json` lub w `$XDG_DATA_HOME/genesis/workspaces.json`, jeśli ustawiono bezwzględną ścieżkę `XDG_DATA_HOME`. Flaga `--workspace` wybiera katalog po nazwie z rejestru. Bez flagi Genesis szuka konfiguracji w katalogu bieżącym i jego katalogach nadrzędnych. Względna ścieżka do importowanego pliku zawsze odnosi się do katalogu, z którego uruchomiono polecenie.

`add` obsługuje PDF, [TeX i PDF z TeX-em](tex.md), DOC, DOCX, ODT, XLSX, XLSM, ODS, EPUB, TXT, MD, CSV, HTML, JSON i XML. Oryginał, `extraction.json` i znormalizowany `content.md` bieżącej rewizji są zapisywane w `sources/<id>/`. Wcześniejsze wersje przechowuje Git. PDF zachowuje numery stron. W pozostałych formatach zakresy bajtów wskazują fragmenty w `content.md`. Ekstrakcja arkuszy zachowuje nazwy arkuszy, adresy komórek, zapisane wartości i formuły. EPUB zachowuje kolejność czytania z pakietu oraz ścieżkę źródłową każdej odczytanej części książki.

Import PDF-u używa `pdftotext` i `pdfimages` z pakietu Poppler (`poppler-utils` w Ubuntu i Debianie), a binarny DOC korzysta z `wvWare` (pakiet `wv`). Tekst i formaty Office oparte na XML są odczytywane lokalnie przez Genesis. Tagi są wspólne dla wszystkich rewizji dokumentu, a Genesis zapisuje je małymi literami.

## Kolejność implementacji

1. **Szkielet Go i workspace.** Utworzyć punkt wejścia `cmd/genesis` i wydzielić logikę workspace, importu, analizy i projekcji. Model dokumentów i przebieg operacji należą do core Genesis. Wersję schematu workspace zapisać w `genesis.init.json`. Wzorzec rozdziału komend, inicjalizatora i rozpoznawania projektu daje [Procyon CLI](https://github.com/bartek5186/procyon-cli).
2. **Import PDF-u.** Wprowadzić `Document`, `DocumentRevision` i `SourceFragment`. Tożsamość logiczna dokumentu pochodzi z `--id`. Referencja do fragmentu wskazuje dokument, rewizję, numer strony oraz blok lub zakres w znormalizowanym tekście. Zachować ścieżkę do oryginału, hash i metadane konwertera. Oznaczyć strony, z których nie udało się wydobyć tekstu. Najpierw uruchomić `init → add → project` i sprawdzić linki w indeksie strukturalnym.
3. **Jeden analizator i dwa adaptery.** Uruchamiać lokalny [Codex CLI w trybie `exec`](https://learn.chatgpt.com/docs/non-interactive-mode#create-structured-outputs-with-a-schema) i [Claude Code w trybie `-p`](https://code.claude.com/docs/en/headless#get-structured-output) poza logiką core. Oba dostają fragmenty z identyfikatorami, ograniczony rozmiar partii i wspólny schemat wyniku. Analizator zwraca krótki opis sekcji i odnośniki do użytych fragmentów. Genesis sprawdza schemat i pochodzenie odnośników, po czym zapisuje wynik jako adnotację nawigacyjną wraz z rewizją, dostawcą, identyfikatorem modelu dostępnym z konfiguracji lub przebiegu oraz wersją analizatora. Tylko kompletny, poprawny wynik trafia do projekcji.
4. **Projekcja Markdown.** Rozwinąć indeks strukturalny o poprawne adnotacje dla jego rewizji. Manifest wskazuje wejściowe rewizje, użyte wyniki analizy, zakres odczytu i wersję formatu projekcji. Treść widoku ma być odtwarzalna z tych samych zapisanych wejść przy ponownym uruchomieniu `project`, bez ponownego wywoływania dostawcy AI.
5. **Porównanie wydań.** Dodać tekstowy `diff` oparty na znormalizowanych fragmentach. Raport pokazuje dodaną i usuniętą treść oraz adresy w odpowiednich rewizjach. Zmiany znaczenia, np. wpływ nowego zapisu na warunek wykonania procedury, mogą później interpretować analizatory dziedzinowe.

Agent uruchomiony przez użytkownika może korzystać z komend Genesis, manifestu i projekcji Markdown. Gdy Genesis sam uruchamia agenta do analizy, agent zwraca ustrukturyzowany wynik, a trwały zapis wykonuje core po walidacji.

## Kryteria odbioru

- `genesis init demo` oraz `genesis init` wewnątrz `demo` tworzą równoważny workspace. Ponowienie pozostawia istniejące pliki i ustawienia w spójnym stanie.
- Import dwóch wydań dużej instrukcji technicznej zachowuje oba oryginały. Powtórny import identycznych bajtów pod tym samym ID jest idempotentny. Cytaty ze starszego wydania nadal prowadzą do jego stron.
- Kompletny przebieg `init → add → analyze → project` przechodzi na tym samym PDF-ie z każdym dostawcą. Wyniki obu analiz przechodzą ten sam walidator, nawet jeśli opisy się różnią. Publikacja adnotacji wymaga pomyślnego zakończenia analizy i poprawnych odnośników do przekazanych fragmentów.
- Po usunięciu wygenerowanego widoku `project markdown` odtwarza tę samą treść i manifest z tych samych zapisanych wejść, także przy niedostępnym dostawcy AI.
- `diff` pokazuje znaną zmianę między wydaniami i pozwala otworzyć oba wskazane źródła. `add --json` i `diff --json` można odczytać bez parsowania komunikatów dla człowieka.
- PDF z drugiej domeny przechodzi ten sam import, analizę i projekcję bez dodatkowego kodu domenowego. Agent może przejść od wpisu w indeksie do właściwego źródła.

## Kolejne etapy

Poniższa lista przedstawia pierwotne kierunki prac. [Zestawienie MVP](roadmap.md#realizacja-mvp) uwzględnia m.in. wdrożone formaty i działające elementy silnika projekcji.

OCR, kolejne formaty, twierdzenia dziedzinowe, semantyczna analiza wpływu zmian, pełny runtime projekcji, Evolution Guard i integracja z panelem Grantozy rozwijają się po zweryfikowaniu tego przebiegu. Pierwsze wydanie Grantozy korzystające z Genesis może oprzeć się na CLI i wynikach JSON, dodając własne powiązania `REQ → Q` w swoim module.
