# Genesis · przewodnik funkcjonalny

[Dokumentacja](README.md) · [Pełna lista komend CLI](cli.md) · [Realizacja planu](roadmap.md) · [Zadania](TODO.md)

Genesis pozwala sprawdzić, co wynika z dokumentów i w którym wydaniu można to znaleźć. W jednym projekcie (*workspace*) trzymasz oryginały, tekst, wyniki analiz, decyzje i czytelne pliki Markdown. Historię przechowuje Git. Z zatwierdzonej wiedzy można korzystać w edytorze, terminalu lub przez [interfejs Go i skille](agents.md).

| Chcę… | Od czego zacząć |
| --- | --- |
| Zachować plik i porównać dwa wydania | [Przykład lokalny](#dwa-wydania-bez-ai) |
| Odkrywać nowe pola i typy wymagań | [Profile dziedzinowe i przykład naboru](profiles.md) |
| Przetworzyć książki i śledzić postęp | [Przebieg analizy](#od-źródła-do-wiedzy) |
| Sprawdzić dowód albo poprawić decyzję AI | [Pliki projektu](#gdzie-są-wyniki) i [procedura korekty](knowledge.md#sprawdzenie-i-zmiana-decyzji) |
| Odszukać cytat, zadać pytanie lub porównać źródła | [Dobór zapytania](#jak-szukać) |
| Wywołać funkcję z aplikacji lub z terminala | [Katalog akcji Go](#katalog-akcji) · [Składnia i przykłady CLI](cli.md) |
| Sprawdzić, co dopiero jest planowane | [Stan MVP](roadmap.md) |

## Dwa wydania bez AI

Jeżeli masz gotową paczkę na Windows lub Linux, skorzystaj z [instrukcji instalacji](installation.md). Wykonaj `genesis doctor` i `genesis setup --mode core`. Przykład poniżej używa składni Bash.

Do zbudowania narzędzia potrzeba Go w wersji wskazanej w [go.mod](../go.mod), programu Make i Gita. W katalogu repozytorium wykonaj `make build`. [Makefile](../Makefile) instaluje `genesis` domyślnie w `~/.local/bin`. Katalog powinien być w `PATH`. Sprawdź instalację przez `genesis help`.

Wykonaj poniższe polecenia w pustym katalogu poza istniejącym repozytorium Git. Przykład zakłada wolną nazwę `biblioteka` w rejestrze użytkownika i domyślne automatyczne commity. Przy inicjalizacji w istniejącym repozytorium sprawdź [tryb zapisu](git.md#automatyczny-zapis-i-migracja).

```bash
printf '# Serwis\n\nKontrola filtra co 30 dni.\n' > serwis.md
genesis init biblioteka
genesis add serwis.md --workspace biblioteka --id serwis --tag drukarka-x,serwis --json
genesis list --workspace biblioteka --tag serwis
genesis status --workspace biblioteka
genesis plan --workspace biblioteka
```

Pierwszy import zwraca `revision: 1`. W `status` zobaczysz `needs_structure`, a w planie jako pierwszy krok `analyze.structure`. Możesz już porównać wydania.

```bash
printf '# Serwis\n\nKontrola filtra co 45 dni.\n' > wydanie-2.md
genesis add wydanie-2.md --workspace biblioteka --id serwis --json
genesis history serwis --workspace biblioteka
genesis diff serwis --from 1 --to 2 --workspace biblioteka --json
genesis show serwis --revision 1 --workspace biblioteka
```

W polu `patch` zobaczysz usunięcie wiersza z „30 dni” i dodanie „45 dni”. `show` nadal wyświetli „30 dni”. To porównanie działa od razu po imporcie. Do porównania **znaczenia** zmian przez `knowledge delta` potrzebujesz zatwierdzonej wiedzy z odpowiednich wydań. W tym celu przetwarzaj każde wydanie przed dodaniem następnego.

- **`--id`** identyfikuje dokument w projekcie. Użyj tego samego ID dla kolejnego wydania. Innej książce nadaj własne ID. Ponowienie znanej treści pod tym samym ID zwraca istniejącą rewizję.
- **`--tag`** grupuje dokumenty niezależnie od wydania. Podaj tagi po przecinkach lub powtórz flagę. Przy wielu filtrach `list` wymaga wszystkich tagów. Tagi Git oznaczają commity.
- **`--workspace`** wybiera lokalny alias. W katalogu projektu i jego podkatalogach zwykle można pominąć tę flagę. Ścieżka do importowanego pliku jest liczona od miejsca wywołania.
- **`--json`** zwraca wynik do przetworzenia przez program. Przy `diff` otrzymasz też identyfikatory obu commitów. [Historia i przywracanie wydań](git.md).

### Jakie pliki można dodać

| Wejście | Co zachowuje Genesis |
| --- | --- |
| PDF | Oryginał, tekst, strony, bloki i osadzone rastry. Potrzebne są `pdftotext` i `pdfimages` z Popplera. |
| TeX oraz PDF z `--tex` | Źródło ze wzorami. Przy parze plików użyj [tego samego wydania](tex.md). |
| DOC, DOCX, ODT, EPUB | Tekst dokumentu. Binarny DOC wymaga `wvWare`. W EPUB ważna jest kolejność czytania z pakietu. |
| XLSX, XLSM, ODS | Arkusze, adresy komórek, zapisane wartości i formuły. |
| TXT, MD, CSV, HTML, JSON, XML | Znormalizowany tekst i odwołania do fragmentów. |

[Import obrazów](media.md) zachowuje także skany bez tekstu. Dokument `no_text` czeka na wydanie z warstwą tekstową. Opcjonalna analiza mediów dopasowuje opisy na podstawie tekstu, nagłówków i podpisów. Genesis obecnie pomija OCR, rozpoznawanie zawartości obrazu, MIDI i MusicXML.

## Od źródła do wiedzy

W powyższym przykładzie analiza obejmie aktualne wydanie, czyli `r2`. Sprawdź [profile dostawców](models.md) przez `genesis ai models --workspace biblioteka`. `genesis ai status` sprawdza lokalne logowanie CLI.

**Przed uruchomieniem** uwzględnij, że `process` przekazuje fragmenty i opisy wybranemu dostawcy, korzysta z limitu konta i automatycznie zatwierdza bieżące propozycje, również przygotowane wcześniej. Możesz zamiast tego [prowadzić analizę etapami](README.md#przepływ-w-terminalu) i [sprawdzić propozycję przed akceptacją](knowledge.md).

```bash
genesis process --workspace biblioteka --provider codex --workers 4
```

Dla Claude Code użyj `--provider claude`. Po przerwaniu powtórz polecenie z tymi samymi ustawieniami. Do obserwacji w drugim terminalu służy `genesis status --workspace biblioteka --watch`. Klawisz `b` pokazuje partie, `q` zamyka podgląd. [Opis TUI, ETA, liczników i A2UI](process.md#podgląd-w-terminalu).

| Krok | Co się zmienia | Co sprawdzić |
| --- | --- | --- |
| 1. Struktura | AI dzieli tekst na sekcje. Genesis sprawdza ich pokrycie i odwołania, po czym zapisuje Markdown. | Czy z indeksu można przejść do właściwego bloku tekstu? |
| 2. Schemat i ekstrakcja | Przy aktywnym [profilu](profiles.md) Genesis odkrywa typy i pola, ocenia partie oraz cały katalog. Ekstrakcja tworzy propozycje artefaktów, wzmianek, twierdzeń, relacji i dowodów. | `schema show` pokazuje stan oceny. `EXTRACTED` pokazuje wynik przed uzgodnieniem tożsamości. |
| 3. Przegląd | Genesis porównuje kandydatów z istniejącymi kartami, scala lub rozdziela tożsamości i zapisuje decyzje. | `APPROVED` pokazuje zatwierdzoną wiedzę. Kilka nazw może wskazywać jeden UUID. |
| 4. Powiązania i czas | [Discovery](GenesisSchemas/discovery/README.md) szuka wniosków, gdy różne dokumenty mają odpowiednie wspólne artefakty. [Temporal](GenesisSchemas/temporal/README.md) porządkuje zdarzenia. | Przy `inferred` sprawdź przesłanki z różnych źródeł. Rozróżnij czas zdarzenia i pozycję w tekście. |
| 5. Zmiany i widoki | Od drugiego zatwierdzonego wydania dokumentu powstaje [raport zmian wiedzy](GenesisSchemas/knowledge-delta/README.md). Genesis aktualizuje zależne projekcje, w tym włączone indeksy. | Porównaj rewizje `SOURCE` i `KNOWLEDGE` w `status`. Sprawdź pominięcia i ostrzeżenia. |

Plan zmienia się wraz z dostępnymi danymi. Podczas ekstrakcji z dostawcą AI Genesis automatycznie [grupuje sekcje i wykorzystuje wcześniejsze wyniki](process.md#wartości-i-kolejne-wersje-dokumentu). [Wybór zakresu](cli.md#plan-i-przetwarzanie) pozwala zatrzymać się po strukturze lub przed zatwierdzeniem wiedzy. Dwie dodatkowe kontrole w `process` są **domyślnie wyłączone**.

- [Cross-check](process.md#opcjonalny-cross-check) przed przeglądem szuka brakujących powiązań kart z tekstem. `--crosscheck strict` sprawdza pełny zakres, `--crosscheck adaptive` wybiera część materiału na podstawie aktualnych indeksów.
- [Reconcile](process.md#opcjonalny-reconcile) porównuje informacje o tym samym obiekcie w różnych źródłach. Dodaj `--reconcile` do `plan`, aby oszacować zakres, lub do `process`, aby zlecić porównanie.

Po Temporal możesz osobno uruchomić [Temporal Discovery](cli.md#genesis-knowledge-temporal-discovery). Łączy opisy zdarzeń, znajduje wątki i sygnalizuje sprzeczności. Zwykła kolejka może być pusta, nawet jeśli ta opcjonalna analiza czeka na ponowienie.

## Gdzie są wyniki

| Ścieżka w projekcie | Do czego służy |
| --- | --- |
| `sources/<id>/` | Oryginał bieżącego wydania, metadane i ekstrakcja. Starsze wydania otworzysz przez `show`. |
| `projection-inputs/` → `documents/<id>/index.md` | Zapisana struktura pozwala odtworzyć indeks i sekcje bez AI. Obok są `manifest.json`, `validation.json` i ewentualnie `media/`. |
| `knowledge/index.md` | Punkt wejścia do propozycji, raportów, decyzji i zatwierdzonych kart. |
| `schemas/index.md` i `schemas/global-reviews/` | Typy, pola i decyzje z oceny schematu dla projektów z profilem. |
| `knowledge/changes/<sha>.json` → `knowledge/reviews/<sha>/index.md` | Oryginał propozycji i podgląd do przeglądu. Skrót SHA-256 wskazuje konkretną propozycję. |
| `knowledge/accepted/<sha>.json` i `knowledge/artifacts/<uuid>.md` | Potwierdzenie akceptacji i karta obiektu z odnośnikami do dowodów. |
| `projections/index.md` i `projections/manifest.json` | Katalog encji, tematy, połączenia, wystąpienia, kontekst oraz dostępne raporty chronologii i porównania. Manifest opisuje zależności i koszty odczytu. |
| `projections/chronology/index.md` i `projections/chronology/discovery.md` | Chronologia oraz, po uruchomieniu Temporal Discovery, przyjęte wnioski o zdarzeniach i wątkach. |
| `genesis.init.json` i `.genesis/instance.json` | [Trwały UUID projektu i tożsamość lokalnej kopii](workspaces.md). Po przeniesieniu lub skopiowaniu folderu ponów w nim `genesis init`. |
| `.genesis/` | Dane operacyjne, w tym pamięć partii i ustawienia lokalnych indeksów. Sprawdź `.gitignore` przed udostępnieniem projektu. |

Punktem odniesienia dla odpowiedzi są wersjonowane pliki projektu i cytaty z właściwego wydania. Czytaj Markdown, a do integracji używaj [rekordów JSON](GenesisSchemas/README.md). Pliki wygenerowane odtwarzaj poleceniami `project`. Korekty wiedzy wprowadzaj przez przegląd. Oryginały, tekst i cytaty mogą znajdować się także w historii Git.

## Jak szukać

Po zatwierdzeniu wiedzy wybierz polecenie zależnie od oczekiwanego wyniku. Przykłady zakładają wywołanie wewnątrz projektu.

| Potrzeba | Polecenie | Wynik |
| --- | --- | --- |
| Znam słowo lub alias | `genesis search "filtr"` | Trafienia tekstowe i identyfikatory do dalszej nawigacji. |
| Znam temat, szukam miejsca w książce | `genesis retrieve "konserwacja urządzenia"` | Lista kandydatów z adresami w Markdown. |
| Chcę zobaczyć, z kim jest powiązana postać | `genesis graph "Czerwona Królowa" --depth 2 --quotes` | [Drzewo z Neo4j](graph.md) z kierunkami relacji i cytatami. |
| Chcę przekazać materiał agentowi | `genesis context "filtr" --budget 1200` | Fragmenty z cytatami w przybliżonym budżecie tokenów. |
| Chcę odpowiedzi z cytatami | `genesis ask "Jak często kontrolować filtr?"` | AI dobiera źródła i przygotowuje odpowiedź z odwołaniami. |
| Potrzebuję wieloetapowego porównania | `genesis research "Które instrukcje podają różne terminy kontroli?"` | Agent planuje kolejne odczyty i osobno sprawdza twierdzenia. |

Pierwsze trzy polecenia działają lokalnie. `ask` i `research` w trybie dostawcy wysyłają wybrane dane do AI. Oba pozostawiają zatwierdzoną wiedzę bez zmian. [Przewodnik po cytatach](ask.md) wyjaśnia, jak zweryfikować odpowiedź.

[Indeksy](indexes.md) są opcjonalne dla tych zapytań. Neo4j odwzorowuje strukturę i powiązania. PostgreSQL łączy dopasowanie słów w ParadeDB z podobieństwem wektorów Qwen3 w pgvector. Indeks obejmuje karty, sekcje, twierdzenia i bloki. Po wyborze kandydatów Genesis wraca do plików po cytaty. Przy problemach z odświeżeniem sprawdź `genesis project indexes --status`. Ostrzeżenie `index_warning` po imporcie oznacza, że źródło jest zapisane, a indeks wymaga uwagi.

## Katalog akcji

Pełną składnię, dostępne flagi i ich wartości domyślne zawiera [dokumentacja CLI](cli.md). Polecenia pomocnicze `help` i `skills` obsługuje sam adapter terminalowy.

Poniżej podano składnię po słowie `genesis` oraz identyfikator przekazywany do `genesis.Invoke`. `genesis help` pokazuje polecenia, a `genesis skills --json` zwraca katalog akcji z parametrami i przypisanymi skillami. [Indeks implementacji](README.md#co-działa) prowadzi do kodu i testów.

### Projekt i dokumenty

| CLI | Akcja Go | Rezultat |
| --- | --- | --- |
| `init [directory] [--profile grants]` | `init` | Tworzy lub odświeża projekt, rejestruje katalog i instaluje skille dla Codexa i Claude Code. |
| `list --workspaces [--all]` | `list.workspaces` | Sprawdza dostępność wpisów. `--all` uwzględnia brakujące katalogi. |
| `workspace register [directory]` | `workspace.register` | Rejestruje katalog. Przy niejednoznacznych przenosinach wybierz `--move` albo `--copy`. |
| `workspace unregister <name>` | `workspace.unregister` | Usuwa alias. Pliki, lokalna tożsamość i ochrona używanych indeksów pozostają. |
| `gc` | `gc` | Wyświetla [raport retencji](workspaces.md#sprzątanie). Dopiero `--apply` usuwa kwalifikujące się dane projekcji. |
| `add <file> --id <id>` | `add` | Importuje wydanie lub odnajduje istniejące. Opcjonalnie dodaje tagi. |
| `list --documents` | `list.documents` | Zwraca dokumenty, najnowsze wydania i tagi. Samo `list` wyświetla pomoc. |
| `history <id>` | `history` | Historia dokumentu i jego analiz w Git. |
| `show <id> --revision <n>` | `show` | Odczyt wydania bez przełączania gałęzi. `--part original` zwraca oryginalne bajty. |
| `diff <id> --from <n> --to <m>` | `diff` | Różnica tekstowa między wydaniami i adresy commitów. |

[Połączenia między projektami](workspaces.md#połączenia-workspace) mają osobne funkcje Go. Polecenia `workspace link`, `workspace links` i `workspace unlink` obsługuje `genesis.WorkspaceLinks`. Do odczytu z opcją `--with-links` służą `analysis.SearchLinked` oraz `analysis.Ask` z ustawieniem `WithLinks: true`.

### Pytania, propozycje i wpływ zmian w instancji

[Praca na własnej instancji](korzystanie-z-wiedzy.md) opisuje zakres pytań, zatwierdzanie propozycji i ocenę skutków nowej publikacji. [Pełna składnia](cli.md#instancje-projekcji) obejmuje także tworzenie instancji, historię, formularze i migracje.

| CLI | Akcja Go | Rezultat |
|---|---|---|
| `instance graph-context ID` | `instance.graph-context` | Lokalny podgląd elementów widocznych w wybranym zakresie. |
| `ask "pytanie" --instance ID` lub `instance ask ID --query "pytanie"` | `instance.ask` | Odpowiedź z cytatami z grafu. Pierwszy wariant domyślnie wywołuje AI, drugi przygotowuje zadanie. |
| `instance generate ID` | `instance.generate` | Szkic dodatków lub odpowiedzi do pola, ocena i osobne zatwierdzenie przez `--apply`. |
| `instance impact ID --path FIELD` | `instance.impact` | Pola zależne od zmienianej odpowiedzi. |
| `instance impact ID` lub `instance impact --projection NAME` | `instance.impact` | Skutki przejścia na nowszą publikację dla jednej instancji lub wszystkich instancji projekcji. |

### Profile dziedzinowe

| CLI | Akcja Go | Rezultat |
| --- | --- | --- |
| `schema use <profiles>` | `schema.use` | Włącza [profile](profiles.md), np. `grants,legal` lub `auto`. |
| `schema show` | `schema.show` | Pokazuje aktywne typy i identyfikatory propozycji. `--json` zwraca także historię. |
| `schema discover` | `schema.discover` | Zbiera propozycje z analizy struktury. AI sprawdza pozostałe bloki i dowody ze szkicu. |
| `schema review` | `schema.review` | Ocenia propozycje i [cały katalog](profiles.md#globalny-przegląd-w-schema-review), przy małym zakresie w jednym zadaniu. Zachowuje uzasadnienia i aliasy. |
| `schema override <id>=<decision> --reason <text>` | `schema.override` | Zapisuje ręczną korektę. |
| `schema enrich` | `schema.enrich` | Sprawdza wybrane sekcje wcześniejszego dokumentu i proponuje uzupełnienia. |
| `schema export` | `schema.export` | Wypisuje przenośny profil JSON bez historii i dowodów. |
| `schema import <file>` | `schema.import` | Wczytuje i sprawdza przenośny profil. |

### Sterowanie przebiegiem i AI

| CLI | Akcja Go | Rezultat |
| --- | --- | --- |
| `ai models` | `ai.models` | Profile modelu i poziomu rozumowania dla poszczególnych etapów. |
| `ai status` | `ai.status` | Stan lokalnego logowania dostawców. |
| `ai test --provider codex` | `ai.test` | Wysyła syntetyczne pytanie do wybranego dostawcy. Może zużyć limit konta. |
| `status [--watch]` | `status` | Stan, liczniki i kolejka. Interaktywny [pasek FLOW](process.md#sterowanie-przebiegiem) pozwala uruchomić następny krok, wstrzymać przebieg lub go wznowić. Dostępny jest też lokalny strumień `--watch --a2ui` oraz opcjonalny układ AI. |
| `plan` | `plan` | Lokalna lista kroków i oszacowanie wejścia. Odpowiednik `process --dry-run`. Obie komendy przyjmują `--until structure` oraz `--until knowledge`. |
| `process` | `process` | Uruchamia lub wznawia analizę projektu wraz z automatycznym zatwierdzaniem. `--next` wykonuje jeden krok. [`--next --review-series`](process.md#sterowanie-przebiegiem) obejmuje serię recenzji i odświeżenia indeksów. [`--until structure`](process.md#tylko-struktura-i-markdown) kończy pracę po przygotowaniu struktury i Markdown. [`--until knowledge`](process.md#do-propozycji-artefaktów) zatrzymuje proces na propozycjach przed zatwierdzeniem. |

### Analiza i decyzje

| CLI | Akcja Go | Rezultat |
| --- | --- | --- |
| `analyze <id> --stage structure` | `analyze.structure` | Podział na sekcje, walidacja i publikacja indeksu dokumentu. |
| `analyze <id> --stage media` | `analyze.media` | Dopasowanie obrazów do kontekstu tekstowego. |
| `analyze <id> --stage knowledge` | `analyze.knowledge` | Propozycja wiedzy z cytatami, gotowa do recenzji. |
| `knowledge crosscheck --plan` | `knowledge.crosscheck` | Zakres audytu. Zamiast `--plan` użyj `--auto` dla osobnego raportu AI. |
| `knowledge review <sha>` | `knowledge.review` | Przegląd decyzji. `--auto` rozstrzyga i zatwierdza, `--override` z uzasadnieniem koryguje decyzję. |
| `knowledge revise <sha> --patch <file>` | `knowledge.revise` | Nowa propozycja z poprawkami i własnym skrótem. |
| `knowledge accept <sha>` | `knowledge.accept` | Zatwierdzenie propozycji, w razie potrzeby z `--decisions <file>`. |
| `knowledge discover` | `knowledge.discover` | Odkrywanie i recenzja relacji między dokumentami. [Podział grup i `--discovery-fallback`](process.md#wznowienie-relation-discovery). |
| `knowledge temporal` | `knowledge.temporal` | Zdarzenia, przedziały i powiązania czasowe z dowodami. |
| `knowledge temporal-discovery` | `knowledge.temporal-discovery` | [Opcjonalna analiza zdarzeń](GenesisSchemas/temporal-discovery/README.md) między dokumentami i wątków powiązanych z artefaktami. `--plan` pokazuje zakres lokalnie. |
| `knowledge reconcile` | `knowledge.reconcile` | Porównanie twierdzeń i dat o wspólnych obiektach na żądanie. |
| `knowledge delta <id>` | `knowledge.delta` | Raport zmian zatwierdzonej wiedzy. Także `diff <id> --knowledge`. |

### Projekcje i odczyt

| CLI | Akcja Go | Rezultat |
| --- | --- | --- |
| `project markdown <id>` | `project.markdown` | Odtwarza widok dokumentu z zapisanej struktury. |
| `project media <id>` | `project.media` | Ponownie wydobywa obrazy z bieżącego oryginału. |
| `project knowledge` | `project.knowledge` | Buduje widoki zatwierdzonej wiedzy. `--plan` pokazuje zmiany, `--rebuild` przelicza całość. |
| `project list` | `project.list` | Wyświetla dostępne cele, wersje i zależności. |
| `project registry` | `project.registry` | Pokazuje biblioteki oraz wybrane wersje. |
| `project use` | `project.use` | Przypina wersję wraz z zależnościami i obsługuje zgodę na AI. |
| `project import` | `project.import` | Wczytuje lokalny plik lub pakiet z drugiego workspace. |
| `project export` | `project.export` | Zapisuje samodzielny pakiet do wykorzystania w innym projekcie. |
| `project design` | `project.design` | [Tworzy definicję na podstawie celu](projection-designer.md). |
| `project review` | `project.review` | Sprawdza opublikowane wiersze z AI. |
| `project enhance` | `project.enhance` | Proponuje rozszerzenie z uwzględnieniem recenzji. |
| `project build <name>` | `project.build` | [Buduje i publikuje spójny zestaw](projection-sdk.md) z opcjonalnymi indeksami. |
| `project status <name>` | `project.status` | Porównuje HEAD z opublikowaną generacją. |
| `project read <name>` | `project.read` | Odczytuje plik wraz z pochodzeniem lub wykonuje zapytanie do przypiętych baz. |
| `project indexes` | `project.indexes` | Włącza lub odświeża pgvector i Neo4j. Obsługuje `--status`, `--backend` i `--disable`. |
| `project validate` | `project.validate` | [Porównuje](validation.md) publikację przyrostową i pełną z Git. Opcja `--indexes` obejmuje Neo4j, pgvector i wyszukiwanie hybrydowe. |
| `search <query>` | `search` | Wyszukiwanie tekstowe kart i sekcji, z opcjonalnym filtrem typu. |
| `retrieve <query>` | `retrieve` | Wyszukiwanie kandydatów, opcjonalnie z pomocą indeksów. |
| `graph <query>` | `graph` | Przeglądanie zatwierdzonych relacji w Neo4j z filtrami i odsyłaczami do źródeł. |
| `artifact <uuid>` | `artifact` | Karta, aliasy, decyzje i udokumentowane twierdzenia. |
| `relations <uuid>` | `relations` | Relacje przychodzące i wychodzące do podanej głębokości. |
| `timeline [uuid]` | `timeline` | Bez UUID pokazuje zdarzenia. Z UUID pokazuje wystąpienia w tekście, a z `--chronological` czas zdarzeń. |
| `context <query>` | `context` | Paczka Markdown z cytatami i limitem `--budget`. |
| `ask <question>` | `ask` | [Odpowiedź ze wskazaniem źródeł](ask.md). |
| `research <question>` | `research` | [Badanie wieloetapowe i recenzja twierdzeń](research.md). |
