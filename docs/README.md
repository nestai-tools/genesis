# Genesis · indeks implementacji

[Skille i interfejs Go](agents.md) · [Genesis Knowledge Schema v1](GenesisSchemas/README.md) · [Przykładowe dane](GenesisSchemas/example/README.md) · [Historia zmian](../CHANGELOG.md)

[Obrazy w dokumentach](media.md) opisują import skanów, odtwarzanie plików i opcjonalne przypisywanie kontekstu przez AI.

## Co działa

| Operacja | Skill i komenda | Kod |
| --- | --- | --- |
| Tworzenie lub odświeżanie workspace | `genesis-init` · `init [directory]` | [Inicjalizacja](../internal/workspace/init.go), [instalacja skilli](../internal/workspace/skills.go) |
| Import i wersjonowanie | `genesis-add` · `add <file> --id <id>` | [Dokumenty](../internal/workspace/documents.go), [ekstrakcja](../internal/workspace/extraction.go), [EPUB](../internal/workspace/epub.go) |
| [Osadzone obrazy](GenesisSchemas/media/README.md) | `genesis-add` · `add` oraz `genesis-project` · `project media <id>` | [Spis](../internal/workspace/media.go), [PDF](../internal/workspace/media_pdf.go), [EPUB i Office](../internal/workspace/media_archive.go) |
| [Kontekst obrazów](GenesisSchemas/media-context/README.md) | `genesis-media` · `analyze <id> --stage media` | [Dopasowania](../analysis/media.go), [testy](../internal/adapters/cli/media_test.go) |
| [Wydania dokumentu i migracja](git.md) | `genesis-history` · `history <id>`, `show <id>`, `diff <id>` | [Historia](../internal/workspace/history.go), [commity](../internal/workspace/git.go), [migracja](../internal/workspace/migrate.go) |
| Historia i gałęzie workspace | Bezpośrednio w Git, np. `git log`, `git tag`, `git switch`, `git merge` | [Wskazówki dla agenta](../skills/genesis-versions/SKILL.md) |
| Wyszukiwanie dokumentów i katalogów | `genesis-list` · `list --documents` lub `list --workspaces` | [CLI dokumentów](../internal/adapters/cli/documents.go) |
| Rejestr i aliasy | `genesis-workspace` · `workspace register` lub `workspace unregister` | [Rejestr](../internal/workspace/registry.go) |
| Kontrola logowania i test dostawcy | `genesis-ai` · `ai status` lub `ai test` | [Adaptery](../ai/local.go) |
| Struktura semantyczna | `genesis-structure` · `analyze <id> --stage structure` | [Sterowanie](../analysis/analyze.go), [sekcje](../analysis/structure.go) |
| [Analiza równoległa i kontrola struktury](agents.md#podział-pracy-i-kontrola-struktury) | `genesis-structure` · `analyze <id> --parallel --prepare`, `analyze <id> --validate-only` | [Plan i scalanie](../analysis/parallel.go), [testy walidacji](../analysis/parallel_test.go) |
| Proponowanie wiedzy | `genesis-knowledge` · `analyze <id> --stage knowledge` | [Obiekty i cytaty](../analysis/knowledge.go), [walidacja schematu](GenesisSchemas/schemas.go) |
| [Przegląd, tożsamość i zatwierdzanie](knowledge.md) | `genesis-review` · `knowledge review` oraz `genesis-knowledge` · `knowledge accept` | [Walidacja](../analysis/review.go), [scalanie](../analysis/merge.go), [karty](../analysis/cards.go) |
| [Automatyczne decyzje i korekty](GenesisSchemas/review/README.md) | `genesis-review` · `knowledge review --auto`, `knowledge review --override` | [Oceny AI](../analysis/decisions.go), [odtwarzanie rekordów](../analysis/override.go), [testy](../analysis/auto_review_test.go) |
| [Kontrola wszystkich dokumentów i korekty](knowledge.md) | `genesis-crosscheck` · `knowledge crosscheck`, `knowledge revise` | [Pełny przegląd](../analysis/crosscheck.go), [korekta](../analysis/revise.go) |
| [Widoczny indeks dokumentu](GenesisSchemas/projection/README.md) | `genesis-project` · `project markdown <id>` | [Markdown i manifest](../analysis/project.go), [publikacja w Git](../internal/workspace/projection.go) |
| [Projekcje zatwierdzonej wiedzy](navigation.md#budowa-i-aktualizacja) | `genesis-project` · `project knowledge` | [Silnik](../projection/build.go), [widoki](../analysis/projections.go), [publikacja](../analysis/build_views.go) |
| [Nawigacja i dobór kontekstu](navigation.md) | `genesis-navigate` · `search`, `artifact`, `relations`, `timeline`, `context` | [Odczyt](../analysis/view.go), [zapytania](../analysis/navigate.go), [testy](../analysis/navigation_test.go) |
| [Odpowiedzi z cytatami](ask.md) · [test demo1](demo1-queries.md) | `genesis-ask` · `ask "<question>"` | [Plan i walidacja](../analysis/ask.go), [dobór źródeł](../analysis/ask_context.go), [CLI](../internal/adapters/cli/ask.go), [testy](../analysis/ask_test.go) |

Katalog `genesis skills --json` udostępnia 27 akcji. `init` instaluje 15 skilli, w tym `genesis-versions` z samymi instrukcjami pracy w Git. Nazwy i parametry akcji definiuje [skills/catalog.go](../skills/catalog.go). [Interfejs Go](../actions.go) i [CLI](../internal/adapters/cli/cli.go) korzystają ze wspólnych funkcji [workspace](../genesis.go) oraz pakietów [analysis](../analysis/) i [ai](../ai/).

## Przepływ w terminalu

```bash
genesis init library
genesis add ./book.epub --workspace library --id book --tag book,epub --json
genesis list --workspace library --json
genesis ai status --json
genesis ai test --provider codex --json
genesis analyze book --workspace library --stage structure --provider codex --json
genesis project markdown book --workspace library --json
genesis analyze book --workspace library --stage knowledge --provider codex --json
```

`add` wykonuje lokalny import. W trybie dostawcy polecenia analizy, automatycznego przeglądu i `ask` wysyłają dane do wybranego modelu. `ai test` wysyła syntetyczne pytanie i może zużyć limit konta. Dla Claude użyj `--provider claude`. Narzędzia korzystają z lokalnego logowania CLI. Genesis nie kopiuje tokenów. `ai status` odczytuje stan lokalny. Dopiero `ai test` sprawdza odpowiedź usługi. Przy odrzuceniu logowania użyj odpowiednio `codex login` lub `claude auth login`.

`structure` zapisuje strukturę i od razu tworzy widok w `documents/<id>/index.md`. `project markdown` umożliwia odtworzenie plików z wcześniejszej analizy bez uruchamiania AI. Pola `index` i `path` w wyniku są ścieżkami względem korzenia wybranego workspace. Etap `knowledge` kończy się propozycją do przeglądu. Możesz wznowić przerwany przebieg, powtarzając polecenie z tymi samymi ustawieniami.

## Konfiguracja

Nowy `genesis.init.json` zawiera sekcję `ai`. W istniejących projektach, w których jej brakuje, Genesis stosuje poniższe wartości domyślne bez przepisywania pliku.

```json
{
  "ai": {
    "provider": "codex",
    "model": "default",
    "effort": "high",
    "language": "pl"
  }
}
```

Flagi `--provider`, `--model`, `--effort` i `--language` działają dla pojedynczej analizy. Jeśli wybierzesz innego dostawcę bez podania modelu, CLI użyje domyślnego modelu tego dostawcy. Dla agenta już działającego w folderze dostępna jest [wymiana zadań](agents.md#analiza-w-bieżącej-sesji).

## Dane i testy

- `sources/` zawiera oryginały, metadane i ekstrakcje. `projection-inputs/` zawiera zatwierdzone technicznie wyniki struktury. `knowledge/changes/` przechowuje propozycje wiedzy. Rozważ poufność tekstu, streszczeń i cytatów przed publikacją repozytorium.
- `documents/<id>/` zawiera indeks, sekcje, pełny tekst, manifest i raport walidacji. Historia Git obejmuje ten katalog.
- Lokalny katalog `.genesis/` zawiera m.in. odpowiedzi AI, blokady oraz historię instalacji skilli. Nowe workspace dodają go do `.gitignore`. Istniejący własny `.gitignore` pozostaje bez zmian.
- `go test -race ./...` i `go vet ./...` sprawdzają implementację. [Testy aplikacji](../actions_test.go) obejmują działanie bez binarki Genesis, [testy analizy](../analysis/analyze_test.go) obejmują wznowienie, cytaty i zmianę wydania, a [testy adapterów](../ai/local_test.go) korzystają z lokalnych atrap.
- [Indeks wiedzy](knowledge.md) znajduje się w `knowledge/index.md`. [Plan MVP](GENESIS-MVP-etap-1-plan.md) oraz [RFC v0.3](GENESIS-architecture-v0.3.md) opisują również dalszy rozwój.
