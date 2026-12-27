# Tożsamość projektu i kopie lokalne

Po skopiowaniu lub przeniesieniu katalogu otwórz go w terminalu i wykonaj

```bash
genesis init
genesis list --workspaces --all
```

Genesis zarejestruje nową lokalizację i odświeży zainstalowane skille. Nie musisz ponownie analizować książek. Jeżeli chcesz tylko zarejestrować katalog, użyj `genesis workspace register .`.

## Co się stanie z kopią

| Zdarzenie | Skutek |
|---|---|
| Ponowne `init` w tej samej lokalizacji | UUID projektu i instancji pozostają te same. |
| Przeniesienie katalogu na tym samym systemie plików | Jeżeli stara lokalizacja zniknęła, a lokalny identyfikator i numer katalogu się zgadzają, Genesis aktualizuje ścieżkę dotychczasowego aliasu. |
| Kopia całego folderu przy istniejącym oryginale | Projekt zachowuje UUID. Kopia dostaje własny lokalny identyfikator. Przy kolizji domyślnej nazwy w obrębie projektu powstaje np. `projekt-copy`, następnie `projekt-copy-2`. |
| `git clone` lub oddzielny worktree | Nowy katalog dostaje własną lokalną instancję. Przy pierwszej rejestracji Genesis może podłączyć indeks istniejącej kopii, jeśli oba drzewa wejściowe Git są czyste i identyczne. |
| Nowy dokument w jednej kopii | Nową generację grafu i wyszukiwania dostaje tylko ta kopia. Pozostałe zachowują swoje wersje. |
| `genesis workspace unregister projekt-copy` | Alias znika z listy. Zapis lokalnej instancji pozostaje w rejestrze bez aliasu, aby chronić jej aktywną generację i umożliwić ponowną rejestrację. |

Jeżeli pod dotychczasową ścieżką znajduje się zupełnie inny projekt, sprawdź wpis przez `genesis list --workspaces --all`. Po potwierdzeniu zamiany wyrejestruj stary alias poleceniem `genesis workspace unregister <alias>` i wykonaj `genesis init` w nowym projekcie. Stary wpis pozostaje chroniony przez okres przewidziany dla brakującego folderu.

Współdzielenie grafu działa w obrębie lokalnej instalacji korzystającej z tego samego rejestru i Neo4j. Zarejestruj kopię przed dalszą pracą w oryginale. Genesis może chronić tylko kopie, o których wie. Na innym komputerze lokalną bazę Markdown odtworzysz przez `genesis project sqlite`. Opcjonalny graf opublikujesz przez `genesis project indexes`.

Przy kopiowaniu między dyskami i usunięciu oryginału lokalny identyfikator może być ten sam, choć katalog ma już inny numer. Genesis zgłosi niejednoznaczność. Wybierz wtedy **jedną** z poniższych operacji.

| Intencja | Polecenie w nowym katalogu |
|---|---|
| To przeniesienie. Zachowaj alias zaginionej instancji. | `genesis workspace register . --move` |
| To osobna kopia. Zachowaj wpis oryginału. | `genesis workspace register . --copy --name projekt-kopia` |

`--move` wymaga niedostępności poprzedniej ścieżki i jednoznacznego dopasowania projektu. W razie potrzeby wskaż dotychczasowy alias opcją `--name`. Podłączony katalog z innym UUID w miejscu dotychczasowego wpisu powoduje `CONFLICT`. Sprawdź ścieżkę i zawartość `genesis.init.json` przed jakąkolwiek zmianą.

## Połączenia workspace

