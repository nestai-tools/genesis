# Modele AI dla etapów Genesis

`genesis ai models` wyświetla modele i poziomy rozumowania dla obu dostawców. Działa lokalnie. Bez wskazania workspace i poza zainicjalizowanym katalogiem pokazuje ustawienia wbudowane w program. Z poziomu workspace odczytuje też jego konfigurację. To zestawienie ustawień. Dostęp do modelu zależy od konta i wersji CLI.

```bash
genesis ai models
genesis ai models --workspace demo1 --provider codex
genesis ai models --workspace demo1 --provider claude --json
```

| Etap | Codex CLI | Claude Code |
| --- | --- | --- |
| Struktura, artefakty i opisy obrazów (`analyze.structure`, `analyze.knowledge`, `analyze.media`) | gpt-6.2-sol · medium | sonnet · medium |
| Proste partie artefaktów (`analyze.knowledge.simple`) | gpt-6-luna · low | haiku · default |
| Naprawa partii artefaktów (`analyze.knowledge.fallback`) | gpt-6.3-astra · medium | opus · medium |
| Wykrywanie i uzupełnianie pól (`schema.discover`, `schema.enrich`) | gpt-6.2-sol · medium | sonnet · medium |
| Ocena zmian schematu (`schema.review`) | gpt-6.3-astra · medium | opus · medium |
| Projektowanie, recenzja i ulepszanie projekcji (`project.design`, `project.review`, `project.enhance`) | gpt-6.3-astra · medium | opus · medium |
| Adnotacje semantyczne w projekcjach (`project.build`) | gpt-6.2-sol · medium | sonnet · medium |
| Planowanie wyszukiwania i deklaracje instancji (`instance.context`, `instance.extract`) | gpt-6.2-sol · medium | sonnet · medium |
| Spójność semantyczna odpowiedzi (`instance.validate`) | gpt-6.3-astra · medium | opus · medium |
| Wykrywanie ulepszeń (`refine.discover`) | gpt-6.2-sol · medium | sonnet · medium |
| Niezależna weryfikacja (`refine.review`) | gpt-6.3-astra · medium | opus · medium |
| Kontrola między dokumentami (`knowledge.crosscheck`) | gpt-6.2-sol · medium | haiku · default |
| Weryfikacja uzupełnień i decyzje o tożsamości (`knowledge.verify`, `knowledge.review`) | gpt-6.3-astra · medium | opus · medium |
| Zmiany między wydaniami, odkrywanie relacji, chronologia (`knowledge.delta`, `knowledge.discover`, `knowledge.temporal`, `knowledge.temporal-discovery`) | gpt-6.2-sol · medium | sonnet · medium |
| Uzgadnianie twierdzeń (`knowledge.reconcile`) | gpt-6.3-astra · medium | opus · medium |
| Odpowiedź (`ask`) | gpt-6.2-sol · medium | sonnet · medium |
| Badanie źródeł (`research`) | gpt-6.3-astra · medium | opus · medium |
| Układ terminala na żądanie (`status.watch`) | gpt-6-luna · low | haiku · default |

