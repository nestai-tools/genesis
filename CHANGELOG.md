# Historia zmian

## v0.5.0 · 2027-01-02 · Planowanie zadań AI i weryfikacja ekstrakcji

- [Analiza dokumentów](docs/process.md) dobiera rozmiar partii do przewidywanej odpowiedzi. Po wyczerpaniu limitu dzieli zadania, które można przetworzyć w częściach. Liczba równoległych zadań dostosowuje się do obciążenia.
- [Adapter API](docs/models.md) wykrywa obsługę Structured Outputs i przekazuje schemat bezpośrednio do modelu. Profile Mistral 5 Nano uwzględniają osobne budżety rozumowania i odpowiedzi.
- Genesis sprawdza kompletność wyników i zgodność cytatów ze źródłami. Opcja [`--reverify`](docs/cli.md) pozwala ponownie zweryfikować jedną zapisaną propozycję.
- Odpowiedź [`instance-suggest`](docs/GenesisSchemas/instance-suggest/response.schema.json) zawiera teraz pole `value` z tekstem, liczbą lub wartością logiczną. Zastępuje ono `value_json`.

## v0.4.0 · 2026-12-31 · OCR, lokalny podział dokumentów i własne API

- [OCR](docs/ocr.md) odczytuje skany PDF oraz pliki PNG i JPEG przez Tesseract, lokalny serwer lub zewnętrzne API. Genesis zachowuje numery stron i wznawia pracę od brakujących wyników.
- [Docling i HybridChunker](docs/docling.md) umożliwiają lokalny podział dokumentów na sekcje. Polecenie [`add --attachment`](docs/docling.md#pojedynczy-załącznik) odczytuje pojedynczy załącznik bez tworzenia projektu.
- [Dostawca `api`](docs/models.md#własny-serwer-api) obsługuje serwery zgodne z Chat Completions i może korzystać z konfiguracji Grantozy.
- [Dodawanie dokumentów](docs/process.md#dodawanie-dokumentów) opisuje import bez AI, publikację przeszukiwalnych sekcji oraz przyrostową integrację wiedzy.
- Po ekstrakcji Genesis przechodzi do przeglądu tożsamości. Wcześniejsze zatwierdzenia, cytaty i decyzje pozostają dostępne.

## v0.3.0 · 2026-12-27 · Wyszukiwanie i schematy w dużych projektach

- [Pełna analiza](docs/process.md) publikuje lokalny graf Neo4j po zatwierdzeniu dokumentów i przygotowaniu widoków. [Kolejne publikacje](docs/indexes.md#przyrostowe-aktualizacje-neo4j) wykorzystują niezmienione węzły i relacje. Przy niedostępnej usłudze synchronizacja czeka na zgodną wersję danych.
- [`ask --hybrid`](docs/ask.md#pytanie-z-planem-i-grafem) planuje wyszukiwanie w językach dokumentów, korzysta z SQLite FTS5, zweryfikowanego grafu i źródłowych fragmentów Markdown. [Test 20 pytań](benchmarks/hybrid/README.md) mierzy czas, dobór źródeł i zgodność cytatów.
- [Lokalna projekcja Markdown w SQLite FTS5](docs/markdown.md) indeksuje pliki, nagłówki, odsyłacze i zweryfikowane bloki dokumentów. `genesis rg` obsługuje ripgrep i SQLite, `genesis outline` pokazuje zależności. Pytanie `ask --markdown` może obejmować materiały robocze.
- `add` i `process` aktualizują lokalny indeks. Podział na partie nadal poprzedza ekstrakcję wiedzy. [Pomiary](benchmarks/markdown/README.md) obejmują 20 zapytań i kontrolę zawartości dokumentu.
- Usunięto pgvector, usługę tworzenia wektorów i zależności PostgreSQL. [Neo4j](docs/indexes.md) jest jedyną usługą opcjonalną. `genesis list workspaces` i `genesis list --workspaces` pokazują dostępność SQLite i liczbę węzłów opublikowanego grafu.
- [FlatBuffers](docs/flatbuffers.md) obsługują rekordy projektu, punkty wznowienia, postęp, `--flatbuffers` i API `/v2`. Genesis otwiera starsze wydania z Git i weryfikuje je w pierwotnym formacie.
- [Status i podgląd schematu](docs/cli.md#genesis-schema-use-i-genesis-schema-show) pokazują, ile propozycji zatrzymał limit wielkości katalogu oraz ilu dokumentów i nazw typów to dotyczy.
- Po przerwaniu ekstrakcji pełny przebieg może dokończyć rozpoczęte dokumenty przed oceną nowych pól z pozostałych propozycji. Ustawienie [`reuse_from`](docs/models.md#zmiana-modelu-podczas-ekstrakcji-wiedzy) pozwala ponownie zweryfikować zgodne partie przy zmianie modelu i zachowuje ich pochodzenie.

## 2026-12-26 · Planowanie partii wielu dokumentów

- `genesis process` dzieli wszystkie dokumenty bieżącego etapu na partie przed pierwszym wywołaniem modelu. Podgląd pokazuje postęp planowania, a następnie [pełną mapę partii](docs/process.md#mapa-partii). Dotyczy to analizy struktury i ekstrakcji wiedzy.

## 2026-12-23 · Genesis na macOS

- [Paczki dla macOS](docs/installation.md#macos) zawierają program `genesis` i instalator dla Apple Silicon lub Intela. Od wersji `v0.2.9` oba warianty przechodzą test instalacji i lokalnego API na Macach przed publikacją w GitHub Releases.

## 2026-12-23 · Wyszukiwanie hybrydowe i kontekst odpowiedzi

- [Indeks v5](https://github.com/nestai-tools/genesis/blob/v0.2.9/docs/indexes.md#aktualizacja-do-indeksu-v5) obejmuje także pojedyncze twierdzenia i bloki źródłowe. PostgreSQL z ParadeDB i pgvector dostarcza wyniki do wspólnego rankingu z grafem Neo4j. Starsze instalacje mogą nadal używać wyszukiwania tekstowego PostgreSQL.
- [Pytania do dokumentów](docs/ask.md#ile-tekstu-trafia-do-odpowiedzi) otrzymują automatyczny budżet źródeł. Opcja `--budget` pozwala wskazać stały limit.
- [Planowanie wyszukiwania](docs/ask.md#pytanie-po-polsku-dokument-po-angielsku) w `ask` uwzględnia języki dokumentów. Genesis uzupełnia plan o nazwy i wyrażenia odnalezione w zatwierdzonych cytatach i pokazuje je w `source_terms`.

## 2026-12-23 · Pytania, generowanie i zależności workspace

- [Instancje](docs/instances.md#pytania-do-grafu-instancji) obsługują pytania do wybranej warstwy grafu, propozycje dodatków i odpowiedzi z recenzją oraz raporty wpływu publikacji przed migracją.
- [Połączenia workspace](docs/workspaces.md#połączenia-workspace) rozszerzają wyszukiwanie i pytania o jawnie wskazane źródła z identyfikacją projektu i wydania.

## 2026-12-22 · Graf instancji i osobne repozytoria

- [Projekcje workspace](docs/projection-sdk.md#projekcje-w-repozytorium-workspace) korzystają z Git workspace. Nowe instancje lokalne mają własny Git w `instances/<id>/`. CLI odnajduje je po ID i nadal obsługuje wcześniejszy magazyn.
- [Samodzielna projekcja](docs/projection-sdk.md#samodzielna-projekcja) może mieć własne repozytorium Git i wersjonowane publikacje. Opcje `--project-dir` oraz `--instance-dir` pozwalają przechowywać prywatną instancję osobno i migrować ją po sprawdzeniu planu.
- [Instancje](docs/instances.md#graf-rozszerzeń-instancji) zapisują własne obiekty, relacje i adnotacje. CLI, Go i HTTP udostępniają trzy widoki, eksport JSON i HTML oraz opcjonalną synchronizację przyrostową z Neo4j. Migracja wykrywa brakujące odwołania i kolizje identyfikatorów.

## 2026-12-22 · Przyrostowe projekcje

- [Projection SDK](docs/projection-sdk.md#zakres-grafu-i-ponowne-użycie-wyników) filtruje wejścia, ponownie wykorzystuje karty Markdown i identyczne wyniki między projekcjami. Adapter może wskazać konkretne pliki. Receptury obsługują zakres grafu, aktualizacje przyrostowe Neo4j i liczniki w `status --watch`.

## 2026-12-22 · Aktualizacje Neo4j

- [Neo4j](docs/indexes.md#przyrostowe-aktualizacje-neo4j) przechowuje podpowiedzi typów z analizy schematu, przekazuje kontekst do przeglądu tożsamości i ponownie wykorzystuje wycofane wersje grafu podczas zatwierdzania dokumentów.

## 2026-12-22 · Analiza zdarzeń i terminów

- [Temporal](docs/GenesisSchemas/temporal/README.md#grupowanie-i-recenzja) z dostawcą AI korzysta z dat z wcześniejszej ekstrakcji, łączy małe fragmenty i uruchamia recenzje w trakcie analizy. Przy zmianie wydania może odtworzyć wyniki niezmienionych fragmentów oraz oceny powiązanych zdarzeń. Wiersz `LOCAL` w podglądzie pokazuje oba liczniki.

## 2026-12-22 · Przypisania pól do grup i sekcji

- [Structural Discovery](docs/GenesisSchemas/structural-discovery/README.md#grupowanie-i-ponowne-użycie-ocen) z dostawcą AI domyślnie łączy fragmenty dokumentu, wykorzystuje kontekst grup z ekstrakcji i odtwarza sprawdzone oceny pojedynczych kart. Obie kontrole globalne korzystają ze skróconego zapisu pełnej hierarchii. Wiersz `LOCAL` pokazuje liczbę odtworzonych ścieżek.

## 2026-12-22 · Relacje między dokumentami

- [Relation Discovery](docs/GenesisSchemas/discovery/README.md#grupowanie-porównań) domyślnie łączy porównania według rozmiaru danych, przekazuje kontekst sekcji i grup oraz używa krótkich identyfikatorów u dostawcy AI. Genesis zapamiętuje również porównania bez nowych relacji. Osobna recenzja sprawdza konkurencyjne propozycje w obrębie grupy.

## 2026-12-22 · Kontekst pól i przegląd tożsamości

- Ekstrakcja wiedzy zapisuje sekcję i grupę nadrzędną cytatu, gdy można je ustalić z układu źródła. [Przegląd tożsamości](docs/knowledge.md#równoległa-kontrola-scaleń) z dostawcą AI domyślnie pomija niemożliwe scalenia, skraca dane zapytań i wykorzystuje ponownie oceny pojedynczych obiektów. Historia wskazuje decyzje podjęte lokalnie.

## 2026-12-22 · Ekstrakcja wartości i ponowne użycie wyników

- `genesis process` z dostawcą AI domyślnie [grupuje sekcje podczas ekstrakcji wiedzy](docs/process.md#wartości-i-kolejne-wersje-dokumentu). Genesis rozpoznaje liczby i daty lokalnie, dobiera model do partii, dzieli trudniejsze fragmenty i sprawdza, które odpowiedzi można wykorzystać w kolejnej wersji źródła. Widok `status --watch` pokazuje wywołania lżejszego modelu i liczbę odzyskanych partii.

## 2026-12-22 · Dobór typów do fragmentów dokumentu

- Genesis zapisuje [miejsca występowania typów](docs/profiles.md#mapa-wystąpień-typów) przy wykrywaniu schematu. Podczas ekstrakcji wiedzy skraca opisy typów mniej istotnych dla danej partii. Zachowuje cały tekst źródłowy i sprawdza wyniki według pełnego profilu.

## v0.2.2 · 2026-12-20 · Licencja Apache 2.0

- Kod Genesis jest dostępny na [licencji Apache 2.0](LICENSE). Archiwa dla Linuksa i Windows zawierają plik `LICENSE`, a jego sumę kontrolną znajdziesz w `SHA256SUMS`.

## v0.2.1 · 2026-12-19 · Recenzja Temporal

- [Walidator Temporal](docs/GenesisSchemas/temporal/README.md#kiedy-niejednoznaczność-pozwala-kontynuować) zapisuje niejednoznaczne powiązania w historii i pozwala kontynuować analizę, gdy ich akceptacja jest wykluczona. Recenzent otrzymuje ograniczenia dla konkretnych identyfikatorów. `watch` pokazuje liczbę niejednoznacznych decyzji.

## 2026-12-19 · Odporność analizy struktury

- [Analiza struktury](docs/process.md#ponawianie-analizy-struktury) ponawia błędną partię z dokładniejszą wskazówką. Trwały błąd układu dokumentu pozwala pozostałym dokumentom dokończyć pracę.

## 2026-12-19 · Łączenie etapów analizy

- [Struktura i schemat](docs/profiles.md) mogą powstać podczas jednej lektury. Przy małym katalogu Codex i Claude łączą ocenę propozycji i przegląd globalny. Pozostają osobne zapisy decyzji.
- [Relation Discovery](docs/GenesisSchemas/discovery/README.md) łączy małe porównania. [Structural Discovery](docs/GenesisSchemas/structural-discovery/README.md) przejmuje uzupełnianie brakujących rodziców. Indeksy mogą odświeżyć się raz po obu etapach.
- [Temporal](docs/GenesisSchemas/temporal/README.md) korzysta z powiązań zebranych przy odczycie zatwierdzonej wiedzy i ponownie wykorzystuje niezmienione partie po dodaniu źródła.

## 2026-12-18 · Recenzja hierarchii i układ PDF

- [Globalna recenzja](docs/GenesisSchemas/structural-global-review/README.md) ponownie wykorzystuje istniejące decyzje, weryfikuje korekty w osobnym przebiegu i pozwala je wycofać.
- [Strony PDF](docs/cli.md#oryginalna-strona-pdf) można wyświetlić lokalnie. Podczas analizy Codex i Claude mogą poprosić o wybrane obrazy. Nowe struktury umożliwiają zapis nagłówków, grup i kolumn w Markdown.

## 2026-12-18 · Structural Discovery

- [Nowy etap](docs/GenesisSchemas/structural-discovery/README.md) uzupełnia hierarchię po Relation Discovery. Obsługuje podgląd lokalny, osobną recenzję AI, korekty z historią i publikację w Markdown, SDK oraz aktywnych indeksach.
- [Próba na kopii INNOSTART](docs/grantoza.md#kontrola-przynależności-pól) sprawdza rozróżnienie pól o identycznej etykiecie w dwóch sekcjach.

## 2026-12-18 · Hierarchia obiektów

- Ekstrakcja uwzględnia [reguły hierarchii profilu](docs/GenesisSchemas/profile/README.md#hierarchia). Profil `grants` rozróżnia pola wniosku, grupy, sekcje i dokumenty.
- [Relation Discovery](docs/GenesisSchemas/discovery/README.md#hierarchia-obiektów) dobiera kandydatów do brakujących relacji, sprawdza dwa cytaty z tego samego wydania i przekazuje propozycje do niezależnej recenzji. Dodano lokalny podgląd `knowledge discover --plan` i liczniki HIERARCHY w terminalu.

## 2026-12-18 · Doskonalenie wiedzy

- [Etap H](docs/refinement.md) łączy opcjonalną kolejkę adresów źródeł z wykrywaniem nowych odsyłaczy, niezależną recenzją, rejestrem jakości i kontrolą publikacji.
- Dodano polecenia `refine`, akcje HTTP, skill `genesis-refine` i [Decision Model SDK](evolution/guard.go). Na kopii workspace sprawdzono odrzucenie duplikatu, publikację i wycofanie odsyłacza do bloku 138.

## 2026-12-18 · Instancje projekcji

- [`genesis instance`](docs/instances.md) udostępnia niezależny stan i historię dla wielu użytkowników wspólnej publikacji. Obsługuje przypinanie generacji i migrację po sprawdzeniu planu.
- Wprowadzono analizę wpływu edycji, budowanie kontekstu, walidację reguł, kolejkę ekstrakcji deklaracji i kontrolę spójności z agentem. Te same operacje są dostępne w Go, lokalnym HTTP i skillu `genesis-instance`.

## 2026-12-18 · Lokalne API i wydania

- [`genesis serve`](docs/serve.md) udostępnia HTTP i SSE dla aplikacji takich jak Grantoza 2. Obsługuje filtrowanie workspace, tworzenie naborów, import, akcje, zadania w tle i sterowanie przebiegiem. Token jest wymagany, zapis i wywołania AI są opcjonalne.
- [Workflow GitHub Actions](docs/releases.md) obsługuje ręczną próbę wydania i publikację archiwów z sumami SHA-256 po wypchnięciu tagu. `genesis version` pokazuje wersję binarki.

## 2026-12-18 · Instalacja na Windowsie i Linuxie

- [Pakiety x64 i ARM64](docs/installation.md) obejmują instalatory użytkownika, sumy SHA-256 i lokalny zestaw Compose. Genesis obsługuje blokady Windows, długie ścieżki Git i uruchamianie kolejnych kroków z terminala.
- [`doctor`, `setup` i `services`](docs/cli.md#instalacja-i-usługi) diagnozują narzędzia, konfigurują Core, AI lub Full oraz sterują usługami z dowolnego katalogu.
- Gdy bazy są niedostępne, zwykła analiza może działać na Markdown. `status` i `watch` sygnalizują zaległości. Po uruchomieniu usług Genesis ponawia synchronizację zarejestrowanych projektów.

## 2026-12-18 · Definicje przenośne i projektowanie z AI

- [Biblioteki projekcji](docs/projection-designer.md) obejmują profilowe przypięcia, dziedziczenie, import i eksport z pełnym zestawem zależności oraz jawne migracje.
- `project design`, `project review` i `project enhance` korzystają z nowych skilli, wymiany zadań z agentem albo CLI dostawcy. Adnotacje AI są opcjonalne.
- `process` i `watch` obsługują automatyczną budowę. [Próba INNOSTART](docs/grantoza.md) zachowała 227 ID między dwiema wersjami indeksu kandydatów na pola.

## 2026-12-18 · Projection SDK i publikacja zestawów

- [Publiczne SDK w Go](docs/projection-sdk.md) pozwala składać wersjonowane projekcje, dostarczać walidatory, aktualizacje przyrostowe, generator AI i własne adaptery.
- [`project list`, `build`, `status` i `read`](docs/cli.md#publikowanie-zestawów-projekcji) obsługują pliki i opcjonalne generacje Neo4j oraz pgvector. Runtime wznawia sprawdzone kroki i udostępnia zestaw przez jeden manifest. `gc` chroni aktywne generacje.
- [Notatka o Grantozie](docs/grantoza.md) dokumentuje format formularza, podział odpowiedzialności i wynik próby z czterema polami INNOSTART.

## 2026-12-17 · Drzewo relacji z Neo4j

- [`genesis graph`](docs/graph.md) pokazuje powiązania zatwierdzonych kart po nazwie, aliasie lub UUID. Można ograniczyć głębokość i liczbę gałęzi oraz filtrować relacje po rodzaju, kierunku, treści i dokumencie.
- Opcja `--quotes` prowadzi do zweryfikowanych fragmentów Markdown. Wnioski oznaczone `[inferred]` zachowują wszystkie źródła. Akcja `graph` jest dostępna też przez `genesis.Invoke` i skill `genesis-navigate`.

## 2026-12-17 · Seria recenzji w terminalu

- [`Review` w `FLOW`](docs/process.md#sterowanie-przebiegiem) pokazuje liczbę propozycji. Jedno naciśnięcie Enter uruchamia serię recenzji z automatycznym zatwierdzaniem i odświeżaniem aktywnych indeksów między dokumentami.
- W CLI odpowiada temu `genesis process --next --review-series`. Samo `--next` zachowuje pojedynczą recenzję. Przebieg zatrzymuje się przed kolejnym etapem.

## 2026-12-17 · Powtarzalne wektory Qwen3

- [Usługa kodująca](https://github.com/nestai-tools/genesis/blob/v0.2.9/docs/indexes.md#qwen3-i-niezależność-od-partii) przetwarza każdy fragment osobno w ONNX. Żądania HTTP nadal mogą zawierać wiele tekstów. Dodano testy składu i kolejności partii.
- Zmiana wersji kodera na `u8-single-v2` odłącza poprzednie wektory od nowej pamięci podręcznej. Starsze generacje mają status `stale` do pierwszego odświeżenia przez `genesis project indexes`.
- [Powtórka walidacji](docs/validation.md) dała zgodne 529 par wektorów i 18 porównań zapytań. Wcześniej 522 pary przekraczały próg odległości kosinusowej.

## 2026-12-17 · Walidacja projekcji z historii Git

- [`genesis project validate`](docs/validation.md) porównuje publikację przyrostową, czystą odbudowę i ponowienie bez zmian. Zgłasza rozbieżności w plikach i wynikach wyszukiwania. Opcja `--indexes` dodaje test Neo4j i pgvector w wydzielonych przestrzeniach.
- Akcja `project.validate` i skill `genesis-project` udostępniają tę samą kontrolę agentom. Raport JSON i kod wyjścia ułatwiają automatyzację.

## 2026-12-17 · Przewodnik po CLI i przykład pracy z agentem

- [Dokumentacja poleceń](docs/cli.md) obejmuje składnię, opcje, wartości domyślne, skutki zapisu, sterowanie przebiegiem i obsługę zadań agenta.
- [Indeks projektu](docs/README.md) opisuje analizę etapami i diagnostykę. W osobnym projekcie przetestowano interaktywną scenę. Przykładowa karta JSON oddziela materiał źródłowy od reakcji dopisanych dla słuchacza.

## 2026-12-17 · Zmiana liczby workerów w trakcie pracy

- W `status --watch` klawisze `-` i `+` zmieniają [limit wywołań AI](docs/process.md#zmiana-liczby-workerów) w wierszu `WORKERS` nad `FLOW`. Wywołania w toku kończą się normalnie. Genesis przelicza ETA dla nowej liczby workerów.

## 2026-12-17 · Wznawianie Temporal Discovery

- [Naprawa zablokowanych partii](docs/GenesisSchemas/temporal-discovery/README.md#ponowienie-zablokowanych-partii) działa w `watch` przez `r` i `Enter` oraz z CLI przez `--retry-blocked`. `--plan` sprawdza lokalnie zapisane wyniki. Recenzja dzieli problematyczne partie i wskazuje niedozwolone decyzje przy niższej pewności.

## 2026-12-17 · Sterowanie przebiegiem z terminala

- [Pasek FLOW](docs/process.md#sterowanie-przebiegiem) w `status --watch` pokazuje kolejność i stan etapów. Strzałki i `Enter` uruchamiają jeden dostępny krok, `p` wstrzymuje nowe partie, a `r` wznawia pracę. `genesis process --next` wykonuje taki krok z linii poleceń.

## 2026-12-17 · Budowa indeksów w terminalu

- `status --watch` pokazuje postęp samodzielnego `project indexes` oraz indeksowania w `process`. Widać partie Qwen3, ponownie użyte wektory, węzły i krawędzie Neo4j, walidację oraz publikację. [Opis liczników](docs/indexes.md#podgląd-budowy-indeksów).

## 2026-12-17 · Naprawa ekstrakcji artefaktów

- [Grupowa ekstrakcja](docs/process.md#wznowienie-ekstrakcji-artefaktów) przekazuje modelowi dokładniejszy powód odrzucenia. Po dwóch nieudanych próbach dla części bez dalszego podziału może użyć modelu zapasowego. Terminal pokazuje przebieg naprawy, a metadane wyników zachowują informację o użytym modelu.
- Wznowienie `--until knowledge` odkłada wykrywanie nowych pól z już zapisanych propozycji do pełnego przebiegu. Dzięki temu można dokończyć ekstrakcję na tym samym schemacie.

## 2026-12-17 · Temporal Discovery i ekstrakcja bez zatwierdzania

- Opcjonalny [Temporal Discovery](docs/GenesisSchemas/temporal-discovery/README.md) porównuje zdarzenia, wykrywa sprzeczności i wiąże wątki z artefaktami. `--plan` pokazuje zakres lokalnie. Przyjęte wnioski są widoczne w Markdownie i `timeline`. Raport zachowuje recenzje i ręczne korekty.
- `plan` i `process` przyjmują `--until knowledge`. Można zakończyć analizę na propozycjach artefaktów przed automatycznym zatwierdzeniem.

## 2026-12-16 · Stan workspace w TUI

- `genesis status --watch` pokazuje `READY` dla gotowego workspace z pustą kolejką. Po zatrzymaniu lub zakończeniu przebiegu jego liczniki nie przesłaniają stanu dokumentów. Szczegóły `Last run` można otworzyć klawiszem `b`.

## 2026-12-16 · Delta między wydaniami jednego dokumentu

- [Delta](docs/process.md#c--zmiana-wiedzy) pomija pierwsze zatwierdzenie dokumentu i analizuje zmiany między dwiema zatwierdzonymi rewizjami. Samodzielna komenda zwraca `no_previous_revision`, jeśli brakuje wcześniejszego zatwierdzenia.
- Porównania między dokumentami pozostają dostępne przez opcjonalny Reconcile. Starsze raporty Delty zachowują swoje adresy.

## 2026-12-16 · Automatyczna naprawa Temporal

- [Ekstrakcja i recenzja](docs/GenesisSchemas/temporal/README.md#automatyczna-naprawa-partii) po dwóch nieudanych próbach dzielą zadanie i po naprawie kontynuują pracę. Wznowienie odtwarza podziały oraz ponownie sprawdza poprawne wyniki.
- Dziennik prób i widok blokad wskazują przyczynę odrzucenia bez zapisywania cytatów i treści odrzuconej odpowiedzi.

## 2026-12-16 · Globalna ocena schematu

- `schema review` oraz `process` kończą ocenę partii [przeglądem całego katalogu](docs/profiles.md#globalny-przegląd-w-schema-review). Starsze projekty wykorzystują zapisane decyzje. Globalny przegląd może łączyć typy, pola i relacje, doprecyzować dziedziczenie oraz odzyskiwać zgodne elementy z zablokowanych scaleń.
- W projekcie pozostają aliasy, raporty kolejnych rund i powody niejednoznaczności. CLI i podgląd terminala pokazują etap globalny.

## 2026-12-16 · Przebieg do etapu struktury

- `process --until structure` przygotowuje strukturę i Markdown dla wszystkich oczekujących dokumentów. [Zakres przebiegu](docs/process.md#tylko-struktura-i-markdown) działa też w `plan`, `--dry-run`, trybie agenta i API Go.

## 2026-12-16 · Profile dziedzinowe

- [Profile](docs/profiles.md) można wybrać przy `init --profile` i w istniejącym workspace. Komenda `schema` oraz skill `genesis-schema` obsługują odkrywanie, ocenę, korekty, eksport i import.
- `process` wykonuje ocenę propozycji po analizie struktury oraz ponownie dla nowo wykrytych pól szkicu. Wybrane sekcje starszych dokumentów mogą dostarczyć uzupełnień. [Schemat](docs/GenesisSchemas/profile/README.md) ma wersje, historię decyzji i dowody w `schemas/`.
- Dodano [fikcyjny regulamin](docs/examples/grants/zasady.md) oraz testy walidacji, równoległego odkrywania, zgodności z poprzednimi wynikami i działania CLI.

## 2026-12-16 · Wznowienie Relation Discovery

- [Discovery](docs/process.md#wznowienie-relation-discovery) dzieli problematyczne grupy z zachowaniem par przesłanek między dokumentami. Zapisuje powody odrzucenia i wznawia pracę z udanych części.
- `process` i `knowledge discover` obsługują opcjonalne `--discovery-fallback`. TUI pokazuje liczbę dodatkowych wywołań. Raport zachowuje profil zapasowy i numery grup, w których wykorzystano jego wynik.

## 2026-12-16 · Dokumentacja i odbiór MVP

- [Przewodnik funkcjonalny](docs/features.md) obejmuje przykład porównania wydań, drogę od importu do cytatu i katalog akcji CLI oraz Go.
- [Stan realizacji planu](docs/roadmap.md) zestawia kryteria pierwszego etapu i MVP z testami oraz raportami. [Lista zadań](docs/TODO.md) rozdziela najbliższe próby odbiorowe i prace odłożone na później.

## 2026-12-16 · Trwały UUID projektu

- [Projekt i lokalne kopie](docs/workspaces.md) mają osobne identyfikatory. Przeniesienie zachowuje indeksy, a identyczne kopie mogą współdzielić generację do czasu zmiany treści.
- `list --workspaces --all` pokazuje stan, liczbę węzłów i wpisów RAG oraz czas ostatniej obserwacji. `workspace register` rozpoznaje przenosiny i kopie. Opcje `--move` oraz `--copy` rozstrzygają niejednoznaczność.
- `genesis gc` raportuje nieużywane dane lokalne. `--apply` stosuje okresy ochronne i sprawdza aktywne odwołania.

## 2026-12-16 · Równoległa kontrola scaleń

- [Auto review](docs/knowledge.md#równoległa-kontrola-scaleń) sprawdza niezależne scalenia współbieżnie w ramach `--workers` w trybie adaptacyjnym. Zachowuje kolejność publikacji i korzysta z pamięci podręcznej wcześniejszych przebiegów.
- Pierwszy przegląd w trybie adaptacyjnym pomija niedopuszczalne cele scalenia o innym typie. Odpowiedzi z poprzednich przebiegów nadal przechodzą walidację.
- `status`, TUI i JSON pokazują liczbę rozstrzygniętych tożsamości, zależności i wyniki dodatkowych ocen. Mapa pierwszego przeglądu ma stały rozmiar, a każdy pracownik ma osobny wskaźnik. Podgląd nie skanuje pełnej bazy co 30 sekund podczas przeglądu jednego dokumentu.
- [Zapis do Git](docs/git.md) obsługuje dziesiątki tysięcy plików w jednym commicie. Genesis przekazuje duże listy ścieżek przez standardowe wejście i zachowuje pozostałe zmiany przygotowane przez użytkownika.

## 2026-12-16 · Liczniki kontroli scaleń

- [Podgląd przeglądu tożsamości](docs/process.md#liczniki-wiedzy) rozdziela zależne oceny scaleń i ponowienia błędnych wywołań. Mapa zachowuje rozmiar, a podczas dodatkowych ocen TUI i A2UI pomijają prognozę czasu. Obsługa obejmuje uruchomione wcześniej procesy.

## 2026-12-16 · Reconcile na żądanie

- Zwykłe `plan` i `process` pomijają pełne porównanie źródeł. [Reconcile](docs/process.md#opcjonalny-reconcile) można zlecić przez `--reconcile` lub samodzielnie przez `knowledge reconcile`. Zapisane aktualne raporty pozostają dostępne. W JSON `reconcile_enabled` dotyczy planu, a `reconcile` wskazuje raport.
- [Instrukcja dla modelu](skills/genesis-reconcile/SKILL.md) wymaga uwzględnienia autorów wypowiedzi i znaczenia porównywanej cechy. Nowa instrukcja zmienia klucz pamięci podręcznej dla niezakończonych partii Reconcile. Dotychczasowe pliki pozostają na dysku.
- [Plan `enhance`](docs/TODO.md#porównanie-pojedynczych-twierdzeń) obejmuje ocenę wybranych twierdzeń z kontekstem i oba przykłady testowe.

## 2026-12-16 · Odkrywanie relacji

- [Relation Discovery](docs/GenesisSchemas/discovery/README.md) działa na zatwierdzonych relacjach i cytatach. Zachowuje obsługę wcześniejszych raportów.
- [Plan dalszych prac](docs/TODO.md#sprzężenie-zwrotne-podczas-pracy-z-dokumentami) wiąże pomysł `enhance` z trybem `on-discovery` opisanym w architekturze.

## 2026-12-16 · Modele dla etapów

- [`genesis ai models`](docs/models.md) wyświetla ustawienia Codex i Claude. Plik `genesis.models.json` w workspace pozwala zmieniać je dla poszczególnych etapów. Status podaje model i poziom rozumowania.

## 2026-12-16 · Qwen3-Embedding

- Lokalny [Qwen3-Embedding-0.6B](https://github.com/nestai-tools/genesis/blob/v0.2.9/docs/indexes.md#zmiana-modelu-na-qwen3) generuje wektory 1024-wymiarowe do wyszukiwania i selekcji sekcji. `project indexes` migruje tabelę ze starszych generacji E5, a `--status` wyświetla nazwę modelu.
- W czasie przeliczania dłuższego indeksu usługa priorytetowo obsługuje zapytania. Ponowienie przebudowy korzysta z już zapisanych partii.

## 2026-12-16 · Agent badawczy

- [`genesis research`](docs/research.md) i `genesis-research` obsługują kolejne rundy badań w zatwierdzonych dokumentach. `--trace` pokazuje działania i wykorzystanie budżetu. `--prepare` oraz `--state` z `--submit` pozwalają obsłużyć zadanie zewnętrznemu agentowi.
- Genesis sprawdza jednoznaczność cytatów w Markdown, sprawdza wersję dokumentów oraz usuwa twierdzenia odrzucone w osobnej recenzji. Dodano testy powtarzanych cytatów, błędnych decyzji, anulowania, zmiany danych i współpracy z lokalnymi indeksami.

## 2026-12-16 · Lokalne projekcje

- [Nawigacja po Markdown](docs/indexes.md) korzysta z grafu struktury i adresów. Wektory obejmują opisy artefaktów i sekcji. `add` automatycznie odświeża aktywne projekcje i zgłasza `index_warning` po awarii bazy. Identyczne wpisy korzystają z zapisanych wektorów.
- `retrieve` i `context` odczytują wskazane pliki, a przy braku usług korzystają z wyszukiwania lokalnego. `ask` sprawdza treść bloków Markdown względem ekstrakcji.

- [pgvector, Neo4j i wielojęzyczny model E5](docs/indexes.md) działają w lokalnym Docker Compose. `project indexes` odświeża i sprawdza indeksy. `retrieve` wyszukuje fragmenty bez generowania odpowiedzi. `ask` korzysta z zaakceptowanych źródeł.
- `process` buduje indeksy po przygotowaniu struktury, po wydobyciu artefaktów i po zmianach wiedzy.

## 2026-12-16 · Temporal i Reconcile

- [Temporal](docs/GenesisSchemas/temporal/README.md) wydobywa zdarzenia i okresy obowiązywania, weryfikuje je w osobnym przebiegu i udostępnia chronologię przez `timeline` z filtrami lat.
- [Reconcile](docs/GenesisSchemas/reconcile/README.md) porównuje informacje o wspólnych artefaktach w różnych dokumentach. Zachowuje oba cytaty, ocenę AI i historię ręcznych korekt.
- Oba etapy działają w `process` i osobno przez CLI, skille oraz akcje Go. TUI pokazuje postęp, `ask` może cytować zweryfikowane daty i obie strony sporu. Test na próbce rozróżnia rocznik i datę publikacji.

## 2026-12-16 · Relation Discovery

- [Odkrywanie relacji](docs/GenesisSchemas/discovery/README.md) działa jako etap `process`, komenda `knowledge discover` i akcja skilla `genesis-discover`. Osobny przebieg AI recenzuje propozycje. Każda decyzja ma uzasadnienie i obsługuje korektę przez `--override`.
- Karty, `relations` i `ask` wyróżniają zatwierdzone wnioski jako `inferred` i wskazują cytaty z co najmniej dwóch dokumentów. TUI pokazuje grupy i decyzje recenzenta.
- Test na fragmentach obu tomów Todhuntera sprawdza kolejność publikacji, odrzucenie hipotezy o wpływie i wznowienie bez duplikatów.

## 2026-12-15 · Liczniki wiedzy na żywo

- [Panel wiedzy](docs/process.md#liczniki-wiedzy) pokazuje wyniki ekstrakcji obok zatwierdzonego grafu w `status`, TUI, JSON i A2UI. Aktualizuje się po każdej zweryfikowanej części partii.
- Podczas przeglądu tożsamości widać decyzje o scaleniu i przypadki niejednoznaczne.

## 2026-12-15 · Tabele i niezależne ponowienia

- [Tryb adaptacyjny](docs/process.md#podział-tabel-i-obsługa-błędów) dzieli długie tabele na grupy wierszy. Skill ekstrakcji rozróżnia indeksy, bibliografie, tabele liczbowe i tekst opisowy.
- Nieudane żądanie po wyczerpaniu prób otrzymuje stan `blocked`. Pozostałe zadania mogą się zakończyć. `status` i mapa partii pokazują zakresy wierszy oraz przyczyny blokad.

## 2026-12-15 · Siatki partii w terminalu

- [Mapa partii](docs/process.md#mapa-partii) pokazuje oddzielne prostokąty na tle terminala. Aktywne zadania pulsują w miejscu. Na szerokim ekranie można śledzić dwa dokumenty obok siebie, z osobnymi licznikami postępu.

## 2026-12-15 · Równoległa ekstrakcja i mapa partii

- [Tryb adaptacyjny](docs/process.md#równoległe-partie-jednego-dokumentu) grupuje sekcje, współdzieli pulę wywołań między dokumentami, ponawia błędne partie i zapamiętuje podziały. Weryfikacja obejmuje pełny tekst każdego dokumentu.
- [Mapa partii](docs/process.md#mapa-partii) pokazuje aktywne wywołania, wyniki walidacji, pamięć podręczną, ponowienia i błędy. Klawisz `b` przełącza skalę na 1:1.

## 2026-12-15 · Licznik czasu i ETA

- [Podgląd terminalowy](docs/process.md#licznik-czasu-i-eta) pokazuje czas pracy, liczbę partii na godzinę, pozostały czas i przewidywaną godzinę zakończenia etapu. Obliczenia działają lokalnie, także w układzie wybranym przez AI.

## 2026-12-15 · Interaktywny podgląd i A2UI

- [`status --watch`](docs/process.md#podgląd-w-terminalu) pokazuje pasek postępu, szczegóły dokumentów, stan wiedzy, kolejkę i ostatnie zmiany. Obsługuje klawiaturę i zmianę rozmiaru terminala.
- Klawisz `a` lub `--ai` zleca modelowi jednorazowe ułożenie paneli. `--a2ui` udostępnia komunikaty A2UI 1.0. Zwykłe `--json` zachowuje dotychczasowy format.

## 2026-12-15 · Postęp analizy w terminalu

- [`status --watch`](docs/process.md#podgląd-w-terminalu) śledzi zmiany w workspace. Opcja `--json` udostępnia strumień JSON Lines.
- `process` pokazuje postęp etapów, poprawne partie i wyniki użyte ponownie. Host Go może odbierać te dane przez `analysis.WithProgress`.

## 2026-12-15 · Źródła TeX

- [Import TeX](docs/tex.md) obsługuje samodzielny plik `.tex` i parę `add książka.pdf --tex książka.tex`. Tekst do analizy zachowuje zapis wzorów, a oryginały, strony PDF i obrazy pozostają w jednym dokumencie.
- `show --part tex` odczytuje historyczne źródło. Zmiana samego TeX-a tworzy rewizję. Markdown wskazuje zakresy wierszy i przybliżone strony PDF.

## 2026-12-15 · Stan, plan, zmiany wiedzy i automatyczne przetwarzanie

- [`status` i `plan`](docs/process.md) pokazują rewizje, zaległe etapy, zmiany projekcji i szacowaną liczbę tokenów.
- `knowledge delta` i `diff --knowledge` zestawiają zatwierdzone wydania. [Raport](docs/GenesisSchemas/knowledge-delta/README.md) pokazuje dowody z pozostałych dokumentów, konflikty i niejednoznaczności.
- `process` wznawia analizę, automatyczne zatwierdzanie, porównania oraz aktualizację widoków. Obsługuje dostawców CLI, sesję agenta i równoległe zadania.
- `init` odświeża katalog akcji i instaluje `genesis-status`, `genesis-process` oraz `genesis-delta` dla Codexa i Claude.

## 2026-12-15 · Pytania do kilku dokumentów

- [`genesis ask`](docs/ask.md) oraz akcja `ask` i skill `genesis-ask` obsługują planowanie wyszukiwania i syntezę odpowiedzi przez AI. Genesis sprawdza adresy i treść cytatów w aktualnych źródłach.
- Podział tekstu preformatowanego wykrywa przerwy między utworami. Dotychczasowe mapy bloków zachowują numerację. `knowledge revise` umożliwia też korektę opisu proponowanego artefaktu.
- Test trzech książek obejmuje łączenie wiedzy z wielu dokumentów, automatyczny przegląd tożsamości i porównanie wierszy ze śpiewnikiem.

## 2026-12-15 · Obrazy w źródłach

- `add` zachowuje osadzone obrazy z PDF, EPUB i pakietów Office w `documents/<id>/media/`. `project media <id>` odtwarza je z zapisanego oryginału.
- [Opcjonalny etap `media`](docs/media.md) sprawdza tekst obok obrazów. Agent wskazuje cytat i pewność dopasowania albo pozostawia otwartą decyzję. Same obrazy pozostają lokalne.
- Poprawiono odczyt metadanych stron PDF. Kontrola wiedzy pomija dokumenty bez tekstu i podaje przyczynę.

## 2026-12-15 · Projekcje i nawigacja po wiedzy

- `genesis project knowledge` tworzy pięć widoków w `projections/`. `--plan` pokazuje zakres zmian, a `--rebuild` przelicza wszystkie strony. Silnik Go umożliwia dodanie własnych definicji, składa zależności i wykorzystuje niezmienione wyniki.
- Nowy skill `genesis-navigate` korzysta z komend `search`, `artifact`, `relations`, `timeline` i `context` oraz odpowiadających im akcji Go. [Instrukcja](docs/navigation.md) pokazuje pracę z budżetem i cytatami.
- Projekcje aktualizują się wraz z zatwierdzeniem wiedzy i późniejszymi korektami. Po wymianie wydania wcześniejsze cytaty są dostępne jako archiwalne.

## 2026-12-15 · Automatyczne decyzje i ich korekty

- `knowledge review --auto` rozstrzyga niejednoznaczne tożsamości i zatwierdza propozycję. Skill `genesis-review` obsługuje bieżącą sesję. CLI i akcja Go obsługują również wywołanie modelu partiami.
- [Historia decyzji](docs/GenesisSchemas/review/README.md) zachowuje kandydatów, cytaty, pewność i uzasadnienia AI. `knowledge review` pokazuje ją również po zatwierdzeniu.
- [Korekta przez `--override`](docs/knowledge.md#sprawdzenie-i-zmiana-decyzji) pozwala scalić i rozdzielić obiekty, odtworzyć powiązania oraz zachować wcześniejsze rozstrzygnięcia.

## 2026-12-15 · Artefakty i zatwierdzanie

- `genesis-knowledge` pozwala rozdzielać sekcje między agentów. Podgląd kart i stan zatwierdzenia można znaleźć w `knowledge/index.md`.
- Dodano `knowledge review`, `knowledge revise` i `knowledge accept` oraz odpowiadające im akcje Go. [Instrukcja](docs/knowledge.md) opisuje osobne kroki korekty i zatwierdzania.

## 2026-12-15 · Dokumenty dostępne w projekcie

- Indeks, pełny tekst, sekcje, manifest i raport walidacji są dostępne w `documents/<id>/`. Analiza zapisuje je w Git razem ze strukturą.
- `genesis project markdown <id>` udostępnia wyniki wcześniejszych analiz bez ponownego użycia AI. [Opis widoku](docs/GenesisSchemas/projection/README.md) wyjaśnia aktualizację plików i ochronę lokalnych notatek.

## 2026-12-15 · Równoległa analiza struktury

- Skill `genesis-structure` opisuje podział dokumentu między agentów, przegląd granic i kontrolę zgodności streszczeń ze źródłem. Koordynator przekazuje całość przez `--parallel --submit`.
- `--validate-only` sprawdza zestaw odpowiedzi przed publikacją albo strukturę bieżącej rewizji zapisaną wcześniej. Indeks Markdown zawiera odnośnik do raportu pokrycia.
- [Instrukcja CLI i interfejsu Go](docs/agents.md#podział-pracy-i-kontrola-struktury) oraz [reguły łączenia sekcji](docs/GenesisSchemas/structure/README.md).

## 2026-12-15 · Natywny Git dla workspace

- Usunięto `snapshot`, `restore`, `branch` i `merge` z CLI, katalogu akcji oraz API Go. Skill `genesis-versions` kieruje agenta bezpośrednio do Gita.
- `history` wymaga ID dokumentu. Do historii całego workspace służy `git log`. Automatyczne commity, `show` i `diff` działają jak dotychczas.
- [Przykłady pracy z Git i wydaniami dokumentów](docs/git.md).

## 2026-12-15 · Angielskie etykiety poleceń

- Etykiety `genesis skills` i `genesis.skills.json` oraz przykłady w pomocy używają angielskiego. Identyfikatory akcji i nazwy flag pozostały bez zmian.
- [Porównanie poleceń Git i Genesis](docs/git.md#kiedy-użyć-bezpośrednio-gita) pokazuje różnice w pracy z wydaniami dokumentów i historią workspace.

## 2026-12-15 · Historia całego workspace w Git

- `init` przygotowuje lokalną historię i przenosi starsze rewizje do osobnych commitów po sprawdzeniu źródeł. Bieżące pliki znajdują się bezpośrednio w `sources/<id>/`.
- Automatyczne commity obejmują pliki operacji Genesis. Dla nowych workspace w istniejącym repozytorium domyślnie działa tryb ręczny.
- Dodano `history`, `show`, `diff`, `snapshot`, `restore`, `branch` i `merge` oraz ich odpowiedniki w interfejsie Go i skillach `genesis-history` i `genesis-versions`.
- [Instrukcja migracji, konfiguracja oraz przykłady](docs/git.md).

## 2026-12-15 · Genesis Knowledge Schema v1 i skille workspace

- `init` instaluje osiem skilli lokalnie dla Codexa i Claude Code. Ponowienie uzupełnia starsze katalogi oraz zachowuje lokalne edycje.
- `genesis skills --json` i `genesis.skills.json` opisują 11 akcji. Aplikacje Go mogą wywoływać je przez `genesis.Invoke`. Dostępne są m.in. import przez `add`, tagi, lista dokumentów i obsługa rejestru.
- `ai status` sprawdza lokalne logowanie, a `ai test` wykonuje krótki test odpowiedzi JSON. Dodano adaptery Codex CLI i Claude Code.
- `analyze --stage structure` tworzy sekcje, streszczenia, tematy i indeks Markdown. `project markdown <id>` odbudowuje widok bez wywoływania AI.
- `analyze --stage knowledge` przygotowuje proponowane artefakty, wzmianki, dowody, twierdzenia i relacje. Wyliczanie zakresów cytatów i kontrola odwołań odbywają się w Genesis.
- Oba etapy obsługują wymianę `--prepare` i `--submit` oraz wznowienie po przerwaniu. Dodano ochronę przed publikacją wyniku dla zmienionej rewizji.
- Udostępniono [standard i przykładowe dane](docs/GenesisSchemas/README.md), [indeks implementacji](docs/README.md) oraz [opis integracji](docs/agents.md).

### Aktualizacja istniejącego workspace

Po `make build` wykonaj `genesis init <directory>`. Istniejące dokumenty, alias katalogu i ustawienia zostaną zachowane. Nowe ustawienia AI są opcjonalne. Zatwierdzanie i scalanie propozycji pozostaje osobnym etapem.