[Kiedy połączyć dwa workspace](korzystanie-z-wiedzy.md#kiedy-połączyć-dwa-workspace) wyjaśnia, jak odróżnić wspólne źródło przepisów od danych konkretnego projektu.

Jeśli kilka naborów korzysta z tych samych przepisów, można je przeanalizować raz w zarejestrowanym workspace `prawo`. Wskaż jawnie, który nabór może odczytywać zatwierdzoną wiedzę.

```bash
genesis workspace link prawo --workspace nabor
genesis workspace links --workspace nabor --json
genesis search "pomoc publiczna" --workspace nabor --with-links --json
genesis ask "Jakie warunki obowiązują w tym naborze?" --workspace nabor --with-links --prepare
genesis workspace unlink prawo --workspace nabor
```

- `link` zapisuje w lokalnym rejestrze alias, UUID projektu i identyfikator wybranej kopii. Połączenie biegnie w jedną stronę. Kopia katalogu, zmiana właściciela aliasu i kolejna zależność po stronie `prawo` nie nadają dodatkowego dostępu. Przy niedostępnym celu odczyt zwraca błąd. `links` i `unlink` działają także wtedy.
- Domyślny zakres pozostaje lokalny. `--with-links` działa w CLI przy `search` i `ask`. W Go użyj `genesis.WorkspaceLinks`, `analysis.SearchLinked` i `analysis.AskOptions{WithLinks:true}`. Lokalny serwer HTTP nie dziedziczy połączeń z rejestru. Zależności nie udostępniają prywatnych instancji.
- `search` przeplata wyniki projektów. Zwraca alias, UUID workspace, dokument, rewizję i ścieżkę źródła. `ask` wyszukuje fragmenty w plikach, rozdziela wspólny budżet między projekty i sprawdza cytaty we właściwym katalogu. Zmiana zakresu lub stanu wiedzy unieważnia zadanie. Usunięcie `--prepare` pozwoli dostawcy AI otrzymać wybrany kontekst z podłączonych projektów.
- Połączenie nie kopiuje dokumentów i nie scala grafów. Każdy projekt zachowuje własne analizy. Nazwy plików i identyfikatory dokumentów mogą się powtarzać.

## Co identyfikuje projekt

- `genesis.init.json` zawiera `workspace.id`, trwały UUID projektu wersjonowany w Git. `workspace.name` to nazwa w projekcie. Lokalny alias wybierany przez `--name` może być inny.
- `.genesis/instance.gfb` zawiera UUID projektu i lokalnej instancji. Plik jest wyłączony z Git. Gdy system skopiuje też ten plik, Genesis sprawdza poprzednią ścieżkę przy rejestracji.
- `${XDG_DATA_HOME:-~/.local/share}/genesis/workspaces.gfb` przechowuje rejestr wersji 2. Pole `index_space` wskazuje klucz używany w Neo4j. Nowy projekt otrzymuje go od pierwszej instancji w danym rejestrze. Klucz zachowuje wartość także po odłączeniu tej instancji. Każda instancja może wskazywać inną generację w tej samej przestrzeni. Przy wyszukiwaniu obowiązują oba klucze.
- `.genesis/indexes.gfb` wskazuje opublikowaną generację. Ze względu na zgodność ze starszymi instalacjami pole `workspace_id` **w tym pliku oraz w wyniku `project indexes --status`** oznacza techniczny klucz bazy. Pole `workspace_id` w `list --workspaces --json` i `status --json` oznacza UUID projektu. Identyfikatory służą do wyboru danych. Dostęp do całej bazy mają użytkownicy znający jej dane logowania.

### Migracja

Uruchom `genesis init <directory>` jeszcze w dotychczasowej lokalizacji. Program nada UUID, przeniesie rejestr wersji 1 i zachowa istniejący klucz SHA-256, jeśli pasuje do wcześniejszej ścieżki oraz zapisanego indeksu. Zachowuje obce pola konfiguracji. W trybie automatycznym zapisuje zmianę czystej konfiguracji w lokalnym Git. Przy własnych zmianach konfiguracji lub w trybie ręcznym sprawdź różnice i zapisz plik samodzielnie. Migracja nie wymaga wywołania AI. Jeżeli poprzedni proces nadal używa starszego programu, zarządzanie współdzielonymi generacjami zacznie dla niego działać po ponownym uruchomieniu.

## Diagnostyka

`genesis list --workspaces --all --json` podaje aliasy, ścieżki, identyfikatory, czas ostatniej obserwacji, generację, liczbę węzłów i wpisów wyszukiwania. Pole `sqlite` sygnalizuje obecność pliku lokalnej bazy. Stan `LOCAL` oznacza taki plik bez podłączonej generacji zewnętrznej. Zweryfikuj skład dokumentów i liczby bloków przez `genesis project sqlite --status --workspace projekt --flatbuffers`. Stan `READY` oznacza zgodność wskaźnika generacji zewnętrznej z drzewami Git, `PROCESSING` aktywny proces, `STALE` zmienione wejścia, `UNINDEXED` brak podłączonego indeksu, `MISSING` brak katalogu lub konfiguracji, a `CONFLICT` niespójną tożsamość lub nieczytelne dane. Test usług zewnętrznych wykonuje `genesis project indexes --status --workspace projekt --json`.

## Sprzątanie

`genesis gc` oraz `genesis gc --json` sprawdzają generacje Neo4j i odnotowują czas pierwszej obserwacji w rejestrze. Raport nie usuwa danych. `genesis gc --apply` ponownie sprawdza stan przed usunięciem kwalifikujących się generacji. Operacja wymaga dostępu do Neo4j. Lokalne pliki, historia Git i baza SQLite pozostają w projekcie.

| Dane | Zasada |
|---|---|
| Wersja zastąpiona przez nową publikację | Sprzątana przy publikacji po sprawdzeniu innych zarejestrowanych i odłączonych kopii. |
| Pozostała generacja bez odwołań w znanej przestrzeni | Po 24 godzinach od pierwszego wykrycia przez `gc`. |
| Niedostępny katalog | Co najmniej 30 dni od zaobserwowania braku. Powrót katalogu chroni jego aktywną generację. |
| `ORPHANED`, brak powiązania z lokalnym rejestrem | Wyłącznie raport. Inna instalacja może nadal korzystać z tych danych. |
| Konflikt tożsamości, aktywny przebieg lub zapis | Ochrona przed usunięciem. |

Sprzątanie obejmuje wyłącznie projekcje. Pliki źródłowe, Markdown, historia Git i pamięć odpowiedzi AI pozostają na dysku.

[Kod rejestru](../internal/workspace/registry.go) · [Identyfikatory](../internal/workspace/identity.go) · [Ochrona generacji](../internal/workspace/inventory.go) · [Zasady GC](../internal/workspace/gc.go) · [Operacje bazodanowe](../projection/indexes/gc.go)
