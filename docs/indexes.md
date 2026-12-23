# Lokalne wyszukiwanie w PostgreSQL i Neo4j

Źródłem wiedzy do odczytu są pliki Markdown w workspace. Karty znajdują się w `knowledge/artifacts/`, propozycje w `knowledge/reviews/<sha>/artifacts/`, a tekst podzielony na bloki w `documents/<id>/sections/`. Pliki JSON przechowują m.in. UUID, zakresy bajtów, strukturę, decyzje i dane do walidacji. Git zachowuje historię wydań. Obie bazy można odtworzyć z plików workspace.

Do sprawdzenia powtarzalności służy [`genesis project validate --indexes`](validation.md). Porównuje oddzielne generacje, również pod kątem wpływu grupowania tekstów w partie Qwen3 na wektory i kolejność trafień.

Do przeglądania powiązań w samym Neo4j służy [`genesis graph`](graph.md). Na przykład `genesis graph UUID --depth 2` pokazuje dwa poziomy drzewa. Zapytanie korzysta tylko z lokalnego grafu i plików workspace.

## Jak Genesis dobiera kontekst

Załóżmy, że w umowie podano czas naprawy, a na karcie urządzenia jest tylko ogólny opis serwisu. Pytanie „Ile godzin ma serwis na usunięcie usterki?” może trafić bezpośrednio w zdanie o terminie albo w twierdzenie zapisane podczas analizy. W obu przypadkach Genesis wraca do konkretnego bloku w umowie. Użytkownik może sprawdzić, czy termin obowiązuje także w dni wolne.

1. **Neo4j** szuka identyfikatora, nazwy, aliasu lub tytułu. Przy dokładnym dopasowaniu Genesis korzysta od razu z połączeń do bloków. Jeżeli nazwa jest częścią dłuższego pytania, pozostałe słowa uczestniczą w wyszukiwaniu. Graf przechowuje adresy bloków i powiązania z dowodami. Tekst bloków pozostaje poza Neo4j.
2. **PostgreSQL** przechowuje kopie opisów kart, streszczeń sekcji, pojedynczych twierdzeń z nazwą podmiotu oraz tekstów bloków. Każdy z tych wpisów można znaleźć po słowach i po znaczeniu. `search_entries` podaje liczbę wpisów. Wzmianki, relacje, wnioski i obrazy nie mają własnych wektorów. Projekcje SDK z filtrem typów nadal ograniczają wyszukiwanie do kart wybranych przez definicję.
3. **ParadeDB** ocenia dopasowanie słów za pomocą BM25. **pgvector** porównuje wektor pytania z wektorami wpisów obliczonymi lokalnie przez Qwen3. Obie listy uwzględniają identyfikator workspace, opublikowaną generację i dostęp do danych roboczych przed nałożeniem limitu. Każda lista mieści do 50 kandydatów lub do podanego limitu, jeżeli jest większy.
4. **Ponowne ustalenie kolejności** odbywa się w Go bez kolejnego wywołania modelu. Genesis sprowadza wyniki każdej listy do przedziału 0–1. Przy dwóch listach waga słów wynosi 75%, a podobieństwa wektorów 25%. Pojedyncza dostępna lista ma pełną wagę. Silnik dodaje punkty za trafienie w grafie, dokładną nazwę, całą frazę i różne słowa pytania. Kilka twierdzeń z jednego bloku prowadzi do jednego wyniku. Graf uzupełnia listę o bloki powiązane z kartami i sekcjami. Wynik `score` służy do porządkowania w obrębie zapytania i może przekraczać 1.
5. **Odczyt źródła** odbywa się w Markdown. `retrieve` zwraca przy trafieniu w twierdzenie adres oryginalnego bloku i `assertion_id`. `context` dołącza wpisy z kart, gdy zgadzają się dokument, wydanie, sekcja i blok. [`ask`](ask.md) sprawdza jeszcze treść i zakresy cytatów. [`research`](research.md) pozwala porównać dowody z kilku dokumentów.

