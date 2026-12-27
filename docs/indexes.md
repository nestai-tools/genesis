# Lokalna wyszukiwarka i opcjonalny graf Neo4j

Do pracy z dokumentami wystarcza [SQLite FTS5 i ripgrep](markdown.md). Genesis aktualizuje lokalną bazę razem z publikacją sekcji Markdown. Można wyszukiwać tekst i sprawdzać odsyłacze w trakcie opracowywania pozostałych dokumentów. Import, podział na partie, analiza, audyt i chronologia nie wymagają serwera baz danych.

[Neo4j](graph.md) przydaje się, gdy chcesz prześledzić powiązania między kartami, przejść przez kilka relacji albo odczytać cytaty uzasadniające te relacje. Graf jest odbudowywalną projekcją. Pliki projektu pozostają podstawą weryfikacji wyników.

## Uruchomienie

W katalogu projektu zawierającego opracowane dokumenty zacznij od sprawdzenia lokalnego indeksu. W starszym projekcie użyj `genesis project sqlite`, żeby go utworzyć lub uzupełnić.

```bash
genesis project sqlite --status
genesis list workspaces
genesis retrieve --markdown --limit 5 -- "termin składania"
```

Do publikacji grafu potrzebujesz lokalnego Dockera i Compose. Wspólny kontener Neo4j 5.26 Community ma osobne przestrzenie dla projektów. [Browser](http://127.0.0.1:17474) i Bolt na porcie 17687 są dostępne na interfejsie lokalnym. Hasło użytkownika `neo4j` znajduje się w prywatnym pliku [`indexes.env`](installation.md#pliki-użytkownika) w zmiennej `GENESIS_NEO_PASSWORD`. Zachowaj je przy przenoszeniu wolumenu.

```bash
genesis services start
genesis services status
genesis project indexes
genesis project indexes --status
genesis search "Alicja"
genesis graph "Alicja" --depth 2 --quotes
```

`genesis project indexes` i `genesis project indexes --backend neo4j` wykonują tę samą operację. Podstaw nazwę, alias lub UUID z własnych wyników `search`. Z innego katalogu wskaż `--workspace <nazwa>` w poleceniach dotyczących dokumentów i grafu.

## Jak Genesis dobiera kontekst

- `genesis rg --engine sqlite -- "Alicja"` znajduje dosłowną frazę w plikach. `genesis outline <ścieżka.md>` pokazuje nagłówki i odsyłacze.
- `genesis retrieve --markdown` szuka w blokach źródłowych, również przed zatwierdzeniem wiedzy. Używa lokalnego indeksu i weryfikuje źródła.
- `genesis retrieve` może użyć aktualnej generacji Neo4j. Uwzględnia nazwy, aliasy, identyfikatory i tekst. Od kart i sekcji przechodzi do powiązanych bloków. Gdy nie może potwierdzić zgodności generacji, korzysta z bieżących plików. Pole `via` wskazuje pochodzenie trafienia. Cytowany tekst pochodzi z materiału źródłowego.
- [`genesis ask --hybrid`](ask.md#pytanie-z-planem-i-grafem) rozpoczyna od planu AI. Z dokumentów wybiera zweryfikowane bloki, dołączając trafienia z aktualnego grafu, gdy jest dostępny.

- `genesis graph` wymaga aktualnego grafu i zgodności z zapisanym stanem Git. Do sprawdzenia bezpośrednich relacji bez Neo4j użyj `genesis relations <uuid>`.

## Włączenie i cykl życia

Pełny `genesis process` w instalacji z konfiguracją Neo4j publikuje graf po zatwierdzeniu wszystkich źródeł i ukończeniu projekcji. Publikacja korzysta z już zapisanych danych. Pomiń ją w pojedynczym przebiegu przez `process --no-graph`. Przy braku konfiguracji podstawowa analiza pozostaje lokalna. Plan, import źródła i etapy `--until` zachowują poprzednią generację.

W Grantozie pełna analiza uruchamia `process --no-graph`, potwierdza zatwierdzone wydania i odświeża `project sqlite`. Ostatnim poleceniem jest `project indexes --after-analysis --expect-sources <sha256>`. [Skrót paczki](markdown.md#kontrola-wydania) wiąże publikację z potwierdzonymi źródłami. To polecenie sprawdza też, czy plan jest ukończony, a dane grafu zapisane w Git. Można je ponowić bez wywoływania AI. Zwykłe `project indexes` pozostaje narzędziem ręcznej publikacji, także na wcześniejszym etapie.

| Polecenie | Wynik |
| --- | --- |
| `genesis list --workspaces --all` | `SQLITE` wskazuje obecność lokalnej bazy. `GRAPH` podaje liczbę węzłów przypisanej generacji. Kreska oznacza brak publikacji. |
| `genesis project indexes --status` | `disabled` oznacza brak publikacji, `current` zgodność z bieżącym stanem, `stale` potrzebę odświeżenia, `offline` niedostępność Neo4j, `deferred` oczekującą aktualizację. |
| `genesis project indexes --rebuild` | Buduje nowy graf od początku. |
| `genesis project indexes --disable` | Odłącza generację i usuwa zlecenie synchronizacji. Trwale wyłącza automatyczną publikację w tej kopii. Ręczna publikacja przez `genesis project indexes` włącza ją ponownie. SQLite i dane w Neo4j pozostają na dysku. |
| `genesis gc` | Pokazuje [reguły ochrony i generacje do sprzątania](workspaces.md#sprzątanie). Tylko `--apply` usuwa kwalifikujące się generacje. |

## Przerwa w działaniu usług

`genesis services stop` zatrzymuje kontener z zachowaniem danych. `genesis services start` i `restart` po uruchomieniu ponawiają oczekujące aktualizacje. `genesis services sync` sprawdza kolejkę bez uruchamiania kontenera. Brak Neo4j można zdiagnozować przez `genesis doctor` i `genesis services logs neo4j --tail 40`.

Jeżeli Neo4j jest wyłączony, ostatni krok zapisuje lokalne zlecenie z identyfikatorem zatwierdzonego zestawu danych. Zmiana źródeł albo wiedzy blokuje ponowienie starego zlecenia. Wznów pełny przebieg dla nowych danych. Pytania hybrydowe w tym czasie korzystają z SQLite i Markdown.

## Podgląd budowy indeksów

W drugim terminalu uruchom `genesis status --watch`. Podgląd pokazuje przygotowanie grafu, liczniki węzłów i relacji, walidację i publikację. W `project indexes --status --json` pole `phase` odróżnia materiał źródłowy (`source`), propozycje (`draft`) i wiedzę zatwierdzoną (`accepted`). Stan `current` opisuje zgodność z danym etapem.

### Przyrostowe aktualizacje Neo4j

[Warstwa projekcji](../projection/indexes/runtime.go) buduje osobną generację i sprawdza liczby węzłów oraz krawędzi. Przed przełączeniem ponownie weryfikuje stan plików i poprzednią generację. Równoległa zmiana przerywa publikację.

Po pierwszej publikacji Genesis porównuje sygnatury właściwości węzłów i list wychodzących relacji wraz z dowodami. Przy przejściu między dwiema zatwierdzonymi wersjami Neo4j może skopiować bez zmian zachowane elementy wewnątrz serwera. Kolejne publikacje mogą wykorzystać wycofaną generację i zastosować różnice. Usunięte elementy znikają z nowej wersji. Przełączenie następuje po walidacji. Inna kopia projektu zachowuje swoją generację.

`reused_nodes` i `reused_edges` oznaczają elementy zachowane albo skopiowane po stronie Neo4j. Obliczenie sygnatur i walidacja nadal obejmują cały zestaw. `--rebuild` wymusza pełny zapis.

## Wyszukiwanie i diagnostyka

Aby sprawdzić relacje w Browserze, pobierz `index.workspace_id` i `index.generation` z `genesis project indexes --status --json`. Ustaw je jako parametry `$space` i `$gen`. Węzły należą do fizycznej kopii wskazanej przez `GenesisSlot`.

```cypher
MATCH (m:GenesisSlot {space:$space,generation:$gen})
MATCH (a:Genesis {space:$space,generation:m.slot,kind:'artifact'})-[r:LINK]->(b:Genesis)
WHERE r.kind = 'relation' AND NOT a.draft AND NOT b.draft
RETURN a.label, r.predicate, b.label, r.evidence LIMIT 20
```

### Jak porównywać czas aktualizacji

Porównuj te same dokumenty i ten sam stan wiedzy. Zmierz osobno start usługi, pierwszą publikację, zapis po zmianie oraz sprawdzenie bez zmian. Porównaj liczbę węzłów, relacje, sąsiadów wybranych kart i treść dowodów. [Walidacja](validation.md) pozwala porównać przebieg przyrostowy z pełną odbudową.

Po przygotowaniu Neo4j testy integracyjne można uruchomić przez `GENESIS_TEST_INDEXES=1 go test -count=1 -run 'TestLocalIndexesWorkflow|TestIncrementalNeo4j|TestFinalGraphDocumentUpdates' ./analysis ./projection/indexes`. Używają tymczasowych danych i kontrolowanych odpowiedzi modelu.

## Koszt i pokrycie Cross-check

[Kiedy uruchomić audyt](crosscheck-cost.md) wyjaśnia wybór trybu i interpretację kosztu.

`genesis knowledge crosscheck --mode adaptive --plan` oblicza liczbę wybranych partii i par artefakt–blok lokalnie. Zarówno plan, jak i audyt korzystają z bieżących plików.

- `strict` przegląda wszystkie bloki wszystkich opracowanych dokumentów, domyślnie grupami po 12 artefaktów. `--adaptive-batching` pozwala na większe okna i dzielenie trudnych partii bez zmniejszania zakresu.
- `adaptive` grupuje domyślnie do 80 artefaktów. Korzysta z nazw, aliasów, wcześniejszych cytatów i relacji. Genesis odczytuje wybrane bloki z bieżących wydań dokumentów.
- Oba tryby obsługują `--group-size 1..100`. Zakres kontroli selektywnej znajduje się w `plan.selected_windows` [raportu](GenesisSchemas/crosscheck/README.md). Kontrola selektywna może pominąć pośrednie odwołania. Raport `adaptive` nigdy nie zaspokaja żądania `strict`. Pełny aktualny raport może zastąpić selektywny.
- Przy jawnie zleconym audycie w `process` etap `knowledge.verify` poddaje nowe wzmianki, twierdzenia i relacje z otwartych propozycji osobnej recenzji AI. Tylko akceptacja z wysoką pewnością może trafić do korekty. Niejednoznaczności i konflikty pozostają w raporcie. [Historia decyzji](GenesisSchemas/crosscheck-review/README.md) pozwala odtworzyć zmianę.

Do oszacowania kosztu użyj [porównania planów audytu](crosscheck-cost.md#jak-oszacować-koszt-dla-własnych-dokumentów). Jakość wyszukiwania sprawdź osobno. Wybierz pytania o dokładną nazwę, alias i opis bez użycia nazwy. Dla każdego ustal oczekiwany dokument i blok. Sprawdź ich pozycję w `retrieve --json` oraz treść cytatu po otwarciu źródła. Zachowaj identyczny limit wyników i stan wiedzy przy porównywaniu różnych konfiguracji.
