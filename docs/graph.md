# Drzewo relacji w Neo4j

[Pełna składnia i limity](cli.md#genesis-graph) · [Indeksy lokalne](indexes.md) · [Nawigacja po kartach](navigation.md)

Użyj `genesis graph`, gdy znasz nazwę postaci, obiektu lub pojęcia i chcesz prześledzić jego związki z innymi kartami. Komenda czyta lokalny Neo4j i pliki workspace. Nie wywołuje AI ani modelu embeddingowego. Uruchom polecenia w katalogu workspace z [aktualnym indeksem](#dostępność-i-aktualność).

## Od nazwy do drzewa

Zacznij od wyszukania karty według fragmentu nazwy. W miejsce `UUID` wstaw identyfikator z wyników. Dla zapytania o urządzenie pierwszy poziom może pokazać części urządzenia, a kolejny dokumenty opisujące ich wymianę.

```bash
genesis search "pompa"
genesis graph UUID --depth 2 --branches 2
```

- **Czytaj w kierunku strzałek.** Zapis `pompa → zawiera → filtr` oznacza, że podmiotem jest pompa. Jeśli zaczniesz od filtra, tę samą relację zobaczysz jako `filtr ← zawiera ← pompa`.
- **`↩`** oznacza, że w drzewie jest już ta karta. Każda karta rozwija się najwyżej raz. Inne relacje prowadzące do niej pozostają widoczne.
- **`[inferred]`** oznacza zatwierdzony wniosek z Relation Discovery. Przy jego ocenie sprawdź wszystkie przesłanki. Pozostałe krawędzie to relacje bezpośrednio przypisane do fragmentów źródłowych.
- **`Tree limited`** informuje, że osiągnięto limit gałęzi lub całego drzewa. Domyślnie Genesis rozwija jeden poziom, do 5 relacji na kartę i do 30 łącznie. Przy rozbudowanych kartach najpierw pokazuje różne karty sąsiednie, potem kolejne relacje z tym samym sąsiadem. Kolejność nie ocenia ważności.

`--depth` wyznacza maksymalną liczbę przejść od korzenia. Żeby przejrzeć wszystkie strony relacji z plików, użyj `genesis relations <uuid> --depth 2 --limit 20 --offset 0 --json` i zwiększaj `--offset`, dopóki `more` jest prawdziwe.

## Od relacji do cytatu

Użyj `--quotes`, żeby sprawdzić, jaki fragment uzasadnia połączenie. Numery w nawiasach kwadratowych odsyłają do cytatów pod drzewem. Każdy podaje dokument, wydanie, ścieżkę sekcji i numer bloku. Otwórz sekcję względem katalogu workspace, aby przeczytać także otoczenie cytatu.

```sh
genesis graph UUID --quotes
genesis graph UUID --direction in --kind relation --relation zawiera --quotes
genesis graph UUID --kind inferred --document DOKUMENT --quotes
```

`--relation` dopasowuje fragment nazwy relacji bez względu na wielkość liter. Kierunek `in` oznacza, że inna karta jest podmiotem. Przy `out` podmiotem jest bieżąca karta. Filtry obowiązują na każdym poziomie. `--document` wybiera relacje, dla których przynajmniej jeden dowód pochodzi z podanego dokumentu. Jeśli drugi dowód pochodzi z innego źródła, również znajdziesz go pod drzewem.

## Wybór karty i praca z JSON

Genesis dopasowuje UUID albo całą nazwę lub alias po normalizacji wielkości liter, odstępów i interpunkcji. Pod tą samą nazwą mogą występować różne urządzenia. Komenda pokazuje do 20 kandydatów z UUID i typami. Wybierz UUID właściwej karty i powtórz odczyt przez `genesis graph UUID --json`.

W JSON pole `root` wskazuje wybraną kartę, `root.children` jej sąsiadów, a `edges` liczbę wyświetlonych relacji. Przy wielu dopasowaniach wynik zawiera `matches` zamiast `root`. Przy braku dopasowania oba pola są pominięte. Pusta lista powiązań przy obecnym `root` oznacza, że karta istnieje, lecz nie znaleziono pasujących krawędzi. Ograniczony wynik sygnalizuje `truncated`. Porównując odczyty, sprawdzaj `snapshot_sha256`.

```bash
genesis graph UUID --json |
  jq -r '.root.children[]? | [.direction, .predicate, .label, .id] | @tsv'
```

Pole `direction` opisuje relację względem rodzica. W `sources` znajdują się identyfikatory dowodów, dokumenty, wydania, ścieżki i bloki. Dodaj `--quotes`, aby dostać również `sources[].quote`. Do dalszej nawigacji użyj `genesis graph <uuid>` lub `genesis artifact <uuid>`. Aplikacja może wywołać [akcję `graph`](agents.md) z `root` i `query`.

## Dostępność i aktualność

```bash
genesis project indexes --status
```

Wymagany jest aktualny indeks z backendem `neo4j` lub `both`. Jeżeli indeksów jeszcze nie ma, [uruchom usługi lokalne](indexes.md) i wykonaj `genesis project indexes --backend neo4j`. Jeśli używasz także pgvector, wybierz `--backend both`. Do odświeżenia aktywnych indeksów wystarcza `genesis project indexes`.

Odczyt obejmuje zatwierdzone karty i powiązania dostępne w bieżącej generacji. Komenda weryfikuje powiązanie indeksu z workspace, stan plików w Git i adresy w Markdown. Przy `--quotes` porównuje cytat z dokładnym zakresem bajtów w bloku. Gdy podczas zapytania zmieni się generacja, ponów odczyt. Przy lokalnych zmianach danych sprawdź `git status` w workspace. Bez dostępu do aktualnego Neo4j możesz korzystać z `genesis search` i `genesis relations`.