[Interfejs SearchProvider](../projection/indexes/retrieve.go) oddziela pobieranie kandydatów od [ustalania kolejności](../projection/indexes/ranking.go). Implementacja przekazuje dwie listy posortowane od najlepszego wyniku. [Adapter PostgreSQL](../projection/indexes/postgres_search.go) wykonuje zapytania parametryzowane. Jeżeli Qwen3 nie odpowie, Genesis może wykorzystać znalezione już dopasowania słów. Przy braku jednej z baz w trybie `both` odczyt może korzystać z drugiej.

`retrieve` i `context` działają również bez baz. Przy braku aktualnej projekcji Genesis odczytuje dane z plików. Wyszukiwanie lokalne ma mniejszy zakres dopasowań semantycznych. Tryb `adaptive` wymaga aktualnych indeksów. Podczas przerwy w dostępie do baz zwykłe przetwarzanie korzysta z plików. Jeżeli potrzebujesz audytu bez baz, wybierz `strict`.

## Uruchomienie

Po [instalacji na Windowsie lub Linuxie](installation.md) uruchom lokalny silnik Docker z wtyczką Compose. Polecenia działają w dowolnym katalogu. Pierwsze uruchomienie pobiera obrazy, biblioteki i model.

```bash
genesis doctor
genesis services start
genesis services status
```

