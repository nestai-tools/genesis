# Stan i przetwarzanie workspace

Po `genesis add` sprawdź stan i koszt następnego przebiegu.

```bash
genesis status --workspace library
genesis plan --workspace library --json
genesis process --workspace library --dry-run
```

Te polecenia działają lokalnie. Sprawdzają źródła, mapy sekcji, sumy plików Markdown, propozycje, zatwierdzenia, raporty i stan projekcji. W katalogu workspace można pominąć `--workspace`.

## A · Stan

`status` podaje rewizję źródła, liczbę sekcji, obecność Markdown i ostatnią rewizję z zaakceptowaną wiedzą. Przykładowo `SOURCE r3` i `KNOWLEDGE r1` oznaczają, że wiedza pochodzi z pierwszego wydania. Liczby w `counts` obejmują całą historię katalogu. `active_evidence` obejmuje wyłącznie dowody zgodne z aktualnym wydaniem zatwierdzonego źródła.

- `empty` oznacza pusty workspace, `ready` oznacza brak zaplanowanych operacji.
- `pending` wskazuje następny krok w `next`. `stale_changes` zawiera starsze propozycje, które nie zostaną zatwierdzone automatycznie.
- `partial` oznacza zakończenie dostępnych kroków z pominięciem źródeł bez tekstu. Dokumenty `no_text` zachowują obrazy. Dodaj wydanie z warstwą tekstową, aby je przeanalizować.
- `crosscheck_mode` opisuje plan. Domyślne `off` pomija Cross-check i weryfikację jego uwag. `findings` oraz `crosscheck` opisują pasujący zapisany raport. Wstrzymany audyt w `progress` dotyczy ostatniego uruchomienia. Kolejny krok wskazuje `next`.
- `reconcile_enabled` pokazuje, czy plan obejmuje pełne porównanie źródeł. Zawsze jest wyłączone w domyślnym planie pokazywanym przez `status`. Pole `reconcile` wskazuje aktualny, zapisany raport, jeśli istnieje. Brak raportu oznacza, że licznik `conflicts` nie pozwala ocenić zgodności źródeł.

### Podgląd w terminalu

```bash
genesis status --workspace library --watch
genesis status --workspace library --watch --ai --provider codex
genesis status --workspace library --watch --json
genesis status --workspace library --watch --a2ui
```

Uruchom podgląd w drugim terminalu. Interaktywny ekran korzysta z Bubble Tea i Lip Gloss. Podgląd sprawdza postęp co sekundę. Odświeża inwentarz dokumentów po zmianie etapu, zakończeniu zadania i co 30 sekund. Panel aktywności zbiera zmiany od otwarcia podglądu. Samo `status` daje pojedynczy odczyt.

Gdy workspace jest gotowy i kolejka jest pusta, pulpit pokazuje `READY`. Wiersz `Last run` podaje etap i wynik ostatniego zakończonego lub zatrzymanego przebiegu. Klawisz `b` otwiera jego mapę partii. Ponowne naciśnięcie `b` przywraca pulpit. Aktywny proces, blokada, błąd lub brak aktualizacji (`STALE`) pozostają widoczne w głównym panelu nawet przy pustej kolejce.

| Klawisz | Działanie |
| --- | --- |
| `↑` i `↓` lub `k` i `j` | Wybór dokumentu, kiedy panel dokumentów jest widoczny |
| `Enter` | Pokazanie lub ukrycie szczegółów dokumentu i tagów |
| `b` | Przełączenie między pulpitem a mapą partii 1:1 z listą aktywnych wywołań |
| `PgUp`, `PgDn`, `Home` i `End` | Przewijanie ekranu |
| `a` | Jedno zapytanie do AI o układ paneli |
| `l` | Anulowanie zapytania o układ i powrót do widoku lokalnego |
| `q`, `Esc` lub `Ctrl+C` | Zamknięcie podglądu. Analiza działa dalej |

Domyślny układ działa lokalnie. `--ai` zleca kompozycję raz przy otwarciu widoku. Dostawcę określa konfiguracja workspace lub `--provider codex` albo `--provider claude`. Model dostaje zbiorcze liczniki, etap z ustalonej listy oraz wymiary ekranu. Nazwy workspace, nazwy dokumentów, tagi i treść źródeł zostają lokalnie. Odświeżanie liczników nie uruchamia kolejnych zapytań. Przy błędzie dostawcy, niepoprawnym układzie lub braku odpowiedzi w ciągu minuty widok zachowuje dotychczasowe panele.

#### Liczniki wiedzy

W `genesis status` i `status --watch` tabela `KNOWLEDGE` porównuje liczbę artefaktów, wzmianek, twierdzeń, relacji i dowodów. Na wąskim ekranie te same dane są ułożone w dwóch kolumnach. W szczegółach dokumentu pod `Enter` można sprawdzić jego własne wyniki ekstrakcji.

