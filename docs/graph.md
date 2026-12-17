# Drzewo relacji w Neo4j

[Pełna składnia i limity](cli.md#genesis-graph) · [Indeksy lokalne](indexes.md) · [Nawigacja po kartach](navigation.md)

Użyj `genesis graph`, gdy znasz nazwę postaci, obiektu lub pojęcia i chcesz prześledzić jego związki z innymi kartami. Komenda czyta lokalny Neo4j i pliki workspace. Nie wywołuje AI ani modelu embeddingowego. Przykłady korzystają z `demo1`. W katalogu workspace można pominąć `--workspace demo1`.

## Od nazwy do drzewa

```bash
genesis graph "Czerwona Królowa" --workspace demo1 --depth 2 --branches 2
```

Przykładowy wynik z dwóch poziomów w `demo1`

```text
Czerwona Królowa · Character · 067fb19c-2b02-58f2-a363-7ab21192883d
├── ← chwyta i zapowiada przemianę w kotka ← Alicja
│   ├── → wyklucza podobieństwo do → Ada
│   └── → rozważa, czy we śnie widziała grupę → Anglosascy posłańcy
└── ← odwzajemnia zaproszenie na ucztę ← Biała Królowa
    ├── ← dostrzega biegnącą ← Alicja ↩
    └── → w pośpiechu przewraca w popiół → Biały Król
Tree limited. Increase --branches or --limit, or narrow the filters.
Use --quotes for sources or --json for IDs and paths.
```

- **Czytaj w kierunku strzałek.** W pierwszym wierszu gałęzi to Alicja chwyta Czerwoną Królową. Na kolejnym poziomie rodzicem jest Alicja.
- **`↩`** oznacza, że w drzewie jest już ta karta. Każda karta rozwija się najwyżej raz. Inne relacje prowadzące do niej pozostają widoczne.
- **`[inferred]`** oznacza zatwierdzony wniosek z Relation Discovery. Przy jego ocenie sprawdź wszystkie przesłanki. Pozostałe krawędzie to relacje bezpośrednio przypisane do fragmentów źródłowych.
- **`Tree limited`** informuje, że osiągnięto limit gałęzi lub całego drzewa. Domyślnie Genesis rozwija jeden poziom, do 5 relacji na kartę i do 30 łącznie. Przy rozbudowanych kartach najpierw pokazuje różne karty sąsiednie, potem kolejne relacje z tym samym sąsiadem. Kolejność nie ocenia ważności.

`--depth` wyznacza maksymalną liczbę przejść od korzenia. Żeby przejrzeć wszystkie strony relacji z plików, użyj `genesis relations <uuid> --depth 2 --limit 20 --offset 0 --json` i zwiększaj `--offset`, dopóki `more` jest prawdziwe.

## Od relacji do cytatu

```bash
genesis graph "Czerwona Królowa" --workspace demo1 --relation tempo --quotes
```

Gałąź `→ nadaje tempo podczas → Bieg Alicji z Czerwoną Królową [1]` odsyła do `documents/through-the-looking-glass/sections/0015.md`, wydanie `r1`, blok 129. Pod drzewem pojawi się dokładny cytat, w którym Królowa woła „Faster! Faster!”. Ścieżki są względem katalogu workspace. Otwórz sekcję i odszukaj nagłówek `### Blok 129`, żeby przeczytać także otoczenie cytatu.

**Kto zaprasza Królową na obiad w śpiewniku?**

```bash
genesis graph "Czerwona Królowa" --workspace demo1 \
  --direction in --kind relation --relation zaprasza \
  --document songs-from-through-the-looking-glass --quotes
```

Wynik `← zaprasza na wspólny obiad z ← Alicja [1]` prowadzi do sekcji `0021.md` i bloku 138. Opcja `--relation` dopasowuje fragment nazwy relacji bez względu na wielkość liter. Kierunek `in` oznacza, że inna karta jest podmiotem. Przy `out` podmiotem jest bieżąca karta.

**Które wnioski korzystają z pierwszej książki?**

```bash
genesis graph "Czerwona Królowa" --workspace demo1 \
  --kind inferred --document alice-in-wonderland --quotes
```

Filtry obowiązują na każdym poziomie. `--document` wybiera relacje, dla których przynajmniej jeden dowód pochodzi z podanego dokumentu. Jeśli drugi dowód pochodzi z innej książki, również znajdziesz go pod drzewem. Numery w nawiasach kwadratowych odsyłają do cytatów w ramach pojedynczego wyniku.

## Wybór karty i praca z JSON

```bash
genesis graph "Red Queen" --workspace demo1
genesis graph 067fb19c-2b02-58f2-a363-7ab21192883d --workspace demo1 --json
```

Genesis dopasowuje UUID albo całą nazwę lub alias po normalizacji wielkości liter, odstępów i interpunkcji. W `demo1` alias `Red Queen` pasuje do postaci oraz do figury szachowej. Komenda pokazuje do 20 kandydatów z UUID i typami. Wybierz UUID właściwej karty. Jeśli znasz tylko część nazwy, zacznij od `genesis search "królowa" --workspace demo1`.

W JSON pole `root` wskazuje wybraną kartę, `root.children` jej sąsiadów, a `edges` liczbę wyświetlonych relacji. Przy wielu dopasowaniach wynik zawiera `matches` zamiast `root`. Przy braku dopasowania oba pola są pominięte. Pusta lista powiązań przy obecnym `root` oznacza, że karta istnieje, lecz nie znaleziono pasujących krawędzi. Ograniczony wynik sygnalizuje `truncated`. Porównując odczyty, sprawdzaj `snapshot_sha256`.

```bash
genesis graph "Czerwona Królowa" --workspace demo1 --relation tempo --json |
  jq -r '.root.children[]? | [.direction, .predicate, .label, .id] | @tsv'
```

Pole `direction` opisuje relację względem rodzica. W `sources` znajdują się identyfikatory dowodów, dokumenty, wydania, ścieżki i bloki. Dodaj `--quotes`, aby dostać również `sources[].quote`. Do dalszej nawigacji użyj `genesis graph <uuid>` lub `genesis artifact <uuid>`. Aplikacja może wywołać [akcję `graph`](agents.md) z `root` i `query`.

## Dostępność i aktualność

```bash
genesis project indexes --workspace demo1 --status
```

Wymagany jest aktualny indeks z backendem `neo4j` lub `both`. Jeżeli indeksów jeszcze nie ma, [uruchom usługi lokalne](indexes.md) i wykonaj `genesis project indexes --workspace demo1 --backend neo4j`. Jeśli używasz także pgvector, wybierz `--backend both`. Do odświeżenia aktywnych indeksów wystarcza `genesis project indexes --workspace demo1`.

Odczyt obejmuje zatwierdzone karty i powiązania dostępne w bieżącej generacji. Komenda weryfikuje powiązanie indeksu z workspace, stan plików w Git i adresy w Markdown. Przy `--quotes` porównuje cytat z dokładnym zakresem bajtów w bloku. Gdy podczas zapytania zmieni się generacja, ponów odczyt. Przy lokalnych zmianach danych sprawdź `git status` w workspace. Bez dostępu do aktualnego Neo4j możesz korzystać z `genesis search` i `genesis relations`.