| Usługa | Adres na hoście | Rola |
| --- | --- | --- |
| PostgreSQL 17 z [pgvector](https://github.com/pgvector/pgvector#hybrid-search) i [ParadeDB](https://www.paradedb.com/docs/reference/hybrid/overview) | `127.0.0.1:15432`, baza i użytkownik `genesis` | BM25 i podobieństwo kosinusowe dla kart, sekcji, twierdzeń oraz bloków. |
| [Neo4j](https://neo4j.com/docs/cypher-manual/current/patterns/variable-length-paths/) 5.26 Community | [Browser](http://127.0.0.1:17474), `bolt://127.0.0.1:17687`, użytkownik `neo4j` | Struktura, relacje i adresy w Markdown. |
| [Qwen3-Embedding-0.6B](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B) | `127.0.0.1:18091/health` | Lokalny [ONNX](https://huggingface.co/onnx-community/Qwen3-Embedding-0.6B-ONNX) na CPU, 1024 wymiary. |

Genesis generuje plik z hasłami `indexes.env` w [katalogu konfiguracji użytkownika](installation.md#pliki-użytkownika). Zachowuje dane utworzone wcześniej przez polecenie `genesis services start`. Zmienna `GENESIS_INDEX_ENV` pozwala wskazać inny plik. W Browser użyj hasła `GENESIS_NEO_PASSWORD`. Zachowaj plik przy ponownym uruchomieniu z tymi samymi wolumenami. Hasła i dane dokumentów pozostają poza repozytorium aplikacji. Docker i użytkownicy z dostępem do jego wolumenów mogą odczytać zindeksowane treści, również robocze. Identyfikator workspace rozdziela zapytania aplikacji. Wszystkie workspace używają tych samych kont baz danych.

Zatrzymaj usługi przez `genesis services stop`. Ponownie uruchom `genesis services start`. Obliczanie wektorów i `retrieve` działają lokalnie. Wywołania generatywne `process`, `ask` i `research` nadal przekazują wybrane dane dostawcy AI lub agentowi.

## Aktualizacja do indeksu v5

Nowa wersja zapisuje w PostgreSQL także pełne bloki dokumentów, w tym roboczych. Uwzględnij to przy ustalaniu dostępu do lokalnego wolumenu i jego kopii. Oddzielny identyfikator workspace ogranicza wyniki aplikacji. Osoby z dostępem administracyjnym do PostgreSQL mogą odczytać wszystkie projekty.

Po aktualizacji programu uruchom usługi raz. Wykonaj polecenie `project indexes` w każdym workspace, w którym chcesz korzystać z rozszerzonego wyszukiwania. Poniżej `biblioteka` oznacza lokalny alias projektu.

```bash
genesis services start
genesis doctor
genesis project indexes --workspace biblioteka --backend both
genesis project indexes --workspace biblioteka --status --json
genesis retrieve "termin naprawy urządzenia" --workspace biblioteka --limit 5 --json
```

[Obraz PostgreSQL](../deploy/postgres/Dockerfile) zachowuje bazę obrazu pgvector dla PostgreSQL 17 i dotychczasowy wolumen. Podczas budowy pobiera z obrazu ParadeDB rozszerzenie `pg_search` 0.28.3. `doctor` sprawdza dostępność zgodnego rozszerzenia. Pierwsze polecenie budowy indeksów tworzy wspólny indeks BM25. Na starszym serwerze bez rozszerzenia działa tekstowe wyszukiwanie PostgreSQL z indeksem GIN. Po wymianie obrazu wystarczy ponowić `project indexes`, również przy aktualnej generacji.

Zgodną z obecnym modelem generację v4 można odczytać do czasu publikacji v5. Status `stale` informuje o dostępnej zmianie formatu. Przy pierwszej budowie Genesis wykorzystuje wcześniejsze wektory kart i sekcji, a oblicza brakujące wektory twierdzeń i bloków. Czas operacji i wymagane miejsce rosną wraz z liczbą nowych tekstów. Nie trzeba powtarzać analizy dokumentów. W `--status --json` sprawdź `index.format`, `index.embedded` i `index.reused`.

## Przerwa w działaniu usług

Gdy baza lub model są niedostępne, `status` może wskazać `offline`. Zmiany wymagające ponownej publikacji otrzymują stan `deferred`. Plik `.genesis/index-pending.json` wiąże zlecenie z konkretną instancją i wyborem baz. Zachowana generacja pozostaje w `.genesis/indexes.json`. `genesis services start` i `restart` ponawiają zaległości. Po ręcznym uruchomieniu usług użyj `genesis services sync`. Jawna budowa indeksów, `graph`, `--crosscheck adaptive` i publikacja zestawu wymagającego baz zgłaszają błędy zależności.

## Podgląd budowy indeksów

W drugim terminalu uruchom `genesis status --workspace library --watch`. Zarówno osobne `genesis project indexes`, jak i krok `project.indexes` w `genesis process` raportują postęp w `.genesis/progress.json`. Podczas pełnego przebiegu identyfikator i zegar procesu pozostają wspólne dla wszystkich etapów.

- **Qwen3 embeddings** pokazuje liczbę zakończonych partii, ETA obliczeń oraz liczbę nowych i ponownie użytych wektorów. Każda partia może zawierać inną liczbę tekstów. Mapa partii i ETA dotyczą wyłącznie nowych obliczeń.
- **Writing pgvector entries** oznacza zapis listy wpisów wyszukiwania. Jeżeli wszystkie wektory są dostępne, Genesis przechodzi od razu do zapisu.
- **Writing Neo4j graph** pokazuje liczby zapisanych węzłów i krawędzi. Procent dotyczy obu rodzajów rekordów łącznie.
- **Validating indexes** i **Publishing indexes** oznaczają sprawdzenie danych i publikację nowej generacji. Po pomyślnym zakończeniu `genesis project indexes --workspace library --status` powinno zwrócić `current`.

`status --json` udostępnia szczegóły w `progress.tasks[0].indexing`. Odczyt stanu, wyłączenie indeksów i wywołanie bez zmian nie zastępują ostatniego przebiegu. Automatyczne odświeżenie wywołane przez inne samodzielne polecenie pozostawia jego dotychczasowy zapis postępu.

## Zmiana modelu na Qwen3

Po aktualizacji programu uruchom `genesis services start` i `genesis project indexes --workspace library` osobno dla każdego aktywnego workspace. `--rebuild` jest opcjonalne. Status `stale` przy starszej generacji oznacza, że trzeba przeliczyć indeks. Sprawdź `model`, `format` i `generation` przez `genesis project indexes --workspace library --status --json`. Dane logowania, oryginały, Markdown, UUID i wyniki analizy pozostają bez zmian. Nie trzeba uruchamiać ponownie `process`.

- [Pobieranie wag](../deploy/embeddings/fetch.py) podczas budowy obrazu używa przypiętej rewizji oraz sum SHA-256 modelu i tokenizera. [Usługa](../deploy/embeddings/service.py) wysyła instrukcję wyszukiwania tylko w zapytaniu. Długie teksty dzieli lokalnie na odcinki do 512 tokenów razem z instrukcją i tokenem końca tekstu. Odczytuje stan ostatniego rzeczywistego tokenu, sumuje reprezentacje odcinków i normalizuje wektor.
- [Adapter pgvector](../projection/indexes/semantic.go) usuwa ograniczenie `vector(384)` ze starszej tabeli. Pozwala to przechować starsze wektory w czasie tworzenia nowej generacji. Klucz uwzględnia model. Genesis przed publikacją sprawdza generację i rozmiar wektorów. Zapytania do pgvector używają wyłącznie generacji zgodnej z modelem aplikacji.
- Przeliczenie pierwszej generacji na CPU może trwać długo. Po przerwaniu ponów `genesis project indexes`. Zatwierdzone partie pozostają w pamięci podręcznej PostgreSQL. Przy zmianie dokumentu ponownego przeliczenia wymagają tylko nowe treści.

### Qwen3 i niezależność od partii

Wersja `qwen3-embedding-0.6b-c25a394-u8-single-v2` zachowuje wagi i wymiar wektora. Klient grupuje opisy w żądania HTTP. Tokenizer pracuje na grupie, a ONNX dostaje za każdym razem tylko jeden fragment, bez dopełniania do długości innego tekstu. Zapytania interaktywne mają pierwszeństwo między fragmentami. Przy długich opisach usługa sumuje wektory fragmentów w kolejności tekstu i normalizuje wynik.

Po przejściu z `u8-last-v1` uruchom aktualną wersję CLI i usługi. Starsza generacja ma stan `stale`. Pierwsze odświeżenie przelicza wektory pod nowym kluczem. W razie błędu Genesis zachowuje wskaźnik poprzedniej generacji. Dla każdej kolejnej biblioteki wystarczy powtórzyć polecenia `project indexes`. W środowisku ze standardową lokalizacją konfiguracji możesz wymienić samą usługę kodującą.

```bash
make build
docker compose --env-file "$HOME/.config/genesis/indexes.env" up -d --no-deps --build --wait embeddings
genesis project indexes --workspace library
genesis project indexes --workspace library --status --json
```

[Test niezależności kodowania](../projection/indexes/semantic_test.go) porównuje bezpośrednio wektory dla pojedynczych i pogrupowanych opisów, duplikatów, przestawionej kolejności, zapytań i tekstu podzielonego na fragmenty. Wymaga działających usług lokalnych. [Walidator](validation.md) dodatkowo sprawdza wyniki całego procesu z historią Git.

```bash
GENESIS_TEST_INDEXES=1 go test -count=1 -run '^TestQwenBatchIndependence$' ./projection/indexes
```

## Włączenie i cykl życia

Indeksy można włączyć przed pierwszym importem. Ostatnie polecenie wymaga przygotowanych dokumentów i artefaktów.

```bash
genesis project indexes --workspace library
genesis project indexes --workspace library --status --json
genesis plan --workspace library
genesis knowledge crosscheck --workspace library --mode adaptive --plan
```

Po włączeniu indeksów zwykły `genesis process --workspace library --workers 4` odświeża projekcje i automatycznie zatwierdza propozycje. Cross-check pozostaje wyłączony. [Opcjonalny audyt](process.md#opcjonalny-cross-check) dodasz przez `--crosscheck strict` lub `--crosscheck adaptive`. Ten drugi wariant może też włączyć lokalne indeksy podczas przebiegu.

1. Po włączeniu projekcji `add` odświeża dokument, jego wydanie, tagi i adresy obrazów. Import bez analizy nie wymaga wektora dla nowego dokumentu. Jeśli usługa jest niedostępna, import pozostaje zapisany, a `index_warning` informuje o potrzebie odświeżenia. Po przygotowaniu struktury `project.indexes` buduje widok `source` z sekcjami i blokami. Przy kolejnych dokumentach ekstrakcja może ustawić kolejność znanych kandydatów według podobieństwa treści.
2. Po wydobyciu artefaktów Genesis publikuje widok `draft` z propozycjami i adresami cytatów. Domyślnie przechodzi do przeglądu tożsamości.
3. Po korektach i zatwierdzeniach aktualizuje indeksy według bieżących identyfikatorów. Etap `accepted` oznacza, że dokumenty z tekstem mają zatwierdzoną wiedzę i nie ma otwartych propozycji. W trakcie `process` recenzent może dostać dodatkową kandydaturę tożsamości do oceny.
4. Po Discovery, Temporal i opcjonalnym Reconcile sprawdza aktualność kolejnej generacji. Podczas tych etapów sąsiednie nazwy są jedynie wskazówką dla modelu. Dowodem pozostaje fragment źródła. Liczba wywołań tych etapów może pozostać taka sama.

Przy włączonych indeksach samodzielny zapis struktury, propozycji, decyzji lub syntezy przez CLI również odświeża widok. Po zmianach z Git lub zakończeniu procesu uruchomionego starszą binarką sprawdź `--status`. W razie `stale` powtórz `genesis project indexes`. Awaria indeksowania po zapisie zostawia zapisane pliki. Pierwsze przeliczenie dużego zbioru może potrwać. Po przerwaniu można ponowić komendę.

## Koszt i pokrycie Cross-check

[Kiedy uruchomić audyt](crosscheck-cost.md) wyjaśnia wybór trybu i interpretację kosztu.

`genesis knowledge crosscheck --mode adaptive --plan` oblicza liczbę wybranych partii i par artefakt–blok bez wysyłania tekstu do dostawcy AI. Podaje też pełny wariant dla **tej samej wielkości grup i limitu 64 000 bajtów na okno**. Opcja `--json` zwraca m.in. `selected_batches`, `strict_batches`, `selected_artifact_blocks` i `possible_artifact_blocks`. `genesis plan --crosscheck adaptive` szacuje koszt wejścia dla pełnego skanu przed selekcją.

- `strict` przegląda wszystkie bloki wszystkich opracowanych dokumentów, domyślnie grupami po 12 artefaktów. `--adaptive-batching` pozwala na większe okna i dzielenie trudnych partii bez zmniejszania zakresu.
- `adaptive` stosuje domyślnie grupy do 80 artefaktów. Bierze okna z nazwami i aliasami oraz miejscami wskazanymi przez graf. Uwzględnia łamanie wierszy w nazwach, współwystępowanie słów i powtarzające się terminy. Porównuje wektor karty z wektorami sekcji każdego dokumentu. Dobiera sąsiednie sekcje w całości, o ile mieszczą się w oknie. Długie sekcje dzieli na granicach bloków. Rozszerza bliskie wyniki i dodaje deterministyczną próbkę kontrolną. Tekst do weryfikacji pochodzi z bloków Markdown sprawdzonych względem wydania. Jeżeli selekcja w danym oknie wymaga tylu samo partii co pełny przegląd, dołącza pozostałe artefakty. Pojedynczy blok pozostaje w całości. Późniejsze podziały, ponowienia, trafienia w pamięci podręcznej i weryfikacja wpływają na rzeczywisty czas.
- Oba tryby obsługują `--group-size 1..100`. Zakres kontroli selektywnej znajduje się w `plan.selected_windows` [raportu](GenesisSchemas/crosscheck/README.md). Kontrola selektywna może pominąć pośrednie odwołania. Raport `adaptive` nigdy nie zaspokaja żądania `strict`. Pełny aktualny raport może zastąpić selektywny.
- Przy włączonych indeksach i jawnie zleconym audycie w `process` etap `knowledge.verify` poddaje nowe wzmianki, twierdzenia i relacje z otwartych propozycji osobnej recenzji AI. Tylko akceptacja z wysoką pewnością może trafić do korekty. Niejednoznaczności i konflikty pozostają w raporcie. [Historia decyzji](GenesisSchemas/crosscheck-review/README.md) pozwala odtworzyć zmianę.

Do oszacowania kosztu użyj [porównania planów audytu](crosscheck-cost.md#jak-oszacować-koszt-dla-własnych-dokumentów). Jakość wyszukiwania sprawdź osobno. Wybierz pytania o dokładną nazwę, alias i opis bez użycia nazwy. Dla każdego ustal oczekiwany dokument i blok. Sprawdź ich pozycję w `retrieve --json` oraz treść cytatu po otwarciu źródła. Zachowaj identyczny limit wyników i stan wiedzy przy porównywaniu różnych konfiguracji.

### Porównanie modeli wektorowych

Opcjonalny [skrypt porównawczy](../deploy/embeddings/compare.sh) mierzy pozycję oczekiwanej etykiety w rankingu lokalnego modelu oraz BGE-M3. Wymaga działających usług Compose i zaindeksowanego workspace. Przygotuj plik JSON z parami hasło i dokładna etykieta karty, na przykład `[["termin wymiany", "Harmonogram przeglądów"]]`. Użyj etykiet obecnych w Twoim indeksie. W katalogu repozytorium wykonaj poniższe polecenia, podstawiając obie ścieżki. Budowa obrazu pobiera model. Porównanie czyta lokalne dane i nie publikuje nowego indeksu.

```bash
docker build -t genesis-bge-compare:local -f deploy/embeddings/compare.Dockerfile deploy/embeddings
./deploy/embeddings/compare.sh KATALOG_WORKSPACE PLIK_ZAPYTAN.json
```

## Wyszukiwanie i diagnostyka

```bash
genesis retrieve "Kiedy należy przeprowadzić przegląd?" --workspace library --limit 8
genesis retrieve "harmonogram" --workspace library --draft --json
genesis project indexes --workspace library --rebuild
```

Pole `via` wskazuje źródło dopasowania. `graph` oznacza graf, `bm25` dopasowanie ParadeDB, `fts` wyszukiwanie tekstowe PostgreSQL, `vector` podobieństwo wektorowe, `hybrid` zgodność kilku metod, a `markdown` odczyt z plików. `retrieve` domyślnie pomija dane robocze. `--draft` jawnie je dołącza. Sprawdź `via`, `draft`, `path`, `revision` i `block`. Wyniki stanowią kandydatów do lektury. `ask` sprawdza adresy w zatwierdzonym zbiorze i wraca do wyszukiwania w plikach, jeśli indeks jest nieaktualny lub niedostępny.

Wybierz `--backend both` (domyślnie), `pgvector` albo `neo4j`. Sam graf używa dopasowań tekstowych i powiązań, sam pgvector pomija rozszerzenie grafowe. Identyfikatory `workspace_id` i `generation` odczytaj z `project indexes --status --json`. Parametry `$space` i `$gen` w Browser ustaw na te wartości.

```cypher
MATCH (m:GenesisSlot {space:$space,generation:$gen})
MATCH (a:Genesis {space:$space,generation:m.slot,kind:'artifact'})-[r:LINK]->(b:Genesis)
WHERE r.kind = 'relation' AND NOT a.draft AND NOT b.draft
RETURN a.label, r.predicate, b.label, r.evidence LIMIT 20
```

[Warstwa projekcji](../projection/indexes/runtime.go) buduje nową generację, sprawdza liczbę węzłów, wektorów i krawędzi oraz ponownie sprawdza wersję danych. Dopiero wtedy podmienia lokalny wskaźnik `.genesis/indexes.json`. [Trwały UUID projektu](workspaces.md) umożliwia przeniesienie katalogu z zachowaniem klucza bazy. Identyczne kopie mogą korzystać z jednej generacji. Format `genesis-navigation-v5` obsługuje przyrostowy zapis grafu. Lista wpisów pgvector powstaje dla każdej generacji, a przeliczenia wektorów wymagają tylko nowe treści. Po zastąpieniu generacji sprawdza odwołania wszystkich lokalnych kopii przed usunięciem jej wpisów i nieużywanych wektorów. `--rebuild` wymusza publikację nawet przy tej samej wersji danych. Klucz wektora obejmuje workspace, wersję modelu i dokładną treść. `--disable` odłącza workspace, pozostawiając dane w bazach. Po przerwanym zapisie lub zmianie adapterów w wolumenach mogą pozostać wcześniejsze generacje. Sprawdź je przez [`genesis gc`](workspaces.md#sprzątanie).

### Przyrostowe aktualizacje Neo4j

Po włączeniu indeksów pełny przebieg publikuje strukturę dokumentów, a po analizie schematu dodaje połączenia `type_hint` z bloków do aktywnych typów `schema_type`. Każde wskazanie dotyczy konkretnej wersji struktury. Podpowiedź nie jest dowodem. W Identity Review model może zobaczyć do ośmiu sąsiadów każdego obiektu wraz z ich typami. Wspólny sąsiad nie wymusza scalenia.

W trakcie zatwierdzania kolejnych dokumentów Genesis zachowuje jedną wycofaną kopię grafu do ponownego użycia. Bieżący graf pozostaje dostępny do czasu publikacji następnej generacji. Przy kolejnym zapisie Genesis porównuje właściwości węzłów oraz zbiory ich wychodzących relacji, uwzględniając cytaty i powtórzenia. Zapisuje zmienione węzły, zastępuje zmienione listy relacji i usuwa nieaktualne węzły. Przy braku wolnej kopii, pierwszej migracji z v3 lub `--rebuild` zapisuje pełny graf. Kopia używana przez inny projekt pozostaje chroniona.

`genesis project indexes --status --json` pokazuje `reused_nodes` i `reused_edges`, kiedy udało się uniknąć części zapisów. Zmiana formatu wymaga jednorazowego odświeżenia przez `genesis project indexes` lub zwykły pełny przebieg `process`. Przebudowa indeksu nie wymaga ponownej analizy dokumentów przez model generatywny.

### Jak porównywać czas aktualizacji

Porównuj zapis przyrostowy oraz pełny dla tego samego stanu docelowego. Sprawdź liczbę węzłów i krawędzi, odsyłacze do bloków i sąsiadów kilku wybranych kart. Rozdziel czas przygotowania danych, zapisu w Neo4j i walidacji. Koszt przeliczenia wektorów w pgvector oraz pracy modelu zależy od innych czynników.

Testy integracyjne po uruchomieniu kontenerów wykonuje `GENESIS_TEST_INDEXES=1 go test -count=1 -run 'TestLocalIndexesWorkflow|TestIncrementalNeo4j' ./analysis ./projection/indexes`. Używają tymczasowych danych, kontrolowanych odpowiedzi modelu generatywnego i rzeczywistych usług lokalnych.
