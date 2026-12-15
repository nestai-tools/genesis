# Historia zmian

## 2026-12-15 · Pytania do kilku dokumentów

- [`genesis ask`](docs/ask.md) oraz akcja `ask` i skill `genesis-ask` obsługują planowanie wyszukiwania i syntezę odpowiedzi przez AI. Genesis sprawdza adresy i treść cytatów w aktualnych źródłach.
- Podział tekstu preformatowanego wykrywa przerwy między utworami. Dotychczasowe mapy bloków zachowują numerację. `knowledge revise` umożliwia też korektę opisu proponowanego artefaktu.
- [Test trzech książek](docs/demo1-queries.md) obejmuje kontrolę między dokumentami, automatyczny przegląd tożsamości i porównanie wierszy ze śpiewnikiem.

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

## 2026-12-15 · Artefakty i kontrola wsteczna

- `genesis-knowledge` pozwala rozdzielać sekcje między agentów. Podgląd kart i stan zatwierdzenia można znaleźć w `knowledge/index.md`.
- `genesis-crosscheck` obejmuje wszystkie artefakty i opracowane dokumenty. Genesis wyszukuje nazwy równolegle, weryfikuje pokrycie zadań i sprawdza cytaty recenzentów.
- Dodano `knowledge review`, `knowledge crosscheck`, `knowledge revise` i `knowledge accept` oraz odpowiadające im akcje Go. [Instrukcja](docs/knowledge.md) opisuje osobne kroki korekty i zatwierdzania.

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
