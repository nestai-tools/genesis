# Od rozmowy z AI do projekcji dla wielu naborów

[Wybór rodzaju projekcji i przykład z akt](projections.md) · [Komendy](cli.md#definicje-i-biblioteki) · [Format JSON](GenesisSchemas/projection-definition/README.md) · [SDK i publikacja](projection-sdk.md) · [Grantoza](grantoza.md)

Wynik dla jednego naboru powstaje z jego zatwierdzonej wiedzy. Wspólna biblioteka przechowuje sposób przygotowania wyników. Każdy nabór ma lokalną kopię wybranych definicji, ich rodziców i zależności.

## Pierwszy wzór

W katalogu naboru możesz poprosić agenta o przygotowanie projekcji.

> Użyj genesis-projection-designer. Przygotuj grants.fields dla profilu grants. Chcę spis pól z identyfikatorami, nazwami i odsyłaczami do kart. Zachowaj osobne wpisy o tej samej nazwie. Potrzebuję JSON dla aplikacji i Markdown do czytania. Odświeżaj spis po zatwierdzeniu wiedzy. Pokaż propozycję i jej ograniczenia.

Wcześniej zainicjalizowany projekt może otrzymać aktualne skille po ponownym `genesis init` w jego katalogu. Zmienione przez użytkownika instrukcje są chronione. W trybie rozmowy agent może obsłużyć zadanie przez `--prepare` i `--submit`, również bez kolejnej sesji Codexa lub Claude'a.

Alternatywnie poniższe polecenie wysyła cel, zestawienie typów, przykładowe nazwy kart, opisy dostępnych definicji i ewentualną bazę do [skonfigurowanego dostawcy](models.md).

```bash
genesis project design grants.fields --workspace innostart-2 \
  --profile grants --auto --version 1.0.0 \
  --prompt "Karty ApplicationField jako fields.json i fields.md. Zachowaj pola id, label i card. Wymagaj unikalnego id."
```

Odczytaj `path` oraz `rationale`. Wygenerowany plik to propozycja gotowa do importu. `--apply` przy projektowaniu od razu instaluje nowy identyfikator. Zastąpienie już przypiętej wersji wymaga osobnego kroku migracji.

### Próba lokalna bez wywołania modelu

Z katalogu repozytorium Genesis można użyć [sprawdzonej definicji](GenesisSchemas/projection-definition/projection.json). Poniższe polecenia zapisują definicję i wynik w wybranym workspace.

```bash
genesis project import docs/GenesisSchemas/projection-definition/projection.json --workspace innostart-2 --plan
genesis project import docs/GenesisSchemas/projection-definition/projection.json --workspace innostart-2
genesis project build grants.fields --workspace innostart-2
genesis project read grants.fields fields.md --workspace innostart-2
```

W projekcie potrzeba przynajmniej jednej zatwierdzonej karty `ApplicationField`. Inaczej zadziała `min_rows`. Plan sprawdza strukturę i zależności. Zgodność faktycznych danych z regułami jest sprawdzana przy budowie.

## Kolejny nabór w Grantozie

Po sprawdzeniu wzoru uruchom polecenia z katalogu Grantozy. Ścieżka `--out` jest liczona od katalogu roboczego. Eksport tworzy potrzebne podkatalogi i chroni istniejący plik.

```bash
genesis project export grants.fields --workspace innostart-2 \
  --out .genesis/projections/grants.fields/1.0.0/projection.json
genesis init calls/nabor-x --profile grants
genesis project registry --workspace nabor-x
genesis project list --workspace nabor-x
```

Następnie dodaj dokumenty i uruchom zwykły proces. Każde `add` przyjmuje jeden plik z własnym `--id`. Pełny `process` uruchamia też etapy analizy AI.

```bash
genesis add /sciezka/do/instrukcji.pdf --workspace nabor-x --id instrukcja
genesis add /sciezka/do/wzoru.pdf --workspace nabor-x --id wzor
genesis process --workspace nabor-x --workers 4
genesis status --workspace nabor-x --watch
```

### Skąd pochodzą definicje

| Priorytet | Położenie | Zastosowanie |
| --- | --- | --- |
| 1 | `<workspace>/projections/definitions/<id>/projection.json` | Lokalne przypięcie. Własne pliki bez zależności też działają. |
| 2 | `<projekt>/.genesis/projections/<id>/<wersja>/projection.json` | Pierwsza biblioteka znaleziona od katalogu nadrzędnego wzwyż. |
| 3 | `~/.config/genesis/projections/<id>/<wersja>/projection.json` | Biblioteka użytkownika. Na Linuksie respektuje `XDG_CONFIG_HOME`. |

W bibliotekach współdzielonych można pominąć katalog wersji dla pojedynczej definicji. Przy kilku wersjach tego samego ID w danym zakresie wygrywa najwyższa pełna wersja liczbowa. `1.10.0` jest nowsza od `1.9.0`. Powtórzenie tej samej pary ID i wersji w jednym zakresie jest błędem. `project registry` pokazuje wszystkie wpisy. Gwiazdka oznacza domyślny wybór.

`init --profile grants` i `schema use grants` instalują domyślne definicje z `auto: true` i pasującym profilem. Wybór profilu działa lokalnie. O dopasowanie znaczenia pól do konkretnej dokumentacji można poprosić agenta po analizie naboru. Samo wykrycie nowej wersji pozostawia wcześniejsze przypięcie. Zwykłe `project list` i `project registry` czytają biblioteki bez zapisu. Projekt korzysta z zainstalowanych definicji także po przeniesieniu na komputer bez biblioteki.

Do ręcznego wyboru wersji lub importu z zarejestrowanego workspace użyj jednej z poniższych metod.

```bash
genesis project use grants.fields@1.0.0 --workspace nabor-x
genesis project import grants.fields --from innostart-2 --workspace nabor-x
```

Import z pliku i przez `--from` przenosi kompletną definicję, łącznie z zależnościami. Przed udostępnieniem przeczytaj opisy i instrukcje zapisane w definicji. Mogą zawierać informacje wpisane przez autora. Zestaw nie zawiera automatycznie dołączonych dokumentów, wierszy wynikowych, odpowiedzi wnioskodawców, ustawień poświadczeń ani lokalnych zgód.

## Dostosowanie i migracja

Przy nowym wymaganiu można zlecić projektantowi przygotowanie lokalnej wersji dziedziczącej.

```bash
genesis project design grants.fields --workspace nabor-x \
  --version 1.1.0 --base grants.fields@1.0.0 --auto --profile grants \
  --prompt "Rozszerz wynik o opis pola, zachowaj klucze i odnośniki."
```

Wynik o tej samej ścieżce zastępuje cały opis danego wyniku rodzica. Pozostałe pliki są dziedziczone. `depends_on` łączy osobne projekcje w jednym zestawie. Gdy dziedziczenie dotyczy tej samej nazwy, użyj nowej wersji. Przykład kontroli z plikiem wskazanym przez `path` w wyniku projektowania, z katalogu naboru.

```bash
genesis project import propozycja.json --plan
genesis project import propozycja.json --migrate
genesis project build grants.fields
genesis project status grants.fields
```

`--plan` pokazuje poprzednią i proponowaną wersję, zmiany celów oraz pola wyjściowe. Do oceny wszystkich reguł porównaj również zawartość obu pakietów. Przy zmianach wzoru w bibliotece można zamiast importu użyć `project use grants.fields@1.1.0 --plan`, a następnie `--migrate`. Zmiana treści pod tym samym numerem wersji jest odrzucana. W razie potrzeby można jawnie przypiąć dostępną starszą wersję. Zmiany lokalnych definicji podlegają ustawieniom Git workspace. Sprawdź też, czy repozytorium nadrzędne wersjonuje swoją bibliotekę w `.genesis/projections/`.

## Kiedy powstaje kolejna publikacja

1. Po wczytaniu dokumentu Genesis wykonuje zwykłą analizę. Granice `--until structure` i `--until knowledge` kończą pracę przed automatycznymi projekcjami.
2. Pełny `process` po zatwierdzeniu wiedzy i standardowych widokach planuje `project.build` dla aktywnych definicji `auto`. W `watch` zobaczysz etap `Projections`. `--next` wykonuje jeden krok. Po serii recenzji nowy krok może pozostać w kolejce.
3. Samodzielne zatwierdzenie przez akcję CLI, ukończone odkrywanie relacji, chronologia i uzgodnienia odświeżają automatyczne projekcje deterministyczne. Pełny proces obsługuje również dozwolone projekcje semantyczne. Po ręcznej zmianie w Git wykonaj `genesis process` lub `project build`. Mechanizm działa podczas wykonywania poleceń, bez stale działającego serwisu.
4. Zmiana HEAD może uruchomić kontrolę także po niezwiązanym commicie. Runtime porównuje skróty wejść, zależności i konfiguracji. Niezmienione kroki zwracają `reuse`. Przy zmianie danych projekcja semantyczna zachowuje adnotacje dla identycznych wierszy wejściowych. Usunięty wiersz znika, a nowe i zmienione wiersze trafiają do AI. Zmiana wersji, modelu lub `--rebuild` może wymagać pełnego przeliczenia.
5. Odbiorca czyta `projections/runtime/<id>/current.json` albo używa `project read`. Publikacja następuje po walidacji wszystkich plików i skonfigurowanych indeksów. Błąd w jednym celu zachowuje jego poprzednią poprawną generację. Osobne cele mają niezależne publikacje. Dla wspólnego przełączenia użyj jednego celu z zależnościami.

## AI przy budowaniu wyniku

Przy projektowaniu fragmentu grafu użyj [zakresu wyszukiwania](GenesisSchemas/projection-definition/README.md#zakres-wyszukiwania). [Atlas lokacji](projection-sdk.md#atlas-lokacji-krok-po-kroku) pokazuje budowę, odczyt i ponowne użycie kart oraz indeksów.

Do generowania adnotacji służą `enrich` i `instructions`. Zwykłe zestawienia można przeliczać bez dostawcy. Model otrzymuje wskazane pola, maksymalnie 24 wiersze w partii i około 60 kB JSON. Adnotacje są tekstem. Pola źródłowe pozostają pod kontrolą kodu. Wynik obliczeń modelu wymaga oceny semantycznej. Istniejące adnotacje są przenoszone po identyczności wszystkich wybranych wartości, więc w `fields` trzeba ująć pełny kontekst potrzebny do decyzji.

```bash
genesis project build grants.notes --ai --provider codex
genesis project use grants.notes --allow-ai
genesis project use grants.notes --disable-ai
```

`grants.notes` oznacza przykładową zainstalowaną projekcję semantyczną z `auto: true`. `--ai` zezwala na pojedynczą budowę. `--allow-ai` włącza wywołania w `process` dla bieżącego użytkownika, ścieżki, UUID i skrótu pakietu. Zgoda jest przechowywana obok rejestru workspace w katalogu danych użytkownika. Po przeniesieniu, skopiowaniu lub zmianie pakietu sprawdź `automatic-ai` w `project registry`. `--disable-ai` wyłącza automatyczne wywołania. `--plan` nie uruchamia modeli. Przerwanie wewnątrz definicji może skutkować powtórzeniem jej niezakończonej pracy.

## Review i Enhance

```bash
genesis project review grants.fields --workspace innostart-2 --workers 4
genesis project enhance grants.fields --workspace innostart-2 --version 1.1.0
```

Te polecenia w trybie dostawcy wysyłają dane do AI. Recenzja obejmuje wszystkie pliki JSON zestawu, również zależności. Partie mają do 32 wierszy i do 80 kB samych wierszy. Model otrzymuje definicje, liczniki typów i próbkę dowodów dla rozpoznanych ID kart, do trzech faktów na kartę i około 30 kB na partię. Objęcie wszystkich wierszy nie dowodzi kompletności względem oryginalnego PDF. Bardzo duży wiersz wymaga zawężenia pól. Uwaga wskazuje plik, numer wiersza liczony od zera lub `-1` dla całej części, wagę, problem i sugerowaną poprawkę.

Raport `projections/runtime/<id>/feedback/review-<generacja>.json` dotyczy jednej generacji. Powtórna ocena tej samej generacji zastępuje jej raport. Enhance używa tego raportu albo dodatkowego `--prompt`. Przygotowuje dziedziczącą propozycję nowszej wersji w `feedback/proposal-<sha256>.json`. Po zatwierdzeniu przez `import --migrate` można wyeksportować definicję do biblioteki. Uogólnienie poprawek z kilku naborów pozostaje decyzją autora biblioteki lub pracującego z nim agenta.

## Próby i ograniczenia

Na kopii `innostart-2` w trybie agentowym zbudowano indeks 227 kart `ApplicationField`. Wszystkie odsyłacze wskazywały istniejące pliki. W ośmiu partiach recenzji zapisano siedem sugestii dotyczących powtarzających się etykiet. Wersja `1.1.0` dodała opisy z kart, zachowując 227 unikalnych ID. Drugi nabór zachował `1.0.0`. Test nie zmieniał oryginalnych naborów i nie wymagał zewnętrznej sesji modelu.

Karty obejmują wniosek i załączniki. Ustalenie 200 docelowych miejsc odpowiedzi, powtarzalnych grup oraz reguł Grantozy jest [osobnym zadaniem](grantoza.md). Format v1 tworzy tablice rekordów i towarzyszący Markdown. Dla dowolnego zagnieżdżonego kontraktu aplikacji można użyć [własnej definicji Go](projection-sdk.md#własne-definicje-w-go).

```bash
go test -race ./...
go vet ./...
```

Testy obejmują [reguły i zmiany wierszy](../projection/recipe_test.go), [cykl AI i automatyczną publikację](../analysis/projection_recipes_test.go), [biblioteki i przenoszenie](../internal/adapters/cli/recipes_test.go) oraz [kolejność w terminalu](../internal/watchui/pipeline_test.go). Odpowiedzi dostawców w testach są kontrolowane lokalnie.