Są to ustawienia startowe. Warianty Claude używają [aliasów Claude Code](https://code.claude.com/docs/en/model-config). Dokładna wersja zależy od dostawcy i instalacji. `default` w kolumnie poziomu rozumowania oznacza, że Genesis pomija flagę `--effort`. Konfiguracja nie przełącza dostawcy bez polecenia. [Qwen3-Embedding](indexes.md) nadal działa lokalnie przy indeksowaniu i wyszukiwaniu. Polecenia `--prepare` i `--submit` pozostawiają generowanie agentowi.

## Jak zmienić ustawienia

Do automatycznej publikacji odsyłaczy potrzebny jest również [lokalny rejestr jakości](refinement.md#rejestr-jakości-modeli). Sama konfiguracja etapu pozwala wybrać model do analizy.

Źródłem konfiguracji wbudowanej jest [ai/models.json](../ai/models.json). Można dodać w katalogu workspace plik `genesis.models.json` z wybranymi etapami. Każdy zmieniany wpis zawiera oba pola `model` i `effort`. Przykład zmienia wyłącznie kontrolę między dokumentami dla Claude.

```json
{
  "knowledge.crosscheck": {
    "claude": {"model": "sonnet", "effort": "medium"}
  }
}
```

Od najwyższego priorytetu obowiązują kolejno

1. Jawne flagi `--model` i `--effort`. Każda zmienia tylko swoje pole. W `process` obejmują cały przebieg.
2. Wpis dla etapu i dostawcy w `genesis.models.json`.
3. Konkretny model przypięty w `genesis.init.json` w polu `ai.model` dla `ai.provider` wraz z jego poziomem `ai.effort`. Ogólne `"model": "default"` pozwala używać ustawień etapów.
4. Ustawienia wbudowane.

Dostawcę wybiera `--provider` lub `ai.provider`. Pole `ai.language` ustala język. W pliku etapów dozwolone wartości `effort` to `default`, `low`, `medium`, `high` i `xhigh`. Genesis wczytuje listę przy starcie komendy. Zmiana pliku w trakcie pracy dotyczy kolejnego uruchomienia. Model określony dla etapu obejmuje też jego wewnętrzne rundy i recenzje. `knowledge.verify` jest osobnym etapem.

`process` i samodzielne polecenia używają tych samych profili. `status --watch` pokazuje ustawienia aktywnego etapu, jeśli zapisał je uruchomiony proces i pozwala na to szerokość terminala. `ai.models` udostępnia zestawienie hostowi przez `genesis.Invoke`. Własny host może przekazać pary ustawień i funkcji generowania przez `Input.Providers` razem z główną funkcją generowania.

## Model dla prostych partii

Przy [grupowej ekstrakcji](process.md#wartości-i-kolejne-wersje-dokumentu) Genesis lokalnie sprawdza każdą partię. Do lżejszego modelu kieruje krótkie partie, w których co najmniej jedna trzecia bloków zawiera pole formularza lub rozpoznaną wartość. Limit wynosi 6000 bajtów tekstu łącznie i 400 bajtów na blok. Tabele, schematy graficzne i wybrane sygnały wyjątków lub odniesień prawnych, np. „chyba że” i „art.”, kierują partię do modelu głównego. To reguły orientacyjne, które mogą nie wykryć trudnego fragmentu.

Flaga `--model` przypina jeden model dla całego przebiegu. Jeśli w `genesis.models.json` ustawisz `analyze.knowledge` dla dostawcy, Genesis użyje go również przy prostych partiach, chyba że podasz osobny wpis `analyze.knowledge.simple` dla tego samego dostawcy. Własny host może przekazać oba modele w `Input.Providers`. Obowiązują wspólny dostawca, język i limit pracowników.

## Model zapasowy dla ekstrakcji

Przy [grupowej ekstrakcji](process.md#wznowienie-ekstrakcji-artefaktów) `process` może raz użyć modelu `analyze.knowledge.fallback` dla części, której nie udało się podzielić ani poprawić. Oba modele korzystają z tego samego dostawcy, języka i wspólnego limitu `--workers`. Każda próba zużywa limit konta. Model zapasowy można zmienić w `genesis.models.json`. Podanie `--model` dla całego przebiegu lub ustawienie tej samej nazwy modelu dla obu etapów wyłącza trzecią próbę.

## Wznowienie Cross-check po zmianie modelu

Przypisanie modelu do `knowledge.crosscheck`, `knowledge.verify` lub `knowledge.reconcile` nie włącza tych etapów. [Cross-check](process.md#opcjonalny-cross-check) i [Reconcile](process.md#opcjonalny-reconcile) można włączać niezależnie.

Zwykły przebieg wykorzystuje zwalidowane wyniki dla bieżącego modelu i poziomu rozumowania. W kontrolowanym wznowieniu można jawnie dopuścić inny profil tego samego dostawcy i języka.

```bash
genesis knowledge crosscheck --workspace demo1 --mode adaptive --plan
genesis knowledge crosscheck --workspace demo1 --mode adaptive --auto \
  --provider codex --model gpt-6.2-sol --effort medium --workers 8 \
  --reuse-from default:medium
```

Genesis najpierw sprawdza bieżący profil, a następnie wskazane profile w kolejności po przecinku. Dla każdej partii odtwarza klucz z dokładnego wejścia, instrukcji, schematu oraz wcześniejszych ustawień. Ponownie waliduje zapisane odpowiedzi i zachowuje podział trudnych partii. Wyniki pozostają w oryginalnej pamięci podręcznej. `coverage.model` identyfikuje model nowych wywołań, a `coverage.reuse_from` zawiera dopuszczone wcześniejsze ustawienia. Licznik `reused` oznacza całe partie odtworzone z pamięci. Przy niezależnym porównaniu modeli pomiń `--reuse-from`.

## Próba w demo1

W próbie z 16 grudnia 2026 r. dla 32 zaplanowanych partii zachowano 18 partii ze starszego przebiegu `default:medium`. Wśród pozostałych 14 partii `gpt-6-luna low` zwrócił 12 całkowicie pustych wyników. Jedna partia pozostała nieukończona, a w jednej trzy z czterech odpowiedzi po podziale były puste. Wynik pusty jest dozwolony przez schemat. Nie stanowi potwierdzenia, że w tekście nie ma istotnych miejsc.

Osobna próba `gpt-6-luna medium` użyła oryginalnych wejść dwóch partii, bez ponowień i bez zmiany raportu. Dla partii 10 model zwrócił 7 uwag, z których 4 przeszły walidację oddzielnie. Dla partii 19 zwrócił 227 uwag, z których 8 przeszło oddzielnie. Obie kompletne odpowiedzi zostałyby odrzucone. Częstym błędem była polska nazwa zamiast dosłownej formy z angielskiego cytatu. To pomiar zgodności odpowiedzi z wymaganiami Genesis na dwóch konkretnych wejściach. Jakość merytoryczna i koszt wymagają odrębnej oceny.
