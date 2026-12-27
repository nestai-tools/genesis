# GRIEG-v2 · 20 pytań do 39 dokumentów

Pomiar z 27 grudnia 2026 r. na kopii lokalnego naboru. **Planowanie i graf pomogły dotrzeć do dodatkowych źródeł, ale wydłużyły oczekiwanie na odpowiedź.** W obu wariantach co najmniej jeden wzorcowy blok dla każdej wymaganej części pytania trafił do modelu. Różnice pojawiły się przy wyborze cytatów i sprawdzaniu odpowiedzi.

## Pełna odpowiedź z modelem

[Zestaw pytań i wzorcowe adresy](../markdown/grieg.json) obejmuje 18 pytań z materiałem źródłowym oraz dwie próby braku podstawy. SOL (`gpt-6.2-sol`, Codex, `medium`, język odpowiedzi `pl`) wykonywał oba warianty na tym samym zbiorze. Każde pytanie przechodziło raz przez każdy wariant, kolejność zmieniała się co pytanie. [Wyniki 40 prób](results/grieg-v2.csv) zawierają również odrzuconą odpowiedź. Przerwaną próbę wstępną z niedostępnym grafem wykluczono przed właściwym pomiarem.

| Miara | `ask --markdown` | `ask --hybrid` |
| --- | ---: | ---: |
| Mediana całości | 6,455 s | 14,121 s |
| Łącznie 20 prób | 150,181 s | 289,870 s |
| Mediana planowania przez AI | 0 s | 5,614 s |
| Mediana pracy lokalnej | 0,092 s | 1,249 s |
| Mediana generowania odpowiedzi | 6,360 s | 7,389 s |
| Mediana szacowanych tokenów źródłowych | 4 966,5 | 7 780 |
| Pytania z kompletem wzorcowych bloków w kontekście | 18/18 | 18/18 |
| Odpowiedzi po walidacji cytatów | 17/18 | 18/18 |
| Pytania z cytatami obejmującymi wszystkie wzorcowe grupy | 14/18 | 15/18 |
| Cytaty sprawdzone niezależnie w ekstrakcji | 55/55 | 70/70 |
| Poprawna informacja o braku podstawy | 2/2 | 2/2 |

Mediany liczone są osobno dla 20 prób, więc nie sumują się do mediany całości. Dwa braki wyników mają czas generowania odpowiedzi równy zero. Pomiar obejmuje `analysis.Ask` w Go wraz z uruchomieniem CLI dostawcy. Nie obejmuje budowy grafu, interfejsu Grantozy, zapisu wyników ani dodatkowego sprawdzenia cytatów przez test. Oba warianty korzystają z automatycznego budżetu do 12 000 tokenów. Seria z modelem odbyła się przed opisaną niżej optymalizacją kontroli lokalnych.

**W pytaniu 7** wariant bez planu wskazał cytat, którego nie dało się jednoznacznie odnaleźć w zadanym bloku. Genesis odrzucił odpowiedź. Wariant z planem dostarczył trzy sprawdzone cytaty. **W pytaniu 18** obie metody wskazały podstawę odpowiedzi zarówno o złożeniu wniosku, jak i logowaniu użytkowników zagranicznych.

Wzorzec to grupy dopuszczalnych par dokument–blok. Pokrycie wymaga przynajmniej jednej pary z każdej grupy. Pytania 17 i 18 wymagają po dwie grupy. Dla cytatów końcowych kompletnego pokrycia zabrakło przy pytaniach 3, 7, 9 i 14 w pierwszym wariancie oraz 1, 3 i 14 w drugim. Istnieją równoważne fragmenty poza listą wzorcową. Test sprawdza tekst, rewizję, sumę źródła i przesunięcia bajtowe. Samo dopasowanie cytatu nie potwierdza poprawności interpretacji. Jeden przebieg z modelem nie rozstrzyga o stałej przewadze jakościowej.

## Oddzielny pomiar udziału Neo4j

Trzy powtórzenia każdej z 20 par na tych samych [zapisanych planach](results/grieg-plans.gfb). Bez wywołań modelu. W każdym powtórzeniu narzędzie najpierw przygotowuje zadanie planowania, a następnie przekazuje odpowiedź planisty z biletem. Mierzy czas do przygotowania zadania odpowiedzi. Kolejność wariantów jest naprzemienna. Proces testowy może wskazać nieistniejącą konfigurację usługi na czas jednej próby. Kontener i dane pozostają bez zmian.

| Mediana z median poszczególnych pytań | SQLite i Markdown | SQLite, Markdown i Neo4j |
| --- | ---: | ---: |
| Przed zmianą kontroli lokalnych | 606,0 ms | 1190,5 ms |
| Po zmianie | 350,0 ms | 825,5 ms |
| Pokryte wzorcowe grupy | 20/20 | 20/20 |
| Cytaty z pełnej odpowiedzi hybrydowej możliwe do odnalezienia w wybranych blokach | 61/70 | 70/70 |

