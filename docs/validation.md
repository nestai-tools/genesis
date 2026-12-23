# Walidacja projekcji z historii Git

[Opcje CLI](cli.md#genesis-project-validate) · [Kryteria MVP-10](roadmap.md#próba-przyrostowa)

`genesis project validate` sprawdza, czy po kolejnych aktualizacjach dostajemy to samo, co po odbudowie od zera. Uruchom go po zmianie silnika, przy podejrzeniu błędu pamięci podręcznej albo przed wydaniem aplikacji. Polecenie działa na żądanie, poza zwykłym `process`.

## Jak uruchomić

Workspace musi mieć własną historię Git i przynajmniej jeden zatwierdzony artefakt w każdym wybranym stanie. W katalogu projektu można pominąć `--workspace`.

```bash
# Pełna historia zmian wiedzy, bez usług bazodanowych
genesis project validate

# Szybka kontrola końcowego commita i publikacji bez zmian
genesis project validate --commit HEAD

# Dwa punkty z historii własnego projektu, od starszego do nowszego
genesis project validate --commit STARSZY_COMMIT --commit NOWSZY_COMMIT

# Próba z lokalnymi indeksami i hasłami z własnych dokumentów
genesis project validate --indexes \
  --query "przegląd" --query "kiedy wymienić filtr" \
  --limit 12 --json > validation-indexes.json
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
