# Nawigacja po zatwierdzonej wiedzy

Po zatwierdzeniu pierwszej propozycji otwórz `projections/index.md`. Dla starszego workspace uruchom raz `genesis project knowledge`. Nawigacja działa lokalnie. `retrieve` i `context` korzystają z lokalnych plików lub aktualnego grafu Neo4j. Opcja `--markdown` wybiera bloki źródłowe z lokalnej projekcji Markdown. [Polecenie `ask`](ask.md) korzysta z AI do planowania i przygotowania odpowiedzi. Żeby zlecić odpowiedź agentowi, użyj [genesis-navigate](../skills/genesis-navigate/SKILL.md), np. „Porównaj części i wskaż fragmenty, na których opierasz odpowiedź”.

## Od hasła do źródła

Poniższe polecenia wykonaj w katalogu swojego workspace. Wybierz hasło z własnych dokumentów. `search` przydaje się, kiedy znasz nazwę. `retrieve` pozwala zacząć od opisu zagadnienia. Użyj `context`, gdy potrzebujesz krótkiego zestawu fragmentów do przeczytania.

```sh
genesis search "filtr"
genesis retrieve "co wymienić przy przeglądzie pompy"
genesis context "filtr" --budget 1200
```

`search` zwraca UUID, typ i nazwę. Wstaw identyfikator wybranej karty w miejsce `UUID`. Jeśli kilka kart ma tę samą nazwę, porównaj ich opisy i cytaty przed wybraniem jednej. `artifact` zawiera bieżącą decyzję oraz odnośnik do jej historii. W przypadku sprzeczności sprawdź oryginalny fragment i [historię decyzji](knowledge.md#sprawdzenie-i-zmiana-decyzji).

```sh
genesis artifact UUID
genesis relations UUID --depth 2 --limit 10
genesis timeline UUID --json
```

| Polecenie i akcja Go | Zakres |
| --- | --- |
| `search <query>` | Wyszukiwanie fragmentu tekstu z pominięciem wielkości liter. Priorytet mają UUID, nazwy i aliasy, dalej opisy, treść rekordów i cytaty. Osobno są zwracane tematy i tytuły sekcji. Opcja `--type` zawęża wyniki do artefaktów wybranego typu. |
| `artifact <uuid>` | Opis, aliasy, liczniki, decyzje i udokumentowane twierdzenia. |
| `relations <uuid> --depth 2` | Przejście wszerz po połączeniach przychodzących i wychodzących do podanej głębokości. Domyślna głębokość wynosi 1. Każda relacja pojawia się raz, z oryginalnym kierunkiem i cytatem. |
| `timeline <uuid>` | Wzmianki, twierdzenia i relacje według dokumentu, wydania, fragmentu i pozycji w tekście. Przy retrospekcji czas zdarzenia może wyprzedzać wcześniejsze sceny. |
| `context <query> --budget 4000` | Paczka Markdown dla agenta. Można wskazać UUID albo użyć hasła i opcjonalnego `--type`. |

Pierwsze cztery komendy przyjmują `--limit` (domyślnie 20) i `--offset` (od 0). Przy `more=true` zwiększ offset o limit. W trybie `--json` kontroluj `snapshot_sha256`. Po zmianie skrótu ponów odczyt stron. `total` oznacza liczbę wyników przed zastosowaniem limitu. Dla `artifact` liczy twierdzenia. Przy `archived=true` zweryfikuj cytat przez `genesis show <document_id> --revision <revision> --sha256 <source_sha256> --part extraction`, używając numeru fragmentu i zakresu bajtów.

Przy aktualnym Neo4j [`genesis graph`](graph.md) pozwala od razu przejść od nazwy do drzewa. Opcje `--kind`, `--direction`, `--relation` i `--document` filtrują każdy poziom, a `--quotes` pokazuje cytaty. Do pełnego, stronicowanego przeglądu użyj `relations`.

## Chronologia

Po opcjonalnym [Temporal Discovery](GenesisSchemas/temporal-discovery/README.md) pole `temporal_findings` zawiera przyjęte wnioski powiązane z widocznymi zdarzeniami. Mogą one wskazywać też inne zdarzenia poza stroną. Zawężenia okresów pozostają opisane osobno. Filtry zakresu lat korzystają z dat pierwotnych.

Po [analizie Temporal](GenesisSchemas/temporal/README.md) można odczytać zaakceptowane zdarzenia w całym workspace albo dla jednego artefaktu.

```bash
genesis timeline --from 1750 --to 1800
genesis timeline UUID --chronological --json
```

Bez UUID domyślną osią jest czas zdarzeń. Podanie UUID bez opcji nadal pokazuje wystąpienia w tekście. `--chronological` albo dowolna granica czasu przełącza na zdarzenia. Filtry lat od 1 do 9999 obejmują obie granice oraz zdarzenia, których przedział przecina wybrany okres. Pomijają zdarzenia o obu datach nieznanych. Bez filtrów widoczne są też wpisy o kolejności wyłącznie względnej.

`--limit` i `--offset` dotyczą zdarzeń. Dołączone powiązania mogą prowadzić do zdarzenia poza bieżącą stroną lub zakresem. Skrót artefaktu w `projections/context/<uuid>.md` prowadzi do chronologii, gdy są dostępne zatwierdzone zdarzenia. W widokach `projections/chronology/index.md` i `projections/chronology/<uuid>.md` można przejść do cytatów. Sporne interpretacje sprawdź też w [raporcie Reconcile](GenesisSchemas/reconcile/README.md).

## Budżet kontekstu

Przy [aktualnych indeksach](indexes.md) i bez filtra typu `context` dobiera maksymalnie 24 trafienia. Czyta treść z kart i sekcji Markdown. Zwraca pełne bloki wraz z adresem i pasującymi wpisami z karty. Liczniki dotyczą tylko wybranych kandydatów. Gdy osiągnięto limit, `more` sygnalizuje możliwe dalsze wyniki. Przejdź do `search`, `artifact` i `relations`, żeby sprawdzić pełny zakres.

Przy pracy z plikami `context` wybiera najlepiej dopasowaną grupę, więc dokładne trafienie w nazwę lub alias pozwala pominąć poboczne wzmianki. Każdy obiekt dostaje szansę na pierwszy cytat przed rozwinięciem kolejnych. Genesis uwzględnia bieżące wydania, powiązanie z frazą oraz rodzaj faktu. Wspólny dowód trafia do paczki raz. Przy ograniczonym budżecie może zmieścić się sam opis. Przy bardzo małym limicie paczka może być pusta.

Budżet dotyczy dokładnie `context.content`, czyli Markdown przesyłanego na standardowe wyjście bez flagi `--json`. Wyliczenie `ceil(liczba znaków Unicode / 4)` jest szacunkowe i może odbiegać od kosztu u konkretnego dostawcy. Obudowa JSON, instrukcje, historia sesji oraz odpowiedź modelu wymagają osobnego budżetu. Statystyki trafiają na stderr lub do `context` w JSON.

- `included_artifacts` i `omitted_artifacts` opisują zasięg w wybranej grupie.
- `included_evidence` i `omitted_evidence` liczą unikalne bloki w kontekście dobranym przez graf lub unikalne cytaty w kontekście dobranym z rekordów. Jeden fragment może uzasadniać wiele wpisów.
- Do pytań o wszystkie wystąpienia użyj pełnego `timeline` i sprawdź odpowiednie sekcje. Nawet komplet zatwierdzonych dowodów może pomijać informacje z tekstu.

## Budowa i aktualizacja

```bash
genesis project knowledge --plan --json
genesis project knowledge
genesis project knowledge --rebuild
```

`--plan` oblicza zmiany w pamięci. Zwykła budowa wykorzystuje strony o niezmienionych danych i zależnościach. `--rebuild` przelicza wszystkie strony. Identyczny wynik pozostawia pliki i commit bez zmian. `changed` i `removed` zawierają ścieżki względem `projections/`. Plik `manifest.gfb` jest liczony osobno. Widoki odświeżają się razem z zatwierdzeniem wiedzy lub korektą tożsamości. Wymiana wydania wycofuje z projekcji odnośniki do dawnych sekcji. Wcześniejsze dowody pozostają dostępne. Po przebudowie struktury bieżącego wydania aktualizują się powiązania z sekcjami.

Nową książkę dodaj pod **osobnym ID**. Sam import zapisuje tekst źródłowy bez zmiany wspólnych kart. Do wyszukiwania w sekcjach użyj `genesis process --until structure`. Pełny `genesis process` [włączy nową wiedzę do projektu](process.md#dodawanie-dokumentów) i odświeży wspólne widoki.

## Dodawanie projekcji w Go

Do publikacji wersjonowanych zestawów JSON i Markdown z punktami wznowienia użyj [Projection SDK](projection-sdk.md#własne-definicje-w-go). Poniższe API stron nadal służy do składania standardowego widoku Markdown w pamięci.

Aplikacje mogą wywołać `genesis.Invoke` dla `project.knowledge`, `project.indexes`, `retrieve`, `graph`, `search`, `artifact`, `relations`, `timeline` i `context`. Parametry wskazuje `genesis skills --json`. Własną stronę można skomponować z wbudowanymi definicjami w kodzie hosta, np. policzyć osoby w katalogu. Poniższy fragment zwraca generację w pamięci.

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

Przekaż poprzednią generację do kolejnego `Build`, aby wykorzystać pamięć podręczną. Wszystkie dane odczytywane przez renderer spoza zależności umieść w `Input`. Zmień `Version` po zmianie logiki renderowania. Host sam wybiera sposób publikacji własnych plików. CLI publikuje pięć podstawowych widoków (encje, relacje, wystąpienia, tematy i kontekst). Po analizie czasu i porównaniu źródeł dołącza także dostępne widoki chronologii i uzgodnień. [Silnik projekcji](../projection/build.go) definiuje manifest zależności, skrótów i liczników w `projections/manifest.gfb`. [Manifest dokumentu](GenesisSchemas/projection/README.md) dotyczy osobno każdego `documents/<id>/`.
