# Deklaratywna projekcja v1

[JSON Schema](schema.json) · [Przykład indeksu pól formularza](projection.json) · [Pakiet z zależnościami](../projection-bundle/README.md) · [Instrukcja użytkownika](../../projection-designer.md)

Jedna definicja opisuje sposób uzyskania plików z zatwierdzonej wiedzy. Walidacja JSON działa offline. [Kompilator](../../../projection/recipe.go) sprawdza dodatkowo dostępność wejść, graf zależności, zgodność pól i kolizje ścieżek.

| Pole | Znaczenie |
| --- | --- |
| `schema` | `genesis.projection/v1` |
| `id` | Do 96 znaków. Małe litery ASCII, cyfry, kropki, myślniki i podkreślenia. Pierwszy znak to litera. `catalog`, `relations` i `knowledge` są zarezerwowane. |
| `version` | Trzy liczby oddzielone kropkami, bez zer wiodących, np. `1.2.0`. |
| `description` | Czytelny cel i zakres. |
| `profiles` | Opcjonalne profile wybierające definicję podczas inicjalizacji, np. `["grants"]`. |
| `auto` | Włącza automatyczną przebudowę lokalnego celu. Domyślnie `false`. |
| `extends` | Dokładna wersja rodzica. Dziecko przejmuje pliki i zależności, definiuje własne profile i automatyzację. |
| `depends_on` | Dokładne wersje projekcji, których wyniki wchodzą do tego samego zestawu. |
| `graph` | Opcjonalny zakres indeksów Neo4j i pgvector. Jest dziedziczony, można go zastąpić w całości. |
| `outputs` | Do 32 opisów wyników w jednej definicji. Pusta lista wymaga rodzica. |

### Pojedynczy wynik

`path` to względna ścieżka pliku JSON, a `markdown` to opcjonalna ścieżka widoku MD tych samych danych. Nazwy katalogów i plików zawierają małe litery ASCII, cyfry, myślniki i podkreślenia. Dopuszczalna jest jedna kropka przed rozszerzeniem. Powtarzanie ścieżek w zestawie jest zabronione.

`source` wybiera jedną tablicę. Zapis `grants.fields/fields.json` odczytuje plik JSON zadeklarowanej zależności. Pozostałe źródła dostarcza [widok wiedzy](../../../analysis/sdk.go).

| Źródło | Dostępne pola |
| --- | --- |
| `entities` | id, type, label, aliases, description, card, counts, reviews |
| `cards` | Jak entities oraz facts i inferred z odwołaniami do źródeł |
| `assertions`, `mentions`, `relations` | id, kind, subject, predicate, value, target, source, sources, reason, confidence |
| `sections` | document, revision, section, path, title, topics, entities |
| `events` | schema, id, artifact, label, axis, start, end, approximate, confidence, reason, source, history |
| `time_links` | id, from, to, kind, reason, source, history |

`types` filtruje pole `type` według dokładnej wartości. `fields` wybiera pola wiersza. Pusta lista zachowuje wszystkie. Brak opcjonalnej wartości dla wybranego klucza daje `null`. `required` wymaga wartości różnej od `null` i niepustej przy zapisie jako tekst. `unique_by` wymaga obecności klucza bez powtórzeń. `min_rows` sprawdza liczbę rekordów po filtracji. Te warunki muszą być spełnione przed publikacją.

`enrich` to lista dodatkowych pól tekstowych wypełnianych przez AI. Wymaga jawnego `fields` oraz `instructions`. Blokada nadpisywania kluczy źródłowych chroni tożsamość wierszy. Używaj pełnych danych potrzebnych do adnotacji. W szczególności wybierz `facts`, gdy interpretacja ma uwzględniać cytaty.

### Zakres wyszukiwania

```json
{"graph":{"types":["Location"],"neighbors":["Object"],"inferred":false}}
```

`types` wybiera typy początkowe. Opcjonalne `neighbors` dodaje sąsiadów podanych typów po jednym przejściu relacji. Domyślne `inferred` dla jawnego zakresu wynosi `false`. Wybranie `{"graph":{"full":true}}` włącza indeks całego projektu. Bez jawnego zakresu Genesis używa sumy filtrów typów, gdy wszystkie pierwotne źródła to filtrowane `entities` lub `cards`. Ten automatyczny zakres obejmuje również relacje wnioskowane. W pozostałych przypadkach pozostaje pełny indeks.

[Opis budowania indeksów](../../projection-sdk.md#zakres-grafu-i-ponowne-użycie-wyników) wyjaśnia, jak ograniczyć graf bez usuwania danych z plików wynikowych.

### Własne rozszerzenie

```json
{
  "schema": "genesis.projection/v1",
  "id": "grants.fields",
  "version": "1.1.0",
  "description": "Opisy odróżniające pola o podobnym brzmieniu",
  "profiles": ["grants"],
  "auto": true,
  "extends": "grants.fields@1.0.0",
  "outputs": [{
    "path": "fields.json",
    "markdown": "fields.md",
    "source": "entities",
    "types": ["ApplicationField"],
    "fields": ["id", "label", "card", "description"],
    "required": ["id", "label", "card"],
    "unique_by": "id",
    "min_rows": 1
  }]
}
```

Ten plik można zaimportować po zainstalowaniu przykładu `1.0.0`. Przy deklaracji `extends` o tej samej nazwie zmień wersję. Dla całkowicie niezależnej pochodnej wybierz nowe ID. Wersja `1.1.0` zastępuje cały opis `fields.json`, więc ponownie wskazuje też widok Markdown.

### Schematy odpowiedzi agentów

[Design i Enhance](../projection-design/response.schema.json) zwracają opis, uzasadnienie, zależności i wyniki. Nazwę, wersję, rodzica i tryb automatyczny nadaje host. [Review](../projection-review/response.schema.json) zwraca podsumowanie i listę uwag, które Genesis sprawdza względem zakresu partii.
