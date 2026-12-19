# Projekcje w Genesis

**Projekcja to sposób przedstawienia wiedzy z projektu do konkretnego zadania.** Z tych samych akt można przygotować chronologię dla prawnika, dane dla interaktywnej osi czasu i listę fragmentów do sprawdzenia przez asystenta. Każdy z tych wyników można odbudować po dodaniu dokumentów.

[Wybór rozwiązania](#kiedy-warto-utworzyć-projekcję) · [Przykład z akt](#chronologia-z-akt) · [Godziny z cytatów](#godziny-z-cytatów) · [Praca asystenta](#analiza-rozbieżności-przez-asystenta) · [Własna definicja](#jak-zaprojektować-własny-wynik) · [Integracja](#odczyt-w-aplikacji) · [Aktualizacje](#aktualizacja-i-przenoszenie)

## Kiedy warto utworzyć projekcję

| Czego potrzebujesz | Od czego zacząć | Co otrzymasz |
| --- | --- | --- |
| Chcę raz sprawdzić, kiedy ktoś pojawia się w aktach. | [`timeline`, `context`](navigation.md) lub [`research`](research.md) | Zdarzenia, kontekst lub odpowiedź z cytatami. |
| Chcę przeglądać istniejącą chronologię. | [Temporal](GenesisSchemas/temporal/README.md) i `projections/chronology/index.md` | Indeks Markdown i odsyłacze do źródeł. |
| Aplikacja potrzebuje po każdej aktualizacji tych samych kolumn i plików. | **Projekcja deterministyczna** z [definicją JSON](GenesisSchemas/projection-definition/README.md) | Sprawdzony zestaw plików JSON i opcjonalnie Markdown. |
| W każdym wierszu potrzebna jest krótka interpretacja cytatu. | **Projekcja semantyczna** z polami `enrich` i `instructions` | Dodatkowe kolumny tekstowe wypełniane przez AI. |
| Potrzebuję grupowania, obliczeń, łączenia kilku tabel albo zagnieżdżonego formatu aplikacji. | [Projection SDK w Go](projection-sdk.md#własne-definicje-w-go) | Własna transformacja i reguły walidacji wykonywane przez Runtime. |
| Użytkownik ma zapisywać odpowiedzi, wybory lub notatki. | [Instancja projekcji](instances.md) z odpowiednim schematem | Osobny stan i historia pracy powiązane z konkretną publikacją. |

**Definicja** opisuje wejścia, pola, reguły i nazwy plików. **Projection Runtime** wykonuje definicję i jej zależności, sprawdza wyniki i publikuje je razem. **Generacja** to jeden taki zestaw z identyfikatorem i wskazaniem wersji danych w Git. Jedną wersję definicji, np. `1.0.0`, można wykorzystać do utworzenia wielu generacji w różnych projektach.

### Wbudowane widoki i indeksy

| Polecenie | Wynik |
| --- | --- |
| `genesis project markdown <id>` | Zapisana struktura dokumentu trafia do `documents/<id>/` jako indeks i sekcje. |
| `genesis project knowledge` | Standardowe widoki zatwierdzonej wiedzy w `projections/`, w tym dostępna chronologia. |
| `genesis project build knowledge` | Wbudowany zestaw dla aplikacji. Cele `catalog` i `relations` dostarczają `catalog.json` i `relations.json`, a `knowledge` dodaje `index.md`. |
| `genesis project indexes` | Opcjonalne [indeksy nawigacyjne](indexes.md) w Neo4j i pgvector. |

Własna projekcja plikowa działa bez Dockera. Do korzystania z wyników w przeglądarce aplikacja może zbudować tabelę, wykres lub oś czasu na podstawie JSON. Wygląd i obsługę kliknięć określa aplikacja.

## Chronologia z akt

Załóżmy, że w projekcie `sprawa-01` są protokoły, zeznania i opisy nagrań. Prawnik chce sprawdzić dwie relacje dotyczące samochodu. Tak mógłby wyglądać **widok w aplikacji** na fikcyjnych danych po odczytaniu godzin.

| Dzień | Godzina według źródła | Co opisano | Gdzie sprawdzić |
| --- | --- | --- | --- |
| 14.03.2025 | około 18:40 | Świadek opisuje wyjazd samochodu z parkingu. | Zeznania, karta 128 |
| 14.03.2025 | 18:47 | W protokole odnotowano przejazd przy szlabanie. | Protokół oględzin, karta 342 |

Datę i cytat można pobrać z zatwierdzonych zdarzeń. Godzinę można odczytać z tekstu podczas analizy lub zapisać osobno jako adnotację. Numer karty akt można pokazać, gdy jest dostępny w materiale. Numer bloku Genesis identyfikuje fragment tekstu i ma inne znaczenie.

### 1. Sprawdź dostępne zdarzenia

W poleceniach zastąp `sprawa-01` aliasem własnego workspace. Do próby wystarczy dowolny projekt z co najmniej jednym zatwierdzonym zdarzeniem, również zbiór książek. Polecenia z plikami `docs/examples/` wykonuj z katalogu repozytorium Genesis lub podaj pełną ścieżkę do pobranego pliku.

```sh
genesis timeline --workspace sprawa-01 --limit 5
genesis project list --workspace sprawa-01
```

Jeśli brakuje zdarzeń, sprawdź `genesis plan --workspace sprawa-01`. Po zatwierdzeniu artefaktów etap [Temporal](GenesisSchemas/temporal/README.md) wyodrębnia zdarzenia i wiąże je z cytatami. Taka analiza może przekazywać treść dostawcy AI. Poniższe polecenia budowy `case.timeline` korzystają z gotowych danych lokalnie.

Runtime wymaga danych wejściowych zapisanych w Git. W nowym projekcie możesz zainstalować definicje od razu po `init`. Z planowaniem budowy poczekaj do pierwszego importu dokumentu. Do publikacji tej konkretnej chronologii potrzebny jest jeszcze wynik Temporal.

### 2. Zainstaluj definicję i zbuduj wynik

Przykładowa definicja [`case.timeline.json`](examples/projections/case.timeline.json) wybiera dwie tablice z wiedzy projektu. Ustawienie `auto: false` pozwala samodzielnie wybrać moment przebudowy.

```sh
genesis project import docs/examples/projections/case.timeline.json --workspace sprawa-01 --plan
genesis project import docs/examples/projections/case.timeline.json --workspace sprawa-01
genesis project build case.timeline --workspace sprawa-01 --plan
genesis project build case.timeline --workspace sprawa-01
genesis project status case.timeline --workspace sprawa-01
```

Pierwszy `--plan` pokazuje zmiany w definicjach. Import zapisuje pakiet w `projections/definitions/case.timeline/projection.json`. Drugi `--plan` pokazuje plan budowy. Dopiero budowa sprawdza rzeczywiste wiersze. `min_rows: 1` zatrzyma publikację przy pustej liście zdarzeń. `required` i `unique_by` chronią przed brakiem wymaganych wartości i powtórzeniem identyfikatora.

### 3. Otwórz publikację

```sh
genesis project read case.timeline timeline.md --workspace sprawa-01
genesis project read case.timeline timeline.json --workspace sprawa-01
genesis project read case.timeline time-links.json --workspace sprawa-01
```

| Plik | Zawartość | Jak go użyć |
| --- | --- | --- |
| `timeline.json` | Tablica zdarzeń z `events`. Każde ma własne `id`, identyfikator artefaktu `artifact` i dowód `source`. | Połącz zdarzenie z kartą artefaktu. Pokaż cytat `source.quote` i odsyłacz do `source.path` dla danego wydania. |
| `timeline.md` | Te same rekordy jako numerowane sekcje z listą pól. | Sprawdź pojedynczy wpis i jego źródło bez pisania aplikacji. |
| `time-links.json` | Zależności z `time_links`. Pola `from` i `to` zawierają identyfikatory zdarzeń. | Odtwórz zależności `before`, `after`, `during` i `overlaps`. Lista może być pusta. |

Zachowaj `axis`. Wartość `event` opisuje czas zdarzenia, `document` czas powstania lub wydania dokumentu, a `valid` okres obowiązywania. Świadek może 20 marca opisać zdarzenie z 14 marca. Obie daty mogą być prawidłowe.

[Format zdarzenia](GenesisSchemas/event/README.md) obsługuje rok, miesiąc i dzień. Pusta granica oznacza brak znanej daty. `approximate` sygnalizuje przybliżenie. Kolejność wierszy w JSON odzwierciedla wejście. Do ustalania kolejności zdarzeń wykorzystaj daty i jawne zależności. Zachowaj możliwość oznaczenia kolejności jako nieustalonej.

## Godziny z cytatów

Jeśli godziny są potrzebne tylko przy pojedynczym pytaniu, możesz od razu [zlecić analizę asystentowi](#analiza-rozbieżności-przez-asystenta). Gdy aplikacja ma wyświetlać godziny przy każdym otwarciu osi czasu, warto przygotować je raz i zachować w publikacji.

[`case.clock.json`](examples/projections/case.clock.json) korzysta z zainstalowanej definicji `case.timeline@1.0.0`. Pole `depends_on` wskazuje dokładną wersję, a `source` wybiera plik tej zależności. Model otrzymuje wybrane pola każdego zdarzenia, w tym cytat. Ma przepisać z niego określenie godziny do nowego pola `time_mention`.

| Tekst w `source.quote` | Oczekiwana adnotacja | Dlaczego |
| --- | --- | --- |
| „Wyjechał około 18:40.” | `około 18:40` | Przybliżenie jest częścią relacji. |
| „Przejazd odnotowano o 18:47.” | `18:47` | Podano godzinę opisanego zdarzenia. |
| „Widziałem go wieczorem.” | `""` | Brak godziny w cytacie. |

Po instalacji `case.timeline` można lokalnie sprawdzić zależności i plan budowy drugiej projekcji.

```sh
genesis project import docs/examples/projections/case.clock.json --workspace sprawa-01 --plan
genesis project import docs/examples/projections/case.clock.json --workspace sprawa-01
genesis project build case.clock --workspace sprawa-01 --plan
```

**Poniższa budowa z `--ai` przekazuje wybrane pola i cytaty skonfigurowanemu dostawcy.** Przed uruchomieniem na aktach sprawdź zakres przekazywanych danych. Pierwsza budowa może objąć wszystkie zatwierdzone zdarzenia projektu. `--limit` z wcześniejszego podglądu `timeline` dotyczy tylko tego podglądu.

```sh
genesis project build case.clock --workspace sprawa-01 --ai
genesis project read case.clock clock.json --workspace sprawa-01
genesis project read case.clock timeline.json --workspace sprawa-01
```

Odczytaj `clock.json`, `clock.md` oraz pliki zależności przez jeden cel `case.clock`. Powiąż adnotacje ze zdarzeniami po `id`. Runtime buduje komplet dla tego celu niezależnie od osobnej publikacji `case.timeline`. Przy kolejnej budowie z tą samą definicją i modelem Genesis może ponownie wykorzystać adnotacje dla wierszy, w których wszystkie wybrane wartości pozostały identyczne.

**Granice analizy.** `enrich` dodaje pola tekstowe. Model przetwarza partie do 24 wierszy i około 60 kB. Genesis sprawdza m.in. kompletność odpowiedzi i zachowanie danych źródłowych. Aplikacja może dodatkowo sprawdzić, czy niepuste `time_mention` występuje dosłownie w `source.quote`. Nawet przy zgodności tekstu sprawdź, którego zdarzenia dotyczy godzina. Cytat może pomijać potrzebne zdanie. Wtedy wróć do pełnej sekcji.

## Analiza rozbieżności przez asystenta

W przykładzie z parkingiem różnica między „około 18:40” i „18:47” sama w sobie nie przesądza o sprzeczności. Asystent może przeczytać sąsiednie fragmenty, porównać opis miejsc i sprawdzić, czy oba źródła dotyczą tego samego przejazdu. Taką analizę można wykonać bez `case.clock` i bez zmiany kodu Genesis.

### Przykładowe polecenie dla agenta w katalogu sprawy

> Odszukaj relacje dotyczące wyjazdu samochodu 14 marca. Oddziel czas zdarzenia od czasu sporządzenia dokumentu. Przy każdym opisie podaj dosłowny cytat, dokument, wydanie i blok. Sprawdź, czy opisano ten sam pojazd, miejsce i moment. Zachowaj przybliżenia. Podaj możliwe wyjaśnienia różnic, wskaż brakujące dane i wypisz fragmenty, których nie udało się sprawdzić. Oddziel treść źródeł od hipotez.

Agent może korzystać z [`context` i `timeline`](navigation.md), [grafu](graph.md) lub [`research`](research.md). Przy porównywaniu większej liczby dokumentów przydaje się opcjonalny etap [Temporal Discovery](GenesisSchemas/temporal-discovery/README.md). Ocenia m.in. możliwą tożsamość zdarzeń i konflikty czasowe. Zobacz liczbę grup i ewentualne wcześniejsze wyniki lokalnie.

```sh
genesis knowledge temporal-discovery --workspace sprawa-01 --plan
genesis timeline --workspace sprawa-01 --chronological --limit 20 --json
```

Uruchomienie Discovery bez `--plan` może przekazać materiał do AI. Po recenzji `timeline` pokazuje przyjęte wnioski w `temporal_findings`. Przy `more=true` zwiększ `--offset` o rozmiar strony. Przykładowe `time-links.json` zawiera wyłącznie powiązania z Temporal. Własny kod Go może pobrać także `temporal_discovery` przez [widok wiedzy SDK](../analysis/sdk.go).

### Inne zastosowania

Poniższe pomysły można zrealizować na podstawie [dostępnych źródeł danych](GenesisSchemas/projection-definition/README.md#pojedynczy-wynik). Kolumna po prawej opisuje dodatkową pracę aplikacji lub agenta.

| Cel | Co opublikować w projekcji | Co zrobić z wynikiem |
| --- | --- | --- |
| Zestawienie zeznań | Twierdzenia `assertions` z autorem, jeśli wskazuje go materiał, i cytatami | Porównać kolejne wersje opisu, zachować wyjaśnienia zmian. |
| Powiązania osób | `entities` i `relations` z identyfikatorami obu stron i źródłami | Narysować graf, oznaczyć osobno relacje wywnioskowane. |
| Analiza hipotezy | `cards` z `facts` i `inferred` | Wskazać materiały wspierające hipotezę, podważające ją i pozostające bez rozstrzygnięcia. |
| Przygotowanie pytań | `mentions` i `sections` z adresami fragmentów | Zaproponować pytania o niewyjaśnione szczegóły wraz z cytatami. |
| [Formularz Grantozy](grantoza.md) | Karty typu `ApplicationField` z identyfikatorami | Rozróżnić pola wniosku i załączników, określić reguły i zapisać odpowiedzi w instancji. |
| [Scena z Alicji](demo1-scene.md) | Postacie, relacje, zdarzenia i cytaty | Wybrać wątek, zaproponować dialog i zapisać wybory czytelnika. |

## Jak zaprojektować własny wynik

Najpierw ustal, kto będzie czytał wynik, z jakich danych ma powstać jeden wiersz i po czym aplikacja go rozpozna. Dla każdej wartości określ, czy wystarczy przepisać ją ze źródła, czy wymaga interpretacji. Zdecyduj, co oznacza brak danych i kiedy publikacja powinna się zatrzymać.

Możesz samodzielnie przygotować [definicję JSON](GenesisSchemas/projection-definition/README.md) albo poprosić agenta o użycie skilla [`genesis-projection-designer`](../skills/genesis-projection-designer/SKILL.md).

> Przygotuj projekcję case.notes. Każde zatwierdzone zdarzenie ma być oddzielnym wierszem. Zachowaj id, label i source. Wymagaj unikalnego id. Przygotuj notes.json dla aplikacji i notes.md do przeglądu. Budowa ma działać lokalnie bez modelu. Pokaż propozycję przed instalacją.

```sh
genesis project design case.notes --workspace sprawa-01 --prepare --prompt "Z events wybierz id, label i source. Przygotuj notes.json i notes.md. Zachowaj osobne wpisy i wymagaj unikalnego id."
```

`--prepare` przygotowuje zadanie do [obsługi przez agenta](cli.md#definicje-i-biblioteki). Aby od razu zlecić projektowanie skonfigurowanemu dostawcy AI, pomiń tę flagę. Dostawca otrzyma cel, informacje o typach, przykładowe nazwy kart i opisy dostępnych definicji. W wyniku `proposed` sprawdź uzasadnienie `rationale` oraz plik wskazany w `path`. Użyj tego pliku przy `project import`, tak jak w przykładzie `case.timeline`.

**AI może zaprojektować definicję jednorazowo.** Jeśli wyniki i ich zależności korzystają tylko z zapisanych danych, kolejne budowy wykonasz lokalnie. Dodanie `enrich` oznacza, że także budowa wymaga dostępu do modelu.

## Odczyt w aplikacji

Po udanej publikacji `projections/runtime/<id>/current.json` wskazuje bieżący zestaw w `sets/<generacja>/`. Runtime przełącza ten wskaźnik po sprawdzeniu wszystkich wyników. Gdy kolejna budowa się nie powiedzie, poprzedni komplet pozostaje dostępny.

- `genesis project read case.timeline timeline.json --workspace sprawa-01` wypisuje zawartość pliku, czyli tablicę JSON.
- Ta sama komenda z `--json` zwraca obiekt z metadanymi. Pole `content` jest tekstem. Dla pliku JSON aplikacja odczytuje tablicę przez `JSON.parse(result.content)`, gdzie `result` jest już odczytanym obiektem odpowiedzi.
- W [lokalnym HTTP API](serve.md#połączenie-z-aplikacji) wyślij poniższą treść przez `POST /v1/workspaces/sprawa-01/actions` z tokenem serwera. Do samego odczytu wystarcza domyślny tryb `genesis serve --workspace sprawa-01`.

```json
{
  "action": "project.read",
  "input": { "name": "case.timeline", "path": "timeline.json" }
}
```

Przy pobieraniu kilku plików sprawdzaj `generation`. Jeśli między odczytami zmieniła się generacja, pobierz pliki ponownie z tego samego celu. `published_commit` wskazuje wersję Git, z której pochodzą dane. Przy starszej publikacji otwieraj cytat z tej wersji, bo bieżący tekst mógł już się zmienić.

## Aktualizacja i przenoszenie

| Sytuacja | Działanie |
| --- | --- |
| Doszedł dokument | Przetwórz go i zatwierdź wiedzę. Po odświeżeniu Temporal ponów `project build case.timeline`. Własne definicje z `auto: true` może odświeżać pełny `process`. |
| Potrzebujesz automatycznych adnotacji AI | Dla zainstalowanej definicji z `auto: true` ustaw lokalną zgodę przez `project use <id> --allow-ai`. `--ai` przy pojedynczej budowie obowiązuje tylko dla niej. [Zasady odświeżania](projection-designer.md#kiedy-powstaje-kolejna-publikacja). |
| Zmieniają się kolumny lub instrukcje | Zwiększ wersję definicji. Sprawdź zmianę przez `project import <plik> --plan` i zastosuj ją przez `--migrate`. Zależności wskazują konkretne wersje. Zaktualizuj także definicje korzystające ze zmienionej wersji. |
| Wynik wymaga korekty | `project review` ocenia opublikowane wiersze z AI. `project enhance` proponuje kolejną wersję definicji. [Przegląd i ulepszenia](projection-designer.md#review-i-enhance). |
| W trakcie pracy odkryto brak w wiedzy | [`refine`](refinement.md) przyjmuje propozycje poprawek z cytatami i obsługuje ich recenzję. Sygnał `contradiction` można zachować do analizy. Ma wyłączoną bezpośrednią publikację. |

### Ta sama definicja w kolejnej sprawie

Po zainstalowaniu obu przykładów wyeksportuj `case.clock` wraz z jego zależnością. Zastąp `sprawa-02` aliasem istniejącego projektu docelowego. Wybierz wolną nazwę pliku eksportu.

```sh
genesis project export case.clock --workspace sprawa-01 --out case.clock.bundle.json
genesis project import case.clock.bundle.json --workspace sprawa-02 --plan
genesis project import case.clock.bundle.json --workspace sprawa-02
```

Pakiet zawiera definicje. Dane wynikowe powstaną z akt drugiej sprawy po uruchomieniu budowy w tym projekcie. Przed przekazaniem pakietu sprawdź, czy autor nie umieścił informacji z akt w opisach lub instrukcjach. Przy wielu sprawach możesz też utrzymywać [wspólną bibliotekę](projection-designer.md#skąd-pochodzą-definicje).

### Jak rozpoznać stan publikacji

`genesis project status case.timeline --workspace sprawa-01` porównuje publikację z bieżącym stanem Git.

| Wynik | Co oznacza | Co zrobić |
| --- | --- | --- |
| `unpublished` | Brak opublikowanego zestawu. | Wykonaj `project build` i sprawdź walidację. |
| `current` | Publikacja odpowiada bieżącemu stanowi. | Odczytaj pliki przez `project read`. |
| `stale` | Stan projektu zmienił się od publikacji. Dotyczy to również commita po imporcie drugiej definicji. | Sprawdź `project build <id> --plan` i ponów budowę. Runtime może wykorzystać wcześniejsze wyniki przez `reuse`. |

Przy błędzie sprawdź nazwę celu w `project list`, dostępne wersje w `project registry` i komunikat walidatora. Po usunięciu przyczyny ponów tę samą budowę. [SDK i Runtime](projection-sdk.md#spójność-i-wznowienie) opisują warunki wznowienia oraz ponownego użycia wyników.

[Indeks dokumentacji](README.md) · [Komendy CLI](cli.md#projekcje-i-indeksy) · [Format JSON](GenesisSchemas/projection-definition/README.md) · [Projektowanie z AI](projection-designer.md) · [SDK w Go](projection-sdk.md)