[Seria kontrolna](results/replay-control.csv) wykonuje dwa pełne sprawdzenia drzewa Git oraz kolejno weryfikację Neo4j i odczyt relacji. [Wersja końcowa](results/replay-final.csv) najpierw sprawdza zapisane drzewa Git, przed wykorzystaniem trafień wykonuje pełną kontrolę katalogu roboczego i równolegle waliduje graf oraz odczytuje powiązania. Skróty list adresów w kolejności przekazania do modelu są zgodne we wszystkich 60 parach między wersjami. Szybkość zależy też od obciążenia komputera i pamięci podręcznej.

W 18 pytaniach graf wskazał łącznie 328 przekazanych bloków, wliczając wspólne trafienia z FTS5. W porównaniu ze stałym planem bez grafu do kontekstu weszło 238 dodatkowych adresów, a 422 inne wypadły z budżetu. Te liczby sumują wystąpienia na pytanie. Dziewięć z 70 cytatów z pierwotnego przebiegu miało adres dostępny wyłącznie w wariancie z grafem. Siedem z nich dotyczyło raportów. Wiele cytatów może pochodzić z jednego bloku. Model mógłby odpowiedzieć na podstawie innych źródeł, gdyby nie otrzymał tych adresów.

## Wyniki poszczególnych pytań

Pierwszy wariant korzysta z jednego zadania odpowiedzi, drugi z planu i odpowiedzi. Ostatnia kolumna dotyczy powtórzenia identycznego planu bez Neo4j. Podaje liczbę cytatów hybrydowych, dla których zabrakło danego bloku.

| Nr | Temat | Bez planu, s | Z planem, s | Cytaty bez planu | Cytaty z planem | Poza kontekstem bez grafu |
| ---: | --- | ---: | ---: | ---: | ---: | ---: |
| 1 | Termin i godzina | 6,42 | 11,76 | 2 | 2 | 1 |
| 2 | Budżet konkursu | 6,00 | 11,53 | 2 | 3 | 0 |
| 3 | Czas projektu | 6,49 | 13,71 | 2 | 3 | 0 |
| 4 | Maksymalny grant | 6,08 | 11,79 | 2 | 3 | 0 |
| 5 | Koszty pośrednie | 13,21 | 24,00 | 5 | 6 | 0 |
| 6 | Rodzaj podpisu | 5,42 | 14,53 | 1 | 2 | 0 |
| 7 | Partner z państwa darczyńcy | 11,36 | 15,02 | odrzucona | 3 | 0 |
| 8 | Język rozstrzygający | 5,24 | 12,86 | 1 | 1 | 0 |
| 9 | Data kwalifikowalności | 8,04 | 16,24 | 3 | 2 | 0 |
| 10 | Termin na pytania | 5,23 | 12,41 | 1 | 1 | 0 |
| 11 | Logowanie do OSF | 7,62 | 15,40 | 3 | 4 | 0 |
| 12 | Zasady FAIR | 7,32 | 13,49 | 2 | 2 | 0 |
| 13 | Prawo właściwe | 6,23 | 12,02 | 1 | 1 | 0 |
| 14 | Raporty lidera | 21,86 | 32,49 | 17 | 24 | 7 |
| 15 | Odzyskanie VAT | 8,99 | 16,22 | 3 | 2 | 0 |
| 16 | Amortyzacja | 9,96 | 15,70 | 2 | 2 | 1 |
| 17 | Zaliczka | 5,68 | 15,26 | 3 | 5 | 0 |
| 18 | Składanie wniosku i dostęp do OSF | 9,01 | 14,82 | 5 | 4 | 0 |
| 19 | Brak frazy | 0,01 | 4,95 | 0 | 0 | 0 |
| 20 | Fikcyjny identyfikator | 0,02 | 5,68 | 0 | 0 | 0 |

## Odtworzenie

Potrzebna jest kopia tych samych 39 dokumentów z gotową wiedzą, SQLite i aktualną generacją Neo4j w fazie `accepted`. Narzędzie przypina zestaw źródeł przez `expected_sources`. Wskaż ścieżkę workspace w zmiennej `GRIEG` i wybierz nowe katalogi na wyniki. Polecenia wykonaj z katalogu Genesis.

```bash
go test ./benchmarks/hybrid
go run ./benchmarks/hybrid --root "$GRIEG" --out ./wyniki-odczytu \
  --replay benchmarks/hybrid/results/grieg-plans.gfb --repeat 3
```

Poniższy wariant wywołuje dostawcę AI i zużywa limit konta. Prywatny katalog wynikowy zawiera odpowiedzi i cytaty. Zachowaj go poza repozytorium. Do kolejnego pomiaru lokalnego można użyć zapisanego tam `plans.gfb`.

```bash
go run ./benchmarks/hybrid --root "$GRIEG" --out "$HOME/wyniki-grieg-sol" \
  --provider codex --model gpt-6.2-sol --effort medium
```

Przy błędzie walidacji narzędzie zapisuje wiersz `error`, kontynuuje serię i kończy kodem 1. Niedostępny graf przerywa pomiar hybrydowy, aby uniknąć porównywania dwóch lokalnych przebiegów. Dane testowe w tym katalogu zawierają plany, adresy i miary. Wzorcowe adresy służą wyłącznie ocenie po wyszukaniu.