- **EXTRACTED** obejmuje zweryfikowane propozycje dla bieżących wydań, przed scaleniem tożsamości. Dwie partie mogą niezależnie zaproponować tę samą osobę. Ponowne użycie istniejącego UUID nie tworzy kolejnego artefaktu. Dowody o takim samym adresie i treści są liczone raz.
- **APPROVED** pokazuje liczby w zatwierdzonym grafie workspace, łącznie z historią. Po publikacji `PUBLISHED` podaje liczbę unikalnych identyfikatorów artefaktów. Jeśli część dowodów dotyczy starszych wydań, `CURRENT` wskazuje liczbę aktualnych.
- **CROSS-CHECK** zalicza grupę artefaktów po sprawdzeniu wszystkich części wszystkich dokumentów. Pokazuje liczbę uwag, konfliktów, niejednoznaczności i nowych proponowanych relacji. Ta sama trójka identyfikatora źródła, predykatu i identyfikatora celu jest liczona tylko raz. Relacje już obecne w grafie lub badanych propozycjach są pomijane w liczniku nowych relacji.
- **REVIEW** dotyczy aktualnego dokumentu. Kandydat to nowy artefakt z przynajmniej jednym możliwym dopasowaniem. Panel zlicza rozpatrzonych kandydatów, decyzje o scaleniu i decyzje o średniej lub niskiej pewności. Ponowna ocena aktualizuje poprzednią decyzję. Liczby zatwierdzone zmieniają się dopiero po publikacji.
- **MERGE CHECKS** pokazuje dodatkowe oceny tożsamości w `knowledge.review`. Przykładowo AI zaproponowało scalenie B z A, a następnie C z B. Po pierwszym scaleniu B przestaje być samodzielnym celem. Genesis pyta o C jeszcze raz, z listą dostępnych celów. Podobnie sprawdza scalenia, które połączyłyby oba końce jednej relacji. W trybie `process --adaptive-batching --workers 8` Genesis może równolegle sprawdzać do ośmiu niezależnych decyzji. Zależne oceny czekają na wynik wcześniejszego scalenia. Kontrola tożsamości działa niezależnie od `knowledge.reconcile`.

Mapa zachowuje liczbę partii z pierwszego przeglądu. Wiersz `RECHECKS` pokazuje osobny wskaźnik dla każdego pracownika. Pod klawiszem `b` widać numer oceny i czas wywołania. `queued` liczy gotowe zadania czekające na pracownika, `waiting on dependencies` liczy kandydatów czekających na wcześniejsze decyzje. Niektórzy z nich zostaną rozstrzygnięci lokalnie. `rechecked` liczy ukończone dodatkowe oceny, a `retries` ponowienia po błędzie walidacji lub przekroczeniu czasu.

W pierwszym przeglądzie `First pass ETA` dotyczy tylko zaplanowanych partii. Podczas kontroli scaleń procent pokazuje udział rozstrzygniętych tożsamości, wraz z decyzjami lokalnymi. Łączna liczba wywołań modelu zależy od kolejnych odpowiedzi, dlatego na tym etapie prognoza czasu jest ukryta.

Podczas `knowledge.review` podgląd `--watch` odczytuje na bieżąco plik postępu. Po pierwszym odczycie pełny stan opublikowanych dokumentów odświeża przy zmianie dokumentu, etapu, stanu procesu lub po publikacji. Ręczne zmiany innych plików w tym czasie można sprawdzić w osobnym `genesis status`.

`DECISIONS` podaje wyniki samych dodatkowych ocen. `confirmed` oznacza scalenie z obiektem, do którego prowadził pierwotny łańcuch, `kept separate` pozostawienie osobnego obiektu, a `redirected` inny dopuszczalny cel.

W `progress.tasks[]` pola `total_batches` i `validated_batches` obejmują wszystkie dotychczas zlecone i sprawdzone partie. `review.rechecks` podaje liczbę dodatkowo zleconych ocen, włącznie z aktywną. `review.resolved` liczy rozstrzygnięte tożsamości. Pola `review.recheck_workers` i `review.waiting_on_dependencies` zawierają limit pracowników oraz liczbę kandydatów oczekujących na decyzje. `review.confirmed`, `review.kept_separate` i `review.redirected` zliczają wyniki. Zerowe wartości opcjonalne są pomijane. Starsze procesy mogą nie przekazywać tych liczników. Nowy podgląd rozpoznaje ich dodatkowe oceny i oddziela je od ponowień bez modyfikowania pliku procesu.

Każda poprawna odpowiedź aktualizuje liczniki, także po podziale tabeli na części. Kafelek partii zmienia się na ukończony po walidacji wszystkich części. Przy wznowieniu Genesis odtwarza liczniki z odpowiedzi pasujących do zadania. Zapisana propozycja zastępuje odpowiednie liczniki robocze dokumentu. Po zatwierdzeniu źródłem `EXTRACTED` pozostaje pierwotna propozycja dla bieżącego wydania.

