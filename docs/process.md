# Stan i przetwarzanie workspace

## Dodawanie dokumentów

**Lekki import** przez `add` zapisuje plik lokalnie. **Pełną integrację** uruchamiasz później przez `process`. Możesz zebrać kilka plików i połączyć ich treść z wiedzą projektu w jednym przebiegu. W tym przykładzie dodajesz protokół do projektu `library` i sprawdzasz kolejkę bez wywoływania AI.

```bash
genesis add protokol.pdf --id naprawa --workspace library
genesis status --workspace library
genesis plan --workspace library
```

`add` zachowuje oryginał, metadane i dostępne obrazy. Wydobyty tekst możesz od razu otworzyć w `sources/naprawa/content.md`. Po pierwszym imporcie dokumentu z tekstem `status` pokaże `needs_structure`. Pole `"markdown": false` w `status --json` oznacza, że Genesis czeka na publikację sekcji w `documents/naprawa/`. Plik źródłowy Markdown już istnieje.

| Cel | Polecenie po imporcie | Co będzie dostępne |
| --- | --- | --- |
| Lekki import | Zakończ po `add` | Oryginał i tekst źródłowy. Bez wywołań AI i zmian we wspólnych kartach. |
| Czytanie i wyszukiwanie | `genesis process --workspace library --until structure` | [Docling z HybridChunker](docling.md) lub wybrany model tworzy sekcje. Genesis publikuje `documents/naprawa/index.md` i aktualizuje SQLite. Sprawdź `genesis retrieve "drukarka" --markdown --workspace library`. |
| Przegląd przed zatwierdzeniem | `genesis process --workspace library --until knowledge` | Dodatkowo powstają propozycje z cytatami. Sprawdź je w `knowledge/index.md`. |
| Pełna integracja | `genesis process --workspace library` | Genesis uzgadnia tożsamości, **automatycznie zatwierdza bieżące propozycje** i aktualizuje relacje, chronologię oraz zależne widoki. |

Jeśli potrzebujesz pełnej integracji, możesz od razu uruchomić `process`. Warianty z `--until` pozwalają zatrzymać się wcześniej. Po przerwie wybierz docelowy zakres. Genesis wykorzysta opublikowane wyniki i wykona brakujące kroki bez ponownego importu. Plan obejmuje **cały projekt**, w tym aktualne propozycje pozostawione przez wcześniejsze uruchomienia.

### Co wpływa na koszt

