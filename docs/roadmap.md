# Genesis · stan realizacji planu

**Przegląd z 18 grudnia 2026 r.** · [Spis funkcji](features.md) · [Komendy CLI](cli.md) · [Zadania do wykonania](TODO.md) · [Historia zmian](../CHANGELOG.md)

Genesis obsługuje już drogę od importu przez analizę i zatwierdzenie wiedzy do odpowiedzi z cytatami. Do zamknięcia pierwszego etapu brakuje udokumentowanych prób na rzeczywistych materiałach. W szerszym MVP najwięcej pracy pozostaje przy pomiarach, ocenie jakości i kontroli przyszłych automatycznych zmian wiedzy.

| Zakres | Potwierdzone | Częściowe | Do wdrożenia |
| --- | --- | --- | --- |
| [Odbiór etapu 1](#odbiór-etapu-1) | 3 z 6 | 3 z 6 do sprawdzenia na wskazanych danych | — |
| [MVP z RFC](#realizacja-mvp) | 13 z 16 | 3 z 16 | — |

**Jak czytać zestawienie.** Ocena dotyczy konkretnego kryterium z planu. „Potwierdzone” oznacza, że w repozytorium lub w opisanej próbie jest dowód spełnienia kryterium. „Częściowe” wskazuje działający fragment i brakujący warunek. „Do wdrożenia” oznacza brak wymaganego mechanizmu. Liczby opisują kryteria o różnej pracochłonności. Oba plany częściowo się pokrywają.

## Future roadmap

### Weaviate jako opcjonalny silnik wyszukiwania

Obecny [RAG w Genesis](indexes.md) korzysta z PostgreSQL z pgvector i ParadeDB oraz z grafu Neo4j. Rozważymy [wyszukiwanie hybrydowe w Weaviate](https://docs.weaviate.io/weaviate/concepts/search/hybrid-search), jeśli duże zbiory lub wiele równoczesnych pytań będą wymagać niezależnego skalowania wyszukiwania. Na razie Genesis nie instaluje Weaviate i nie wysyła do niego danych.

**Jak sprawdzić, czy warto dodać usługę**

1. Przygotować pytania o identyfikatory, nazwy, parafrazy i wiedzę rozproszoną w wielu dokumentach. Dla każdego pytania oznaczyć właściwe bloki oraz wymagane cytaty. Porównać silniki na tych samych wersjach tekstów i wektorach Qwen3.
2. Przygotować próbny adapter [`SearchProvider`](../projection/indexes/retrieve.go). Pobierać osobno dopasowania słów i wektorów, żeby dało się porównać oba silniki przy tym samym rankingu Genesis. Osobno ocenić łączenie wyników po stronie Weaviate. Pozostawić w Neo4j nawigację po relacjach, a w plikach workspace weryfikację cytatów.
3. Sprawdzić izolację workspace, wersji indeksu i szkiców przed ograniczeniem wyników. Uwzględnić zakresy projekcji i prywatne instancje. Przetestować zmianę jednego dokumentu, usuwanie, nieudaną publikację i powrót do poprzedniego indeksu. Ustalić, jak dostarczać wektory kart i sekcji używane przez etapy analizy.
4. Porównać udział pytań z właściwym blokiem w pierwszych pięciu wynikach, kompletność cytatów i koszt kontekstu. Zmierzyć czas odpowiedzi dla 95% zapytań, czas aktualizacji, zużycie pamięci i koszt utrzymania kolejnej usługi.

**Warunek wdrożenia** to powtarzalna poprawa jakości lub czasu odpowiedzi przy docelowym obciążeniu, z zachowaniem izolacji danych i możliwości odbudowy z Git. Przy podobnych wynikach pozostaniemy przy PostgreSQL. Docelowy wybór silnika powinien pozwolić korzystać z jednej aktywnej kopii indeksu wyszukiwania dla danego workspace.

## Uzupełnienie z 18 grudnia

[Projection SDK i Runtime](projection-sdk.md) publikują wersjonowane zestawy plików z opcjonalnymi bazami. Test odtworzył awarię przed przełączeniem zestawu i wznowił zweryfikowane generacje Neo4j i pgvector. Osobnym zadaniem jest [pełny eksport formularza Grantozy](grantoza.md).

## Uzupełnienie z 17 grudnia

W terminalu można już [uruchomić jeden krok, zmienić limit workerów i wznowić pracę](process.md#sterowanie-przebiegiem). [Temporal Discovery](GenesisSchemas/temporal-discovery/README.md) dodaje opcjonalne wnioski o wątkach i relacjach między zdarzeniami.

## Odbiór etapu 1

[Plan etapu 1](GENESIS-MVP-etap-1-plan.md#kolejność-implementacji) obejmuje szkielet Go, import, analizator z dwoma adapterami, widok Markdown i porównanie wydań. Wszystkie pięć elementów ma implementację. Poniżej przedstawiono [sześć warunków odbioru](GENESIS-MVP-etap-1-plan.md#kryteria-odbioru) w kolejności z planu.

| Nr | Kryterium | Stan | Dowód i brakująca próba |
| --- | --- | --- | --- |
| 1 | Inicjalizacja w podanym i bieżącym katalogu, bez utraty ustawień przy ponowieniu | Potwierdzone | [Testy CLI](../internal/adapters/cli/cli_test.go) sprawdzają oba warianty i ochronę istniejących plików. [Testy tożsamości](../internal/workspace/identity_test.go) obejmują kopię, przeniesienie i klon. |
| 2 | Dwa wydania dużej instrukcji technicznej, powtórny import i stare cytaty | Częściowe | [Test PDF](../internal/adapters/cli/documents_test.go) sprawdza dwa małe wydania, oryginały, skróty i strony. Próba z dwoma tomami obejmuje duże PDF-y i dodanie TeX-a do tego samego wydania. Pozostaje przejść z historycznej karty do strony po rzeczywistej zmianie treści dużej instrukcji. |
| 3 | Ten sam PDF przechodzi pełny cykl przez Codex CLI i Claude Code | Częściowe | [Test adapterów](../ai/local_test.go) korzysta z atrap. Jest [wspólna walidacja struktury](../analysis/structure.go). Brakuje raportu z wykonania `init → add → analyze → project` na identycznych bajtach PDF przez oba rzeczywiste CLI. |
| 4 | Odbudowa identycznego Markdown i manifestu bez modelu | Potwierdzone | [Test analizy](../analysis/analyze_test.go) usuwa widok i sprawdza odtworzony indeks. [Test publikacji](../analysis/project_test.go) sprawdza brak dodatkowego commita i ochronę lokalnych zmian. Poniższa próba obejmuje cały katalog. |
| 5 | Znana zmiana, oba wydania dostępne, odczyt przez JSON | Potwierdzone | [Test historii CLI](../internal/adapters/cli/analysis_test.go) i [testy importu](../internal/adapters/cli/documents_test.go) obejmują `add`, `show` i `diff`. [Przykład użytkowy](features.md#dwa-wydania-bez-ai) pokazuje zmianę terminu i odczyt poprzedniego wydania. |
| 6 | Druga domena na PDF-ie, od indeksu do właściwego źródła | Częściowe | Literatura i historia matematyki korzystają ze wspólnej aplikacji. Do odbioru zapisać ten sam scenariusz na dwóch domenach PDF z pytaniem kontrolnym, adresem sekcji, numerem strony i sprawdzonym cytatem. |

### Próba lokalna z 16 grudnia

Na dwóch plikach Markdown z [przykładu serwisowego](features.md#dwa-wydania-bez-ai) `diff --json` wskazał zmianę z 30 na 45 dni, a `show --revision 1` zwrócił 30 dni. Dla `r2` przekazano przez `--prepare` i `--submit` jedną sekcję obejmującą oba bloki. Po przeniesieniu katalogu `documents/serwis/` poza workspace wykonano `project markdown serwis`. Porównanie `diff -r` potwierdziło identyczność `index.md`, `content.md`, `sections/0001.md`, `manifest.json` i `validation.json`. Drzewo Git pozostało czyste. Próba dotyczyła lokalnej odbudowy, bez wywołań dostawców.

## Realizacja MVP

Punktem odniesienia jest [tabela 17.3 RFC v0.3](GENESIS-architecture-v0.3.md#173-zakres-mvp). Przyjęto minimalne kryteria z tej tabeli. Szersze koncepcje z pozostałych rozdziałów zaznaczono tam, gdzie zmieniają ocenę gotowości.

### Potwierdzone

| ID | Zakres | Co działa i jak to sprawdzić |
| --- | --- | --- |
| MVP-01 | Workspace i CLI | [Inicjalizacja, identyfikatory, aliasy, kopie](workspaces.md), [import z SHA-256](../internal/adapters/cli/documents_test.go) i [stan przebiegu](process.md). |
| MVP-02 | Import | Tekstowy PDF zachowuje strony, Markdown ma adresowalne bloki i zakresy. [Format źródła](GenesisSchemas/source/README.md) i [odczyt fragmentów](../internal/workspace/extraction.go). |
| MVP-03 | Core | Artefakty, wzmianki, twierdzenia, dowody i relacje mają [osobne rekordy](GenesisSchemas/README.md). [Akceptacja i korekty](git.md#co-trafia-do-commita) są wersjonowane. |
| MVP-04 | Ekstrakcja | [Dwa adaptery AI](../ai/local.go), istniejące UUID w zadaniach oraz [test przeglądu i scalenia](../analysis/knowledge_flow_test.go). RFC wymaga co najmniej jednego adaptera. Próba na tym samym PDF-ie u dwóch dostawców należy do etapu 1. |
| MVP-05 | Delta | Powtórzenie importu jest idempotentne. [Korekty](knowledge.md) oraz [operacje delty](GenesisSchemas/knowledge-delta/README.md) reprezentują zmiany twierdzeń i relacji między wydaniami dokumentu. [Test pierwszego i kolejnego zatwierdzenia](../analysis/process_test.go). Sam raport zachowuje historię i nie zmienia kart. |
| MVP-06 | Projection SDK | [Kontrakt publiczny](projection-sdk.md#własne-definicje-w-go) i [test dwóch projekcji oraz trzeciej złożonej](../projection/runtime_test.go) w pakiecie klienta. |
| MVP-07 | Runtime | [Wykonanie grafu zależności](../projection/runtime.go), punkty wznowienia, zmiana wersji i tryb przyrostowy. [Test restartu procesu](../projection/runtime_test.go) wznawia pracę z dysku. |
| MVP-08 | Projekcje wbudowane | [EDP](GenesisSchemas/projection/README.md) daje lokalny indeks dokumentu. [Katalog encji i widok kontekstu](../analysis/projections.go) łączą się z relacjami, wystąpieniami i [chronologią](../analysis/synthesis_views.go). Odczyt działa bez serwera baz danych. |
| MVP-09 | Publikacja | [Jeden manifest i oddzielne generacje](../projection/store.go). [Testy z bazami i bez nich](../analysis/sdk_test.go) sprawdzają zachowanie poprzedniej publikacji, wznowienie, odczyt i zmianę HEAD. |
| MVP-12 | Model Registry | [Rejestr jakości](refinement.md#rejestr-jakości-modeli) kontroluje wersję, archiwalną sumę SHA-256, próg i niepewność. Oceny rzeczywistych modeli zatwierdza administrator. |
| MVP-13 | Evolution Guard | [Kontrole zapisu](../evolution/guard.go) i [testy cykli, słabszego, równego i nieznanego modelu](../evolution/guard_test.go). |
| MVP-14 | Decision Model SDK | [Kontrakt i adapter](../evolution/guard.go) sprawdzają kompletność dowodów, werdykt i identyfikator zadania. |
| MVP-15 | Autonomous Refinement | [Przebieg i kontrola publikacji](refinement.md), [testy publikacji i ograniczeń](../analysis/refine_test.go). Automatyczna publikacja ogranicza się do nawigacji. |

### Częściowe

| ID | Zakres | Co już jest | Warunek zamknięcia |
| --- | --- | --- | --- |
| MVP-10 | Benchmark | [Walidator](validation.md) obejmuje wspólną kartę, publikację, odbudowę z Git, indeksy i wyszukiwanie. Potwierdzono [powtarzalność Qwen3](indexes.md#qwen3-i-niezależność-od-partii). | Zmierzyć cały cykl od importu po akceptację na tym samym zbiorze. [Scenariusz poniżej](#próba-przyrostowa). |
| MVP-11 | Token Awareness | [Estymator](../projection/build.go) liczy znaki Unicode, dzieli przez cztery i zaokrągla w górę. Manifest uwzględnia wersję estymatora i wspólne zależności tylko raz w sumie strony. [Kontekst](navigation.md) korzysta z budżetu. | Przypisać tokenizer i wersję do zasobów, sprawdzić liczniki na znanym tekście i przeliczenie po zmianie tokenizera. Dzisiejszy szacunek może różnić się od rozliczenia modelu. |
| MVP-16 | Dwie domeny | [Pytania z cytatami](ask.md), [duże dokumenty z TeX](tex.md) i [testy nawigacji](../analysis/navigation_test.go) dają materiał do regresji. | Wykonać [scenariusze 16.3](GENESIS-architecture-v0.3.md#163-rozszerzenie-obu-scenariuszy-nawigacja-i-ewolucja) dla instrukcji technicznej i wskazanych ksiąg Biblii. Zmierzyć trafność nawigacji, koszty, regresje oraz błędne zgody i odmowy guarda. |

## Próba przyrostowa

Scenariusz łączy minimalną demonstrację z RFC z MVP-10. Część dotyczącą odbudowy i ponowienia można już wykonać przez [`genesis project validate`](validation.md) na zapisanych wynikach analizy.

1. W osobnym projekcie zaimportować i zatwierdzić dokument A. Zapisać commit, czasy, rozmiar wejścia i skróty stron katalogu encji, relacji i kontekstu.
2. Dodać dokument B pod osobnym ID. Powinien zawierać ten sam obiekt oraz nową relację z jednoznacznym cytatem. Zapisać `genesis plan --json`. Sprawdzić, czy sama propozycja pozostawia zatwierdzoną kartę A bez zmian.
3. Po akceptacji sprawdzić UUID, oba dowody i zmianę widoku kontekstu. Zmierzyć publikację i liczbę zmienionych zasobów. Zachować manifest i skróty plików. `project knowledge --plan` wykonane po automatycznej publikacji może już pokazywać zero zmian.
4. W czystej kopii tego samego commita odtworzyć widoki dokumentów przez `project markdown <id>` i wiedzę przez `project knowledge --rebuild --json`, bez ponownego zlecania analizy AI. Porównać zawartość plików, manifesty i adresy dowodów. Zapisać czas pełnej odbudowy.
5. Powtórzyć bez zmiany wejść. Oczekiwany wynik to brak dodatkowego commita i brak różnic między odbudową a stanem przyrostowym. Jeżeli włączono bazy, sprawdzić dodatkowo te same trafienia i cytaty. Identyfikatory nowych generacji baz mogą się różnić.

[Test na dwóch dokumentach](../analysis/navigation_test.go) pokrywa już część tego scenariusza na małych danych. Raport porównawczy powinien podawać wersję programu, skróty wejść, ustawienia, stan pamięci podręcznej, czasy i wynik sprawdzenia zgodności.

## Co zmieniło się względem koncepcji

[Rejestr propozycji i pytań z RFC](GENESIS-architecture-v0.3.md#19-decyzje-i-pytania-otwarte) pozostaje zapisem dyskusji. Poniżej zebrano wybory widoczne w działającym programie i obszary pozostające do rozstrzygnięcia.

| Temat RFC | Stan w projekcie |
| --- | --- |
| Dane, Git i akceptacja (Q-01–05, Q-16) | Markdown służy do czytania, JSON do walidacji i integracji, Git do historii. Tożsamość obiektu jest wspólna w projekcie. Propozycję można przyjąć ręcznie lub automatycznie. Czas zdarzeń jest niezależny od daty commita. |
| Projekcje i integracje (Q-07–11) | Host może wywołać akcje w Go. Agent może korzystać ze skilli projektu. Są widoki Markdown i opcjonalne indeksy. SDK obsługuje deklaracje w kodzie hosta, wznowienie i publikację przez jeden manifest. [Definicje JSON](projection-designer.md) dodają biblioteki, wersje, przebudowę i współpracę z AI. Standardowe widoki w Git zachowują własny cykl. |
| Koszt i bezpieczeństwo zmian (Q-12, Q-17–24, Q-26–27) | Są profile etapów, szacunki, limity kontekstu i ślad decyzji. Nadal trzeba ustalić progi jakości, benchmarki, zakres chronionych treści, uprawnienia do zapisu i budżet automatycznych poprawek. |
| Rozszerzenia dziedzinowe (Q-06) | Działają [profile, odkrywanie pól, recenzja, wersje i uzupełnianie dokumentów](profiles.md). Do oceny pozostaje jakość ekstrakcji na większych zbiorach. |
| Zakres produktu (Q-13–15, Q-25) | Kod Genesis, w tym CLI i SDK, jest dostępny na [licencji Apache 2.0](../LICENSE). Nazewnictwo i zasady dystrybucji wtyczek pozostają do ustalenia. |

### Poza podstawowym MVP

- **Już dostępne** są dodatkowe formaty, TeX, zapis obrazów, graf Neo4j, pgvector, lokalne embeddingi, interaktywny terminal, badanie źródeł i obsługa lokalnych kopii projektu.
- **Dalsze kierunki** obejmują OCR i analizę obrazu, integrację z panelem Grantozy, wyszukiwanie między projektami, semantyczne scalanie, rozszerzenia domenowe, OWL/RDF, PostGIS, dane strumieniowe i pracę rozproszoną. [Lista z RFC](GENESIS-architecture-v0.3.md#174-kierunki-po-mvp) nie ustala terminów.

## Aktualizacja zestawienia

Przy zmianie stanu dopisz dowód w odpowiednim wierszu, przelicz podsumowanie i zaktualizuj [TODO](TODO.md). Dla nowej akcji sprawdź `genesis skills --json`, uzupełnij [katalog funkcji](features.md#katalog-akcji) i [mapę implementacji](README.md#co-działa). Do [historii zmian](../CHANGELOG.md) trafiają datowane wpisy. Pierwotne plany zachowują własne kryteria odbioru.