**DISCOVERY** podaje liczbę grup, a po publikacji liczbę wniosków i przypadków niejednoznacznych. **AUTO REVIEW** pokazuje, ile propozycji sprawdzono i jak rozłożyły się decyzje. Te same liczniki działają przy samodzielnym uruchomieniu `genesis knowledge discover --provider codex --workers 4`.

W JSON odpowiadają temu pola `extracted`, `documents[].extracted`, `counts` i `active_evidence`. Szczegóły trwającego etapu są w `progress.tasks[].extracted`, `progress.tasks[].crosscheck` lub `progress.tasks[].review`. Komponent A2UI `Knowledge` korzysta z `/state`. Starszy proces, który jeszcze nie raportuje liczników, udostępnia tylko dane z zapisanych propozycji i zatwierdzonego grafu.

**TEMPORAL** pokazuje liczbę zdarzeń, powiązań i sprawdzonych propozycji. **RECONCILE** liczy porównania, konflikty i niejednoznaczności. Po publikacji podsumowania są dostępne w **CHRONOLOGY** i **SOURCES**. Odnośniki do raportów zawiera `genesis status --json`.

#### Mapa partii

![Dwie siatki partii demo2 z podświetleniem aktywnych zadań](images/demo2-batch-map.gif)

Prostokąty odpowiadają partiom w kolejności tekstu. Kilka wywołań może skończyć się w innej kolejności. Skala `1:3` oznacza, że jeden prostokąt obejmuje do trzech partii. Klawisz `b` otwiera mapę z osobnym prostokątem dla każdej partii i numerem pierwszej partii przy każdym wierszu. `W03` oznacza trzecie miejsce w puli, `#17` to numer partii w danym dokumencie. Obok widać czas bieżącego wywołania. Ponowne `b` przywraca pulpit.

Kafelki są rozdzielone odstępami na tle terminala. Aktywne zadania pulsują co pół sekundy, zachowując położenie i rozmiar. Legenda pozostaje nieruchoma. Gdy dwa dokumenty mają dużo partii, na ekranie o szerokości co najmniej 80 kolumn w zwykłym układzie pojawiają się dwie siatki w tej samej skali. Nad każdą widać licznik i procent wykonanej pracy. W szczegółach `Home` przewija do początku mapy, a `End` do listy aktywnych wywołań.

| Stan | Kolor | Bez kolorów | Kod w `progress.tasks[].batches` |
| --- | --- | --- | --- |
| Czeka w kolejce | szary | `▁▁` | `q` |
| W pracy | złoty | `▇▇` | `r` |
| Po walidacji | miętowy | `▅▅` | `d` |
| Odtworzona z pamięci | lawendowy | `▃▃` | `c` |
| Ponawiana lub dzielona | pomarańczowy | `↻` | `!` |
| Zablokowana po dwóch próbach | różowy | `!!` | `b` |
| Błąd | czerwony | `××` | `x` |

W widoku zbiorczym pierwszeństwo mają błąd, blokada, ponawianie i aktywna praca. Jasnoniebieski kafelek oznacza częściowo ukończoną grupę. Starszy monitor dostarcza tylko sumy. Wtedy mapa ilustruje proporcje, a widok szczegółowy oznacza je jako `aggregate`. Praca w kolejce i aktywne wywołania są widoczne w nowym procesie. `active` zawiera numery miejsc w puli, numery partii i czasy rozpoczęcia. Liczniki `retries` i `splits` dotyczą danego uruchomienia.

Przy podziale tabeli `status` i lista `LIVE` w widoku `b` pokazują zakres wierszy. Na przykład `#24 · block 113 rows 25–48/338` oznacza drugą część tabeli w bloku 113. Prostokąt odpowiada całej partii 24. W JSON obiekt aktywnego wywołania zawiera wtedy `block`, `first_row`, `last_row` i `total_rows`.

Wiersz `BLOCKED` pokazuje numer partii, przyczynę, liczbę prób i dostępny adres źródła. Widok `b` wyświetla wszystkie blokady. Przy blokadzie prognoza końca etapu znika, bo jego dokończenie wymaga wznowienia.

#### Licznik czasu i ETA

`Stage` pokazuje czas od początku etapu, a `Run` czas całego uruchomienia, jeśli Genesis zna jego początek. Przy starszym monitorze Genesis odczytuje początek etapu z `run.log`. Jeśli go brakuje, `Watching` mierzy czas od otwarcia podglądu. Liczniki odświeżają się co sekundę także w układzie kompaktowym.

`Left` odlicza przewidywany czas do końca bieżącego etapu. `Stage ETA` pokazuje lokalną godzinę zakończenia i datę, gdy prognoza wypada innego dnia. Genesis oblicza średnie tempo ze wszystkich równoległych zadań etapu. Uwzględnia wyłącznie nowe, zwalidowane partie. Po co najmniej trzech takich partiach i przy znanej liczbie wszystkich partii wyznacza ETA. Każda nowa partia aktualizuje szacunek. Po zmianie etapu pomiar zaczyna się od nowa.