Jeśli 100 dokumentów ma aktualne sekcje i zatwierdzoną wiedzę, a dodasz 10 nowych z tekstem, Genesis zaplanuje podział na sekcje i ekstrakcję wiedzy dla tych 10. Jeżeli sekcje już powstały, pełny przebieg je wykorzysta. Wspólne analizy mogą sięgnąć do wcześniejszych dokumentów. Przykładowo po rozpoznaniu tej samej drukarki w protokole i instrukcji na jej karcie pojawią się cytaty z obu dokumentów. Nowe zdarzenia mogą zmienić chronologię, a nowe pola schematu mogą wymagać uzupełnienia części starszych sekcji. [Jak Genesis rozpoznaje wspólne obiekty](knowledge.md#łączenie-dokumentów).

Porównaj `genesis plan --workspace library --until structure` z `genesis plan --workspace library`. Oba podglądy działają lokalnie. Po publikacji sekcji lub propozycji ponów `plan`, bo dopiero wtedy Genesis zna część kolejnych zadań. Szacunek tokenów wejściowych nie jest limitem wydatków. `--workers` ogranicza liczbę jednoczesnych wywołań AI.

### Nowy dokument czy kolejne wydanie

- Nowy `--id` tworzy osobny dokument. Przy kolejnym wydaniu zachowaj dotychczasowe ID. Genesis wycofa poprzednie sekcje z aktywnego indeksu. Po zatwierdzeniu nowego wydania może je porównać z poprzednim zatwierdzonym wydaniem.
- Znana treść pod tym samym ID zwraca `existing`. Dodanie znanej wersji historycznej pozostawia bieżące wydanie aktywne.
- Przy `no_text` Genesis pomija analizę tekstową. Dla skanu [włącz OCR](ocr.md) na czas importu lub budowy struktury.

[Składnia plan i process](cli.md#plan-i-przetwarzanie) · [Opcje status](cli.md#stan-i-sterowanie) · [Diagnostyka](cli.md#diagnostyka)

### Podgląd bez uruchamiania AI

```bash
genesis status --workspace library
genesis plan --workspace library --json
genesis process --workspace library --dry-run
```

Te polecenia działają lokalnie. Sprawdzają źródła, mapy sekcji, sumy plików Markdown, propozycje, zatwierdzenia, raporty i stan projekcji. W katalogu workspace można pominąć `--workspace`.

## A · Stan

`genesis project sqlite --status` pokazuje liczbę dokumentów, sekcji, bloków, plików, nagłówków i odsyłaczy w [lokalnej bazie](markdown.md). Stan opcjonalnych usług zewnętrznych sprawdzisz przez `genesis project indexes --status`. Analiza dokumentów działa również bez tych usług.

`status` podaje rewizję źródła, liczbę sekcji, obecność Markdown i ostatnią rewizję z zaakceptowaną wiedzą. Przykładowo `SOURCE r3` i `KNOWLEDGE r1` oznaczają, że wiedza pochodzi z pierwszego wydania. Liczby w `counts` obejmują całą historię katalogu. `active_evidence` obejmuje wyłącznie dowody zgodne z aktualnym wydaniem zatwierdzonego źródła.

- `empty` oznacza pusty workspace, `ready` oznacza brak zaplanowanych operacji.
- `pending` wskazuje następny krok w `next`. `stale_changes` zawiera starsze propozycje, które nie zostaną zatwierdzone automatycznie.
- `partial` oznacza zakończenie dostępnych kroków z pominięciem źródeł bez tekstu. Dokumenty `no_text` zachowują obrazy. Włącz [OCR](ocr.md) lub dodaj wydanie z warstwą tekstową, aby je przeanalizować.
- `reconcile_enabled` pokazuje, czy plan obejmuje pełne porównanie źródeł. Zawsze jest wyłączone w domyślnym planie pokazywanym przez `status`. Pole `reconcile` wskazuje aktualny, zapisany raport, jeśli istnieje. Brak raportu oznacza, że licznik `conflicts` nie pozwala ocenić zgodności źródeł.

### Podgląd w terminalu

```bash
genesis status --workspace library --watch
genesis status --workspace library --watch --workers 16
genesis status --workspace library --watch --ai --provider codex
genesis status --workspace library --watch --flatbuffers
genesis status --workspace library --watch --json
genesis status --workspace library --watch --a2ui
```

Uruchom podgląd w drugim terminalu. Interaktywny ekran korzysta z Bubble Tea i Lip Gloss. Podgląd sprawdza postęp co sekundę. Sprawdza plan po zmianie etapu, zakończeniu zadania i co 30 sekund. Gdy trwa `process`, Genesis udostępnia już wyliczony plan z początku etapu w `.genesis/watch-plan.gfb`. Pole `plan_at` wskazuje chwilę jego wyliczenia. Bieżące liczniki pochodzą z `.genesis/progress.gfb`. Podgląd korzysta z zapisanego planu tylko przy zgodności projektu, aktywnego uruchomienia, trybu i czasu rozpoczęcia etapu. Po zakończeniu pracy wykonuje pełną kontrolę. Wariant [`--flatbuffers`](flatbuffers.md) wysyła jedną ramkę na aktualizację. Panel aktywności zbiera zmiany od otwarcia podglądu. Samo `status` daje pojedynczy odczyt.

Gdy workspace jest gotowy i kolejka jest pusta, pulpit pokazuje `READY`. Wiersz `Last run` podaje etap i wynik ostatniego zakończonego lub zatrzymanego przebiegu. Klawisz `b` otwiera jego mapę partii. Ponowne naciśnięcie `b` przywraca pulpit. Aktywny proces, blokada, błąd lub brak aktualizacji (`STALE`) pozostają widoczne w głównym panelu nawet przy pustej kolejce.

| Klawisz | Działanie |
| --- | --- |
| `↑` i `↓` lub `k` i `j` | Powrót do dokumentów i wybór dokumentu |
| `←` i `→` | Pierwsze naciśnięcie wybiera bieżący lub następny etap na pasku `FLOW`. Kolejne przesuwają wybór |
| `Tab` | Przełączenie między etapami i dokumentami |
| `Enter` | Na dokumencie rozwija szczegóły. Na etapie z podpowiedzią `Enter run once` uruchamia jeden krok |
| `-` i `+` | Zmniejszenie lub zwiększenie limitu równoległych wywołań AI w wierszu `WORKERS`. Działają też `[` i `]` |
| `p` i `r` | Pauza i wznowienie aktywnego przebiegu. Spacja przełącza między nimi |
| `r`, potem `Enter` przy `BLOCKED` w Temporal Discovery | Wybór i ponowienie zablokowanych partii ostatniego przebiegu, również przy pustej kolejce. `Tab` pozwala wrócić bez uruchamiania. [Szczegóły naprawy](GenesisSchemas/temporal-discovery/README.md#ponowienie-zablokowanych-partii) |
| `b` | Przełączenie między pulpitem a mapą partii 1:1 z listą aktywnych wywołań |
| `PgUp`, `PgDn`, `Home` i `End` | Przewijanie ekranu |
| `a` | Jedno zapytanie do AI o układ paneli |
| `l` | Anulowanie zapytania o układ i powrót do widoku lokalnego |
| `q`, `Esc` lub `Ctrl+C` | Zamknięcie podglądu. Analiza działa dalej |

Domyślny układ działa lokalnie. `--ai` zleca kompozycję raz przy otwarciu widoku. Dostawcę określa konfiguracja workspace lub `--provider codex` albo `--provider claude`. Model dostaje zbiorcze liczniki, etap z ustalonej listy oraz wymiary ekranu. Nazwy workspace, nazwy dokumentów, tagi i treść źródeł zostają lokalnie. Odświeżanie liczników nie uruchamia kolejnych zapytań. Przy błędzie dostawcy, niepoprawnym układzie lub braku odpowiedzi w ciągu minuty widok zachowuje dotychczasowe panele.

#### Sterowanie przebiegiem

Pasek `FLOW` nad dolnym menu pokazuje wyniki zapisane w workspace i plan dalszej pracy. `✓` oznacza etap wykonany, `▶` aktywny, `Ⅱ` pauzę, `!` problem, `›` następny krok, `○` kolejkę, a `·` etap zależny od wyników przeglądu. Po ekstrakcji `Fields` oznacza ponowne wykrywanie pól schematu. Plan zmienia się po publikacjach. Na wąskim ekranie strzałki przewijają pasek.

Samo otwarcie `--watch` nie uruchamia analizy. Po zakończeniu pojedynczego etapu wybierz `→` i sprawdź nazwę kroku. `Enter` uruchamia w tle odpowiednik `genesis process --next --adaptive-batching`. Dla kroków AI oznacza to przekazanie danych do dostawcy skonfigurowanego w workspace i użycie limitu konta. `--workers` ustala limit dla nowych kroków uruchamianych z tego terminala, od 1 do 32, domyślnie 1. Układ A2UI i strumienie wyjściowe nie mają dostępu do sterowania.

Jeden krok może obejmować wszystkie niezależne dokumenty na etapie struktury lub ekstrakcji. Genesis sprawdza aktualność wyboru i blokuje równoległy start drugiego przebiegu w tym samym workspace.

**Seria recenzji w `FLOW`.** Wybierz strzałką `Review`. Ekran pokaże liczbę propozycji, np. `Enter approve 14`. Jedno naciśnięcie `Enter` uruchamia AI i automatyczne zatwierdzanie całej pokazanej serii. Po każdej akceptacji Genesis publikuje karty i uaktualnia lokalny indeks zmienionych stron.

Dla dwóch dokumentów seria ma przebieg `Review 1/2 → Review 2/2 → stop`.

Seria kończy się przed następnym etapem, np. Relation Discovery lub Temporal. Po zmianie kolejki Genesis nie rozszerza serii o nowe propozycje. Zmiana źródeł może przerwać pracę. Jeśli wystąpi błąd lub przerwanie, sprawdź plan. Po usunięciu przyczyny wybierz ponownie dostępny krok. Wybór `Review` wznowi recenzje pozostałych dokumentów. Zatwierdzone decyzje pozostają w Git.

Poniższe polecenie odpowiada wyborowi `Review` w terminalu z limitem czterech wywołań. Wymaga `knowledge.review` na początku planu. Do pojedynczej recenzji w CLI wystarczy `genesis process --next`.

```bash
genesis process --workspace library --next --review-series --workers 4
```

`p` wstrzymuje pobieranie kolejnych partii. Podczas `PAUSING` trwające wywołania mogą dokończyć pracę i zapisać wyniki. Jeśli nie ma już kolejnej partii, etap może się zakończyć. W stanie `PAUSED` możesz zamknąć pulpit i wznowić ten sam działający proces klawiszem `r` po ponownym otwarciu `--watch`. Pauza wymaga procesu uruchomionego wersją Genesis obsługującą sterowanie. Po zakończeniu procesu przez system można ponownie wydać jego polecenie i wykorzystać zapisane wyniki.

#### Zmiana liczby workerów

Wiersz `WORKERS` nad `FLOW` pozwala wybrać `1, 2, 4, 6, 8, 10, 12, 16, 24, 32`. Wybrany limit jest w nawiasach kwadratowych. Klawisze `-` i `+` działają od razu, również na mapie partii. Jeśli przebieg wystartował z inną wartością, na przykład `--workers 3`, pulpit pokazuje `[3]` do pierwszej zmiany.

| Oznaczenie | Zakres zmiany |
| --- | --- |
| `LIVE` | Aktywny przebieg. Wszystkie dokumenty, ponowienia i modele zapasowe dzielą jeden limit. |
| `APPLYING` | Pulpit czeka, aż proces potwierdzi nowy limit. |
| `PAUSED` | Nowy limit obowiązuje po wznowieniu. Zmiana zachowuje pauzę. |
| `NEXT AI` | Trwa lokalny etap pełnego przebiegu. Limit obejmie następne wywołania AI. |
| `NEXT` | Następny krok lub ponowienie uruchamiane z tego pulpitu. Tak działa również podgląd starszej wersji procesu bez obsługi zmian na żywo. |

Przy zwiększeniu limitu Genesis od razu przydziela dostępne zadania. Przy zmniejszeniu, np. z 8 do 4, pozwala zakończyć rozpoczęte wywołania. Gdy pracuje jeszcze 6 workerów, widzisz `6 busy · reducing to 4`. Kolejne wywołanie ruszy, gdy liczba aktywnych spadnie poniżej 4. Faktyczna równoległość zależy od liczby niezależnych zadań. Pojedyncza partia i etapy sekwencyjne mogą wykorzystywać tylko jedno miejsce. Limit dotyczy AI, a budowa lokalnych indeksów ma własne zasady przetwarzania.

Otwarcie `watch --workers 16` ustawia wartość początkową dla nowych uruchomień z pulpitu. Podłączenie do działającego procesu zachowuje jego bieżący limit. Zmiana przez `-` lub `+` pozostaje w aktywnym przebiegu po zamknięciu podglądu i jest domyślną wartością kolejnego kroku w tym samym oknie. Po zmianie limitu Genesis ponownie wyznacza ETA na podstawie co najmniej trzech nowych, poprawnych odpowiedzi.

#### Liczniki wiedzy

W `genesis status` i `status --watch` tabela `KNOWLEDGE` porównuje liczbę artefaktów, wzmianek, twierdzeń, relacji i dowodów. Na wąskim ekranie te same dane są ułożone w dwóch kolumnach. W szczegółach dokumentu pod `Enter` można sprawdzić jego własne wyniki ekstrakcji.

- **EXTRACTED** obejmuje zweryfikowane propozycje dla bieżących wydań, przed scaleniem tożsamości. Dwie partie mogą niezależnie zaproponować tę samą osobę. Ponowne użycie istniejącego UUID nie tworzy kolejnego artefaktu. Dowody o takim samym adresie i treści są liczone raz.
- **APPROVED** pokazuje liczby w zatwierdzonym grafie workspace, łącznie z historią. Po publikacji `PUBLISHED` podaje liczbę unikalnych identyfikatorów artefaktów. Jeśli część dowodów dotyczy starszych wydań, `CURRENT` wskazuje liczbę aktualnych.
- **REVIEW** dotyczy aktualnego dokumentu. Kandydat to nowy artefakt z przynajmniej jednym możliwym dopasowaniem. Panel zlicza rozpatrzonych kandydatów, decyzje o scaleniu i decyzje o średniej lub niskiej pewności. Ponowna ocena aktualizuje poprzednią decyzję. Liczby zatwierdzone zmieniają się dopiero po publikacji.
- **LOCAL** podaje, ile obiektów Genesis pozostawił osobno według reguł (`review.automatic`) oraz ile pierwszych ocen pobrał z pamięci (`review.reused_decisions`). Wcześniejsza ocena podlega ponownej kontroli zależności.
- **MERGE CHECKS** pokazuje dodatkowe oceny tożsamości w `knowledge.review`. Przykładowo AI zaproponowało scalenie B z A, a następnie C z B. Po pierwszym scaleniu B przestaje być samodzielnym celem. Jeśli istnieje inny dopuszczalny cel, Genesis pyta o C jeszcze raz. W przeciwnym razie zachowuje C osobno. Podobnie sprawdza scalenia, które połączyłyby oba końce jednej relacji. Przy `process --workers 8` Genesis może równolegle sprawdzać do ośmiu niezależnych decyzji. Zależne oceny czekają na wynik wcześniejszego scalenia. Kontrola tożsamości działa niezależnie od `knowledge.reconcile`.

Mapa zachowuje liczbę partii z pierwszego przeglądu. Wiersz `RECHECKS` pokazuje osobny wskaźnik dla każdego pracownika. Pod klawiszem `b` widać numer oceny i czas wywołania. `queued` liczy gotowe zadania czekające na pracownika, `waiting on dependencies` liczy kandydatów czekających na wcześniejsze decyzje. Niektórzy z nich zostaną rozstrzygnięci lokalnie. `rechecked` liczy ukończone dodatkowe oceny, a `retries` ponowienia po błędzie walidacji lub przekroczeniu czasu.

W pierwszym przeglądzie `First pass ETA` dotyczy tylko zaplanowanych partii. Podczas kontroli scaleń procent pokazuje udział rozstrzygniętych tożsamości, wraz z decyzjami lokalnymi. Łączna liczba wywołań modelu zależy od kolejnych odpowiedzi, dlatego na tym etapie prognoza czasu jest ukryta.

Podczas `knowledge.review` podgląd `--watch` odczytuje na bieżąco plik postępu. Po pierwszym odczycie pełny stan opublikowanych dokumentów odświeża przy zmianie dokumentu, etapu, stanu procesu lub po publikacji. Ręczne zmiany innych plików w tym czasie można sprawdzić w osobnym `genesis status`.

`DECISIONS` podaje wyniki samych dodatkowych ocen. `confirmed` oznacza scalenie z obiektem, do którego prowadził pierwotny łańcuch, `kept separate` pozostawienie osobnego obiektu, a `redirected` inny dopuszczalny cel.

W `progress.tasks[]` pola `total_batches` i `validated_batches` obejmują wszystkie dotychczas zlecone i sprawdzone partie. `review.rechecks` podaje liczbę dodatkowo zleconych ocen, włącznie z aktywną. `review.resolved` liczy rozstrzygnięte tożsamości. Pola `review.recheck_workers` i `review.waiting_on_dependencies` zawierają limit pracowników oraz liczbę kandydatów oczekujących na decyzje. `review.confirmed`, `review.kept_separate` i `review.redirected` zliczają wyniki. Zerowe wartości opcjonalne są pomijane. Starsze procesy mogą nie przekazywać tych liczników. Nowy podgląd rozpoznaje ich dodatkowe oceny i oddziela je od ponowień bez modyfikowania pliku procesu.

Każda poprawna odpowiedź aktualizuje liczniki, także po podziale tabeli na części. Kafelek partii zmienia się na ukończony po walidacji wszystkich części. Przy wznowieniu Genesis odtwarza liczniki z odpowiedzi pasujących do zadania. Zapisana propozycja zastępuje odpowiednie liczniki robocze dokumentu. Po zatwierdzeniu źródłem `EXTRACTED` pozostaje pierwotna propozycja dla bieżącego wydania.

**DISCOVERY** podaje liczbę grup, a po publikacji liczbę wniosków i przypadków niejednoznacznych. **AUTO REVIEW** pokazuje, ile propozycji sprawdzono i jak rozłożyły się decyzje. Te same liczniki działają przy samodzielnym uruchomieniu `genesis knowledge discover --provider codex --workers 4`.

W JSON odpowiadają temu pola `extracted`, `documents[].extracted`, `counts` i `active_evidence`. Szczegóły trwającego etapu są w `progress.tasks[].extracted` lub `progress.tasks[].review`. Komponent A2UI `Knowledge` korzysta z `/state`. Starszy proces, który jeszcze nie raportuje liczników, udostępnia tylko dane z zapisanych propozycji i zatwierdzonego grafu.

**TEMPORAL** pokazuje liczbę zdarzeń, powiązań i sprawdzonych propozycji. **RECONCILE** liczy porównania, konflikty i niejednoznaczności. Po publikacji podsumowania są dostępne w **CHRONOLOGY** i **SOURCES**. Odnośniki do raportów zawiera `genesis status --json`.

#### Mapa partii

Przy wielu dokumentach `genesis process` najpierw planuje wszystkie partie bieżącego etapu. Przykładowo `Batch plan · 8/39 documents · 52 batches` oznacza, że Genesis podzielił już 8 dokumentów na 52 partie. Pozostałe dokumenty tego etapu mają status `awaiting plan`. W JSON podczas planowania pojawia się `progress.planning_batches`.

Po zaplanowaniu ostatniego dokumentu Genesis pokazuje pełną mapę i dopiero wtedy rozpoczyna wywołania modelu. Struktura i ekstrakcja wiedzy mają osobne plany, bo podział na partie wiedzy zależy od ustalonych wcześniej sekcji. Czas planowania wlicza się do czasu etapu i jest pomijany przy wyliczaniu tempa analizy.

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

`process` z dostawcą AI raportuje etapy i partie na `stderr`. W trybie `process --json` zwraca wyłącznie końcowy wynik na `stdout`. Oba warianty aktualizują lokalny plik `.genesis/progress.gfb` poza historią Git. Zapis zawiera liczniki, identyfikatory i czasy. Po 12 minutach bez aktualizacji podgląd oznacza trwający proces jako `stale`. Długa odpowiedź modelu może też spowodować ten stan. Starsze procesy z zewnętrznym monitorem mogą podawać tylko sumy w `.genesis/runs/*/progress.json`.

Procent dotyczy bieżącego etapu. `validated_batches` obejmuje poprawne partie, w tym `reused_batches` odtworzone z pamięci podręcznej. `draft_sections` to robocze sekcje dokumentu. Kolumna `SECTIONS` pokazuje sekcje po opublikowaniu całej struktury. Plan może mieć stan `pending`, gdy `progress.phase` ma już wartość `running`.

Host Go może przekazać kontekst z `analysis.WithProgress(ctx, callback)` do akcji `process`. Callback otrzymuje kolejne stany także przy równoległej pracy. Powinien szybko przekazać wynik dalej. Odczyt stanu nie wywołuje modelu.

## B · Plan

`plan` i `process --dry-run` zwracają ten sam wynik. `steps` podaje kolejność, identyfikatory dokumentów, numery wydań i znane identyfikatory propozycji. `candidate_artifacts` zawiera UUID wytypowane według nazw, aliasów, wcześniejszych wzmianek i propozycji. Kandydaci pomagają ocenić zakres wpływu. Decyzję o tożsamości podejmuje recenzent.

`projections.changed` i `projections.removed` wskazują znane zmiany widoków. Zatwierdzenie odświeża widoki w tej samej transakcji, więc ostatni krok planu może być już wykonany.

`estimated_input_tokens` szacuje objętość danych wejściowych, przyjmując około czterech znaków na token. Uwzględnia tekst zaplanowanych etapów, znane propozycje i gotowe partie porównań. Pomija część instrukcji i metadanych, odpowiedzi, przyszłe artefakty i oszczędności z pamięci podręcznej.

## C · Zmiana wiedzy

```bash
genesis knowledge delta book --workspace library
genesis diff book --knowledge --from 1 --to 3 --workspace library --json
```

Obie formy porównują zatwierdzone twierdzenia i relacje **dwóch wydań tego samego dokumentu**. Zwykłe `diff` porównuje tekst. Domyślna para to ostatnie wcześniejsze zatwierdzenie i bieżące zatwierdzone wydanie. Podaj `--to`, aby wybrać starsze wydanie. Jeśli pierwszą zatwierdzoną wersją jest r2, Delta zacznie działać dopiero przy kolejnym zatwierdzonym wydaniu. Bez poprzednika CLI zwraca `no_previous_revision` i pomija generowanie raportu oraz wywołania AI.

Genesis pomija identyczne fakty. Model dostaje tylko potencjalne pary usuniętych i dodanych faktów dla tego samego podmiotu i rodzaju informacji. Kompletne porównanie dokumentów udostępnia [opcjonalny Reconcile](#opcjonalny-reconcile). Ocenę pojedynczych par na podstawie odkryć agenta przewiduje [planowane enhance](TODO.md#porównanie-pojedynczych-twierdzeń).

[Raport zmian](GenesisSchemas/knowledge-delta/README.md) znajduje się w `knowledge/deltas/<sha>/index.md` i `report.gfb`. `knowledge/index.md` prowadzi do raportów. Powtórzenie przy identycznych danych zwraca zapisany wynik. Brak twierdzenia w analizie może wynikać z pominięcia przez model. Sprawdź dowody przed wyciągnięciem wniosku o zmianie treści.

## D · Automatyczny przebieg

### Tylko struktura i Markdown

```bash
genesis process --workspace library --until structure --dry-run
genesis process --workspace library --until structure --workers 8
genesis status --workspace library --watch
```

Pierwsze polecenie sprawdza lokalny plan. Taki sam zakres pokazuje `genesis plan --workspace library --until structure`. Drugie przekazuje partie dokumentów skonfigurowanemu dostawcy. Trzecie służy do obserwacji w osobnym terminalu.

`--until structure` obejmuje brakujące struktury i odtworzenie brakujących widoków Markdown. Uwzględnia bieżące wydania wszystkich dokumentów z tekstem. Do ośmiu dokumentów może być analizowanych równocześnie. Partie jednego dokumentu zachowują kolejność. Genesis zapisuje strukturę w `projection-inputs/enhanced-document/<id>/r<n>/structure.gfb`. Widoki Markdown znajdziesz w `documents/<id>/index.md` oraz `documents/<id>/sections/`. Sprawdź zapis poleceniem `genesis analyze <id> --workspace library --validate-only`.

Po publikacji każdego dokumentu [SQLite](markdown.md) udostępnia jego sekcje. Użyj `genesis retrieve "filtr" --markdown --workspace library` lub `genesis ask "Kiedy wymienić filtr?" --markdown --workspace library --prepare`. Oba polecenia mogą obejmować materiały robocze i działają lokalnie.

Proces kończy się przed wykrywaniem schematu, ekstrakcją wiedzy i akceptacją propozycji. Wznowienie z tą samą flagą pomija opublikowane struktury i używa pasujących zapisanych partii. W trybie agenta zachowaj `--until structure` w `--prepare` oraz `--submit`. Wynik ograniczonego przebiegu może mieć status `complete`, gdy zwykłe `genesis status` wciąż pokazuje kolejne etapy projektu. Pełny przebieg można uruchomić osobno bez `--until`.

### Do propozycji artefaktów

```bash
genesis process --workspace library --until knowledge --dry-run
genesis process --workspace library --until knowledge --workers 8
```

`--until knowledge` obejmuje brakujące struktury, Markdown, potrzebne przygotowanie schematu oraz ekstrakcję do `knowledge/changes/`. Kończy pracę przed recenzją tożsamości, zatwierdzeniem i dalszą syntezą. Karty propozycji można przeszukać przez `genesis rg`. Zapisane propozycje są pomijane przy wznowieniu. Zachowaj granicę również w poleceniach `--prepare` i `--submit`. Zwykłe `genesis status` pokazuje kolejkę całego projektu.

### Pełny przebieg

```bash
genesis process --workspace library --provider codex --workers 3
genesis process --workspace library --provider claude --workers 2 --json
```

Wybierz jeden wariant. Domyślnie Genesis korzysta z konfiguracji `ai` w `genesis.init.json`. W trybie dostawcy treść dokumentów, cytaty i dane o artefaktach trafiają do wybranego modelu przez jego CLI. `process` **automatycznie zatwierdza** bieżące propozycje, również przygotowane wcześniej. Jeżeli chcesz najpierw dokonać ręcznych korekt, skorzystaj z [osobnych etapów](knowledge.md).

Analiza pracuje na wydaniach dokumentów, ich blokach i zweryfikowanych rekordach. Utworzenie struktury aktualizuje [lokalną bazę SQLite](markdown.md). Przy kolejnych publikacjach Genesis aktualizuje zmienione pliki Markdown. Wyszukiwanie służy do jawnych zapytań użytkownika. Przy skonfigurowanym Neo4j pełny przebieg kończy się [publikacją grafu](indexes.md).

1. Genesis odtwarza brakujący Markdown, dzieli nowe źródła na sekcje i sprawdza zakresy bloków. Przy włączonym [profilu](profiles.md) AI może podczas tej samej lektury zaproponować typy, pola i relacje. Krok `schema.discover` zbiera poprawne wyniki lokalnie i zleca AI sprawdzenie brakujących bloków. Po `schema.review` ekstrakcja korzysta z zatwierdzonego słownika. Nowe pojęcia w szkicach mogą wywołać dodatkową ocenę. `schema.enrich` uzupełnia wybrane fragmenty starszych dokumentów.
2. Genesis planuje partie dla dokumentów wymagających ekstrakcji. Po sprawdzeniu wszystkich wymaganych bloków i cytatów przechodzi do przeglądu tożsamości.
3. Auto review zatwierdza propozycje kolejnych dokumentów po kolei, aby następna propozycja widziała poprzednie decyzje. W obrębie dokumentu niezależne [kontrole scaleń](knowledge.md#równoległa-kontrola-scaleń) mogą działać równolegle. Polecenie `genesis knowledge review <sha>` pokazuje uzasadnienia i pozwala zastosować `--override`.
4. [Relation Discovery](GenesisSchemas/discovery/README.md) wykrywa wspólne artefakty w relacjach z różnych dokumentów. Do czterech porównań z tym samym wspólnym artefaktem może trafić do jednego zadania w ramach budżetu danych. Każde wymaga osobnego wyniku, także pustego. Osobny przebieg AI sprawdza każdą propozycję. Tylko zatwierdzone wnioski pojawiają się na kartach jako `inferred`. Bez grup Genesis pomija ten etap.
5. [Structural Discovery](GenesisSchemas/structural-discovery/README.md) uzupełnia brakujące przypisania do rodziców według reguł profilu. Może działać także w projekcie z jednym dokumentem. Genesis łączy fragmenty z tego samego wydania i wykorzystuje kontekst grup z ekstrakcji. AI proponuje brakujące poziomy hierarchii i osobno recenzuje ścieżki. Następnie [globalna recenzja](GenesisSchemas/structural-global-review/README.md) porównuje całość i weryfikuje korekty. W `watch` etap nosi nazwę `Hierarchy`. W ocenie struktury, ekstrakcji i recenzji hierarchii dostawca może poprosić o [wybrane strony PDF](GenesisSchemas/structure/README.md#oryginalne-strony-i-układ).
6. [Temporal](GenesisSchemas/temporal/README.md) korzysta z przypisania artefaktów do bloków i dat z zatwierdzonych twierdzeń. Z dostawcą AI łączy małe fragmenty i zleca osobną recenzję gotowych wyników już podczas ekstrakcji. Obie fazy współdzielą limit `--workers`. Polecenie `genesis timeline --workspace library` pokazuje wynik.
7. Genesis porównuje wydania tylko dla dokumentów z wcześniejszą zatwierdzoną rewizją i weryfikuje aktualność projekcji. Pierwsze zatwierdzenie tworzy punkt odniesienia.
8. Po zatwierdzeniu bieżących rewizji, odświeżeniu widoków i opróżnieniu kolejki Genesis publikuje graf, jeśli skonfigurowano Neo4j. Dodanie źródła, plan, analiza częściowa i seria przeglądów pozostawiają aktywną generację bez zmian. Użyj `--no-graph` do pominięcia tego kroku w jednym przebiegu.

W projektach z [przypiętymi definicjami](projection-designer.md) pełny przebieg kończy się dodatkowymi krokami `project.build` dla celów `auto`. Terminal pokazuje je jako `Projections`. Profil dobiera wzory podczas `init --profile` i `schema use`. Przebudowa stosuje zapisaną wersję. Semantyczne adnotacje wymagają osobnego włączenia automatycznych wywołań przez `project use <id> --allow-ai`.

Pełny przebieg sam przygotowuje brakujące struktury dokumentów. Przerwa w działaniu Neo4j daje `graph.status=deferred`. W takiej sytuacji [ponów synchronizację](indexes.md#przerwa-w-działaniu-usług).

`--workers` ogranicza równoległość do 1–32 wywołań, domyślnie jednego. Równolegle mogą pracować analizy różnych dokumentów oraz niezależne partie kontroli i porównania. Po przerwaniu ponów komendę z tymi samymi ustawieniami. Genesis odtwarza plan z zapisanych wyników. Poprawne partie analizy, kontroli i porównania pozostają w lokalnym `.genesis/analysis/`. W razie blokady sprawdź przyczynę w `status --watch` pod klawiszem `b`. Przy kilku otwartych propozycjach tego samego wydania sprawdź je osobno przez `knowledge review`. Lokalne zmiany w generowanych plikach wymagają zachowania lub przywrócenia przed przebudową.

### Ponawianie analizy struktury

Podczas `analyze.structure` w trybie dostawcy Genesis sprawdza każdą partię przed zapisem. Po błędzie walidacji lub przekroczeniu czasu ponawia tylko tę partię, najwyżej raz. Przy ponowieniu model dostaje opis naruszonej reguły, np. dopuszczalny zakres poziomów nagłówka w konkretnym bloku. Odrzucona odpowiedź nie zmienia poprzedniej sekcji ani zebranych propozycji schematu.

Jeśli druga próba też się nie powiedzie, Genesis oznacza partię jako `BLOCKED`. Dalsze partie tego dokumentu czekają, bo mogą kontynuować niedokończoną sekcję. Pozostałe dokumenty kończą pracę. Po wznowieniu `genesis process` korzysta z zapisanych poprawnych partii i pomija gotowe struktury. Błąd dostępu do plików, błąd połączenia inny niż przekroczenie czasu lub uszkodzona pamięć podręczna nadal mogą przerwać przebieg.

### Opcjonalny Temporal Discovery

Po Temporal użyj `genesis knowledge temporal-discovery --workspace library --plan`, żeby sprawdzić liczbę grup. Drugie polecenie `genesis knowledge temporal-discovery --workspace library --workers 8` zleca AI wykrycie zależności, tożsamych zdarzeń, ograniczeń dat, sprzeczności i wątków. Wyniki i sposób korekty opisuje [Temporal Discovery](GenesisSchemas/temporal-discovery/README.md).

Gdy opcjonalny przebieg zatrzyma się na `BLOCKED`, `genesis process` może już mieć pustą kolejkę. Sprawdź [plan naprawy i opcje ponowienia](cli.md#genesis-knowledge-temporal-discovery) albo naciśnij `r` i potwierdź przez `Enter` w podglądzie.

### Opcjonalny Reconcile

Zwykły `process` po Temporal przechodzi do porównania wydań i aktualizacji widoków. [Reconcile](GenesisSchemas/reconcile/README.md) porównuje twierdzenia, relacje i przyjęte zdarzenia o wspólnym podmiocie w różnych dokumentach. Dotyczy wszystkich takich par. Duża liczba zdarzeń dotyczących jednej osoby może oznaczać tysiące wywołań modelu.

| Cel | Polecenie |
| --- | --- |
| Oszacować koszt bez wywoływania AI | `genesis plan --workspace library --reconcile` |
| Włączyć pełne porównanie po Temporal | `genesis process --workspace library --reconcile` |
| Porównać obecną wiedzę bez wykonywania innych etapów | `genesis knowledge reconcile --workspace library` |

Plan jest przeliczany po każdym etapie. Nowe zdarzenia mogą utworzyć pary, których nie było w pierwszym podglądzie. Przy wznowieniu pełnego porównania powtórz `--reconcile`, również przy `--prepare` i `--submit`. Zwykły przebieg pomija przerwane porównanie. Aktualny raport pozostaje dostępny w widokach i `ask`. Po zmianie źródeł lub przyjętych zdarzeń nowy raport wymaga osobnego zlecenia.

### Równoległe partie jednego dokumentu

```bash
genesis process --workspace library --provider codex --workers 8
```

Polecenie `genesis process` z dostawcą AI automatycznie grupuje tekst do ekstrakcji wiedzy. Domyślnie jedna partia obejmuje do 4 sąsiednich sekcji, a docelowy rozmiar tekstu to 16 000 bajtów. Możesz zmienić te ustawienia przez `--batch-sections` (1–16) i `--batch-bytes` (1–64 000). Jedna partia obejmuje najwyżej 128 bloków. Genesis zachowuje granice sekcji, gdy to możliwe. Pojedynczy większy blok trafia do osobnej partii. Genesis może dodatkowo podzielić tabelę wewnątrz bloku. Limit bajtów pomija instrukcje, metadane oraz odpowiedź modelu. Struktura nadal powstaje w kolejności tekstu.

`--workers` ogranicza sumę wywołań dla wszystkich dokumentów jednego procesu. Można zmienić ten limit przy wznowieniu. Zachowaj pozostałe ustawienia, aby wykorzystać pamięć podręczną. Genesis odtwarza ciąg wcześniejszych zwalidowanych partii sekwencyjnych, grupuje pozostały tekst i zapisuje każdą poprawną odpowiedź niezależnie. Dlatego liczba partii może zmaleć mimo identycznego zakresu źródeł. [Słownik cytatów](GenesisSchemas/knowledge-batch/README.md) ogranicza powtórzenia w odpowiedzi. Genesis scala wyniki w kolejności tekstu, sprawdza dowody i publikuje kompletną propozycję.

### Wartości i kolejne wersje dokumentu

Domyślny przebieg obejmuje [dobór modelu do partii](models.md#model-dla-prostych-partii) oraz [lokalne odczytywanie wartości](GenesisSchemas/knowledge-batch/README.md#potwierdzanie-wartości). Model rozstrzyga, do czego odnoszą się odczytane liczby i daty. W `status --watch` wiersz `SIMPLE` pokazuje liczbę wywołań lżejszego modelu, a `REVISION` liczbę partii odzyskanych z wcześniejszej wersji.

Po dodaniu nowej wersji pod tym samym identyfikatorem Genesis porównuje każdą partię z poprzednimi. Wymaga zgodności tekstu, numerów bloków i stron, kontekstu sekcji, wskazówek, znanych obiektów, profilu, instrukcji i modelu. Pliki `.genesis/analysis/*.reuse` wskazują sprawdzone odpowiedzi tekstowe. Genesis ponownie weryfikuje je na aktualnym źródle i wyznacza nowe adresy cytatów. Odpowiedź korzystająca z obrazu strony lub z modelu zapasowego nie trafia do tego indeksu.

Zmiana jednego bloku wymaga ponownego przetworzenia całej jego partii. Przy częstych poprawkach `--batch-sections 1` ogranicza ten zakres, ale zwiększa liczbę zapytań i powtórzeń instrukcji w pierwszym przebiegu. [Test dwóch wersji PDF-u](../analysis/schema_focus_pdf_test.go) wymienia ostatnią stronę. Przy jednej sekcji na stronę domyślny przebieg powtarza partię ze stronami 9–10. Przy `--batch-sections 1` powtarza tylko stronę 10.

### Automatyczne wznowienie po blokadzie

W trybie z dostawcą AI polecenie `genesis process` po wyczerpaniu zwykłych prób i zakończeniu niezależnej pracy domyślnie czeka 15 minut. Następnie ponawia niedokończone zadania jeden raz. Zachowuje zakres `--next` lub `--until`, sprawdza aktualność źródeł i ponownie korzysta z poprawnych wyników na dysku. Zapis nowej, zweryfikowanej odpowiedzi, także dla części podzielonej partii, odnawia limit. Odczyt z pamięci podręcznej go nie odnawia. Kolejna blokada bez postępu kończy przebieg.

```sh
genesis process --workers 12 --auto-resume 1 --resume-delay 15m
genesis process --workers 12 --auto-resume 0 --adaptive-workers=false
```

Jeżeli model zwróci niepoprawny JSON, `null` albo urwaną odpowiedź z `finish_reason=length`, Genesis kieruje taką odpowiedź do naprawy paczki. Podczas ekstrakcji ponawia zadanie, może dzielić paczkę na mniejsze części i użyć skonfigurowanego profilu ratunkowego. Pozostałe dokumenty mogą być przetwarzane dalej. Weryfikacja wiedzy przechodzi do następnego dostępnego profilu, a przy błędzie planowania grup Genesis może obliczyć podział lokalnie.

Chwilowe błędy dostawcy (HTTP 408, 429, 500, 502, 503 i 504, zerwane połączenie lub uszkodzona odpowiedź transportowa) uruchamiają odczekanie i ponowienie etapu w tym samym limicie `--auto-resume`. Zapobiega to dzieleniu paczek z powodu awarii usługi. Kod nie dołącza surowej odpowiedzi API do diagnostyki naprawy. Błędy HTTP 400, 401 i 403 kończą przetwarzanie.

W czasie oczekiwania proces pozostaje aktywny i utrzymuje blokadę przebiegu. `genesis status --json` pokazuje termin `resume_at`, numer próby `resume_attempt` i liczbę wykonanych wznowień `auto_resumes`. Przerwanie procesu anuluje oczekiwanie. Błędy konfiguracji, logowania, zapisu i ręczne zatrzymanie nie uruchamiają wznowienia. Po wyłączeniu procesu potrzebne jest ponowne uruchomienie polecenia. W Go można przekazać `analysis.DefaultRecovery()` przez wskaźnik `ProcessOptions.Recovery`. Wartość `nil` zachowuje dotychczasowe zachowanie SDK.

Po dwóch przekroczeniach czasu w ciągu 15 minut przy tym samym limicie Genesis zmniejsza go o dwa, do minimum jednego pracownika. Trwające wywołania kończą się normalnie. Ich opóźnione błędy nie obniżą limitu ponownie. Po 10 kolejnych nowych, sprawdzonych i zapisanych odpowiedziach Genesis próbuje podnieść limit o dwa. Od ostatniego przekroczenia czasu lub zmiany limitu musi upłynąć co najmniej 5 minut. Zwiększenie następuje przy poprawnej odpowiedzi po spełnieniu obu warunków. Błąd zeruje serię. Odczyty z dysku oraz wyniki zapytań rozpoczętych przed zmianą limitu nie zwiększają licznika. Górną granicą jest `--workers` albo ostatnia ręcznie ustawiona wartość. Dla początkowej wartości 12 powrót z minimum przebiega kolejno przez 1, 2, 4, 6, 8, 10 i 12.

Progi można zmienić przez `--worker-successes 10 --worker-cooldown 5m`. Opcja `--worker-successes 0` wyłącza zwiększanie, a `--adaptive-workers=false` wyłącza oba kierunki. W `status --json` pola `workers`, `worker_ceiling`, `worker_reductions` i `worker_increases` pokazują aktualny limit, pułap i liczbę zmian w obu kierunkach.

Podczas ekstrakcji wiedzy oczekujące wywołania roli `easy` (zwykle `low`) mają pierwszeństwo do jednej czwartej bieżącego limitu, z zaokrągleniem w górę. Przy 4 workerach to 1 miejsce, przy 6 lub 8 to 2 miejsca. Aktywne wywołania `easy` wliczają się do tego minimum. Jeśli wszystkie miejsca są zajęte, pierwszeństwo działa od najbliższego zwolnienia miejsca. Genesis nie przerywa trwających wywołań. Bez oczekujących zadań `easy` pełna pula jest dostępna dla innych zadań. Pozostałe miejsca są przydzielane w kolejności zgłoszeń, tak samo jak przy jednym workerze. Zasada dotyczy gotowych wywołań u dostawcy i działa także przy stałym limicie.

W jednym przebiegu `genesis process` wspólny limit obowiązuje wywołania modeli AI, także przy zmianie etapu, ponowieniach i użyciu modelu zapasowego. Zwiększanie limitu opiera się na zapisanych odpowiedziach partii analizy. Lokalny odczyt dokumentów, OCR, budowa indeksów i publikacja grafu mają odrębne mechanizmy. Samodzielne polecenia poza `process` nie włączają automatycznie tej regulacji.

Dla `schema.discover`, `schema.review` i `analyze.knowledge` po dwóch nieudanych próbach na najmniejszej części Genesis może użyć innego modelu tego samego dostawcy. Wybiera profil spośród `schema.review`, `analyze.knowledge.fallback` i `knowledge.verify` o najwyższym ustawionym poziomie rozumowania. Przy remisie preferuje profil recenzji schematu dla schematu i profil zapasowy ekstrakcji dla ekstrakcji. To wybór na podstawie konfiguracji. API nie podaje rankingu jakości. Użyj `--fallback-model NAZWA`, aby wskazać konkretny model, lub `--fallback-model off`, aby wyłączyć dodatkowe wywołanie. Gdy dostępny jest tylko jeden model, Genesis pomija tę próbę.

### Wznowienie rozpoznawania schematu

W etapie `schema.discover` Genesis sprawdza każdą definicję i jej dosłowny cytat. Jeśli jedyną różnicą są odstępy lub podziały wierszy, wyszukuje jednoznaczne dopasowanie w przypisanym bloku, kopiuje oryginalny fragment i ponownie sprawdza całą odpowiedź. Jeśli odpowiedź wymaga poprawienia, model dostaje wskazówkę dotyczącą naruszonej reguły. Po kolejnej nieudanej próbie Genesis może podzielić obszerną partię na granicy bloków. Dopuszcza dwa poziomy podziału, czyli maksymalnie cztery fragmenty jednej partii. Każdy z nich ma osobne źródła cytatów i osobny zapis wyniku.

Po usunięciu przyczyny blokady wznów ten sam przebieg. Genesis odtworzy podziały i sprawdzi poprawne odpowiedzi z dysku. W polu `blocked[].part` zobaczysz, która część wymaga dalszej pracy, np. `L` oznacza pierwszą połowę. Genesis połączy wyniki w kolejności tekstu i opublikuje propozycje po zweryfikowaniu wszystkich części.

### Weryfikacja propozycji schematu

W `schema.review` podczas oddzielnego przeglądu lokalnego API, Codex i Claude otrzymują identyfikatory `P1`, `P2` itd. ważne w obrębie danego zapytania. Genesis wiąże je z pełnymi identyfikatorami, wymaga jednej decyzji dla każdej propozycji i przywraca kolejność źródłową. Wznowienie najpierw sprawdza wyniki zapisane ze starszymi, pełnymi identyfikatorami.

Po przekroczeniu czasu albo dwóch niepoprawnych odpowiedziach Genesis dzieli problematyczną partię. Z 20 propozycji tworzy grupy po 10, następnie po 5, a w razie potrzeby sprawdza pojedyncze propozycje. Każdy poprawny fragment zapisuje oddzielnie. `blocked[].part` podaje pozycje w pierwotnej partii, np. `6-10`. Dla pojedynczej propozycji po dwóch nieudanych próbach może użyć modelu zapasowego. Po zebraniu wszystkich decyzji system weryfikuje schemat jako całość. Przegląd globalny wymaga pełnego katalogu i nie podlega podziałowi.

W `.genesis/analysis/<ticket>.failures` znajdują się przyczyny odrzucenia odpowiedzi dla danej partii lub fragmentu, m.in. naruszona reguła formatu, niewłaściwy identyfikator, błędna liczba decyzji, powtórzenie, brak uzasadnienia lub błędny cel połączenia. Diagnostyka pomija treść odpowiedzi i cytaty. Walidator przekazuje wskazówkę do ponownej próby.

### Grupowanie sekcji i korekta cytatów przez AI

Opcja `genesis process --smart-grouping` działa w `analyze.knowledge` w trybie dostawcy. Model pomocniczy otrzymuje konspekt maksymalnie 48 kolejnych sekcji. Dla automatycznych profili Nano używa poziomu `medium`. Widzi krótkie tytuły, streszczenia, tematy, szacowaną złożoność i oznaczenia zależności oraz tabel. Wyznacza granice grup. Genesis sprawdza kolejność i pokrycie sekcji, wydziela tabele oraz pilnuje limitów rozmiaru. Domyślna górna granica to 16 sekcji. Można ją zmniejszyć przez `--batch-sections`. Błędny podział lub przekroczenie czasu planowania uruchamia lokalny podział według tematów i złożoności. Plan jest zapisywany w `.genesis/analysis/*.groups`. Przy wznowieniu użyj tych samych opcji.

Dla wszystkich zadań przez Chat Completions Genesis sprawdza obsługę `response_format=json_schema` krótkim zapytaniem bez treści dokumentu. Wynik pamięta w danym generatorze. Gdy serwer wymusza schemat, w każdym zadaniu trafia on do `response_format` z opcją `strict`. Instrukcja zachowuje zasady znaczeniowe i zasady cytowania. Jeżeli serwer ignoruje format albo odrzuca schemat (HTTP 400 lub 422), Genesis umieszcza schemat w instrukcji i dla Nano ponownie liczy tokeny wejściowe. W obu wariantach lokalnie sprawdza wynik.

Z opcją `--smart-grouping` przed wysłaniem nowej grupy Genesis szacuje rozmiar odpowiedzi na podstawie liczby spodziewanych faktów, relacji, cytatów i obiektów. Gdy szacunek przekracza rezerwę odpowiedzi wybranego profilu, dzieli grupę według sekcji, bloków lub pełnych wierszy tabeli. Zachowuje pierwotne granice partii w liczniku postępu oraz wcześniejsze wyniki. W SDK rezerwę wskazuje `ProcessOptions.AnswerBudget`, np. `ai.AnswerTokenBudget`. Bez znanej rezerwy ten dodatkowy podział jest wyłączony.

Przy `finish_reason=length` Genesis odrzuca urwaną odpowiedź i od razu dzieli partię ekstrakcji. Zapisuje decyzję w pliku `.split`, dzięki czemu wznowienie nie wysyła ponownie całej grupy. Jeśli pozostaje jeden niepodzielny blok lub wiersz, trafia do skonfigurowanego modelu ratunkowego (dla Nano do profilu `extreme`). Bez takiej możliwości Genesis zgłasza blokadę. Zwykłe błędy walidacji przy pełnej odpowiedzi zachowują dotychczasową procedurę naprawy.

W trybie zgodności z opcją `--skip-verification` obowiązuje dotychczasowa ścieżka. Jeżeli walidator wskaże konkretną wzmiankę lub cytat w obrębie znanego bloku, model w trybie `low` proponuje dosłowną poprawkę. Druga próba obejmuje tylko ten fragment i korzysta z głównych ustawień ekstrakcji. Genesis sprawdza dopasowanie do źródła i ponownie waliduje całą odpowiedź. Korekta nie może zmienić faktu, wskazania bloku ani relacji. Niejednoznaczny wynik zatrzymuje daną partię. Osobny plik `.citation` zawiera niezatwierdzoną odpowiedź do wznowienia, usuwaną po zapisie poprawnej partii. Maksymalnie cztery poprawki w jednej partii przypadają na przebieg. Pozostałe błędy, np. nieczytelny JSON, podlegają standardowej procedurze ponawiania.

Limity wywołania w tym trybie wynoszą 5 minut na plan, kontrolę kompletności lub korektę i 25 minut na ekstrakcję oraz uzupełnienie wskazanych bloków. W SDK `analyze.knowledge.coverage` wskazuje pomocnika do [kontroli kompletności](models.md#kontrola-kompletności). Wymaga `PreferLow`, weryfikacji oraz odrębnych poziomów `easy` i `hard`. Wszystkie te wywołania korzystają ze wspólnej puli workerów. Ekstrakcja `easy` i kontrola kompletności współdzielą rezerwację dla lekkich zadań. [Adaptacyjny dobór wysiłku](models.md#adaptacyjny-poziom-rozumowania) i `--prefer-low` są domyślnie włączone dla dostawcy i działają niezależnie od liczby workerów. Nadal działa anulowanie i limit równoległości. Dla SDK wybór `SmartGrouping` pozwala też wskazać dostawcę `analyze.knowledge.assistant` z tym samym językiem i dostawcą. Domyślnie SDK używa przekazanej funkcji ekstrakcji.

### Zbiorcza weryfikacja po ekstrakcji

W trybie dostawcy `genesis process` domyślnie wykonuje `knowledge.verify` po ekstrakcji dokumentów i przed przeglądem tożsamości. `--until knowledge` oraz krok ekstrakcji z `--next` obejmują weryfikację. `process --dry-run` pokazuje ją w planie. W SDK włącz `ProcessOptions.VerifyKnowledge`. Pojedyncze polecenie `analyze` i protokół agenta zachowują dotychczasową walidację.

1. Genesis sprawdza schemat odpowiedzi, powiązania i zakres bloków. Odpowiedzi robocze zapisuje w `.genesis/analysis/*.draft`. Przy wznowieniu odczytuje także zgodne starsze odpowiedzi i oczekujące naprawy `.citation`. Błąd formy gramatycznej pozostaje do weryfikacji.
2. Lokalny kod wyszukuje jednoznaczne wystąpienia, uwzględniając część różnic fleksyjnych i typograficznych. Nazwa obiektu może mieć formę „wniosek o dofinansowanie”, a wzmianka formę „wniosku o dofinansowanie”. Weryfikator ocenia znaczenie do 20 ustaleń w grupie, na podstawie przydzielonych bloków. Szczegóły opisuje [konfiguracja System One](models.md#system-one-i-weryfikacja-wiedzy).
3. Genesis sprawdza dosłowne położenie dowodu w oryginalnym źródle, zakres wierszy i wybrane ograniczenia liczbowe. Model może wskazać tekst cytatu i formę wystąpienia. Nie może przepisać wartości faktu ani zmienić końców relacji.
4. Do propozycji trafiają pozycje `verified` i `corrected`. Raport `knowledge/reviews/<SHA>/verification.json` obejmuje też `ambiguous`, `contradicted`, `unsupported` i przypadki odłożone z powodu zależności. Zawiera treść niepotwierdzonych propozycji. Wykorzystuj go tylko do audytu. Brak poprawnej odpowiedzi dostawcy może zatrzymać weryfikację. Wznowienie korzysta z zapisanych odpowiedzi i decyzji.

Po zmianie profilu weryfikatora można sprawdzić ponownie jedną oczekującą propozycję, łącznie z odłożonymi ustaleniami.

```sh
genesis process --workspace library --reverify SHA_OCZEKUJACEJ_PROPOZYCJI --workers 8
```

Potrzebne są oryginalny raport, lokalny zapis `.genesis/analysis/*.extracted` oraz aktualne źródło, struktura i schemat. Zgodne decyzje `.verdict` można wykorzystać ponownie. Zmiana wyniku tworzy nową propozycję i oznacza poprzednią jako zastąpioną. Polecenie nie zatwierdza wiedzy. Nie działa na zatwierdzonych ani już zastąpionych propozycjach.

### Wznowienie ekstrakcji artefaktów

Przy wznowieniu pełnego przebiegu Genesis sprawdza, czy poprzednia ekstrakcja zostawiła częściowe wyniki dla tej samej rewizji i struktury. W takim przypadku kończy ekstrakcję przed oceną nowych pól wykrytych w gotowych propozycjach. Nadal najpierw sprawdza nowe źródła i oczekujące decyzje dotyczące schematu. Zmiana schematu, wejścia lub instrukcji może spowodować ponowne przetworzenie niezgodnych partii. Aby przejść na inny model i dopuścić zgodne wyniki poprzedniego, skonfiguruj [wznowienie po zmianie profilu](models.md#zmiana-modelu-podczas-ekstrakcji-wiedzy).

Po usunięciu przyczyny przerwania uruchom ponownie `genesis process --workspace library --until knowledge --workers 8` z ustawieniami partii użytymi podczas ekstrakcji. Genesis odtwarza zapisane podziały i ponownie waliduje zapisane odpowiedzi. Jeśli struktury dokumentów mają już zatwierdzony schemat, `--until knowledge` odkłada ocenę nowych pól wykrytych w propozycjach do pełnego przebiegu. Zachowuje przy tym wymóg skanowania nowych struktur i recenzji oczekujących zmian schematu.

1. Po błędzie walidacji model podstawowy ponawia zadanie ze wskazaniem błędu. Przykładowo `mentions[2]` oznacza trzecią wzmiankę. Model dostaje oryginalny zakres źródła i wskazówki do poprawy.
2. Genesis automatycznie dzieli trudne partie według sekcji, bloków lub wierszy tabeli. Zachowuje osobno każdą poprawną część.
3. Gdy dalszy podział jest niedostępny, po dwóch nieudanych próbach lub przekroczeniach czasu [model zapasowy](models.md#model-zapasowy-dla-ekstrakcji) dostaje jedną próbę. Genesis stosuje te same reguły walidacji. Jeżeli wynik nadal jest błędny, oznacza tę część jako `blocked` i kończy pozostałe niezależne zadania.

`status --watch` pokazuje w wierszu `FALLBACK` model, liczbę poprawnych odpowiedzi względem liczby wywołań i liczbę odpowiedzi odzyskanych z pamięci podręcznej. Klawisz `b` otwiera szczegóły blokad. W `.genesis/analysis/<ticket>.failures` znajdziesz numer partii, dokument, pierwszy blok, ewentualny zakres wierszy, model i przyczynę odrzucenia dla prób danego zadania. Plik pomija cytaty i odrzucone odpowiedzi. Zatwierdzony przez walidator wynik ma osobny wpis w pamięci podręcznej, a [metadane przebiegu](GenesisSchemas/run/README.md) wskazują model, który go wygenerował.

### Wznowienie Relation Discovery

```bash
genesis process --provider codex --workers 8 --discovery-fallback
genesis status --watch
```

Podgląd uruchom w drugim terminalu. Przy wznowieniu zachowaj ustawienia modelu podstawowego i ten sam sposób uruchomienia. `process` może korzystać ze wskazówek indeksów, więc osobna komenda `knowledge discover` może przygotować inne zadania. Genesis ponownie waliduje zapisane odpowiedzi. Jeżeli zgadzają się wejście, model, instrukcje i schemat, nie wysyła tych zadań do dostawcy.

Domyślnie Genesis sprawdza też [wyniki pojedynczych porównań](GenesisSchemas/discovery/README.md#ponowne-użycie-porównań), w tym porównań bez nowych relacji. Wiersz `LOCAL` w podglądzie pokazuje, ile porównań odtworzono (`discovery.reused_comparisons`). Liczba grup w planie obejmuje także te, które mogą zostać obsłużone z pamięci. Zmiana składu grupy może wymagać nowej recenzji jej propozycji.

Gdy model zwróci nieprawidłową propozycję, dostaje jedną próbę poprawki z informacją o błędzie. Kolejna porażka lub przekroczenie czasu uruchamia podział, jeśli jest możliwy. Najpierw rozdziela połączone porównania. W pojedynczym porównaniu Genesis dzieli sąsiadów wspólnego artefaktu po stronie jednego dokumentu, zachowując po drugiej stronie komplet przesłanek. Grupa może zostać podzielona najwyżej dwukrotnie wzdłuż każdej gałęzi, do czterech części. Po scaleniu odpowiedzi i usunięciu duplikatów następuje niezależny przegląd. Recenzent otrzymuje propozycje z jednej grupy razem, aby móc porównać konkurencyjne wnioski.

Opcja `--discovery-fallback` w `process` i `knowledge discover` umożliwia dodatkową próbę [modelem z profilu `knowledge.verify`](models.md) u tego samego dostawcy. Domyślnie jest wyłączona. Dotyczy wyłącznie części bez dalszego podziału i recenzji, po dwóch nieudanych próbach. Może zwiększyć koszt. Oba modele dzielą limit workerów. Zmiana modelu przez `--model` dla całego procesu może ograniczyć wykorzystanie pamięci podręcznej.

W `status --watch` sprawdź liczbę ponowień, podziałów i wywołań modelu zapasowego. Przy blokadzie `blocked[].part` wskazuje gałąź podziału (np. `LR`), a `detail` wyjaśnia odrzucenie. Szczegóły prób dla danego zadania zapisują się w `.genesis/analysis/<ticket>.failures` z nazwą modelu i etapem, bez odrzuconych odpowiedzi i cytatów. Kody błędów obejmują m.in. nieznany identyfikator dowodu, użycie wspólnego artefaktu jako końca relacji i brak potwierdzenia po obu stronach.

### Wznowienie Structural Discovery

Przy ponownym uruchomieniu z tym samym modelem Genesis sprawdza [zapisane oceny poszczególnych kart](GenesisSchemas/structural-discovery/README.md#grupowanie-i-ponowne-użycie-ocen). Jeśli zmieniła się tylko grupa nadrzędna jednego pola, pozostałe pola o niezmienionych danych mogą zachować swoje propozycje i recenzje. Wiersz `LOCAL` w podglądzie pokazuje liczbę odtworzonych ścieżek (`synthesis.reused_paths`). Nowy stan wiedzy nadal wymaga wspólnej recenzji hierarchii i osobnej weryfikacji zaproponowanych zmian.

### Wznowienie Temporal

Po dodaniu dokumentu lub nowej wersji Genesis może [ponownie wykorzystać wyniki](GenesisSchemas/temporal/README.md#ponowne-użycie-wyników) niezmienionych fragmentów i oceny niezależnych grup zdarzeń. W `status --watch` wiersz `LOCAL` pokazuje liczbę odtworzonych fragmentów (`synthesis.reused_windows`) i decyzji (`synthesis.reused_verdicts`).

Relacja wymaga dwóch zaakceptowanych zdarzeń. Gdy AI próbuje ją zatwierdzić mimo odrzuconego lub niejednoznacznego zdarzenia, Genesis zapisuje korektę w historii i kontynuuje pracę. W `watch` wiersz `TEMPORAL` pokazuje liczbę niejednoznacznych decyzji. [Reguły walidatora](GenesisSchemas/temporal/README.md#kiedy-niejednoznaczność-pozwala-kontynuować) określają również, kiedy po dwóch próbach można bezpiecznie uzupełnić brakującą decyzję.

Po dwóch błędach walidacji lub przekroczeniach czasu [Temporal](GenesisSchemas/temporal/README.md#automatyczna-naprawa-partii) dzieli partię automatycznie. Ekstrakcja dzieli tekst na granicach bloków. Recenzja zachowuje razem powiązane zdarzenia i ich dowody. Po naprawie `process` kontynuuje pracę w tym samym uruchomieniu. Mechanizm działa także bez `--adaptive-batching`.

Jeśli poprzedni proces zakończył się statusem `blocked`, powtórz tę samą komendę z tym samym modelem. Zachowaj sposób uruchomienia, ponieważ `process` może dodawać kontekst z indeksów. Podgląd uruchom w drugim terminalu.

```bash
genesis process --provider codex --workers 8 --adaptive-batching
genesis status --watch
```

W podglądzie `splits` liczy nowe podziały. W przypadku blokady `blocked[].part` wskazuje gałąź podziału, a `blocked[].detail` zawiera przyczynę odrzucenia. Szczegóły prób znajdziesz w `.genesis/analysis/<ticket>.failures`. Na początku recenzji liczba partii wzrasta o liczbę pierwotnych grup zawierających zdarzenia.

### Podział tabel i obsługa błędów

Podczas ekstrakcji Genesis automatycznie wydziela długie tabele z grupy sekcji. Rozpoznaje wyraźne końce wierszy w tabelach LaTeX (`longtable`, `tabular`, `tabular*`, `tabularx`) i w tabelach Markdown z separatorem nagłówka. Obsługuje tabele mieszczące się w jednym bloku. Gdy nie potrafi bezpiecznie wyznaczyć granic wierszy, pozostawia blok w całości. Tabele powyżej 24 rozpoznanych wierszy dzieli przed pierwszym zapytaniem na części po najwyżej 24 wiersze. Model dostaje również nagłówek jako kontekst. [Walidacja cytatów](GenesisSchemas/knowledge-batch/README.md) zachowuje oryginalny numer bloku i adresy bajtowe.

Po przekroczeniu czasu dostawcy Genesis dzieli partię między sekcjami, blokami lub wierszami tabeli. Przy niepoprawnej odpowiedzi najpierw daje modelowi jedną próbę korekty. Po drugiej nieudanej próbie stosuje podział, jeśli jest dostępny. Każda poprawna część zostaje zapisana osobno. Po wznowieniu Genesis odczyta również zgodne odpowiedzi ekstrakcji sprzed wprowadzenia strategii dla indeksów i tabel, ponownie sprawdzając cytaty i powiązania.

Pojedyncze żądanie, którego nie można już podzielić, dostaje jedną dodatkową próbę na końcu kolejki danego zadania. Pozostałe partie i dokumenty pracują dalej. Kolejka obsługuje grupową ekstrakcję i przegląd tożsamości, odkrywanie i przegląd relacji, a w trybie adaptacyjnym również porównania wydań. Anulowanie całego procesu, błędy logowania, zapisu i uszkodzone wyniki lokalne nadal przerywają pracę.

Po wyczerpaniu dostępnych prób Genesis zapisuje blokadę w `progress.tasks[].blocked` w lokalnym `.genesis/progress.gfb`. Przyczyna to `provider timeout` albo `invalid response`. Poprawne dokumenty mogą uzyskać własne kompletne propozycje. Po zakończeniu niezależnych zadań `progress.phase` przyjmuje wartość `blocked`, polecenie kończy się błędem, a Go zwraca `analysis.ErrBlocked` rozpoznawalny przez `errors.Is`. Genesis nie publikuje niekompletnej propozycji i nie przechodzi do następnego etapu. Po sprawdzeniu przyczyny ponów tę samą komendę. Nowe uruchomienie wczyta zapisane odpowiedzi i odnowi limit prób dla brakujących części.

Przegląd tożsamości domyślnie ocenia niezależne grupy w jednej propozycji równolegle do limitu `--workers`. Model ponownie ocenia tylko te kolizje między decyzjami, dla których pozostaje przynajmniej jeden dopuszczalny cel scalenia. Zatwierdzanie kolejnych propozycji nadal odbywa się po kolei.

## Agent i interfejs

```bash
genesis process --workspace library --prepare
genesis process --workspace library --submit answer.json --ticket "$TICKET"
```

Przekaż agentowi `task.prompt` oraz `task.schema`. Zapisz sam wynik JSON i użyj całego `task.ticket`. Powtarzaj `--submit`, dopóki wynik zawiera `task`. Opcjonalne `--parallel` przy obu wywołaniach udostępnia podział analizy na części. Zachowaj te same parametry. Przy zmianie danych przygotuj bieżące zadanie od nowa. `--prepare` może opublikować gotowe etapy lokalne. Do samego podglądu służy `plan`.

Akcje Go `status`, `plan`, `knowledge.discover`, `knowledge.temporal`, `knowledge.temporal-discovery`, `knowledge.reconcile`, `knowledge.delta` i `process` są w `genesis.skills.json`. Przekazanie `nil` do `genesis.Invoke` jako funkcji generującej umożliwia wymianę z agentem. Przy `workers > 1` funkcja dostarczona przez aplikację musi dopuszczać współbieżne wywołania.
