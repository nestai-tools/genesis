# Projection SDK i Projection Runtime

Do budowania tablic JSON i Markdown z zatwierdzonych danych służą również [deklaratywne definicje projekcji](projection-designer.md). Kompilator zamienia je na definicje Go tego samego Runtime. `process` obsługuje przypięte cele `auto`. Wbudowane zestawy opisane niżej nadal publikuje się jawnie.

[Przewodnik po projekcjach](projections.md) · [Składnia CLI](cli.md#publikowanie-zestawów-projekcji) · [Plan MVP](roadmap.md) · [Projekt integracji z Grantozą](grantoza.md)

Od 18 grudnia 2026 r. aplikacja może zbudować kilka powiązanych plików i indeksów, sprawdzić je i opublikować jako jedną generację. SDK to publiczny pakiet Go [`projection`](../projection/sdk.go). [Runtime](../projection/runtime.go) wykonuje definicje i obsługuje wznowienia. [Integracja z workspace](../analysis/sdk.go) udostępnia zatwierdzoną wiedzę i sprawdza aktualność wejść w Git.

## Projekcje w repozytorium workspace

Dokumenty, wiedzę, kod projekcji i jej wydania możesz trzymać w jednym repozytorium. Katalogi powyżej workspace służą wyłącznie do porządkowania plików. Każdy nabór może mieć oddzielny workspace z własną projekcją formularza. Zmiany regulaminu jednego naboru można zapisać jako kolejne wersje w tym samym repozytorium.

```text
Nabory/
└── nabor-001/                   Git workspace
    ├── genesis.init.json
    ├── documents/
    ├── knowledge/
    ├── projections/
    │   ├── formularz/           definicja i kod
    │   └── runtime/formularz/   wydania
    └── instances/               pomijane przez Git workspace
        └── wniosek-001/         osobny Git
```

Przykład w Bash uruchom w katalogu workspace z zaakceptowanymi obiektami. Nazwa katalogu projekcji odpowiada polu `id`.

```bash
plik=$(mktemp)
cat > "$plik" <<'JSON'
{
  "schema": "genesis.projection/v1",
  "id": "katalog",
  "version": "1.0.0",
  "description": "Katalog obiektów",
  "outputs": [{"path":"items.json","source":"entities","fields":["id","type","label"],"min_rows":1}]
}
JSON
genesis project init katalog --from "$plik"
git add projections/katalog
git commit -m "Zdefiniuj katalog"
genesis project list
genesis project build katalog --plan
genesis project build katalog
git status --short
```

Po przejrzeniu plików zachowaj wydanie w Git. Do takiej publikacji można dodać [prywatną instancję](instances.md#osobne-repozytorium-instancji).

```bash
git add projections/runtime/katalog
git commit -m "Opublikuj katalog 1.0.0"
genesis project status katalog
```

Genesis zapisuje w manifeście identyfikator workspace, commit wiedzy, commit źródeł projekcji, wersję, generację i sumy kontrolne. Przed publikacją zapisz zmiany kodu i definicji w Git. Commity zawierające tylko pliki z `projections/runtime/` nie zmieniają wersji kodu. Zachowaj katalogi `sets/` przy kolejnych publikacjach, bo korzystają z nich starsze instancje. Zawartość wyjściowa może obejmować cytaty lub dane prywatne. Sprawdź ją przed udostępnieniem repozytorium.

Dla aplikacji Go utwórz katalog przez `genesis project init NAZWA` bez `--from`. Aplikacja sama uruchamia [analysis.BuildProject](../analysis/standalone.go) z katalogiem workspace, katalogiem projekcji, `projection.Runtime` i `projection.Options`. Funkcja `instance.GraphFromFiles` pozwala zbudować graf z tabel pośrednich i opublikować gotowy `graph.json`. Po publikacji projekt SDK jest widoczny przez `project list`, `status` i `read`. Genesis nie uruchamia automatycznie znalezionego kodu Go.

## Samodzielna projekcja

Nadal można wskazać katalog poza workspace przez `genesis project init /ścieżka/do/katalogu --from PLIK`. Domyślnie otrzyma własny Git. Opcja `--no-git` pomija jego inicjalizację. Użyj `genesis project publish /ścieżka/do/katalogu --workspace NAZWA` do publikacji oraz `--project-dir /ścieżka/do/katalogu` w poleceniach `instance`. Receptura w `projection.json` powinna być samodzielna i działać bez wywołań modelu. Ta ścieżka publikuje pliki lokalnie.

## Pierwsze uruchomienie

```bash
genesis project list
genesis project build knowledge --workspace demo1 --plan
genesis project build knowledge --workspace demo1 --workers 2
genesis project status knowledge --workspace demo1
genesis project read knowledge index.md --workspace demo1
genesis project read knowledge relations.json --workspace demo1 --json
```

| Cel | Wejścia | Pliki w opublikowanym zestawie |
| --- | --- | --- |
| `catalog` | Zatwierdzone encje z UUID, typem, aliasami i odsyłaczami | `catalog.json` |
| `relations` | Relacje bezpośrednie i zatwierdzone wnioski z dowodami | `relations.json` |
| `knowledge` | Wyniki `catalog` i `relations` | Oba pliki JSON i `index.md` z podsumowaniem |

Wybór `knowledge` uruchamia dwie niezależne definicje, a dopiero po ich walidacji składa indeks. Każdy cel ma własną publikację. Odczyt `project read knowledge catalog.json` zawsze dotyczy wersji wybranej dla `knowledge`. Osobne wywołanie `project build catalog` publikuje niezależny zestaw.

Dotychczasowe `project knowledge` i automatyczny `process` nadal utrzymują standardowe widoki Markdown w Git i lokalne indeksy nawigacji. Nowy `project build` służy do jawnej publikacji wersjonowanego zestawu dla odbiorcy. Można aktualizować go niezależnie od przebiegu AI. Nowe cele CLI działają lokalnie bez modeli językowych.

## Bazy i odczyt

```bash
genesis project build knowledge --workspace demo1 --backend both
genesis project read knowledge --workspace demo1 --query "Alicja" --limit 5 --json
genesis project build knowledge --workspace demo1 --backend none
```

Pierwszy przebieg bez `--backend` tworzy tylko pliki. Kolejne zachowują poprzedni wybór dla tego celu. `neo4j`, `pgvector` i `both` wymagają odpowiednich [usług lokalnych](indexes.md). Przy `both` obie bazy muszą przejść walidację. `--backend none` świadomie publikuje wersję plikową. Nie zmienia ustawień zwykłego `project indexes`.

Bazy korzystają z danych tego samego workspace i jego mechanizmu indeksowania. Każdy adapter ma własny identyfikator generacji w manifeście, niezależny od `.genesis/indexes.json`. Oznacza to dodatkowe miejsce na indeksy, z możliwością wykorzystania istniejących wektorów. Zapytanie przeszukuje zakres danej publikacji i pomija propozycje robocze. Wbudowany zestaw `knowledge` obejmuje cały projekt. Zwraca wyniki oddzielnie dla każdego adaptera. Adresy dotyczą `published_commit`. Po zmianie dokumentu odczytaj cytat z tego commita albo opublikuj nową wersję. `graph` i `retrieve` nadal korzystają z bieżącej nawigacji.

## Atlas lokacji krok po kroku

[Przykład dla Alicji](examples/projections/alicja.atlas.json) tworzy indeks lokacji, JSON z faktami i ich źródłami oraz słownik wszystkich przedmiotów. Identyfikator z relacji w `lokacje.json` pozwala znaleźć nazwę przedmiotu w `przedmioty.json`. Przy uruchomieniu z katalogu repozytorium i zarejestrowanym projekcie `demo1` użyj poniższych poleceń.

```bash
genesis project import docs/examples/projections/alicja.atlas.json --workspace demo1
genesis project build alicja.atlas --workspace demo1 --plan
genesis project build alicja.atlas --workspace demo1 --backend neo4j
genesis project read alicja.atlas indeks.md --workspace demo1
genesis project read alicja.atlas --query "Sala z drzwiami" --workspace demo1
genesis project build alicja.atlas --workspace demo1 --json
```

Dla wersji plikowej wybierz `--backend none`. Drugi terminal z `genesis status --watch --workspace demo1` pokaże ostatni etap, czas, liczbę wywołań AI, rozmiar wysłanych promptów i odebranych odpowiedzi w bajtach oraz ponowne użycie kart i grafu. Zliczane są wywołania generatora SDK. Opłaty dostawcy i wewnętrzne ponowienia poza SDK pozostają poza tym pomiarem.

1. `types` i `fields` wybierają wiersze i pola dla każdego pliku. Zmiana pominiętego pola nie zmienia skrótu wejścia. Dla kart Genesis ogranicza również dane przed serializacją. W projekcjach z ograniczonym grafem lokalna pamięć w `.genesis/` przechowuje jeden zestaw wejść na cel. Muszą zgadzać się drzewa wejściowe Git, filtry, zakres i suma kontrolna.
2. `graph.types` wybiera lokacje. `graph.neighbors` dodaje tylko przedmioty połączone z lokacją w jednym kroku w dowolnym kierunku. W indeksie znajdują się relacje między wybranymi węzłami i dowody. `graph.inferred` pozwala uwzględnić wnioski. Zakres indeksu jest niezależny od pól JSON, więc karta może nadal zawierać fakt o postaci.
3. Dla zmienionej listy Markdown runtime dopasowuje treść wierszy do poprzedniego wyniku. Ponownie oblicza numerację i nagłówek, renderuje zmienione fragmenty i składa cały plik. Identyczny plik w kolejnej generacji może korzystać z dowiązania twardego do pliku tylko do odczytu. Jeśli system plików na to nie pozwala, runtime zapisuje kopię. Do edycji zrób własną kopię.
4. Zmiana nazwy Markdown nie wymusza przebudowy bazy. Neo4j może zastosować zmiany w wycofanej generacji tego samego celu po sprawdzeniu aktywnych odczytów i kopii workspace. Po pierwszej publikacji pierwsza zmiana grafu zwykle wymaga drugiego pełnego zapisu. Dopiero kolejna może użyć wolnej generacji. Liczniki dotyczą faktycznie użytej generacji.
5. `--json` podaje czas przygotowania wejść w `input_ms`, czas runtime w `elapsed_ms`, statystyki kroków w `metrics` oraz liczbę współdzielonych plików w `shared_files`. Liczniki o wartości zero mogą zostać pominięte. Wartość `rows` sumuje rekordy wszystkich wyników JSON, więc jedna lokacja w dwóch zestawieniach liczy się dwukrotnie.

## Spójność i wznowienie

1. Genesis odczytuje identyfikator commita, skróty drzew wejściowych i wybrane dane w ramach blokady workspace. Wymaga zapisanych w Git wejść. Zwalnia blokadę przed kosztowną pracą.
2. Runtime sprawdza identyfikatory, zależności, brak cykli i unikalność ścieżek w zestawie. Układa kroki warstwami. `--workers` ogranicza równoległość w obrębie warstwy.
3. Dla każdej definicji oblicza skróty jej wejść i wyników bezpośrednich zależności. Zmiana kolekcji obejmuje również usunięcia. Identyczny wynik zatrzymuje dalsze przeliczenia zależne wyłącznie od jego treści. Jeżeli pochodzenie ma wpływać na decyzję, przekaż je w danych wynikowych.
4. Po udanej walidacji zapisuje punkt wznowienia. W razie błędu uruchom ponownie tę samą komendę, również z `--rebuild`, jeżeli była użyta. Punkt wznowienia wymaga zgodności celu, commita, stanu wiedzy, poprzedniej generacji, trybu, definicji i wejść. Uszkodzony punkt zostaje pominięty.
5. Adaptery przygotowują prywatne generacje. Runtime zapamiętuje każdy sprawdzony adapter osobno. Po przerwaniu wewnątrz jednego adaptera ten adapter może rozpocząć pracę od początku. Zapisane poprawne embeddingi nadal podlegają ponownemu wykorzystaniu.
6. Runtime zapisuje pliki do nowego katalogu. Po sprawdzeniu plików i adapterów Genesis porównuje HEAD i drzewa wejściowe pod blokadą. W przypadku zmiany źródła należy powtórzyć budowę. Drugi jednoczesny zapis tego samego celu jest odrzucany.
7. Jedna atomowa podmiana `current.json` udostępnia komplet. Nieudana budowa przed tym krokiem zachowuje ostatni opublikowany zestaw. Identyczne ponowienie zwraca `current`, bez nowej generacji. `--rebuild` wymusza świeżą generację.

Wynik `--json` podaje kolejność, decyzje i identyfikatory. `reuse` oznacza wynik z publikacji, `shared` sprawdzony wynik tej samej transformacji w bieżącym projekcie, `resume` ukończony krok przerwanej budowy, `build` pełne obliczenie, `delta` aktualizację przyrostową, `prepare` przygotowanie adaptera. Plan nie uruchamia definicji ani baz. `depends` oznacza, że decyzja wymaga wyniku poprzedniego kroku. `verify-or-prepare` zapowiada kontrolę adaptera.

```text
projections/runtime/knowledge/
├── current.json
├── build.lock
├── cache/
└── sets/<uuid>/
    ├── catalog.json
    ├── relations.json
    └── index.md
```

To lokalne pliki wynikowe w zarezerwowanym podkatalogu ignorowanym przez Git. Zapis pliku używa synchronizacji danych, zmiany nazwy i synchronizacji katalogu. Spójność opiera się na lokalnym systemie plików z obsługą blokad i atomowej zmiany nazwy. Plików `current.json` ani `cache/` nie edytuj ręcznie. Brak lub zmiana pliku w generacji zatrzyma odczyt. `--rebuild` przy poprawnym manifeście tworzy nowy katalog, zachowując poprzednią zawartość. W razie uszkodzenia samego manifestu zachowaj kopię i przywróć prawidłowy wskaźnik.

Starsze katalogi plików pozostają na dysku. `genesis gc` chroni aktywne generacje baz wskazane przez bieżące manifesty. Nieaktywne generacje baz podlegają zasadom retencji, więc starszy katalog plików nie gwarantuje bezterminowego dostępu do starych indeksów. `project status` sprawdza stan Git i pliki. Rzeczywista dostępność usług jest sprawdzana przy budowie lub zapytaniu.

## Własne definicje w Go

Aplikacja rejestruje zaufane funkcje Go. Dokument ani plik konfiguracyjny w workspace nie ładuje kodu. [Test publicznego SDK](../projection/runtime_test.go) pokazuje dwie własne projekcje i trzecią składającą obie. Poniżej przykład użycia własnej definicji w aplikacji korzystającej z Genesis.

```go
package reports

import (
    "context"
    "encoding/json"
    "errors"

    "github.com/nestai-tools/genesis/analysis"
    "github.com/nestai-tools/genesis/projection"
)

func Build(ctx context.Context, root string) (projection.Report, error) {
    d := projection.Definition{
        Descriptor: projection.Descriptor{
            ID: "report.fields", Version: "1",
            Inputs: []string{"entities"}, Outputs: []string{"fields.json"},
        },
        Build: func(ctx context.Context, in projection.Input) (projection.Files, error) {
            var cards []analysis.Entity
            if err := json.Unmarshal([]byte(in.Values["entities"]), &cards); err != nil {
                return nil, err
            }
            fields := []analysis.Entity{}
            for _, c := range cards {
                if c.Type == "ApplicationField" {
                    fields = append(fields, c)
                }
            }
            raw, err := json.Marshal(fields)
            return projection.Files{"fields.json": string(raw)}, err
        },
        Validate: func(ctx context.Context, in projection.Input, files projection.Files) error {
            var fields []analysis.Entity
            if err := json.Unmarshal([]byte(files["fields.json"]), &fields); err != nil {
                return err
            }
            for _, f := range fields {
                if f.Type != "ApplicationField" || f.ID == "" {
                    return errors.New("invalid field")
                }
            }
            return ctx.Err()
        },
    }
    r := projection.Runtime{Definitions: []projection.Definition{d}}
    return analysis.BuildProjections(ctx, root, r, projection.Options{Target: d.ID}, "none")
}
```

- `analysis.BuildProjections` dostarcza selektory `entities`, `cards`, `assertions`, `mentions`, `relations`, `sections`, `events`, `time_links`, `temporal_discovery` i `reconcile` jako tekst JSON. `projection.Runtime.Run` może korzystać także z własnego `Snapshot` hosta. Host odpowiada wtedy za stabilny identyfikator, commit i `Guard`.
- `Descriptor.Depends` wskazuje ID innych definicji. Ich wyniki są dostępne przez `in.Dependencies["catalog"]["catalog.json"]`. Rejestr hosta można rozszerzyć o `analysis.BuiltinProjections()`. Wersję zmień po zmianie logiki. `Config` powinien zawierać stabilny identyfikator konfiguracji bez sekretów.
- `Build` i `Validate` są wymagane. Opcjonalne `ApplyDelta` dostaje `Previous` z poprzednimi skrótami i plikami. Zwróć `projection.ErrRebuild`, jeśli potrzebujesz pełnego obliczenia. Wyniki to zadeklarowane z góry pliki UTF-8 z rozszerzeniem `.md` albo `.json`, z małymi literami ASCII w ścieżkach. Zmienna liczba rekordów może trafić do tablicy JSON.
- Dla projekcji AI ustaw `Descriptor.Model` i dostarcz `Runtime.Generate`. Definicja może wywołać `in.Generate(ctx, prompt, schema)`. Host decyduje o dostawcy i przekazywanych danych. Uwzględnij wersje promptu, schematu i parametrów modelu w wersji lub konfiguracji. Walidator powinien działać lokalnie. Brak generatora przy wymaganym obliczeniu zatrzymuje publikację. Użycie zapisanego wyniku nie wymaga ponownego zlecenia AI.
- `Materializer` deklaruje ID, wersję, klucz danych oraz funkcje `Prepare`, `Validate` i `Discard`. `Prepare` tworzy prywatną generację i zwraca jej potwierdzenie JSON. Przy własnym błędzie sprząta po sobie. Runtime wywołuje `Discard` dla nowej generacji, która nie przeszła wstępnej walidacji lub zapisu punktu wznowienia. Przełączenie widoczności należy wyłącznie do runtime. Adapter zapisujący od razu do aktywnego widoku nie spełnia tego kontraktu.
- W Go użyj jednego `projection.OpenRelease(root, target)` dla powiązanych plików. `Files` zwraca zweryfikowany zestaw, `Explain(path)` wskazuje definicję i skróty wejść oraz zależności. Przy kilku wywołaniach CLI porównaj `generation`. Jeśli się zmieniła, ponów zestaw odczytów.

### Węższe wejścia w Go

```go
d.Filters = map[string]projection.Filter{
    "cards": {Types: []string{"Location"}, Fields: []string{"id", "label"}},
}
d.Graph = &projection.GraphScope{
    Types: []string{"Location"}, Neighbors: []string{"Object"},
}
d.ShareKey = "location-index/v1"
adapter.Inputs = []string{"graf.json"}
```

`cards` musi należeć do `Descriptor.Inputs`. `graf.json` musi być wynikiem osiągalnej definicji. `Prepare` otrzymuje tylko zadeklarowane pliki. `Inputs: nil` zachowuje dotychczasowe zależności adaptera. Pusta lista oznacza, że wszystkie dane zewnętrzne opisuje jego `Key`. `Refresh` może uaktualnić metadane potwierdzenia przed ponowną walidacją.

`ShareKey` stosuj dla funkcji, których wynik zależy wyłącznie od zadeklarowanych danych i wersji. SDK uwzględnia też deskryptor, filtry oraz skróty wejść. Receptury włączają tę optymalizację automatycznie. Przeniesienie wyniku między dwiema recepturami wymaga zgodności reguł, wybranych danych, instrukcji i modelu. Nazwy docelowych plików mogą się różnić. Uprawnienia do automatycznych wywołań AI pozostają przypisane do konkretnej instalacji. `Runtime.Observe` otrzymuje wynik każdego zakończonego etapu w kolejności raportu.

## Weryfikacja

```bash
go test ./projection
go test ./analysis -run TestProjectionActionsAndConcurrentCommit
go test ./internal/workspace -run TestGCRetainsPublishedSDKAdapters
go test ./internal/adapters/cli -run TestProjectionCommands
GENESIS_TEST_INDEXES=1 go test ./analysis -run '^TestProjectionReleaseDatabases$' -count=1
```

Ostatnia próba wymaga lokalnych Neo4j, pgvector i Qwen3. Używa fikcyjnego dokumentu w osobnym workspace. [Test integracyjny](../analysis/sdk_test.go) przerywa końcową walidację po przygotowaniu baz, sprawdza poprzedni zestaw, wznawia oba adaptery i wyszukuje w opublikowanych generacjach. [Test restartu](../projection/runtime_test.go) kończy proces w trakcie budowania grafu zależności i wznawia pracę w innym procesie.

Na kopii `demo1` uzyskano 365 kart, 908 relacji bezpośrednich i 55 wnioskowanych. Ponowienie wykorzystało trzy wyniki. [Projekt eksportu Grantozy](grantoza.md) opisuje kolejny przypadek użycia. Przykład `report.fields` uruchomiony na kopii `innostart-2` wybrał 227 kart danego typu. Zestaw `knowledge` w tym projekcie obejmował 2346 kart, 2548 relacji bezpośrednich i 668 wnioskowanych. Pełne ułożenie wzoru i jego ocena stanowią osobny etap.


Opcjonalny [test atlasu](../analysis/sdk_demo_test.go) wykonuje klon Git, przydziela mu odrębną lokalną przestrzeń baz, porównuje wynik przyrostowy z pełną przebudową i usuwa testowe generacje. Wymaga wydania `demo1` z trzema źródłami i 44 lokacjami oraz lokalnych usług.

```bash
GENESIS_TEST_ALICE="$PWD/demo1" GENESIS_TEST_INDEXES=1 go test -count=1 -v ./analysis -run '^TestAliceProjectionSDK$'
```
