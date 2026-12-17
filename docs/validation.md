# Walidacja projekcji z historii Git

[Opcje CLI](cli.md#genesis-project-validate) · [Wynik demo1](#wynik-demo1) · [Kryteria MVP-10](roadmap.md#próba-przyrostowa)

`genesis project validate` sprawdza, czy po kolejnych aktualizacjach dostajemy to samo, co po odbudowie od zera. Uruchom go po zmianie silnika, przy podejrzeniu błędu pamięci podręcznej albo przed wydaniem aplikacji. Polecenie działa na żądanie, poza zwykłym `process`.

## Jak uruchomić

Workspace musi mieć własną historię Git i przynajmniej jeden zatwierdzony artefakt w każdym wybranym stanie. W katalogu projektu można pominąć `--workspace`.

```bash
# Pełna historia zmian wiedzy, bez usług bazodanowych
genesis project validate --workspace demo1

# Szybka kontrola końcowego commita i publikacji bez zmian
genesis project validate --workspace demo1 --commit HEAD

# Dwa punkty wybrane z historii demo1, w kolejności od starszego
genesis project validate --workspace demo1 --commit 1d2c3fc --commit bc7eb21

# Pełna próba z lokalnymi indeksami i sześcioma zapytaniami
genesis project validate --workspace demo1 --indexes \
  --query "Alicja" --query "zegarek" --query "o bieganiu" \
  --query "zajączek" --query "kto zanurzył zegarek w herbacie" \
  --query "śpiewnik" --limit 12 --json > validation-indexes.json
```

Pierwsze trzy polecenia wymagają wyłącznie Git i Genesis. Ostatnie wymaga działających [usług lokalnych](indexes.md) z przygotowanym schematem. Może zająć kilka minut, ponieważ dwa niezależne indeksy startują z pustą pamięcią wektorów. Każdy wariant korzysta z gotowej analizy. Nie ma połączeń z Codex CLI ani Claude Code.

## Co sprawdza algorytm

1. **Ustala historię.** Wybiera commity zmieniające zaakceptowaną wiedzę, odkrycia relacji, chronologię, Temporal Discovery lub Reconcile na linii pierwszych rodziców. Dopisuje `HEAD`, jeśli trzeba. Własne `--commit` zastępują tę listę. Zmiany niezapisane w Git, w tym dodane do indeksu Git, pozostają poza próbą.
2. **Odtwarza kolejne stany.** W prywatnym katalogu przywraca dane z Git, zostawiając widoki wiedzy wygenerowane przez poprzedni krok. Korzysta z zapisanych widoków dokumentów i wykonuje przyrostowy `project knowledge`. Sprawdza źródła aktywnych cytatów. Liczy identyfikatory, których ubyło od poprzedniego stanu.
3. **Buduje od zera.** W drugim katalogu z tego samego końcowego commita odtwarza widoki dokumentów z zapisanej struktury oraz wszystkie widoki wiedzy. Zachowuje osadzone media. Liczy skróty SHA-256 plików i manifestów, porównuje ścieżki, zawartość, stan wiedzy i liczbę aktywnych dowodów. Sprawdza też oczekiwane strony `projections/` względem plików zapisanych w końcowym commicie.
4. **Opcjonalnie sprawdza bazy.** Przy `--indexes` Neo4j tworzy nową generację w każdym kroku. pgvector może użyć wektorów z wcześniejszych kroków tej samej próby. Walidator porównuje węzły, krawędzie z właściwościami, opisy wpisów oraz wektory sparowane po ID i skrócie tekstu. Próg odległości kosinusowej wynosi `0.0001`.
5. **Powtarza zapytania.** Sprawdza kolejność i treść trafień po uzupełnieniu ich z Markdown. Pomija surowy wynik liczbowy rankingu. Tryb `markdown` działa zawsze. Opcja `--indexes` dodaje `pgvector`, który łączy wektory z dopasowaniem tekstowym, oraz `both`, który wykorzystuje też graf. Każdy tryb jest porównywany z tym samym trybem po pełnej odbudowie.
6. **Ponawia publikację wiedzy bez zmian.** Oczekuje zerowej liczby renderowanych stron, identycznych plików i braku commita w testowym repozytorium.

Pierwotny workspace zachowuje swój katalog roboczy, historię, wpis w rejestrze i aktywną generację. Walidator tworzy prywatne katalogi i losowe przestrzenie `validation-…`, które sprząta po zakończeniu, także przy obsłużonym przerwaniu. Awaria zasilania lub `SIGKILL` może pozostawić dane tymczasowe. Stan aktywnej generacji sprawdzaj osobno przez `genesis project indexes --status`.

## Jak czytać raport

| Pole | Interpretacja |
| --- | --- |
| `status` i `differences` | `passed` oznacza zgodność w wybranym zakresie. `failed` zawiera listę rozbieżności i daje kod wyjścia 1. Przy błędzie wykonania również sprawdź stderr. |
| `published_views` | `current` oznacza zgodne strony zapisane w Git. `different` powoduje błąd. `absent` pozwala zbadać starszy projekt bez zapisanych widoków. Dodatkowe notatki poza zestawem generowanych stron są pomijane. |
| `incremental`, `full`, `repeat` | Pomiary kolejnych aktualizacji, odbudowy i ponowienia. `built` liczy renderowania, `changed` faktyczne zmiany plików, `reused` użyte ponownie strony. |
| `removed_ids` | Ubytki UUID według rodzaju obiektu między kolejnymi stanami. Mogą być skutkiem zamierzonego scalenia lub zmiany wydania. Sam ubytek jest informacją do przeglądu. |
| `matched_vectors`, `vectors_outside_tolerance` | Liczba sparowanych wpisów i liczba przekroczeń progu. Brak pary lub przekroczenie progu powoduje błąd. |
| `queries` | `hits` i `first_id` dotyczą budowy przyrostowej. Przy różnicach `ids` i `full_ids` pokazują kolejność w obu wynikach. Pusta lista oznacza brak trafień. |
| `unchanged_head` | Czy ponowienie pozostawiło ten sam commit w repozytorium testowym. |

Zgodność nie przesądza o trafności odpowiedzi. Dwa identyczne puste wyniki również przechodzą porównanie. Walidator nie ocenia jakości decyzji AI i nie mierzy importu, ekstrakcji ani recenzji. Przy przekazywaniu raportu innym osobom uwzględnij zawarte w nim zapytania i identyfikatory.

## Wynik demo1

**[Po poprawce Qwen3](examples/demo1/validation-indexes-v2.json) · `passed`.** Zgodne są pliki, graf, wszystkie 529 par wektorów i wyniki wszystkich 18 porównań wyszukiwania. [Pierwszy raport](examples/demo1/validation-indexes.json) zachowuje wynik sprzed poprawki.

Pomiar z 17 grudnia 2026 r. obejmuje trzy pliki EPUB i sześć stanów Git. Ostatni commit workspace to `2079b91357c7233f119bb96080277ebfcbf28341`. Użyto lokalnych kompilacji Go 1.25.3 z drzewa roboczego Genesis na bazie `833a615`. Raporty zawierają identyfikatory commitów i skróty stanów wiedzy.

### Wynik po zmianie kodera

Zachowano te same zapytania, limit 12 trafień i próg odległości kosinusowej `0.0001`. W każdym teście dwa indeksy rozpoczynały pracę z pustą pamięcią wektorów. Zmiana wersji wpływa na skrót wpisu pgvector, bo klucz zawiera identyfikator kodera. Skróty wszystkich plików, węzłów i krawędzi są identyczne również między wersjami.

| Kontrola | `u8-last-v1` | `u8-single-v2` |
| --- | ---: | ---: |
| Pary wektorów powyżej progu | 522 z 529 | 0 z 529 |
| Maksymalna odległość kosinusowa | 0,135053 | 0 |
| Zgodne wyniki Markdown | 6 z 6 | 6 z 6 |
| Zgodne wyniki pgvector | 0 z 6 | 6 z 6 |
| Zgodne wyniki hybrydowe | 4 z 6 | 6 z 6 |
| Pozycja karty o biegu w wyszukiwaniu hybrydowym po aktualizacjach | 6 | 1 |
| Pozycja tej karty po pełnej odbudowie | 1 | 1 |
| Odbudowa obu indeksów od zera | 199,48 s | 208,07 s |
| Ostatnia aktualizacja, 529 wpisów użytych ponownie | 4,45 s | 4,81 s |

Przy zapytaniu „o bieganiu” karta „Bieg Alicji z Czerwoną Królową” zajęła pierwsze miejsce w obu wariantach budowy, zarówno przez pgvector, jak i w wyszukiwaniu hybrydowym. Wyniki porównano po odtworzeniu treści z Markdown. Różnica czasu pełnej odbudowy wyniosła 8,59 s (4,3%). To pojedyncze pomiary z obciążonej maszyny, więc do oszacowania typowego kosztu potrzebna byłaby seria powtórzeń.

Skróty SHA-256 programów użytych do walidacji wynoszą `0e6af8eac3aa989d60c6843ed20432b2c5aea488040bbf598a470c9c4dcaf216` dla v1 i `1f89572e9adeedd809a00abb650a9ebf3c0d023e3501e578ccc948ea556ebcda` dla v2.

### Kontrola opublikowanego indeksu demo1

Po walidacji wykonano osobne `genesis project indexes --workspace demo1`. Wersja v2 wyliczyła 523 unikalne wektory dla 529 wpisów. Status obu baz wynosił `current`, a Git zachował ten sam commit. Po próbie pozostało zero przestrzeni testowych.

W zainstalowanym CLI powtórzono sześć zapytań poleceniem `genesis retrieve` z limitem 12. Wszystkie sześć list miało ten sam skrót co odpowiedni wynik `both` z walidacji po pominięciu liczbowej oceny trafień. Przy „o bieganiu” pierwsza była karta biegu, a szósta sekcja 15 z szukanym cytatem. Sam blok 138 nie trafił bezpośrednio do pierwszej dwunastki. Sprawdzenie źródła wymaga otwarcia sekcji.

```bash
genesis project indexes --workspace demo1 --status --json
genesis retrieve "o bieganiu" --workspace demo1 --limit 12
```

### Pliki i czasy publikacji

**[Raport bez baz](examples/demo1/validation.json) · `passed`.** Zgodnych jest wszystkich 1609 plików, w tym 176 plików dokumentów, 1432 strony wiedzy i manifest. Oczekiwane widoki zapisane w Git są aktualne. Końcowy stan obejmuje 365 artefaktów, 1134 wzmianki, 817 twierdzeń, 908 relacji i 1345 aktywnych dowodów. Po drodze nie zniknął żaden identyfikator z tych pięciu grup.

| Stan | Strony | Renderowane | Zmienione | Użyte ponownie | Publikacja wiedzy |
| --- | ---: | ---: | ---: | ---: | ---: |
| Pierwsza książka · `1d2c3fc` | 494 | 494 | 494 | 0 | 947 ms |
| Druga książka · `bc7eb21` | 1029 | 581 | 578 | 448 | 1165 ms |
| Śpiewnik · `8a487e3` | 1115 | 286 | 280 | 829 | 1046 ms |
| Relation Discovery · `490c934` | 1115 | 158 | 111 | 957 | 965 ms |
| Temporal · `8dc97fb` | 1431 | 633 | 633 | 798 | 2111 ms |
| Temporal Discovery · `2079b91` | 1432 | 620 | 620 | 812 | 2506 ms |
| Od zera · `2079b91` | 1432 | 1432 | 1432 | 0 | 3287 ms |
| Ponowienie · `2079b91` | 1432 | 0 | 0 | 1432 | 1694 ms |

Ostatnia aktualizacja wykorzystała ponownie 56,7% stron. Ponowienie nie utworzyło commita. Przy pełnej odbudowie odtworzenie wejść z Git zajęło dodatkowe 1898 ms, a odtworzenie widoków dokumentów 669 ms. To czasy z jednego uruchomienia przy równoległej pracy usług lokalnych. Kolumna publikacji dotyczy samego `project knowledge`.

### Wspólna karta w dwóch książkach

Dodatkowa kontrola historii Git objęła Alicję (`dd635f47-e6d3-59de-875d-dd18a9a9de58`). Skróty karty, kontekstu i relacji były takie same po pierwszej publikacji (`a03030f`), po propozycji drugiej książki (`18253de`) i po jej korekcie (`a1be55e`). Akceptacja zmieniła zawartość i zachowała UUID. W karcie pozostały odsyłacze do pierwszej powieści i doszły odsyłacze do drugiej.

| Publikacja | Wzmianki | Twierdzenia | Relacje | Dowody |
| --- | ---: | ---: | ---: | ---: |
| Pierwsza książka · `a03030f` | 52 | 83 | 176 | 241 |
| Druga książka · `bc7eb21` | 124 | 151 | 328 | 474 |
| Śpiewnik · `8a487e3` | 128 | 151 | 333 | 479 |

To liczby dla karty Alicji z `projections/context/<uuid>.md`. Raport walidatora zawiera liczniki całego workspace.

### Graf, wektory i wyszukiwanie przed poprawką

**[Raport z indeksami](examples/demo1/validation-indexes.json) · `failed`.** W obu przebiegach porównawczych wystąpiło dziewięć rozbieżności. Jedna dotyczy wektorów, sześć wyników pgvector i dwie wyszukiwania hybrydowego. Wszystkie pliki, 13 697 węzłów i 34 715 krawędzi Neo4j oraz 529 opisów w pgvector były zgodne. W **522 z 529** par odległość kosinusowa przekroczyła `0.0001`. Maksimum wyniosło `0.135053`. Ten pomiar opisuje odchylenie wektorów. Nie określa odsetka błędnych odpowiedzi.

| Stan | Węzły | Krawędzie | Wpisy pgvector | Nowe wektory | Użyte ponownie | Czas budowy indeksów |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Pierwsza książka | 2920 | 7387 | 221 | 221 | 0 | 96 589 ms |
| Druga książka | 6745 | 16 608 | 551 | 324 | 227 | 123 439 ms |
| Śpiewnik | 6731 | 16 771 | 529 | 13 | 516 | 9402 ms |
| Relation Discovery | 6786 | 17 050 | 529 | 0 | 529 | 2388 ms |
| Temporal | 12 108 | 25 904 | 529 | 0 | 529 | 3451 ms |
| Temporal Discovery | 13 697 | 34 715 | 529 | 0 | 529 | 4445 ms |
| Odbudowa od zera | 13 697 | 34 715 | 529 | 523 | 6 | 199 481 ms |

Ponowne użycie obejmuje również duplikaty opisów w tym samym kroku. Stąd sześć użyć w przebiegu rozpoczynającym się z pustą pamięcią. Ostatni krok z pełnym wykorzystaniem zapisanych wektorów zajął 4,45 s, a niezależna budowa indeksów końcowych 199,48 s. Suma całej historii obejmuje dodatkowo wcześniejsze generacje.

| Zapytanie | Wspólne trafienia pgvector z 12 | Tryb hybrydowy |
| --- | ---: | --- |
| Alicja | 11 | zgodny |
| zegarek | 9 | zgodny |
| o bieganiu | 7 | 8 z 12 wspólnych, zmiana lidera |
| zajączek | 8 | zgodny |
| kto zanurzył zegarek w herbacie | 9 | 11 z 12 wspólnych, ten sam lider |
| śpiewnik | 8 | zgodny |

Przy **„o bieganiu”** po kolejnych aktualizacjach pierwsze miejsce zajmował „Niepodpisany wiersz”, a „Bieg Alicji z Czerwoną Królową” był szósty. Po odbudowie bieg znalazł się na pierwszym miejscu w obu trybach bazodanowych. Sekcja 15 drugiej powieści z cytatem w bloku 138 pojawiła się na pozycji 5, wcześniej była poza pierwszą dwunastką. Markdown zwrócił dwukrotnie zero wyników. Wszystkie sześć prób Markdown było powtarzalnych.

Po zakończeniu sprawdzono, że repozytorium `demo1` ma nadal ten sam commit i czysty katalog roboczy. Aktywna generacja pozostała w stanie `current`, a w inwentarzu baz nie pozostała żadna przestrzeń testowa.

### Wpływ partii na Qwen3

W osobnej próbie lokalnego `qwen3-embedding-0.6b-c25a394-u8-last-v1` przekazano tekst „Alicja i zegarek” jako opis, z `query=false`. Dla pary dodano drugi opis „Książka o barwach i liczbach. Kolorowe obrazy z pracowni.”. Porównanie dotyczy zawsze wektora pierwszego tekstu.

| Porównane wejścia | Odległość kosinusowa |
| --- | ---: |
| Jeden opis, dwukrotne wywołanie | 0 |
| Identyczna para, dwukrotne wywołanie | 0 |
| Jeden opis i jego dwie kopie w partii | 0 |
| Jeden opis i para z innym tekstem | 0,041186 |

W tej konfiguracji skład partii wpływa na wynik. [Adapter](../projection/indexes/semantic.go) przypisuje wektor do modelu i tekstu. Aktualizacja może więc użyć wektora policzonego w innej partii niż pełna odbudowa. Próba nie rozstrzyga, w której operacji modelu powstaje różnica.

[Wersja `u8-single-v2`](indexes.md#qwen3-i-niezależność-od-partii) koduje każdy fragment osobno i używa nowego klucza pamięci wektorów. W powtórce powyższej próby wszystkie cztery odległości wyniosły 0.

