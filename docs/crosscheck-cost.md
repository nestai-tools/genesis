# Kiedy warto uruchomić Cross-check

**Decyzja z 16 grudnia 2026 r.** Genesis domyślnie pomija Cross-check i weryfikację jego uwag. [Audyt można zlecić osobno lub dodać do procesu](process.md#opcjonalny-cross-check). Ma sens, gdy potrzebne jest systematyczne sprawdzenie kompletności, np. powiązań śpiewnika z powieściami. [Relation Discovery](GenesisSchemas/discovery/README.md) nadal łączy przesłanki z różnych dokumentów. W przyszłości odkrycia w trakcie czytania mają trafiać do [kolejki propozycji](TODO.md#sprzężenie-zwrotne-podczas-pracy-z-dokumentami).

## Co wniosły dwie kontrole w demo1

Porównaliśmy zapisane propozycje przed poprawkami i po nich według `knowledge/superseded/*.json`, `knowledge/changes/` oraz zatwierdzeń w `knowledge/accepted/`. Jeden wpis oznacza wzmiankę, twierdzenie albo relację. Dowody liczymy osobno.

| Dokument | Przed | Po | Przyrost netto | Zmiana |
| --- | ---: | ---: | ---: | ---: |
| Alicja w Krainie Czarów | 1 209 | 1 259 | 50 | 4,1% |
| Po drugiej stronie lustra | 1 239 | 1 282 | 43 | 3,5% |
| Śpiewnik | 277 | 318 | 41 | 14,8% |
| Razem | 2 725 | 2 859 | 134 | 4,9% |

Pierwszy raport (`4bd5e261…`) obejmował jedną książkę. Zawierał 126 uwag, a poprawki dały 50 dodatkowych wpisów netto. Drugi (`d67e973f…`) obejmował wszystkie trzy książki. Zawierał 117 uwag i przyniósł kolejne 84 wpisy netto. Wśród uzupełnień znalazło się powiązanie tytułu piosenki „Kadryl homarów” z nazwą tańca. Łącznie przybyło 36 wzmianek, 52 twierdzenia, 46 relacji i osobno 105 dowodów. Poprawiono też siedem istniejących wpisów. Zmiana liczby wpisów nie mierzy jakości odpowiedzi. Do jej oceny potrzeba porównania na tych samych pytaniach.

Osobne, przerwane powtórzenie w trybie `adaptive` zakończyło się po walidacji 28 z 32 partii. Nie opublikowano nowego raportu. Powyższe liczby obejmują tylko wcześniejsze zaakceptowane poprawki.

## Co robi opcjonalny audyt

1. [Plan](../analysis/plan.go) rozpoznaje raporty, które już wystarczają do kontynuacji `process`. Przy aktualnych dokumentach w `demo1` następnym etapem był Reconcile. Powtórzenie Cross-check zlecono osobno na potrzeby testu.
2. [Selekcja](../analysis/selection.go) sprawdza tekst, graf i podobieństwo kart do opisów sekcji. W trybie `adaptive` okno obejmuje wybrane karty i kolejne bloki tekstu. W `strict` wszystkie karty przechodzą przez wszystkie bloki.
3. [Przebieg AI](../analysis/workflow_tasks.go) przekazuje modelowi oryginalne bloki i zestaw opisów kart. Model zgłasza wzmianki, twierdzenia, relacje, konflikty i niejednoznaczności. Pojedynczy błędny wpis może wymusić ponowienie partii albo jej podział.
4. [Walidacja](../analysis/crosscheck.go) sprawdza identyfikatory, zakres i dosłowne cytaty. Poprawność tych pól nie gwarantuje prawdziwości wniosku. Raport samodzielny nie zmienia zatwierdzonej wiedzy. W `process` z audytem i aktywnymi indeksami dla otwartych propozycji działa osobna [weryfikacja uzupełnień](../analysis/check_review.go).

## Symulacja ponownego audytu

Warianty ograniczone do zmienionych kart są obliczeniami porównawczymi. W CLI dostępne są tryby audytu `strict` i `adaptive`.

Punktem odniesienia był pełny raport `d67e973f…`. W trzech dokumentach zgodne były wydania, skróty źródeł i struktury. Stary raport zawierał 387 UUID, obecny plan 365. Dla 352 obecnych kart zgadzały się wszystkie pola karty w planie. W 12 zmieniły się aliasy, w jednej opis. Zapisane decyzje o tożsamości pozwoliły przypisać wszystkie 22 wycofane UUID do 22 aktywnych kart. Dwanaście z tych kart miało też zmienione aliasy. Łącznie wychodzą 23 karty wymagające sprawdzenia według tych kryteriów.

| Wariant | Karty | Pary artefakt–blok | Partie początkowe |
| --- | ---: | ---: | ---: |
| Pełny przegląd wszystkich kart | 365 | 739 490 | 40 |
| Obecny plan `adaptive` | 365 | 656 956 | 32 |
| Pełne teksty dla zmienionych kart i celów scaleń | 23 | 46 598 | 8 |
| Obecna selekcja ograniczona do tych kart | 23 | 40 391 | 8 |
| Obecna selekcja po dołączeniu kart ze zmienionymi dowodami lub relacjami | 86 | 154 879 | 13 |
| Obecna selekcja z bezpośrednimi sąsiadami 23 kart | 101 | 183 434 | 13 |

Porównanie używa 80 kart na grupę oraz 64 000 bajtów tekstu na okno. Trzy ostatnie warianty zachowują granice z istniejącego planu, filtrują UUID i ponownie grupują je w ramach każdego okna. Sąsiedztwo uwzględnia oba kierunki zatwierdzonych relacji. W wariancie z 23 kartami przeczytanie wszystkich trzech dokumentów mieści się w ośmiu partiach (3 + 1 + 4). Selekcja nie zmniejsza dalej liczby wywołań. Liczby nie obejmują odpowiedzi, powtórzeń, podziałów ani kosztu dodatkowego modelu.

### Co można odziedziczyć ze starszego raportu

W `demo1` raport z 15 grudnia 2026 r. (commit `857e4e7`, `knowledge/crosschecks/d67e973f836ca3162f8ed34169723851222aa6520d79867896b97acda36a00f0/index.md`) obejmował 387 kart, trzy książki i 117 uwag. Zwykły `process` uznał ten raport za wystarczający. Kolejną kontrolę zlecono osobno jako test. Liczba 23 dotyczy symulacji ponownego przeglądu po zmianach.

Porównano zatwierdzone wpisy z chwili zapisu raportu oraz dwie wskazane w nim otwarte propozycje z obecnymi wpisami, uwzględniając mapowanie UUID po scaleniu. Porównanie objęło także zakres bajtów i treść dowodów. Przybyło 28 wzmianek, 23 twierdzenia i 34 relacje, a jedna dawna relacja przestała występować w tej samej postaci. Zmiany dotyczą 63 dodatkowych kart poza grupą 23. Oba późniejsze zestawy poprawek wskazują poprzedni raport.

W pierwszej kolejności warto sprawdzić bezpośrednio te poprawione dowody. Ponowne czytanie książek dla pozostałych 342 kart jest uzasadnione dopiero przy zmianie znaczenia, nowym źródle lub innym konkretnym powodzie. Wyniki odziedziczone powinny pozostać oznaczone nazwą raportu i wydaniem. Ponowny audyt jest nadal możliwy na żądanie.
