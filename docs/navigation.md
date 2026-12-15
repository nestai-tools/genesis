# Nawigacja po zatwierdzonej wiedzy

Po zatwierdzeniu pierwszej propozycji otwórz `projections/index.md`. Dla starszego workspace uruchom raz `genesis project knowledge --workspace demo1`. Budowanie widoków i pięć komend nawigacyjnych działają lokalnie bez modelu. [Polecenie `ask`](ask.md) korzysta z AI do planowania i przygotowania odpowiedzi. Żeby zlecić odpowiedź agentowi, użyj [genesis-navigate](../skills/genesis-navigate/SKILL.md), np. „Porównaj zegarki i wskaż fragmenty, na których opierasz odpowiedź”.

## Przykład z Alicją

```bash
genesis search "zegarek" --workspace demo1
genesis context "zegarek" --budget 1200 --workspace demo1
genesis search "watch" --type Object --workspace demo1 --json
id=74660a6d-3490-5610-a3ce-603044fd72df
genesis artifact "$id" --workspace demo1
genesis relations "$id" --depth 2 --limit 10 --workspace demo1
genesis timeline "$id" --workspace demo1 --json
```

`search` zwraca UUID, typ i nazwę. „watch” to alias obu zegarków. W `context` widać, dlaczego potraktowano je oddzielnie. Źródła prowadzą do sceny przy króliczej norze i herbaty u Kapelusznika. `artifact` zawiera bieżącą decyzję oraz odnośnik do jej historii. W przypadku sprzeczności sprawdź oryginalny fragment i [historię decyzji](knowledge.md#sprawdzenie-i-zmiana-decyzji).

| Polecenie i akcja Go | Zakres |
| --- | --- |
| `search <query>` | Wyszukiwanie fragmentu tekstu z pominięciem wielkości liter. Priorytet mają UUID, nazwy i aliasy, dalej opisy, treść rekordów i cytaty. Osobno są zwracane tematy i tytuły sekcji. Opcja `--type` zawęża wyniki do artefaktów wybranego typu. |
| `artifact <uuid>` | Opis, aliasy, liczniki, decyzje i udokumentowane twierdzenia. |
| `relations <uuid> --depth 2` | Przejście wszerz po połączeniach przychodzących i wychodzących do podanej głębokości. Domyślna głębokość wynosi 1. Każda relacja pojawia się raz, z oryginalnym kierunkiem i cytatem. |
| `timeline <uuid>` | Wzmianki, twierdzenia i relacje według dokumentu, wydania, fragmentu i pozycji w tekście. Przy retrospekcji czas zdarzenia może wyprzedzać wcześniejsze sceny. |
| `context <query> --budget 4000` | Paczka Markdown dla agenta. Można wskazać UUID albo użyć hasła i opcjonalnego `--type`. |

Pierwsze cztery komendy przyjmują `--limit` (domyślnie 20) i `--offset` (od 0). Przy `more=true` zwiększ offset o limit. W trybie `--json` kontroluj `snapshot_sha256`. Po zmianie skrótu ponów odczyt stron. `total` oznacza liczbę wyników przed zastosowaniem limitu. Dla `artifact` liczy twierdzenia. Przy `archived=true` zweryfikuj cytat przez `genesis show <document_id> --revision <revision> --sha256 <source_sha256> --part extraction`, używając numeru fragmentu i zakresu bajtów.

## Budżet kontekstu

`context` wybiera najlepiej dopasowaną grupę, więc dokładne trafienie w nazwę lub alias pozwala pominąć poboczne wzmianki. Każdy obiekt dostaje szansę na pierwszy cytat przed rozwinięciem kolejnych. Genesis uwzględnia bieżące wydania, powiązanie z frazą oraz rodzaj faktu. Wspólny dowód trafia do paczki raz. Przy ograniczonym budżecie może zmieścić się sam opis. Przy bardzo małym limicie paczka może być pusta.

Budżet dotyczy dokładnie `context.content`, czyli Markdown przesyłanego na standardowe wyjście bez flagi `--json`. Wyliczenie `ceil(liczba znaków Unicode / 4)` jest szacunkowe i może odbiegać od kosztu u konkretnego dostawcy. Obudowa JSON, instrukcje, historia sesji oraz odpowiedź modelu wymagają osobnego budżetu. Statystyki trafiają na stderr lub do `context` w JSON.

- `included_artifacts` i `omitted_artifacts` opisują zasięg w wybranej grupie.
- `included_evidence` i `omitted_evidence` dotyczą unikalnych dowodów. Ten sam cytat może uzasadniać wiele rekordów, a paczka pokazuje jeden z nich.
- Do pytań o wszystkie wystąpienia użyj pełnego `timeline` i sprawdź odpowiednie sekcje. Nawet komplet zatwierdzonych dowodów może pomijać informacje z tekstu.

## Budowa i aktualizacja

```bash
genesis project knowledge --plan --workspace demo1 --json
genesis project knowledge --workspace demo1
genesis project knowledge --rebuild --workspace demo1
```

`--plan` oblicza zmiany w pamięci. Zwykła budowa wykorzystuje strony o niezmienionych danych i zależnościach. `--rebuild` przelicza wszystkie strony. Identyczny wynik pozostawia pliki i commit bez zmian. `changed` i `removed` zawierają ścieżki względem `projections/`. Plik `manifest.json` jest liczony osobno. Widoki odświeżają się razem z zatwierdzeniem wiedzy lub korektą tożsamości. Wymiana wydania wycofuje z projekcji odnośniki do dawnych sekcji. Wcześniejsze dowody pozostają dostępne. Po przebudowie struktury bieżącego wydania aktualizują się powiązania z sekcjami.

Nową książkę dodaj pod **osobnym ID**. Przeprowadź analizę struktury, analizę wiedzy, opcjonalną kontrolę wsteczną i przegląd. Zatwierdzenie zaktualizuje wspólne widoki. Sam import kolejnej książki pozostawia istniejące artefakty bez zmian.

## Dodawanie projekcji w Go

Aplikacje mogą wywołać `genesis.Invoke` dla `project.knowledge`, `search`, `artifact`, `relations`, `timeline` i `context`. Parametry wskazuje `genesis skills --json`. Własną stronę można skomponować z wbudowanymi definicjami w kodzie hosta, np. policzyć osoby w katalogu. Poniższy fragment zwraca generację w pamięci.

```go
func buildDirectory(ctx context.Context, root string) (projection.Generation, error) {
    v, err := analysis.KnowledgeView(ctx, root)
    if err != nil {
        return projection.Generation{}, err
    }
    count := 0
    for _, entity := range v.Entities {
        if entity.Type == "Person" {
            count++
        }
    }
    page := projection.Page{
        Path: "people.md", Version: "1", Input: count,
        Depends: []string{"entities/index.md"},
        Render: func(deps map[string]projection.Output) (string, error) {
            index := deps["entities/index.md"]
            return fmt.Sprintf("# Osoby (%d)\n\n[Katalog](entities/index.md) · ~%d tok.\n", count, index.Tokens), nil
        },
    }
    generation, _, err := projection.Build(ctx, v.Snapshot,
        append(v.Pages(), page), projection.Generation{}, false)
    return generation, err
}
```

Przekaż poprzednią generację do kolejnego `Build`, aby wykorzystać pamięć podręczną. Wszystkie dane odczytywane przez renderer spoza zależności umieść w `Input`. Zmień `Version` po zmianie logiki renderowania. Host sam wybiera sposób publikacji własnych plików. CLI publikuje pięć wbudowanych widoków. [Kontrakt manifestu](GenesisSchemas/projection/README.md) opisuje zależności, skróty i liczniki.
