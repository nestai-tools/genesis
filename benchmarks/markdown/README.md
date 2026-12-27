# Testy wyszukiwania i budowy dokumentów

Pomiary z 27 grudnia 2026 r. obejmują działający program Genesis i klienta Grantozy. [Procedura budowy](#odtworzenie) i pliki wynikowe pozwalają sprawdzić, co zmieniło się po przejściu na [SQLite FTS5 Trigram](../../docs/markdown.md) i [FlatBuffers](../../docs/flatbuffers.md).

## GRIEG · zestaw testowy i interpretacja

- GRIEG v2 zawiera 39 źródeł, 518 sekcji i 10 843 bloki. Przed pomiarem skrypt weryfikuje tekst każdego bloku w plikach Markdown względem wskazanego zakresu bajtów ekstrakcji. Sprawdza też cytaty zwrócone przez program.
- [20 zapytań](grieg.json) obejmuje 18 pytań po polsku i angielsku oraz 2 kontrole bez oczekiwanego wyniku. Pytanie jest zaliczone, gdy wynik zawiera co najmniej jeden wskazany blok z każdej wymaganej grupy. Pytania 17 i 18 wymagają dwóch grup. Używamy pierwotnego zestawu dowodów, wspólnego z [wcześniejszą serią pomiarów](history/grieg-results.csv).
- `retrieve` zwraca najwyżej 5 bloków. `ask --prepare` przygotowuje zadanie do wysłania i może wybrać do 64 bloków. Te komendy mają różne limity, dlatego porównujemy silniki w obrębie każdej komendy. Trafność dotyczy znalezionych źródeł. Test nie ocenia odpowiedzi generowanych przez AI.
- Każde pytanie rozpoczyna nowy proces CLI. Czas biegnie od uruchomienia do odkodowania wyniku przez Pythona. W CSV są też osobno `cli_ms` i `decode_ms`. Nie wliczamy walidacji wyników przez test. Kolejność pytań oraz wariantów jest mieszana, z ustalonym ziarnem. Dane pozostają w zwykłej pamięci podręcznej systemu plików.
- Każdy wariant ma 100 prób, po pięć powtórzeń każdego pytania. Raportujemy medianę oraz 95. wynik w uporządkowanej rosnąco setce. Szybkość zależy m.in. od dysku, treści dokumentów i rozmiaru wyników. Zestaw służył również do dostrajania rankingu, więc wynik należy zweryfikować na kolejnych naborach.

## Porównanie wyszukiwania z poprzednim silnikiem

[Skrypt porównawczy](compare.py) · [400 pomiarów](results/ranking.csv) · [Wyniki każdego z 20 pytań](questions.md)

| Wywołanie CLI | Silnik i odpowiedź | Mediana | p95 | Pełne dowody | Poprawny brak trafień |
| --- | --- | ---: | ---: | ---: | ---: |
| `retrieve --limit 5` | FastRAG, JSON | 461,90 ms | 520,30 ms | 13/18 | 1/2 |
| `retrieve --limit 5` | SQLite, FlatBuffers | 38,77 ms | 53,66 ms | 18/18 | 2/2 |
| `ask --prepare` | FastRAG, JSON | 536,88 ms | 604,81 ms | 17/18 | 1/2 |
| `ask --prepare` | SQLite, FlatBuffers | 70,84 ms | 88,89 ms | 18/18 | 2/2 |

Nowe wyszukiwanie pięciu bloków trwało o 91,6% krócej, a przygotowanie paczki o 86,8% krócej. SQLite wygrał czasowo we wszystkich 100 parach dla każdej z dwóch komend. Wyniki kontroli dowodów były stałe we wszystkich pięciu rundach. W starszej wersji w pierwszej piątce brakowało wymaganych dowodów dla pytań 3, 12, 14, 17 i 18. Dawny silnik zwrócił również trafienia dla nieistniejącego identyfikatora z pytania 20.

Oba programy korzystały z kopii pełnego GRIEG v2 z historycznymi rekordami źródeł. Zmieniły się wyszukiwarka, ranking, weryfikacja i format odpowiedzi. Wynik obejmuje ich łączny efekt. Test wcześniejszego silnika korzystał z zachowanej binarki sprzed wycofania rozszerzenia i gotowego indeksu. Sprawdziliśmy sumy jego plików po wykonaniu testu.

## Ten sam program i inny format odpowiedzi

[Test na pełnej projekcji](grieg.py) · [800 pomiarów](results/grieg.csv)

Ta seria wykorzystuje nowy program i jeden zbiór źródeł z historycznymi rekordami. W każdej próbie porównujemy całe odkodowane obiekty w obu protokołach. Dodatkowo porównujemy ścieżki, numery wierszy i ich tekst pomiędzy silnikami wyszukiwania dosłownego.

| Operacja | JSON, mediana / p95 | GNS1, mediana / p95 | Odczyt w Pythonie, JSON / GNS1 |
| --- | ---: | ---: | ---: |
| Dosłownie przez `rg` | 139,68 / 787,82 ms | 134,58 / 771,15 ms | 0,139 / 1,053 ms |
| Dosłownie przez SQLite | 51,28 / 80,98 ms | 51,88 / 80,29 ms | 0,140 / 1,058 ms |
| Pięć bloków źródłowych | 38,21 / 49,58 ms | 38,81 / 48,90 ms | 0,089 / 0,490 ms |
| Przygotowanie pytania | 69,40 / 86,82 ms | 71,27 / 86,59 ms | 0,162 / 0,363 ms |

Dla wyszukiwania dosłownego obowiązywał limit 50 wierszy. Obie metody wskazały te same wyniki we wszystkich 20 przypadkach i powtórzeniach. Z GNS1 mediana czasu w SQLite była o 61,5% niższa. Zależało to od frazy. Przy limicie 50 trafień ripgrep miał krótszą medianę w 8 z 20 przypadków, a FTS5 w 12 z 20. Na przykład „OSF” zajęło w ripgrep 29,18 ms, a w SQLite 32,03 ms. Przy „ZEFIR-99887” było to odpowiednio 758,93 ms i 17,67 ms. Przy braku wyniku ripgrep musi przeczytać wszystkie objęte pliki. To przydatny tryb kontroli po ręcznych zmianach tekstu, zanim indeks zostanie odświeżony.

Sam format odpowiedzi ma niewielki wpływ na czas tych wywołań CLI. Standardowa biblioteka Pythona odkodowała JSON szybciej niż klient GNS1, który przechodzi i sprawdza każdą tabelę. Przy pięciu blokach mediana rozmiaru odpowiedzi wyniosła 2 758 B dla JSON i 4 160 B dla GNS1. Przy przygotowaniu pytania wielkości wynosiły odpowiednio 26 313 B i 26 112 B. GNS1 zachowuje typy oraz nazwy pól i nie gwarantuje zmniejszenia pliku.

## Kodowanie i odczyt wewnątrz Go

[Pomiary Go](results/go-bench.txt) · [Test paczki](../../internal/wire/records_test.go) · [Test długości pytania](../../analysis/prompt_size_test.go)

`BenchmarkPacket` używa 20 wyników, każdy z identyfikatorem, numerem, tekstem i oceną. To jedna paczka w pamięci, bez uruchamiania programu, SQLite, Pythona i modelu. Podajemy mediany z pięciu przebiegów po optymalizacji alokacji. W kolumnach są czas operacji i liczba alokacji na stercie.

| Operacja w Go | JSON | FlatBuffers GNS1 |
|---|---:|---:|
| Kodowanie do nowej tablicy bajtów | 30,46 µs / 2 | 42,91 µs / 3 |
| Zapis do strumienia, odbiornik `io.Discard` | 26,54 µs / 1 | 37,62 µs / 2 |
| Odczyt do nowego obiektu | 103,43 µs / 52 | 42,02 µs / 44 |

Odczyt GNS1 w Go trwał około 2,46 raza krócej. Zapis nadal kosztował więcej niż w JSON. Rozdzielenie tych pomiarów pozwala odróżnić czas odczytu rekordu w Go od czasu dekodowania odpowiedzi w Grantozie.

Podczas przygotowywania pytania Genesis sprawdza długość każdego proponowanego fragmentu po uwzględnieniu znaków specjalnych w formacie dostawcy. Poprzednio kodował w tym celu cały fragment do JSON. Dla jednego testowego fragmentu bezpośrednie liczenie znaków obniżyło medianę z 4,50 do 2,47 µs i liczbę alokacji z 3 do 0. Test jednostkowy sprawdza zgodność z faktycznym kodowaniem.

## Ten sam program i inny zapis na dysku

[Próba archiwów](archives.py) · [800 pomiarów](results/archives.csv)

Test buduje dwie niezależne kopie samych źródeł z 39 oryginałów i tych samych zatwierdzonych podziałów. W jednej zostawia metadane, ekstrakcje i struktury JSON. W drugiej zapisuje GNS1, aktualizuje odwołania do ekstrakcji i ponownie generuje Markdown oraz manifesty poleceniami Genesis. Każda kopia ma własną bazę SQLite. Test wymaga identycznego zbioru bloków i identycznej kolejności znalezionych adresów dla każdej pary. Zbiór pomija strony wiedzy i późniejszych przeglądów, dlatego czasy porównujemy tylko w tym zestawieniu.

| Polecenie i format odpowiedzi | Rekordy JSON | Rekordy GNS1 | Spadek mediany | Pary z krótszym czasem dla GNS1 |
| --- | ---: | ---: | ---: | ---: |
| `retrieve` → JSON | 37,27 ms | 35,63 ms | 4,4% | 67/100 |
| `retrieve` → GNS1 | 37,29 ms | 35,62 ms | 4,5% | 66/100 |
| `ask --prepare` → JSON | 65,61 ms | 63,49 ms | 3,2% | 73/100 |
| `ask --prepare` → GNS1 | 65,16 ms | 63,04 ms | 3,3% | 69/100 |

Wszystkie cztery pary zachowały kompletność 18/18 i puste wyniki 2/2. Po przejściu na FTS5 Genesis odczytuje rekordy tylko wybranych źródeł i sprawdza sumy kontrolne. Zmiana serializacji ma wtedy mniejszy wpływ na całość operacji.

## GRIEG v1 i v2 na zwykłych plikach

[Porównanie wydań](editions.py) · [800 pomiarów](results/editions.csv)

Oba wydania miały 39 tych samych plików wejściowych, sprawdzonych po SHA-256. W v1 korzystamy z ekstrakcji `01-sources/text/*.md`, w v2 z `documents/*/content.md`. Dla każdego wydania test umieszcza pliki w osobnym katalogu notatek, po jednym pliku na oryginał. Limit 1 000 wyników nie został osiągnięty.

| 39 plików, odpowiedź GNS1 | Mediana ripgrep | Mediana SQLite | Zgodne zapytania |
| --- | ---: | ---: | ---: |
| GRIEG v1 | 18,24 ms | 19,31 ms | 20/20 |
| GRIEG v2 | 18,05 ms | 19,09 ms | 20/20 |

W obu małych zbiorach bezpośredni ripgrep był nieco szybszy. W pełnym projekcie z dziesiątkami tysięcy dodatkowych stron przewagę uzyskał indeks. Dla 19/20 fraz oba wydania wskazały ten sam zbiór plików. Dla frazy „Partnership Agreement” było to 10 oryginałów w v1 i 11 w v2. W jednym z wcześniejszych plików separator kolumn rozdzielał słowa, a w późniejszym tworzyły ciągłą frazę.

## Koszt budowy indeksu

[Pomiar projekcji](project.py) · [wyniki](results/build.csv)

| Zakres GRIEG v2 | Pliki MD | Nagłówki | Odsyłacze | Baza | Pełna budowa | Odświeżenie bez zmian |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Źródła i opublikowane sekcje | 618 | 13 071 | 1 615 | 15,39 MB | 4,96 s | 0,132 s |
| Cały projekt z kartami i widokami | 46 667 | 144 277 | 519 955 | 111,84 MB | 63,51 s | 1,858 s |

Każdy wiersz to jedna odbudowa i mediana pięciu synchronizacji na już gotowych plikach. Obie bazy zawierają te same 10 843 bloki źródłowe. Podczas synchronizacji Genesis wykorzystał wszystkie 39 wcześniejszych struktur i nie przepisał żadnej strony. Obie bazy przeszły `quick_check` i `foreign_key_check`. Czas przygotowania kopii projektu jest poza pomiarem.

W normalnym przebiegu zapis kolejnego dokumentu aktualizuje tylko jego bloki i zmienione strony. Pełna odbudowa służy m.in. do odtworzenia utraconego indeksu. Lokalna projekcja czyta tekst i zapisuje pozycje, terminy i zależności. Nie wymaga wywołań modelu.

## Cztery strony od struktury do chronologii

[Dokument PDF](latarnia.pdf) · [tekst źródłowy](latarnia.html) · [test](pipeline.py) · [wyniki 22 przebiegów](results/pipeline.json)

| Mediana z 11 par | v0.2.9 | SQLite + FlatBuffers |
| --- | ---: | ---: |
| Rozpoznanie struktury i publikacja | 0,150 s | 0,215 s |
| Wznowienie aż do zakończenia analizy | 1,025 s | 1,178 s |
| Oba polecenia razem, mediana sum | 1,175 s | 1,420 s |
| Wyszukanie odpowiedzi po samej strukturze | brak zatwierdzonej wiedzy dla `ask` | zweryfikowany cytat w bloku 38, strona 4 |

Na tym przykładzie dodatkowa praca lokalna kosztowała około 0,246 s, czyli 20,9%. Mediana sum nie musi być sumą median. Operacje inicjalizacji, importu, planowania, pytań testowych i sprawdzenia wyniku są mierzone osobno. Test uruchamia `process --until structure`, a potem `process`. Zmienia kolejność wersji po każdej parze. Nowa wersja zapisuje też indeks 219 stron z 1 480 odsyłaczami.

[Testowy dostawca](replay.py) zwraca lokalne [zapisane odpowiedzi](replies) i dopasowuje identyfikatory źródeł chronologii do danego zadania. Genesis wykonuje prawdziwy import PDF, zapis Git, planowanie, walidację, przegląd i budowę widoków. Czas oczekiwania na model i jakość jego samodzielnych odpowiedzi nie są tutaj mierzone. Na tej podstawie nie można przewidzieć, ile potrwa ponowna analiza GRIEG z modelem.

Wyniki były zgodne we wszystkich parach.

- Tekst obejmował 2 783 bajty z czterech stron. Układ 43 bloków w 6 sekcjach, zakresy, elementy tabel i 14 sprawdzanych wartości były zgodne.
- Obie wersje utworzyły 34 obiekty, 42 wzmianki, 40 twierdzeń, 26 relacji, 41 cytatów, 10 zdarzeń, 3 powiązania czasowe i 138 stron widoku.
- Porównanie sprawdza treść i końce relacji po zastąpieniu lokalnych identyfikatorów skrótami zawartości. Wspólny SHA-256 wyniku semantycznego to `198dcf9a004d8512a47fa37281046c9c68f1a81f6469beb70e1be2beb00ebccd`. Pliki binarne i historyczne mają odrębne sumy kontrolne.

### Migracja

Test dodatkowo otwiera kopię z v0.2.9, inicjuje SQLite, sprawdza odbudowę z Git i publikuje widoki w nowym formacie. Ponownie użyto 137 ze 138 stron. Zmienił się odsyłacz do manifestu na stronie głównej. Walidacja przeszła także po połączeniu obu formatów w historii. Po podmianie wydania wcześniejszy dokument zniknął z wyszukiwania bieżącego. Odczyt historycznych danych i wszystkich 41 cytatów pozostał dostępny.

### Migracja pełnego GRIEG v2

[Próba migracji](upgrade.py) tworzy prywatną kopię źródeł i ukończonej analizy w tymczasowym repozytorium Git. Najpierw buduje indeks SQLite. Plan pełnej analizy wskazał tylko jeden krok, `project.knowledge`. Po jego wykonaniu Genesis ponownie wykorzystał 26 431 z 26 432 stron widoków. Zmieniła się strona `projections/index.md` oraz nazwa i format jej manifestu. Test sprawdził listę zmian w Git i zgodność pierwotnego manifestu z poprzednim commitem.

Następny plan zakończył się stanem `ready`. Wszystkie 39 wydań, licznik aktywnych dowodów, 8 175 obiektów, 13 063 wzmianki, 23 125 twierdzeń, 11 275 relacji i 12 702 dowody pozostały zgodne. Kolejne `project sqlite` nie dopisało ani nie usunęło stron. Test nie zmienia oryginalnego projektu.

## Powtórzenie całego testu

Druga seria używa tych samych pytań, źródeł i scenariuszy po ograniczeniu alokacji kodeka w Go. [Pliki pomiarowe](results/repeat) zawierają kolejnych 2 800 pomiarów zapytań, 12 pomiarów projekcji i 11 par przebiegów z PDF. Poniżej podajemy mediany drugiej serii. Rozrzut między seriami obejmuje także zmiany obciążenia komputera.

| Pomiar | Wariant odniesienia | Wariant porównywany |
| --- | ---: | ---: |
| Pięć trafień, dawny silnik → SQLite | 466,23 ms | 40,06 ms |
| Przygotowanie odpowiedzi, dawny silnik → SQLite | 539,19 ms | 71,68 ms |
| Fraza, pełny projekt, ripgrep → FTS5 | 139,91 ms | 53,30 ms |
| Pięć trafień, odpowiedź JSON → GNS1 | 39,10 ms | 39,37 ms |
| Przygotowanie odpowiedzi, JSON → GNS1 | 70,78 ms | 70,17 ms |
| Pięć trafień, rekordy JSON → GNS1, odpowiedź GNS1 | 37,52 ms | 36,03 ms |
| Przygotowanie odpowiedzi, rekordy JSON → GNS1, odpowiedź GNS1 | 64,21 ms | 61,97 ms |
| Lokalny przebieg na czterech stronach, v0.2.9 → nowy program | 1,210 s | 1,443 s |

Zgodność dowodów, liczby trafień i wynik kontroli negatywnych pozostały takie same dla każdej kombinacji pytania i wariantu. W obu seriach zmiana wyszukiwarki miała dużo większy wpływ na czas niż zmiana formatu. Nie ma podstaw do przeliczania tych proporcji na godziny pracy dostawcy AI.

## Odtworzenie

Maszyna pomiarowa pracowała pod Linuksem na AMD Ryzen 7 1700. Użyto Go 1.25.3, `CGO_ENABLED=0`, `GOMAXPROCS=6` i ripgrep 16. Testy były wykonywane osobno, bez równoległych testów obciążeniowych.

Do odczytania zestawu wyników wystarczy Python od wersji 3.10. Nie są potrzebne oryginalne dokumenty GRIEG.

```sh
python3 benchmarks/markdown/report.py
python3 benchmarks/markdown/report.py --questions
python3 benchmarks/markdown/report.py benchmarks/markdown/results/repeat
```

Do powtórzenia testów z katalogu Genesis przygotuj ścieżkę do klienta Grantozy z plikiem `genesis_wire.py`. Na potrzeby PDF program używa Git i narzędzi Poppler. Przykład poleceń dla Linuksa zakłada dostępność tagu `v0.2.9` lokalnie.

```sh
export CGO_ENABLED=0 GOMAXPROCS=6 PYTHONDONTWRITEBYTECODE=1
B=benchmarks/markdown
C=../grantoza/skills/grants/scripts
T=$(mktemp -d)
mkdir "$T/old"
git archive v0.2.9 | tar -x -C "$T/old"
(cd "$T/old" && go build -trimpath -buildvcs=false -o "$T/before" ./cmd/genesis)
go build -trimpath -buildvcs=false -o "$T/after" ./cmd/genesis
python3 "$B/pipeline.py" --before "$T/before" --after "$T/after" \
  --client "$C" --repeat 11 --out "$T/pdf"
go test -run '^$' -bench 'Packet|PassageBudget' -benchmem -count 5 ./internal/wire ./analysis
```

Pozostałe testy wymagają lokalnych danych. Do raportu dołączone są tylko pytania, adresy wzorcowych bloków i pomiary. Ustaw `V1` i `V2` na katalogi dwóch wydań naboru. Użyj kopii w odrębnych katalogach tymczasowych. Test odtworzenia archiwów wymaga dawnych rekordów JSON v2 sprzed publikacji nowych wydań.

```sh
for scope in sources full; do
  git init -q "$T/$scope"
  mkdir -p "$T/$scope/.genesis"
  cp "$V2/genesis.init.json" "$T/$scope/"
  for d in sources projection-inputs documents; do
    cp -a "$V2/$d" "$T/$scope/"
  done
done
for d in schemas knowledge projections notes; do
  if [ -d "$V2/$d" ]; then cp -a "$V2/$d" "$T/full/"; fi
done
python3 "$B/project.py" "$T/sources" "$T/full" "$T/after" "$C" "$T/build.csv"
python3 "$B/grieg.py" "$T/full" "$T/after" "$C" "$T/grieg.csv"
python3 "$B/archives.py" "$T/full" "$T/after" "$C" "$T/archives.csv"
python3 "$B/editions.py" "$V1" "$V2" "$T/after" "$C" "$T/editions.csv"
python3 "$B/upgrade.py" "$T/full" "$T/after" "$C"
```

Do bezpośredniego porównania z dawnym silnikiem potrzeba zachowanej binarki z tym rozszerzeniem i osobnej kopii tego samego projektu z gotowym dawnym indeksem. W zmiennych `LEGACY_BIN` i `LEGACY_COPY` wskaż te dwa zasoby. Test jedynie odczytuje wyniki.

```sh
python3 "$B/compare.py" "$LEGACY_COPY" "$T/full" "$LEGACY_BIN" "$T/after" "$C" \
  "$T/ranking.csv" --previous-search=--fast-rag
cp "$T/pdf/result.json" "$T/pipeline.json"
python3 "$B/report.py" "$T"
```