#### A2UI i strumienie

Ekran obsługuje podzbiór [A2UI 1.0](https://a2ui.org/specification/v1.0-a2ui/) z [katalogiem Genesis](../internal/watchui/catalog.json) o identyfikatorze `urn:genesis:watch:1`. `createSurface` tworzy ekran `genesis-watch` z komponentem `Dashboard` o identyfikatorze `root`. Genesis podaje model danych oraz panele postępu, dokumentów, wiedzy roboczej i zatwierdzonej, kolejki i aktywności. AI może zastąpić `root` przez [`updateComponents`](../internal/watchui/layout.schema.json), wybierając panele, kolejność, gęstość i wyróżnioną metrykę przez `@path`. Postęp zawsze pozostaje pierwszy. Genesis aktualizuje dane przez `updateDataModel`. Klawiaturę obsługuje lokalny renderer. Katalog nie udostępnia modelowi funkcji, poleceń powłoki ani zapisu dokumentów.

- `--watch` w potoku lub przy `TERM=dumb` wypisuje tekst. `--watch --json` wypisuje zwykłe migawki stanu workspace w JSON Lines. Pierwszy odczyt pojawia się od razu, kolejne po zmianach.
- `--watch --a2ui` wypisuje komunikaty protokołu w JSON Lines. Po `Ctrl+C` zamyka widok przez `deleteSurface`. Z `--ai` generuje także układ dla rozmiaru referencyjnego 80 × 24. Ten tryb pozwala sprawdzić komunikaty bez otwierania TUI. Oba strumienie zawierają metadane workspace, w tym identyfikatory i tagi. Traktuj je jak lokalny wynik `status --json`.

`process` z dostawcą AI raportuje etapy i partie na `stderr`. W trybie `process --json` zwraca wyłącznie końcowy wynik na `stdout`. Oba warianty aktualizują lokalny plik `.genesis/progress.json` poza historią Git. Zapis zawiera liczniki, identyfikatory i czasy. Po 12 minutach bez aktualizacji podgląd oznacza trwający proces jako `stale`. Długa odpowiedź modelu może też spowodować ten stan. Starsze procesy z zewnętrznym monitorem mogą podawać tylko sumy w `.genesis/runs/*/progress.json`.

Procent dotyczy bieżącego etapu. `validated_batches` obejmuje poprawne partie, w tym `reused_batches` odtworzone z pamięci podręcznej. `draft_sections` to robocze sekcje dokumentu. Kolumna `SECTIONS` pokazuje sekcje po opublikowaniu całej struktury. Plan może mieć stan `pending`, gdy `progress.phase` ma już wartość `running`.

Host Go może przekazać kontekst z `analysis.WithProgress(ctx, callback)` do akcji `process`. Callback otrzymuje kolejne stany także przy równoległej pracy. Powinien szybko przekazać wynik dalej. Odczyt stanu nie wywołuje modelu.

## B · Plan

`plan` i `process --dry-run` zwracają ten sam wynik. `steps` podaje kolejność, identyfikatory dokumentów, numery wydań i znane identyfikatory propozycji. `candidate_artifacts` zawiera UUID wytypowane według nazw, aliasów, wcześniejszych wzmianek i propozycji. Kandydaci pomagają ocenić zakres wpływu. Decyzję o tożsamości podejmuje recenzent.

Domyślnie `plan` i `process` pomijają kontrolę krzyżową także przy aktywnych indeksach. Przy zleconym audycie `check_documents` i `artifact_document_pairs` określają zakres kontroli. Liczba par może wzrosnąć po otrzymaniu propozycji. `--group-size` ustawia liczbę artefaktów w grupie od 1 do 100, domyślnie 12 dla `strict` i 80 dla `adaptive`. Przy selekcji plan ogólny szacuje koszt pełnego skanu. Użyj `genesis knowledge crosscheck --mode adaptive --plan` dla porównania na aktualnych indeksach. `projections.changed` i `projections.removed` wskazują znane zmiany widoków. Zatwierdzenie odświeża widoki w tej samej transakcji, więc ostatni krok planu może być już wykonany.

`estimated_input_tokens` szacuje objętość danych wejściowych, przyjmując około czterech znaków na token. Obejmuje tekst w każdym przebiegu i grupie kontroli, znane propozycje oraz gotowe partie porównań. Tylko przy zleconym audycie wielu dokumentów zakłada przed pierwszą propozycją co najmniej jedną grupę kontroli. Pomija część instrukcji i metadanych, odpowiedzi, przyszłe artefakty i oszczędności z pamięci podręcznej. Nie służy do rozliczeń ani jako limit.

## C · Zmiana wiedzy

```bash
genesis knowledge delta book --workspace library
genesis diff book --knowledge --from 1 --to 3 --workspace library --json
```

Obie formy porównują zatwierdzone twierdzenia i relacje **dwóch wydań tego samego dokumentu**. Zwykłe `diff` porównuje tekst. Domyślna para to ostatnie wcześniejsze zatwierdzenie i bieżące zatwierdzone wydanie. Podaj `--to`, aby wybrać starsze wydanie. Jeśli pierwszą zatwierdzoną wersją jest r2, Delta zacznie działać dopiero przy kolejnym zatwierdzonym wydaniu. Bez poprzednika CLI zwraca `no_previous_revision` i pomija generowanie raportu oraz wywołania AI.

Genesis pomija identyczne fakty. Model dostaje tylko potencjalne pary usuniętych i dodanych faktów dla tego samego podmiotu i rodzaju informacji. Kompletne porównanie dokumentów udostępnia [opcjonalny Reconcile](#opcjonalny-reconcile). Ocenę pojedynczych par na podstawie odkryć agenta przewiduje [planowane enhance](TODO.md#porównanie-pojedynczych-twierdzeń-w-enhance).

[Raport zmian](GenesisSchemas/knowledge-delta/README.md) znajduje się w `knowledge/deltas/<sha>/index.md` i `report.json`. `knowledge/index.md` prowadzi do raportów. Powtórzenie przy identycznych danych zwraca zapisany wynik. Brak twierdzenia w analizie może wynikać z pominięcia przez model. Sprawdź dowody przed wyciągnięciem wniosku o zmianie treści.

## D · Automatyczny przebieg

### Tylko struktura i Markdown

```bash
genesis process --workspace library --until structure --dry-run
genesis process --workspace library --until structure --workers 8
genesis status --workspace library --watch
```

Pierwsze polecenie sprawdza lokalny plan. Taki sam zakres pokazuje `genesis plan --workspace library --until structure`. Drugie przekazuje partie dokumentów skonfigurowanemu dostawcy. Trzecie służy do obserwacji w osobnym terminalu.

`--until structure` obejmuje brakujące struktury i odtworzenie brakujących widoków Markdown. Uwzględnia bieżące wydania wszystkich dokumentów z tekstem. Do ośmiu dokumentów może być analizowanych równocześnie. Partie jednego dokumentu zachowują kolejność. Genesis zapisuje strukturę w `projection-inputs/enhanced-document/<id>/r<n>/structure.json`. Widoki Markdown znajdziesz w `documents/<id>/index.md` oraz `documents/<id>/sections/`. Sprawdź zapis poleceniem `genesis analyze <id> --workspace library --validate-only`.

Proces kończy się przed indeksowaniem, wykrywaniem schematu, ekstrakcją wiedzy i akceptacją propozycji. Wznowienie z tą samą flagą pomija opublikowane struktury i używa pasujących zapisanych partii. W trybie agenta zachowaj `--until structure` w `--prepare` oraz `--submit`. Wynik ograniczonego przebiegu może mieć status `complete`, gdy zwykłe `genesis status` wciąż pokazuje kolejne etapy projektu. Pełny przebieg można uruchomić osobno bez `--until`.

### Pełny przebieg

```bash
genesis process --workspace library --provider codex --workers 3
genesis process --workspace library --provider claude --workers 2 --json
```

Wybierz jeden wariant. Domyślnie Genesis korzysta z konfiguracji `ai` w `genesis.init.json`. W trybie dostawcy treść dokumentów, cytaty i dane o artefaktach trafiają do wybranego modelu przez jego CLI. `process` **automatycznie zatwierdza** bieżące propozycje, również przygotowane wcześniej. Jeżeli chcesz najpierw dokonać ręcznych korekt, skorzystaj z [osobnych etapów](knowledge.md).

Po włączeniu [projekcji lokalnych](indexes.md) `add` rejestruje w grafie import i odświeża jego metadane. Kolejne etapy dodają sekcje i karty do indeksu semantycznego. Identyczne wejście modelu korzysta z zapisanego wektora. Ostrzeżenie `index_warning` po imporcie oznacza, że trzeba odświeżyć indeksy przez `genesis project indexes`. Pliki są już zapisane.

1. Genesis odtwarza brakujący Markdown, analizuje brakujące struktury, waliduje zakresy bloków i przygotowuje propozycje wiedzy. Przy włączonym [profilu dziedzinowym](profiles.md) między strukturą i ekstrakcją plan może dodać `schema.discover` oraz `schema.review`. Nowe pola w szkicach mogą wywołać dodatkową ocenę. `schema.enrich` uzupełnia wybrane fragmenty starszych dokumentów.
2. Przy aktywnych [indeksach lokalnych](indexes.md) Genesis odświeża je po analizie struktury, po ekstrakcji oraz przy zmianie wiedzy. Domyślnie przechodzi od ekstrakcji do przeglądu tożsamości. [Opcjonalny audyt](#opcjonalny-cross-check) można zlecić przed tym przeglądem.
3. Auto review zatwierdza propozycje kolejnych dokumentów po kolei, aby następna propozycja widziała poprzednie decyzje. W obrębie dokumentu niezależne [kontrole scaleń](knowledge.md#równoległa-kontrola-scaleń) mogą działać równolegle. Polecenie `genesis knowledge review <sha>` pokazuje uzasadnienia i pozwala zastosować `--override`.
4. [Relation Discovery](GenesisSchemas/discovery/README.md) wykrywa wspólne artefakty w relacjach z różnych dokumentów. Po wyznaczeniu grup `knowledge.discover` pojawia się w planie. Osobny przebieg AI sprawdza każdą propozycję. Tylko zatwierdzone wnioski pojawiają się na kartach jako `inferred`. Bez grup Genesis pomija ten etap.
5. [Temporal](GenesisSchemas/temporal/README.md) analizuje bloki z zatwierdzonymi artefaktami, a następnie zleca osobną recenzję zdarzeń i powiązań. `genesis timeline --workspace library` pokazuje wynik.
6. Genesis porównuje wydania tylko dla dokumentów z wcześniejszą zatwierdzoną rewizją i weryfikuje aktualność projekcji. Pierwsze zatwierdzenie tworzy punkt odniesienia.

`--workers` ogranicza równoległość do 1–32 wywołań, domyślnie jednego. Równolegle mogą pracować analizy różnych dokumentów oraz niezależne partie kontroli i porównania. Po przerwaniu ponów komendę z tymi samymi ustawieniami. Genesis odtwarza plan z zapisanych wyników. Poprawne partie analizy, kontroli i porównania pozostają w lokalnym `.genesis/analysis/`. Błędne cytaty lub odpowiedzi zatrzymują dany etap. Przy kilku otwartych propozycjach tego samego wydania sprawdź je osobno przez `knowledge review`. Lokalne zmiany w generowanych plikach wymagają zachowania lub przywrócenia przed przebudową.

### Opcjonalny Reconcile

Zwykły `process` po Temporal przechodzi do porównania wydań i aktualizacji widoków. [Reconcile](GenesisSchemas/reconcile/README.md) porównuje twierdzenia, relacje i przyjęte zdarzenia o wspólnym podmiocie w różnych dokumentach. Dotyczy wszystkich takich par. Duża liczba zdarzeń dotyczących jednej osoby może oznaczać tysiące wywołań modelu.

| Cel | Polecenie |
| --- | --- |
| Oszacować koszt bez wywoływania AI | `genesis plan --workspace library --reconcile` |
| Włączyć pełne porównanie po Temporal | `genesis process --workspace library --reconcile` |
| Porównać obecną wiedzę bez wykonywania innych etapów | `genesis knowledge reconcile --workspace library` |

`--reconcile` działa niezależnie od `--crosscheck`. Plan jest przeliczany po każdym etapie. Nowe zdarzenia mogą utworzyć pary, których nie było w pierwszym podglądzie. Przy wznowieniu pełnego porównania powtórz `--reconcile`, również przy `--prepare` i `--submit`. Zwykły przebieg pomija przerwane porównanie. Aktualny raport pozostaje dostępny w widokach i `ask`. Po zmianie źródeł lub przyjętych zdarzeń nowy raport wymaga osobnego zlecenia.

### Opcjonalny Cross-check

Zwykły `process` ma ustawienie `--crosscheck off`. Włączenie indeksów, dodanie dokumentu, zapisanie raportu lub przerwanie wcześniejszego audytu nie zmienia tej wartości. Analiza tożsamości, Relation Discovery, Temporal, Reconcile i porównania wydań działają niezależnie od audytu.

| Cel | Polecenie |
| --- | --- |
| Podejrzeć plan z pełną kontrolą | `genesis plan --workspace library --crosscheck strict` |
| Włączyć pełną kontrolę w tym przebiegu | `genesis process --workspace library --crosscheck strict` |
| Dobrać fragmenty przez indeksy i przeprowadzić kontrolę | `genesis process --workspace library --crosscheck adaptive` |
| Utworzyć tylko raport bez zatwierdzania propozycji | `genesis knowledge crosscheck --workspace library --mode strict --auto` |

W `process` z audytem Genesis szuka zgodnego raportu dla co najmniej dwóch dokumentów z tekstem. Sprawdza wydania, mapy bloków, objęte UUID i otwarte propozycje. Jeżeli brakuje odpowiedniego raportu, wykonuje kontrolę. Przy aktywnych indeksach `knowledge.verify` może następnie sprawdzić uzupełnienia otwartych propozycji przed przeglądem tożsamości. Przy wznowieniu z audytem powtórz opcję `--crosscheck`.

Pasujący [raport](GenesisSchemas/crosscheck/README.md) może nadal dostarczać wskazówek do odkrywania relacji. Dowodami pozostają cytaty z dokumentów. [Pomiary dla demo1](crosscheck-cost.md) wyjaśniają decyzję o domyślnym pomijaniu audytu.

### Równoległe partie jednego dokumentu

```bash
genesis process --workspace library --provider codex --workers 8 \
  --batch-sections 4 --batch-bytes 16000 --adaptive-batching \
  --effort medium
```

Każda z opcji `--batch-sections`, `--batch-bytes` i `--adaptive-batching` włącza niezależne partie ekstrakcji wiedzy w trybie dostawcy. Domyślne wartości w tym trybie to 4 sąsiednie sekcje i 16 000 bajtów tekstu źródłowego. Zakresy opcji to odpowiednio 1–16 oraz 1–64 000. Jedna partia obejmuje najwyżej 128 bloków. Genesis zachowuje granice sekcji, gdy to możliwe. Pojedynczy większy blok trafia do osobnej partii. Tryb adaptacyjny może dalej dzielić tabelę wewnątrz bloku. Limit bajtów pomija instrukcje, metadane oraz odpowiedź modelu. Struktura nadal powstaje w kolejności tekstu.

`--workers` ogranicza sumę wywołań dla wszystkich dokumentów jednego procesu. Można zmienić ten limit przy wznowieniu. Zachowaj pozostałe ustawienia, aby wykorzystać pamięć podręczną. Genesis odtwarza ciąg wcześniejszych zwalidowanych partii sekwencyjnych, grupuje pozostały tekst i zapisuje każdą poprawną odpowiedź niezależnie. Dlatego liczba partii może zmaleć mimo identycznego zakresu źródeł. [Słownik cytatów](GenesisSchemas/knowledge-batch/README.md) ogranicza powtórzenia w odpowiedzi. Genesis scala wyniki w kolejności tekstu, sprawdza dowody i publikuje kompletną propozycję.

### Wznowienie Relation Discovery

```bash
genesis process --workspace demo2 --provider codex --workers 8 --adaptive-batching --discovery-fallback
genesis status --workspace demo2 --watch
```

Podgląd uruchom w drugim terminalu. Przy wznowieniu zachowaj ustawienia modelu podstawowego i ten sam sposób uruchomienia. `process` może korzystać ze wskazówek indeksów, więc osobna komenda `knowledge discover` może przygotować inne zadania. Genesis ponownie waliduje zapisane odpowiedzi. Jeżeli zgadzają się wejście, model, instrukcje i schemat, nie wysyła tych zadań do dostawcy.

Gdy model zwróci nieprawidłową propozycję, dostaje jedną próbę poprawki z informacją o błędzie. Kolejna porażka lub przekroczenie czasu uruchamia podział, jeśli jest możliwy. Genesis dzieli sąsiadów wspólnego artefaktu po stronie jednego dokumentu, zachowując po drugiej stronie komplet przesłanek. Grupa może zostać podzielona najwyżej dwukrotnie wzdłuż każdej gałęzi, do czterech części. Po scaleniu odpowiedzi i usunięciu duplikatów następuje niezależny przegląd. Recenzent otrzymuje propozycje z jednej grupy razem, aby móc porównać konkurencyjne wnioski.

Opcja `--discovery-fallback` w `process` i `knowledge discover` umożliwia dodatkową próbę [modelem z profilu `knowledge.verify`](models.md) u tego samego dostawcy. Domyślnie jest wyłączona. Dotyczy wyłącznie części bez dalszego podziału i recenzji, po dwóch nieudanych próbach. Może zwiększyć koszt. Oba modele dzielą limit workerów. Zmiana modelu przez `--model` dla całego procesu może ograniczyć wykorzystanie pamięci podręcznej.

W `status --watch` sprawdź liczbę ponowień, podziałów i wywołań modelu zapasowego. Przy blokadzie `blocked[].part` wskazuje gałąź podziału (np. `LR`), a `detail` wyjaśnia odrzucenie. Szczegóły prób dla danego zadania zapisują się w `.genesis/analysis/<ticket>.failures` z nazwą modelu i etapem, bez odrzuconych odpowiedzi i cytatów. Kody błędów obejmują m.in. nieznany identyfikator dowodu, użycie wspólnego artefaktu jako końca relacji i brak potwierdzenia po obu stronach.

### Wznowienie Temporal

Po dwóch błędach walidacji lub przekroczeniach czasu [Temporal](GenesisSchemas/temporal/README.md#automatyczna-naprawa-partii) dzieli partię automatycznie. Ekstrakcja dzieli tekst na granicach bloków. Recenzja zachowuje razem powiązane zdarzenia i ich dowody. Po naprawie `process` kontynuuje pracę w tym samym uruchomieniu. Mechanizm działa także bez `--adaptive-batching`.

Jeśli poprzedni proces zakończył się statusem `blocked`, powtórz tę samą komendę z tym samym modelem i ustawieniami indeksów. Zachowaj sposób uruchomienia, ponieważ `process` może dodawać kontekst z indeksów. Podgląd uruchom w drugim terminalu.

```bash
genesis process --workspace demo2 --provider codex --workers 8 --adaptive-batching
genesis status --workspace demo2 --watch
```

W podglądzie `splits` liczy nowe podziały. W przypadku blokady `blocked[].part` wskazuje gałąź podziału, a `blocked[].detail` zawiera przyczynę odrzucenia. Szczegóły prób znajdziesz w `.genesis/analysis/<ticket>.failures`. Na początku recenzji liczba partii wzrasta o liczbę pierwotnych grup zawierających zdarzenia.

### Podział tabel i obsługa błędów

Podczas ekstrakcji `--adaptive-batching` wydziela długie tabele z grupy sekcji. Rozpoznaje wyraźne końce wierszy w tabelach LaTeX (`longtable`, `tabular`, `tabular*`, `tabularx`) i w tabelach Markdown z separatorem nagłówka. Obsługuje tabele mieszczące się w jednym bloku. Gdy nie potrafi bezpiecznie wyznaczyć granic wierszy, pozostawia blok w całości. Tabele powyżej 24 rozpoznanych wierszy dzieli przed pierwszym zapytaniem na części po najwyżej 24 wiersze. Model dostaje również nagłówek jako kontekst. [Walidacja cytatów](GenesisSchemas/knowledge-batch/README.md) zachowuje oryginalny numer bloku i adresy bajtowe.

Po przekroczeniu czasu dostawcy Genesis dzieli partię między sekcjami, blokami lub wierszami tabeli. Przy niepoprawnej odpowiedzi najpierw daje modelowi jedną próbę korekty. Po drugiej nieudanej próbie stosuje podział, jeśli jest dostępny. Każda poprawna część zostaje zapisana osobno. Po wznowieniu Genesis odczyta również zgodne odpowiedzi ekstrakcji sprzed wprowadzenia strategii dla indeksów i tabel, ponownie sprawdzając cytaty i powiązania.

Pojedyncze żądanie, którego nie można już podzielić, dostaje jedną dodatkową próbę na końcu kolejki danego zadania. Pozostałe partie i dokumenty pracują dalej. Kolejka obsługuje grupową ekstrakcję i przegląd tożsamości, odkrywanie i przegląd relacji, a w trybie adaptacyjnym również kontrolę krzyżową i porównania wydań. Anulowanie całego procesu, błędy logowania, zapisu i uszkodzone wyniki lokalne nadal przerywają pracę.

Po wyczerpaniu dostępnych prób Genesis zapisuje blokadę w `progress.tasks[].blocked` w lokalnym `.genesis/progress.json`. Przyczyna to `provider timeout` albo `invalid response`. Poprawne dokumenty mogą uzyskać własne kompletne propozycje. Po zakończeniu niezależnych zadań `progress.phase` przyjmuje wartość `blocked`, polecenie kończy się błędem, a Go zwraca `analysis.ErrBlocked` rozpoznawalny przez `errors.Is`. Genesis nie publikuje niekompletnej propozycji i nie przechodzi do następnego etapu. Po sprawdzeniu przyczyny ponów tę samą komendę. Nowe uruchomienie wczyta zapisane odpowiedzi i odnowi limit prób dla brakujących części.

Samo `--adaptive-batching` nie uruchamia audytu. W połączeniu z `--crosscheck strict` pozwala czytać do 64 000 bajtów tekstu naraz i dzielić okna przy zachowaniu pełnego zakresu. `--group-size` steruje liczbą artefaktów w grupie. Auto review może oceniać równolegle grupy tożsamości w jednej propozycji. W razie kolizji między decyzjami model dostaje do ponownej oceny konkretną tożsamość z listą dozwolonych celów. Zatwierdzanie kolejnych propozycji nadal odbywa się po kolei.

## Agent i interfejs

```bash
genesis process --workspace library --prepare
genesis process --workspace library --submit answer.json --ticket "$TICKET"
```

Przekaż agentowi `task.prompt` oraz `task.schema`. Zapisz sam wynik JSON i użyj całego `task.ticket`. Powtarzaj `--submit`, dopóki wynik zawiera `task`. Opcjonalne `--parallel` przy obu wywołaniach udostępnia podział analizy na części. Zachowaj te same parametry. Przy zmianie danych przygotuj bieżące zadanie od nowa. `--prepare` może opublikować gotowe etapy lokalne. Do samego podglądu służy `plan`.

Akcje Go `status`, `plan`, `knowledge.discover`, `knowledge.temporal`, `knowledge.reconcile`, `knowledge.delta` i `process` są w `genesis.skills.json`. Przekazanie `nil` do `genesis.Invoke` jako funkcji generującej umożliwia wymianę z agentem. Przy `workers > 1` funkcja dostarczona przez aplikację musi dopuszczać współbieżne wywołania.
