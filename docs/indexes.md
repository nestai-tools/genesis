# Lokalne projekcje pgvector i Neo4j

Źródłem wiedzy do odczytu są pliki Markdown w workspace. Karty znajdują się w `knowledge/artifacts/`, propozycje w `knowledge/reviews/<sha>/artifacts/`, a tekst podzielony na bloki w `documents/<id>/sections/`. Pliki JSON przechowują m.in. UUID, zakresy bajtów, strukturę, decyzje i dane do walidacji. Git zachowuje historię wydań. Obie bazy można odtworzyć z plików workspace.

Do sprawdzenia powtarzalności służy [`genesis project validate --indexes`](validation.md). Porównuje oddzielne generacje, również pod kątem wpływu grupowania tekstów w partie Qwen3 na wektory i kolejność trafień.

Do przeglądania powiązań w samym Neo4j służy [`genesis graph`](graph.md). Na przykład `genesis graph "Czerwona Królowa" --workspace demo1 --depth 2` pokazuje dwa poziomy drzewa. Zapytanie korzysta tylko z lokalnego grafu i plików workspace.

## Jak Genesis dobiera kontekst

W Genesis RAG łączy wyszukiwanie źródeł z przygotowaniem odpowiedzi przez model językowy. Qwen3 koduje tekst jako wektor, a pgvector porównuje go z wektorami kart i sekcji. Wysoka pozycja w wynikach oznacza dopasowanie do zapytania. Aby ustalić, czy źródło potwierdza twierdzenie, trzeba odczytać odpowiedni blok Markdown. [Próba z hasłem „o bieganiu”](research.md#próba-z-qwen3-na-haśle-o-bieganiu) pokazuje oba kroki.

1. **Neo4j** przechowuje układ dokumentów, bieżące wydania, sekcje, adresy bloków, tagi, tematy, odnośniki do obrazów, aliasy, artefakty i powiązania z dowodami. Obejmuje też zatwierdzone wnioski, zdarzenia i porównania. Węzły bloków zawierają adres i szacowany rozmiar. Pełny tekst i cytaty pozostają w plikach.
2. **pgvector** dostaje po jednym wpisie na artefakt (nazwa, typ, aliasy, opis) oraz na sekcję (tytuł, streszczenie, tematy). Bloki, wzmianki, twierdzenia, relacje i obrazy nie mają własnych wektorów. Liczbę wpisów pokazuje `search_entries`, a rozmiar grafu podają `nodes` i `edges`.
3. **`retrieve`** zaczyna od nazw, UUID, aliasów i tytułów w grafie. Przy wyraźnym dopasowaniu pomija obliczenie embeddingu zapytania. Proste warianty polskich słów, np. „zajączek” i „zając”, pomagają wyszukiwać. Nie zmieniają tożsamości postaci. Przy luźnym pytaniu ranking tekstowy i wektorowy wskazuje dodatkowe karty oraz sekcje. Przy słabszym dopasowaniu Genesis przeplata kandydatów z obu list przed zastosowaniem limitu. Pierwszeństwo zachowuje karta dopasowana po słowie z nazwy. Graf prowadzi do bloków z dowodami.
4. **`context`** pobiera karty i całe bloki ze wskazanych plików Markdown. Dołącza wpisy z kart, gdy zgadzają się dokument, wydanie, sekcja i blok. Respektuje `--budget`. Przy aktualnych indeksach i czystych drzewach Git odczytuje tylko wybrane strony. **`ask`** dodatkowo sprawdza zatwierdzone dane, treść wybranych bloków i zakresy cytatów. Sam wynik wyszukiwania nie uzasadnia odpowiedzi.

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
| PostgreSQL 17 z [pgvector](https://github.com/pgvector/pgvector#hybrid-search) | `127.0.0.1:15432`, baza i użytkownik `genesis` | Krótkie wpisy kart i sekcji. Ranking łączy odległość kosinusową z dopasowaniem tekstu i nazw. |
| [Neo4j](https://neo4j.com/docs/cypher-manual/current/patterns/variable-length-paths/) 5.26 Community | [Browser](http://127.0.0.1:17474), `bolt://127.0.0.1:17687`, użytkownik `neo4j` | Struktura, relacje i adresy w Markdown. |
| [Qwen3-Embedding-0.6B](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B) | `127.0.0.1:18091/health` | Lokalny [ONNX](https://huggingface.co/onnx-community/Qwen3-Embedding-0.6B-ONNX) na CPU, 1024 wymiary. |

Genesis generuje plik z hasłami `indexes.env` w [katalogu konfiguracji użytkownika](installation.md#pliki-użytkownika). Zachowuje dane utworzone wcześniej przez [skrypt](.genesis services start). Zmienna `GENESIS_INDEX_ENV` pozwala wskazać inny plik. W Browser użyj hasła `GENESIS_NEO_PASSWORD`. Zachowaj plik przy ponownym uruchomieniu z tymi samymi wolumenami. Hasła i dane dokumentów pozostają poza repozytorium aplikacji. Docker i użytkownicy z dostępem do jego wolumenów mogą odczytać zindeksowane treści, również robocze. Identyfikator workspace rozdziela zapytania aplikacji. Wszystkie workspace używają tych samych kont baz danych.

Zatrzymaj usługi przez `genesis services stop`. Ponownie uruchom `genesis services start`. Obliczanie wektorów i `retrieve` działają lokalnie. Wywołania generatywne `process`, `ask` i `research` nadal przekazują wybrane dane dostawcy AI lub agentowi.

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

[Analiza zmian kart w demo1](crosscheck-cost.md) opisuje efekty dwóch wcześniejszych audytów oraz zakres symulowanej kontroli przyrostowej.

`genesis knowledge crosscheck --mode adaptive --plan` oblicza liczbę wybranych partii i par artefakt–blok bez wysyłania tekstu do dostawcy AI. Podaje też pełny wariant dla **tej samej wielkości grup i limitu 64 000 bajtów na okno**. Opcja `--json` zwraca m.in. `selected_batches`, `strict_batches`, `selected_artifact_blocks` i `possible_artifact_blocks`. `genesis plan --crosscheck adaptive` szacuje koszt wejścia dla pełnego skanu przed selekcją.

- `strict` przegląda wszystkie bloki wszystkich opracowanych dokumentów, domyślnie grupami po 12 artefaktów. `--adaptive-batching` pozwala na większe okna i dzielenie trudnych partii bez zmniejszania zakresu.
- `adaptive` stosuje domyślnie grupy do 80 artefaktów. Bierze okna z nazwami i aliasami oraz miejscami wskazanymi przez graf. Uwzględnia łamanie wierszy w nazwach, współwystępowanie słów i powtarzające się terminy. Porównuje wektor karty z wektorami sekcji każdego dokumentu. Dobiera sąsiednie sekcje w całości, o ile mieszczą się w oknie. Długie sekcje dzieli na granicach bloków. Rozszerza bliskie wyniki i dodaje deterministyczną próbkę kontrolną. Tekst do weryfikacji pochodzi z bloków Markdown sprawdzonych względem wydania. Jeżeli selekcja w danym oknie wymaga tylu samo partii co pełny przegląd, dołącza pozostałe artefakty. Pojedynczy blok pozostaje w całości. Późniejsze podziały, ponowienia, trafienia w pamięci podręcznej i weryfikacja wpływają na rzeczywisty czas.
- Oba tryby obsługują `--group-size 1..100`. Zakres kontroli selektywnej znajduje się w `plan.selected_windows` [raportu](GenesisSchemas/crosscheck/README.md). Kontrola selektywna może pominąć pośrednie odwołania. Raport `adaptive` nigdy nie zaspokaja żądania `strict`. Pełny aktualny raport może zastąpić selektywny.
- Przy włączonych indeksach i jawnie zleconym audycie w `process` etap `knowledge.verify` poddaje nowe wzmianki, twierdzenia i relacje z otwartych propozycji osobnej recenzji AI. Tylko akceptacja z wysoką pewnością może trafić do korekty. Niejednoznaczności i konflikty pozostają w raporcie. [Historia decyzji](GenesisSchemas/crosscheck-review/README.md) pozwala odtworzyć zmianę.

### Porównanie planów z 16 grudnia 2026 r.

Pomiar wykonano przed zmianą modelu z E5 na Qwen3. Oba warianty używały grup do 80 artefaktów. To liczby planowanych partii dla aktualnych wydań, przed ewentualnymi podziałami i ponowieniami. Pomiar nie obejmuje czasu generowania odpowiedzi.

| Workspace | Wpisy pgvector dawniej | Karty + sekcje obecnie | Partie pełne | Partie wybrane | Pary artefakt–blok wybrane / możliwe |
| --- | ---: | ---: | ---: | ---: | ---: |
| `demo1` | 6 564 | 365 + 164 = 529 | 40 | 33 | 670 934 / 739 490 |
| `demo2` | 45 786 | 9 195 + 1 066 = 10 261 | 3 795 | 1 825 | 25 312 474 / 56 043 525 |

W `demo2` nowy zakres zawierał pary UUID i blok dla 159 ze 166 wcześniejszych uwag z pierwszych dziesięciu partii pełnej kontroli. Pominął cztery twierdzenia, jedną wzmiankę i dwie niejednoznaczności. Próbka posłużyła do dostrojenia selekcji i pochodzi wyłącznie z pierwszego tomu. Do pełnego audytu wybierz `strict`.

### Wpływ grafu i wektorów na Cross-check z Qwen3

Wariant `adaptive` dobiera kontekst dla każdej pary artefakt–dokument. Uwzględnia znalezione nazwy, aliasy, charakterystyczne słowa i próbkę kontrolną. Neo4j wskazuje bloki już powiązane z artefaktem. Bloki powiązane z jego sąsiadami otrzymują dodatkowe punkty. Genesis wczytuje z pgvector gotowe wektory kart i sekcji, a następnie [lokalnie porównuje](../analysis/selection.go) każdą kartę z sekcjami każdego dokumentu. Dołącza do dwóch najwyżej ocenionych okien z dodatnią punktacją i trzecie przy zbliżonym wyniku. Sygnały te poszerzają zakres kontroli względem samych dopasowań tekstowych. Generatywna część Cross-check nadal czyta bloki Markdown i wymaga cytatów.

W `demo1` porównano ten sam zestaw dokumentów, grupy do 80 artefaktów i cztery warianty wyboru. W każdym pozostawiono dopasowania tekstowe, próbkę kontrolną i regułę rozszerzenia zakresu bez zwiększania liczby partii. Pełny przegląd przy tych parametrach obejmowałby 40 partii.

| Sygnały dodatkowe | Partie | Pary artefakt–blok | Pokryte uwagi z wcześniejszego przeglądu |
| --- | ---: | ---: | ---: |
| Brak | 22 | 384 769 | 107/110 |
| Neo4j | 27 | 527 640 | 109/110 |
| Qwen3 | 31 | 629 865 | 110/110 |
| Neo4j i Qwen3 | 32 | 656 956 | 110/110 |

Z 117 uwag ostatniego pełnego raportu `demo1` siedem dotyczyło UUID nieobecnych w aktualnym zestawie. Dla każdej z pozostałych 110 sprawdzono dokument, blok i cytat, a potem obecność pary artefakt–blok w planie. Wcześniejsze uwagi mogły wpłynąć na aktualny graf. Ten test mierzy pokrycie znanych miejsc, więc nie dowodzi kompletności ani ponownego wykrycia uwag przez AI. Nie wykonano generowania odpowiedzi.

Dla `demo2` po zmianie na Qwen3 sprawdzono 166 wcześniejszych uwag z pierwszych dziesięciu partii pełnej kontroli. Każda nadal miała odpowiadający UUID, dokument, blok i cytat. Pełny plan obejmowałby 3 795 partii.

| Sygnały dodatkowe | Partie | Pary artefakt–blok | Pokryte uwagi z wcześniejszego przeglądu |
| --- | ---: | ---: | ---: |
| Brak | 1 552 | 21 427 922 | 157/166 |
| Neo4j | 1 585 | 21 894 824 | 159/166 |
| Qwen3 | 1 805 | 25 087 305 | 157/166 |
| Neo4j i Qwen3 | 1 795 | 24 902 242 | 159/166 |

W tej próbce dodatkowe wektory nie zwiększyły liczby pokrytych uwag w porównaniu z grafem i dopasowaniem tekstowym. Z grafem i wektorami poza planem pozostały cztery twierdzenia, jedna wzmianka i dwie niejednoznaczności. Próbka z jednego tomu nie wystarcza do oceny pozostałej części obu książek. Podane liczby opisują wybór fragmentów, bez pomiaru czasu i jakości odpowiedzi generowanych przez AI.

### Porównanie wyszukiwania w demo1

Test na 529 wpisach `demo1` porównał pozycję wskazanej karty przy użyciu samych wektorów [E5](https://huggingface.co/intfloat/multilingual-e5-small), [BGE-M3](https://huggingface.co/BAAI/bge-m3) w [wersji ONNX](https://huggingface.co/Xenova/bge-m3) i Qwen3-Embedding-0.6B w wariancie ONNX UINT8. Mniejsza liczba oznacza wyższą pozycję. Przykłady dobrano ręcznie, a część pytań ma wiele dobrych odpowiedzi.

| Hasło | Wybrana karta | E5 | BGE-M3 | Qwen3 |
| --- | --- | ---: | ---: | ---: |
| zajączek | Marcowy Zając | 135 | 38 | 40 |
| króliczek | Biały Królik | 3 | 4 | 7 |
| zwierzę z zegarkiem | Biały Królik | 1 | 1 | 101 |
| spóźniony królik | Biały Królik | 6 | 2 | 2 |
| March Hare | Marcowy Zając | 2 | 1 | 1 |
| White Rabbit | Biały Królik | 2 | 1 | 1 |
| kot który znika | Kot z Cheshire | 13 | 8 | 23 |
| szalona herbatka | Kapelusznik | 117 | 256 | 41 |

Dla tych ośmiu haseł oczekiwana karta znalazła się w pierwszej piątce odpowiednio 4, 5 i 3 razy. Wyniki dotyczą opisów kart, bez rozwijania relacji ani odpowiedzi agenta. Warianty kwantyzacji, podział na partie i instrukcja po stronie zapytania wpływają na ranking.

Wcześniejsze porównanie pierwszego wyniku `retrieve` w `demo1` z E5 pokazuje, gdzie pomaga pgvector. Sprawdzono tylko wybór kandydatów, bez generowania odpowiedzi.

| Hasło | Sam graf | Graf z pgvector |
| --- | --- | --- |
| zajączek | Marcowy Zając | Marcowy Zając |
| spóźniony królik | Biały Królik | Biały Królik |
| zwierzę z zegarkiem | Brak | Biały Królik |
| kot który znika | Brak | Uśmiech bez kota |
| Kto ciągle sprawdza godzinę, bo boi się spóźnienia? | Brak | H. Bishop, nietrafny wynik |

Rozpoznanie sceny może pomóc odszukać postać w źródle. Przy ostatnim pytaniu pierwsze trafienie jest błędne. Wymaga to sprawdzenia dowodów lub zmiany sformułowania pytania.

Skrypt porównuje BGE-M3 z aktualnie zainstalowanym modelem. Eksperyment można powtórzyć w repozytorium z zaindeksowanym `demo1` i działającym Compose. Zbudowanie obrazu pobiera model. Porównanie działa lokalnie i nie publikuje nowej generacji.

```bash
docker build -t genesis-bge-compare:local -f deploy/embeddings/compare.Dockerfile deploy/embeddings
./deploy/embeddings/compare.sh
```

## Wyszukiwanie i diagnostyka

```bash
genesis retrieve "Kto śpiewał piosenkę o krokodylu?" --workspace library --limit 8
genesis retrieve "śpiewnik" --workspace library --draft --json
genesis project indexes --workspace library --rebuild
```

Pole `via` wskazuje źródło dopasowania. `graph` oznacza graf, `hybrid` ranking pgvector, `markdown` ścieżkę plikową. `retrieve` domyślnie pomija dane robocze. `--draft` jawnie je dołącza. Sprawdź `via`, `draft`, `path`, `revision` i `block`. Wyniki stanowią kandydatów do lektury. `ask` sprawdza adresy w zatwierdzonym zbiorze i wraca do wyszukiwania w plikach, jeśli indeks jest nieaktualny lub niedostępny.

Wybierz `--backend both` (domyślnie), `pgvector` albo `neo4j`. Sam graf używa dopasowań tekstowych i powiązań, sam pgvector pomija rozszerzenie grafowe. Identyfikatory `workspace_id` i `generation` odczytaj z `project indexes --status --json`. Parametry `$space` i `$gen` w Browser ustaw na te wartości.

```cypher
MATCH (m:GenesisSlot {space:$space,generation:$gen})
MATCH (a:Genesis {space:$space,generation:m.slot,kind:'artifact'})-[r:LINK]->(b:Genesis)
WHERE r.kind = 'relation' AND NOT a.draft AND NOT b.draft
RETURN a.label, r.predicate, b.label, r.evidence LIMIT 20
```

[Warstwa projekcji](../projection/indexes/runtime.go) buduje nową generację, sprawdza liczbę węzłów, wektorów i krawędzi oraz ponownie sprawdza wersję danych. Dopiero wtedy podmienia lokalny wskaźnik `.genesis/indexes.json`. [Trwały UUID projektu](workspaces.md) umożliwia przeniesienie katalogu z zachowaniem klucza bazy. Identyczne kopie mogą korzystać z jednej generacji. Format `genesis-navigation-v4` obsługuje przyrostowy zapis grafu. Lista wpisów pgvector powstaje dla każdej generacji, a przeliczenia wektorów wymagają tylko nowe treści. Po zastąpieniu generacji sprawdza odwołania wszystkich lokalnych kopii przed usunięciem jej wpisów i nieużywanych wektorów. `--rebuild` wymusza publikację nawet przy tej samej wersji danych. Klucz wektora obejmuje workspace, wersję modelu i dokładną treść. `--disable` odłącza workspace, pozostawiając dane w bazach. Po przerwanym zapisie lub zmianie adapterów w wolumenach mogą pozostać wcześniejsze generacje. Sprawdź je przez [`genesis gc`](workspaces.md#sprzątanie).

### Przyrostowe aktualizacje Neo4j

Po włączeniu indeksów pełny przebieg publikuje strukturę dokumentów, a po analizie schematu dodaje połączenia `type_hint` z bloków do aktywnych typów `schema_type`. Każde wskazanie dotyczy konkretnej wersji struktury. Podpowiedź nie jest dowodem. W Identity Review model może zobaczyć do ośmiu sąsiadów każdego obiektu wraz z ich typami. Wspólny sąsiad nie wymusza scalenia.

W trakcie zatwierdzania kolejnych dokumentów Genesis zachowuje jedną wycofaną kopię grafu do ponownego użycia. Bieżący graf pozostaje dostępny do czasu publikacji następnej generacji. Przy kolejnym zapisie Genesis porównuje właściwości węzłów oraz zbiory ich wychodzących relacji, uwzględniając cytaty i powtórzenia. Zapisuje zmienione węzły, zastępuje zmienione listy relacji i usuwa nieaktualne węzły. Przy braku wolnej kopii, pierwszej migracji z v3 lub `--rebuild` zapisuje pełny graf. Kopia używana przez inny projekt pozostaje chroniona.

`genesis project indexes --status --json` pokazuje `reused_nodes` i `reused_edges`, kiedy udało się uniknąć części zapisów. Zmiana formatu wymaga jednorazowego odświeżenia przez `genesis project indexes` lub zwykły pełny przebieg `process`. Przebudowa indeksu nie wymaga ponownej analizy dokumentów przez model generatywny.

### Porównanie na 19 dokumentach INNOSTART

Dwie kopie historyczne obejmowały stan po zatwierdzeniu dokumentu `oswiadczenie-woli` i stan po zatwierdzeniu regulaminu, dwa dokumenty później. Docelowy graf zawierał 24 880 węzłów i 70 429 krawędzi, w tym 713 wskazań dla 94 typów. Przyrostowo zachowano 19 671 węzłów i 60 190 połączeń.

| Pomiar | Pełny zapis | Zapis przyrostowy |
| --- | ---: | ---: |
| 1 | 11,88 s | 5,55 s |
| 2 | 7,84 s | 3,12 s |

Obie próby mierzyły zapis i walidację w lokalnym Neo4j po przygotowaniu danych. W drugim pomiarze porównano też punkty odniesienia do bloków, sąsiadów, nazwy i typy zwrócone do analiz. Obie metody dały takie same wyniki. Pomiary nie obejmują pracy modeli, przygotowania pełnego zbioru wejściowego, pgvector ani sprzątania poprzedniej generacji.

Testy integracyjne po uruchomieniu kontenerów wykonuje `GENESIS_TEST_INDEXES=1 go test -count=1 -run 'TestLocalIndexesWorkflow|TestIncrementalNeo4j' ./analysis ./projection/indexes`. Używają tymczasowych danych, kontrolowanych odpowiedzi modelu generatywnego i rzeczywistych usług lokalnych.
