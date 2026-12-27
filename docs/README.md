# Genesis · dokumentacja i indeks implementacji

Genesis przechowuje dokumenty i ich historię w Git. Z pomocą AI tworzy indeksy Markdown, wyodrębnia wiedzę i wiąże ją z cytatami z konkretnych wydań. Możesz przejść od odpowiedzi do źródła, sprawdzić decyzję o połączeniu kart i porównać zmiany między wydaniami.

**[Pierwszy projekt i spis funkcji](features.md)** · **[Pełna dokumentacja CLI](cli.md)** · [Realizacja planu](roadmap.md) · [Future roadmap](roadmap.md#future-roadmap) · [Otwarte zadania](TODO.md) · [Historia zmian](../CHANGELOG.md)

## Jak korzystać z dokumentacji

**[Od dokumentu do własnej instancji](korzystanie-z-wiedzy.md)**

Zacznij tutaj, jeśli chcesz ustalić, co zespół powinien przechowywać wspólnie i co należy do poszczególnych użytkowników. Przewodnik wyjaśnia, jak sprawdzić [źródło odpowiedzi](korzystanie-z-wiedzy.md#skąd-pochodzi-odpowiedź), ocenić [skutki zmian](korzystanie-z-wiedzy.md#co-się-stanie-po-zmianie) i [korzystać z wiedzy drugiego projektu](korzystanie-z-wiedzy.md#kiedy-połączyć-dwa-workspace).

[Instancje projekcji](instances.md) · [Schemat definicji](GenesisSchemas/instance/README.md) · [SDK instancji](../instance/types.go) · [Silnik i migracje](../instance/engine.go) · [Przykładowy formularz](examples/grants/instance.json)

[Lokalny serwer HTTP i SSE](serve.md) · [Wydania na GitHubie](releases.md)

Integrację aplikacji obsługują [polecenie serve](../internal/adapters/cli/serve.go), [router](../internal/adapters/api/server.go), [akcje](../internal/adapters/api/actions.go) i [zadania w tle](../internal/adapters/api/runs.go). [Workflow wydawniczy](../.github/workflows/release.yml) testuje spakowane pliki na Linuxie, Windowsie i macOS.

**[Instalacja na Windowsie, Linuxie i macOS](installation.md)** · [Diagnostyka, ustawienia i obsługa Dockera](cli.md#instalacja-i-usługi) · [Praca bez baz](installation.md#usługi-i-praca-bez-baz)

Obsługę instalacji znajdziesz w [CLI](../internal/adapters/cli/system.go) i [warstwie usług](../system.go). [Konfiguracja](../internal/system/config.go), [Compose](../internal/system/services.go) i [kolejka indeksów](../analysis/offline.go) są niezależne od dostawcy AI.

**[Projekcje krok po kroku](projections.md)** · [Projektowanie z AI](projection-designer.md) · [Projection SDK i Runtime](projection-sdk.md) · [Grantoza i Genesis · projekt integracji](grantoza.md)

| Cel | Gdzie zajrzeć |
| --- | --- |
| Znaleźć składnię i przykład polecenia | [Komendy, opcje i wartości domyślne](cli.md), [wyniki i kody zakończenia](cli.md#pomoc-i-oznaczenia), [diagnostyka](cli.md#diagnostyka) |
| Zacząć bez AI | [Instalacja i dwa wydania](features.md#dwa-wydania-bez-ai), [importowane formaty](features.md#jakie-pliki-można-dodać), [Git i przywracanie](git.md) |
| Wybrać lub przenieść projekt | [Rejestr, UUID, kopie i sprzątanie](workspaces.md) |
| Przetworzyć dokumenty | [Plan i automatyczny przebieg](process.md), [wybór modeli](models.md), [terminal, ETA i partie](process.md#podgląd-w-terminalu), [analiza etapami](#przepływ-w-terminalu) |
| Analizować wymagania naboru | [Profile i uzupełnianie wiedzy](profiles.md), [typy, pola i walidacja](GenesisSchemas/profile/README.md) |
| Pracować ze skanami i wzorami | [Obrazy w dokumentach](media.md), [PDF i TeX](tex.md) |
| Sprawdzić wynik analizy | [Artefakty, audyt i decyzje](knowledge.md), [Discovery](GenesisSchemas/discovery/README.md), [hierarchię](GenesisSchemas/structural-discovery/README.md), [globalną recenzję i strony PDF](GenesisSchemas/structural-global-review/README.md), [Temporal](GenesisSchemas/temporal/README.md), [wątki i zależności czasowe](GenesisSchemas/temporal-discovery/README.md), [Reconcile](GenesisSchemas/reconcile/README.md), [delta wydań](GenesisSchemas/knowledge-delta/README.md) |
| Wznowić zatrzymaną analizę | [Pauza i limit workerów](process.md#sterowanie-przebiegiem), [odzyskiwanie ekstrakcji](process.md#wznowienie-ekstrakcji-artefaktów), [blokady Temporal Discovery](GenesisSchemas/temporal-discovery/README.md#ponowienie-zablokowanych-partii) |
| Znaleźć fragment lub uzyskać odpowiedź | [SQLite i ripgrep](markdown.md), [nawigacja](navigation.md), [drzewo relacji i cytaty](graph.md), [opcjonalne indeksy](indexes.md), [odpowiedzi z cytatami](ask.md), [badanie wielu źródeł](research.md) |
| Przygotować widok dla aplikacji | [Chronologia z akt](projections.md#chronologia-z-akt), [godziny z cytatów](projections.md#godziny-z-cytatów), [odczyt publikacji](projections.md#odczyt-w-aplikacji), [przenoszenie między projektami](projections.md#aktualizacja-i-przenoszenie) |
| Zintegrować aplikację lub agenta | [Katalog CLI i akcji Go](features.md#katalog-akcji), [skille i przyciski](agents.md), [Genesis Knowledge Schema v1](GenesisSchemas/README.md), [dane przykładowe](GenesisSchemas/example/README.md), [mapa kodu](#co-działa) |
| Sprawdzić jakość wyników | [Walidacja odbudowy](validation.md), [cytaty i źródła](ask.md), [weryfikacja odpowiedzi](research.md), [koszt Cross-check](crosscheck-cost.md) |

## Jak powstaje odpowiedź

```mermaid
flowchart TD
    A["Import i wydanie w Git"] --> B["Źródło i adresowalne bloki"]
    B --> C["Struktura i sekcje Markdown"]
    C --> D["Propozycja wiedzy z cytatami"]
    C -.-> S["Przy aktywnym profilu · odkrywanie i ocena schematu"]
    S -.-> D
    D --> E["Przegląd tożsamości i akceptacja"]
    E --> F["Karty i widoki Markdown"]
    E --> K["Relacje, hierarchia i chronologia, gdy są dane"]
    K --> F
    K -.-> T["Opcjonalne Temporal Discovery"]
    T -.-> F
    F --> G["Wyszukanie kandydatów"]
    C -.-> H["Opcjonalny graf Neo4j"]
    F -.-> H
    H -.-> G
    G --> I["Odczyt fragmentów i sprawdzenie cytatów"]
    B --> I
    C --> I
    I --> J["Odpowiedź z odnośnikami do wydań"]
```

Na przykład hasło „wymiana filtra” może prowadzić do karty urządzenia. Aby uzasadnić zalecany termin wymiany, sprawdź oryginalny fragment instrukcji. [Jak ocenić wynik porównania](research.md#jak-ocenić-wynik-porównania) opisuje weryfikację kilku źródeł.

Aplikacja udostępnia te same operacje przez [CLI](../internal/adapters/cli/cli.go) i [interfejs Go](../actions.go). [Skille](agents.md) podpowiadają agentowi, jak je wykorzystać. Dostawca AI zwraca propozycje, a Genesis sprawdza ich format, odwołania i zgodność cytatów ze źródłem. Ocenę znaczenia i rozstrzygnięcia tożsamości zachowuje [przegląd wiedzy](knowledge.md).

## Plany i decyzje

[Plan etapu 1](GENESIS-MVP-etap-1-plan.md) opisuje pierwszy przebieg od importu do porównania wydań. [RFC v0.3](GENESIS-architecture-v0.3.md) przedstawia szerszą koncepcję i przykładowe interfejsy. [Stan realizacji](roadmap.md) zestawia oba dokumenty z kodem, testami i raportami. Aktualną składnię podają [dokumentacja CLI](cli.md) i pomoc zainstalowanej wersji, np. `genesis process --help`. [Katalog akcji](features.md#katalog-akcji) mapuje polecenia na interfejs Go.

W zwykłym przebiegu [Cross-check](process.md#opcjonalny-cross-check) i [Reconcile](process.md#opcjonalny-reconcile) są wyłączone. [Etap H](refinement.md) pozwala kolejkować wykorzystane źródła, sprawdzać odkrycia i publikować ulepszenia. [Kontrola jakości](../evolution/guard.go) i [proces](../analysis/refine.go) mają niezależne testy.

## Co działa

| Operacja | Skill i komenda | Kod |
| --- | --- | --- |
| [Ustawienia modeli](models.md) | `genesis-process` · `ai models` | [Profile](../ai/models.json), [odczyt i priorytety](../ai/models.go) |
| [Stan i plan](process.md) | `genesis-status` · `status`, `plan` | [Stan](../analysis/status.go), [plan](../analysis/plan.go) |
| [Podgląd TUI i A2UI](process.md#podgląd-w-terminalu) | `genesis-status` · `status --watch` | [Widok](../internal/watchui/view.go), [katalog](../internal/watchui/catalog.json), [agent](../internal/watchui/agent.go), [testy](../internal/watchui/watch_test.go) |
| [Partie i mapa](process.md#równoległe-partie-jednego-dokumentu) | `genesis-process` · `process --adaptive-batching` | [Pula](../analysis/batches.go), [ekstrakcja](../analysis/grouped.go), [mapa](../internal/watchui/batches.go), [testy](../analysis/grouped_test.go) |
| [Relacje wnioskowane](GenesisSchemas/discovery/README.md) | `genesis-discover` · `knowledge discover` | [Grupy i dowody](../analysis/discovery_graph.go), [recenzja i publikacja](../analysis/discovery.go), [test na dwóch tomach](../analysis/discovery_test.go) |
| [Chronologia](GenesisSchemas/temporal/README.md) | `genesis-temporal` · `knowledge temporal`, `timeline --chronological` | [Zdarzenia i kolejność](../analysis/temporal.go), [raporty](../analysis/synthesis.go), [walidacja](../analysis/temporal_test.go) |
| [Hierarchia](GenesisSchemas/structural-discovery/README.md) | `genesis-structural-discovery` · `knowledge structural-discovery` | [Kontekst i recenzja](../analysis/structural.go), [publikacja](../analysis/structural_view.go), [testy](../analysis/structural_workflow_test.go) |
| [Temporal Discovery](GenesisSchemas/temporal-discovery/README.md) | `genesis-temporal-discovery` · `knowledge temporal-discovery` | [Dobór grup](../analysis/temporal_discovery_groups.go), [walidacja](../analysis/temporal_discovery.go), [testy przebiegu](../analysis/temporal_discovery_workflow_test.go) |
| [Porównanie źródeł](GenesisSchemas/reconcile/README.md) | `genesis-reconcile` · `knowledge reconcile`, `process --reconcile` | [Pary i oceny](../analysis/reconcile.go), [widoki](../analysis/synthesis_views.go), [test przebiegu](../analysis/synthesis_test.go) |
| [Zmiany wiedzy](GenesisSchemas/knowledge-delta/README.md) | `genesis-delta` · `knowledge delta <id>`, `diff <id> --knowledge` | [Porównania](../analysis/comparison.go), [publikacja](../analysis/knowledge_delta.go) |
| [Automatyczny przebieg](process.md) | `genesis-process` · `process` | [Przebieg](../analysis/process.go), [partie zadań](../analysis/workflow_tasks.go), [CLI](../internal/adapters/cli/workflow.go), [testy](../analysis/process_test.go) |
| Tworzenie lub odświeżanie workspace | `genesis-init` · `init [directory]` | [Inicjalizacja](../internal/workspace/init.go), [instalacja skilli](../internal/workspace/skills.go) |
| Import i wersjonowanie | `genesis-add` · `add <file> --id <id>` | [Dokumenty](../internal/workspace/documents.go), [ekstrakcja](../internal/workspace/extraction.go), [EPUB](../internal/workspace/epub.go) |
| [Wzory matematyczne](tex.md) | `genesis-add` · `add book.pdf --tex book.tex --id book` lub `add book.tex --id book` | [TeX i wskazówki stron](../internal/workspace/tex.go), [testy](../internal/adapters/cli/tex_test.go) |
| [Osadzone obrazy](GenesisSchemas/media/README.md) | `genesis-add` · `add` oraz `genesis-project` · `project media <id>` | [Spis](../internal/workspace/media.go), [PDF](../internal/workspace/media_pdf.go), [EPUB i Office](../internal/workspace/media_archive.go) |
| [Kontekst obrazów](GenesisSchemas/media-context/README.md) | `genesis-media` · `analyze <id> --stage media` | [Dopasowania](../analysis/media.go), [testy](../internal/adapters/cli/media_test.go) |
| [Wydania dokumentu i migracja](git.md) | `genesis-history` · `history <id>`, `show <id>`, `diff <id>` | [Historia](../internal/workspace/history.go), [commity](../internal/workspace/git.go), [migracja](../internal/workspace/migrate.go) |
| Historia i gałęzie workspace | Bezpośrednio w Git, np. `git log`, `git tag`, `git switch`, `git merge` | [Wskazówki dla agenta](../skills/genesis-versions/SKILL.md) |
| Wyszukiwanie dokumentów i katalogów | `genesis-list` · `list --documents` lub `list --workspaces` | [CLI dokumentów](../internal/adapters/cli/documents.go) |
| [UUID, kopie i aliasy](workspaces.md) | `genesis-workspace` · `workspace register` lub `workspace unregister` | [Rejestr](../internal/workspace/registry.go), [tożsamość](../internal/workspace/identity.go) |
| [Sprzątanie projekcji](workspaces.md#sprzątanie) | `genesis-workspace` · `gc` | [Retencja](../internal/workspace/gc.go), [Neo4j](../projection/indexes/gc.go) |
| Kontrola logowania i test dostawcy | `genesis-ai` · `ai status` lub `ai test` | [Adaptery](../ai/local.go) |
| Struktura semantyczna | `genesis-structure` · `analyze <id> --stage structure` | [Sterowanie](../analysis/analyze.go), [sekcje](../analysis/structure.go) |
| [Analiza równoległa i kontrola struktury](agents.md#podział-pracy-i-kontrola-struktury) | `genesis-structure` · `analyze <id> --parallel --prepare`, `analyze <id> --validate-only` | [Plan i scalanie](../analysis/parallel.go), [testy walidacji](../analysis/parallel_test.go) |
| [Profile dziedzinowe](profiles.md) | `genesis-schema` · `init --profile grants`, `schema` | [Typy i walidacja](../analysis/schema_types.go), [historia](../analysis/schema_store.go), [odkrywanie i ocena](../analysis/schema_workflow.go), [globalny przegląd](../analysis/schema_global.go), [operacje](../analysis/schema_operations.go), [testy przeglądu](../analysis/schema_global_test.go), [uzupełnianie](../analysis/schema_enrich.go), [testy](../analysis/schema_workflow_test.go) |
| Proponowanie wiedzy | `genesis-knowledge` · `analyze <id> --stage knowledge` | [Obiekty i cytaty](../analysis/knowledge.go), [walidacja schematu](GenesisSchemas/schemas.go) |
| [Przegląd, tożsamość i zatwierdzanie](knowledge.md) | `genesis-review` · `knowledge review` oraz `genesis-knowledge` · `knowledge accept` | [Walidacja](../analysis/review.go), [scalanie](../analysis/merge.go), [karty](../analysis/cards.go) |
| [Równoległa kontrola scaleń](knowledge.md#równoległa-kontrola-scaleń) | `genesis-process` · `process --workers 8`, `status --watch` | [Zależności](../analysis/merge_checks.go), [testy](../analysis/merge_checks_test.go), [liczniki](process.md#liczniki-wiedzy) |
| [Automatyczne decyzje i korekty](GenesisSchemas/review/README.md) | `genesis-review` · `knowledge review --auto`, `knowledge review --override` | [Oceny AI](../analysis/decisions.go), [odtwarzanie rekordów](../analysis/override.go), [testy](../analysis/auto_review_test.go) |
| [Agent badawczy](research.md) | `genesis-research` · `research` | [Pętla badania](../analysis/research.go), [odczyty](../analysis/research_tools.go), [CLI](../internal/adapters/cli/research.go), [testy](../analysis/research_test.go) |
| [Drzewo relacji w Neo4j](graph.md) | `genesis-navigate` · `graph` | [Przejście po grafie](../projection/indexes/explore.go), [cytaty](../analysis/graph.go), [CLI](../internal/adapters/cli/graph.go), [testy](../projection/indexes/explore_test.go) |
| [Projection SDK i Runtime](projection-sdk.md) | `genesis-project` · `project list`, `build`, `status`, `read` | [Kontrakt](../projection/sdk.go), [wykonanie](../projection/runtime.go), [publikacja](../projection/store.go), [workspace](../analysis/sdk.go), [bazy](../analysis/sdk_indexes.go), [próby awarii](../projection/runtime_test.go) |
| [Biblioteki, wersje i praca z AI](projection-designer.md) | `genesis-projection-designer`, `genesis-projection-review`, `genesis-projection-enhance` | [Kompilator](../projection/recipe.go), [rejestr](../analysis/projection_registry.go), [przebudowa](../analysis/projection_build.go), [wymiana z AI](../analysis/projection_ai.go), [test](../analysis/projection_recipes_test.go) |
| [Struktura i tekst Markdown](markdown.md) | `project sqlite`, `rg`, `outline`, `retrieve`, `context`, `ask` | [Baza](../analysis/sqlite.go), [wyszukiwanie](../analysis/sqlite_search.go), [pomiary](../benchmarks/markdown/README.md) |
| [FlatBuffers](flatbuffers.md) | `--flatbuffers`, API `/v2`, archiwum | [Format](../internal/wire/message.fbs), [testy](../internal/wire/records_test.go) |
| [Indeksy lokalne i wyszukiwanie](indexes.md) | `genesis-project` · `project indexes` oraz `genesis-navigate` · `retrieve` | [Adaptery](../projection/indexes/), [dane](../analysis/index_data.go), [cykl życia](../analysis/indexes.go), [odczyt Markdown i kontekst](../analysis/index_markdown.go), [selekcja sekcji](../analysis/selection.go), [integracja](../analysis/indexes_test.go) |
| [Kontrola selektywna i weryfikacja](GenesisSchemas/crosscheck-review/README.md) | `genesis-process` · `process --crosscheck adaptive` | [Selekcja](../analysis/selection.go), [weryfikacja](../analysis/check_review.go) |
| [Kontrola wszystkich dokumentów i korekty](knowledge.md) | `genesis-crosscheck` · `knowledge crosscheck`, `knowledge revise` | [Pełny przegląd](../analysis/crosscheck.go), [korekta](../analysis/revise.go) |
| [Widoczny indeks dokumentu](GenesisSchemas/projection/README.md) | `genesis-project` · `project markdown <id>` | [Markdown i manifest](../analysis/project.go), [publikacja w Git](../internal/workspace/projection.go) |
| [Projekcje zatwierdzonej wiedzy](navigation.md#budowa-i-aktualizacja) | `genesis-project` · `project knowledge` | [Silnik](../projection/build.go), [widoki](../analysis/projections.go), [publikacja](../analysis/build_views.go) |
| [Walidator odbudowy](validation.md) | `genesis-project` · `project validate` | [Porównanie](../analysis/validate.go), [historia Git](../internal/workspace/replay.go), [tymczasowe indeksy](../projection/indexes/trial.go), [test](../analysis/validate_test.go) |
| [Nawigacja i dobór kontekstu](navigation.md) | `genesis-navigate` · `search`, `artifact`, `relations`, `timeline`, `context` | [Odczyt](../analysis/view.go), [zapytania](../analysis/navigate.go), [testy](../analysis/navigation_test.go) |
| [Odpowiedzi z cytatami](ask.md) | `genesis-ask` · `ask "<question>"` | [Plan i walidacja](../analysis/ask.go), [dobór źródeł](../analysis/ask_context.go), [CLI](../internal/adapters/cli/ask.go), [testy](../analysis/ask_test.go) |

Katalog `genesis skills --json` udostępnia 61 akcji. `init` instaluje 27 skilli, w tym `genesis-versions` z samymi instrukcjami pracy w Git. [Katalog](../skills/catalog.go) definiuje nazwy i parametry akcji. [Interfejs Go](../actions.go) i [CLI](../internal/adapters/cli/cli.go) korzystają ze wspólnych funkcji [workspace](../genesis.go) oraz pakietów [analysis](../analysis/) i [ai](../ai/).

## Przepływ w terminalu

Zacznij lokalnie. Poniższe polecenia zakładają, że masz plik `book.epub` i wolną nazwę `library` w rejestrze.

```bash
genesis init library
genesis add ./book.epub --workspace library --id book --tag book,epub --json
genesis list --workspace library --json
genesis ai status --json
genesis plan --workspace library
```

### Wybór zakresu analizy

Wybierz wariant odpowiedni dla projektu. Operacje AI mogą wysłać treść do dostawcy i zużyć limit konta. [Opcje przebiegu](cli.md#plan-i-przetwarzanie) określają również, kiedy Genesis zatwierdza wiedzę.

| Cel | Polecenie |
| --- | --- |
| Utworzyć strukturę dokumentów | `genesis process --workspace library --until structure` |
| Dojść do propozycji przed akceptacją | `genesis process --workspace library --until knowledge --adaptive-batching --workers 8` |
| Wykonać pierwszy dostępny krok | `genesis process --workspace library --next` |
| Wznowić pełny przebieg z automatycznym zatwierdzaniem | `genesis process --workspace library --adaptive-batching --workers 8` |
| Obserwować i sterować w drugim terminalu | `genesis status --workspace library --watch` |

### Ręczne opracowanie jednej książki

Jeśli chcesz samodzielnie wybrać dokument i moment przeglądu, użyj `analyze`. W wyniku ostatniej komendy znajdź w tablicy `steps` wpis z `action` równym `knowledge.review` dla dokumentu `book`. Wartość `change` identyfikuje propozycję do [przeglądu wiedzy](cli.md#decyzje-i-audyt).

```bash
genesis analyze book --workspace library --stage structure --provider codex --json
genesis analyze book --workspace library --validate-only
genesis analyze book --workspace library --stage knowledge --provider codex --json
genesis plan --workspace library --json
```

`add` wykonuje lokalny import. W trybie dostawcy polecenia analizy, automatycznego przeglądu, `research` i `ask` wysyłają dane do wybranego modelu. `ai test` wysyła syntetyczne pytanie i może zużyć limit konta. Dla Claude użyj `--provider claude`. Narzędzia korzystają z lokalnego logowania CLI. Genesis nie kopiuje tokenów. `ai status` odczytuje stan lokalny. Dopiero `ai test` sprawdza odpowiedź usługi. Przy odrzuceniu logowania użyj odpowiednio `codex login` lub `claude auth login`.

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

Flaga `--provider` wybiera dostawcę, a `--language` język. Przy `"model": "default"` Genesis korzysta z [profili dla etapów](models.md). Jawne `--model` i `--effort` mają pierwszeństwo, w `process` obejmują cały przebieg. Dla agenta już działającego w folderze dostępna jest [wymiana zadań](agents.md#analiza-w-bieżącej-sesji).

## Dane i testy

- `sources/` zawiera oryginały, metadane i ekstrakcje. `projection-inputs/` zawiera zatwierdzone technicznie wyniki struktury. `knowledge/changes/` przechowuje propozycje wiedzy. Rozważ poufność tekstu, streszczeń i cytatów przed publikacją repozytorium.
- `documents/<id>/` zawiera indeks, sekcje, pełny tekst, manifest i raport walidacji. Historia Git obejmuje ten katalog.
- Lokalny katalog `.genesis/` zawiera m.in. odpowiedzi AI, blokady oraz historię instalacji skilli. Nowe workspace dodają go do `.gitignore`. Istniejący własny `.gitignore` pozostaje bez zmian.
- `go test -race ./...` i `go vet ./...` sprawdzają implementację. [Testy aplikacji](../actions_test.go) obejmują działanie bez binarki Genesis, [testy analizy](../analysis/analyze_test.go) obejmują wznowienie, cytaty i zmianę wydania, a [testy adapterów](../ai/local_test.go) korzystają z lokalnych atrap.
- [Indeks wiedzy](knowledge.md) znajduje się w `knowledge/index.md`. [Plan MVP](GENESIS-MVP-etap-1-plan.md) oraz [RFC v0.3](GENESIS-architecture-v0.3.md) opisują również dalszy rozwój.
