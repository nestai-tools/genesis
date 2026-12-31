# Modele AI dla etapów Genesis

`genesis ai models` wyświetla modele i poziomy rozumowania dla wszystkich dostawców. Działa lokalnie. Bez wskazania workspace i poza zainicjalizowanym katalogiem pokazuje ustawienia wbudowane w program. Z poziomu workspace odczytuje też jego konfigurację. To zestawienie ustawień. Dostęp do modelu zależy od konta i konfiguracji dostawcy.

```bash
genesis ai models
genesis ai models --provider codex
genesis ai models --provider claude --json
genesis ai models --provider api
```

## Własny serwer API

Dostawca `api` łączy się bezpośrednio z serwerem zgodnym z Chat Completions.
Jeśli masz już własny serwer w Grantozie, wskaż jej katalog główny.

```bash
genesis ai connect --grantoza /sciezka/do/grantoza
genesis ai status --provider api
genesis ai test --provider api --effort low
```

Podczas łączenia Genesis sprawdza katalog `GET /models`. Wybiera jedyny dostępny model.
Jeżeli serwer udostępnia kilka modeli, dodaj do `connect` opcję `--model <id>`.
W katalogu konfiguracji użytkownika Genesis powstaje `api.json` ze ścieżką
do Grantozy, skrótem adresu i nazwą modelu. Przy uruchomieniu Genesis odczytuje
adres z `.panel/model-api.json` i pasujący klucz z `.panel/.env`. Po zmianie
klucza wystarczy uruchomić kolejne polecenie. Zmiana adresu wymaga ponownego
`connect`. Panel Grantozy może przekazać powiązanie bezpośrednio na czas
konkretnego zadania. Klucz pozostaje w konfiguracji Grantozy.

Bez Grantozy ustaw w środowisku `GENESIS_API_BASE_URL` (np. `http://localhost:8000/v1`),
`GENESIS_API_KEY` i `GENESIS_API_MODEL`. Do przekazania klucza użyj menedżera
sekretów. Ustawienie adresu lub klucza w środowisku wybiera tę konfigurację dla CLI.
Wymagane są wtedy oba. Poza localhost i prywatnymi adresami IP wymagany jest HTTPS.
Używaj HTTP wyłącznie w zaufanej sieci. Genesis odrzuca przekierowania.

`status` sprawdza lokalną konfigurację, a `test` wysyła krótkie sztuczne zadanie.
Po połączeniu wybierasz dostawcę dla konkretnego uruchomienia lub ustawiasz
`genesis setup --mode ai --provider api --language pl` dla nowych projektów.

```bash
genesis process --provider api --until structure --workers 1 --effort high
genesis ask "Jaki jest termin zgłoszeń?" --markdown --provider api --effort low
```

Wszystkie etapy używają wybranego modelu API, chyba że podasz inny przez
`--model` lub w `genesis.models.json`. Domyślnie serwer dobiera poziom rozumowania.
Jawna opcja `--effort` ustawia `reasoning_effort`. Dla Mistral 5 Nano wybierz
`low`, `high` albo `max`. Ustawienie liczby równoległych zadań zależy od zasobów serwera.

Genesis wysyła do `POST /chat/completions` instrukcję, schemat JSON i treść zadania.
Odczyt obrazów stron wymaga modelu obsługującego obrazy. Genesis sprawdza wynik
przed zapisem. Odpowiedź ucięta przez serwer lub próba wywołania narzędzia kończy
się błędem. W razie problemu dostawca pozostaje ten sam.

## Wbudowane profile CLI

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
| Decyzje o tożsamości (`knowledge.review`) i zapasowy model dla Relation Discovery (`knowledge.verify`) | gpt-6.3-astra · medium | opus · medium |
| Zmiany między wydaniami, odkrywanie relacji, chronologia (`knowledge.delta`, `knowledge.discover`, `knowledge.temporal`, `knowledge.temporal-discovery`) | gpt-6.2-sol · medium | sonnet · medium |
| Uzgadnianie twierdzeń (`knowledge.reconcile`) | gpt-6.3-astra · medium | opus · medium |
| Odpowiedź (`ask`) | gpt-6.2-sol · medium | sonnet · medium |
| Badanie źródeł (`research`) | gpt-6.3-astra · medium | opus · medium |
| Układ terminala na żądanie (`status.watch`) | gpt-6-luna · low | haiku · default |

Są to ustawienia startowe. Warianty Claude używają [aliasów Claude Code](https://code.claude.com/docs/en/model-config). Dokładna wersja zależy od dostawcy i instalacji. `default` w kolumnie poziomu rozumowania oznacza, że Genesis pomija flagę `--effort`. Konfiguracja nie przełącza dostawcy bez polecenia. Indeksowanie Markdown i publikacja grafu działają bez modelu. Polecenia `--prepare` i `--submit` pozostawiają generowanie agentowi.

## Jak zmienić ustawienia

Do automatycznej publikacji odsyłaczy potrzebny jest również [lokalny rejestr jakości](refinement.md#rejestr-jakości-modeli). Sama konfiguracja etapu pozwala wybrać model do analizy.

Źródłem konfiguracji wbudowanej jest [ai/models.json](../ai/models.json). Można dodać w katalogu workspace plik `genesis.models.json` z wybranymi etapami. Każdy zmieniany wpis zawiera oba pola `model` i `effort`. Przykład zmienia model przeglądu tożsamości dla Claude.

```json
{
  "knowledge.review": {
    "claude": {"model": "sonnet", "effort": "medium"}
  }
}
```

Od najwyższego priorytetu obowiązują kolejno

1. Jawne flagi `--model` i `--effort`. Każda zmienia tylko swoje pole. W `process` obejmują cały przebieg.
2. Wpis dla etapu i dostawcy w `genesis.models.json`.
3. Konkretny model przypięty w `genesis.init.json` w polu `ai.model` dla `ai.provider` wraz z jego poziomem `ai.effort`. Ogólne `"model": "default"` pozwala używać ustawień etapów.
4. Ustawienia wbudowane.

Dostawcę wybiera `--provider` lub `ai.provider`. Pole `ai.language` ustala język. W pliku etapów dozwolone wartości `effort` to `default`, `low`, `medium`, `high` i `xhigh`. Dostawca `api` obsługuje również `max`. Genesis wczytuje listę przy starcie komendy. Zmiana pliku w trakcie pracy dotyczy kolejnego uruchomienia. Model określony dla etapu obejmuje też jego wewnętrzne rundy i recenzje. Profil `knowledge.verify` dostarcza zapasowy model dla `--discovery-fallback`.

`process` i samodzielne polecenia używają tych samych profili. `status --watch` pokazuje ustawienia aktywnego etapu, jeśli zapisał je uruchomiony proces i pozwala na to szerokość terminala. `ai.models` udostępnia zestawienie hostowi przez `genesis.Invoke`. Własny host może przekazać pary ustawień i funkcji generowania przez `Input.Providers` razem z główną funkcją generowania.

## Model dla prostych partii

Przy [grupowej ekstrakcji](process.md#wartości-i-kolejne-wersje-dokumentu) Genesis lokalnie sprawdza każdą partię. Do lżejszego modelu kieruje krótkie partie, w których co najmniej jedna trzecia bloków zawiera pole formularza lub rozpoznaną wartość. Limit wynosi 6000 bajtów tekstu łącznie i 400 bajtów na blok. Tabele, schematy graficzne i wybrane sygnały wyjątków lub odniesień prawnych, np. „chyba że” i „art.”, kierują partię do modelu głównego. To reguły orientacyjne, które mogą nie wykryć trudnego fragmentu.

Flaga `--model` przypina jeden model dla całego przebiegu. Jeśli w `genesis.models.json` ustawisz `analyze.knowledge` dla dostawcy, Genesis użyje go również przy prostych partiach, chyba że podasz osobny wpis `analyze.knowledge.simple` dla tego samego dostawcy. Własny host może przekazać oba modele w `Input.Providers`. Obowiązują wspólny dostawca, język i limit pracowników.

## Model zapasowy dla ekstrakcji

Przy [grupowej ekstrakcji](process.md#wznowienie-ekstrakcji-artefaktów) `process` może raz użyć modelu `analyze.knowledge.fallback` dla części, której nie udało się podzielić ani poprawić. Oba modele korzystają z tego samego dostawcy, języka i wspólnego limitu `--workers`. Każda próba zużywa limit konta. Model zapasowy można zmienić w `genesis.models.json`. Podanie `--model` dla całego przebiegu lub ustawienie tej samej nazwy modelu dla obu etapów wyłącza trzecią próbę.

## Zmiana modelu podczas ekstrakcji wiedzy

Zatrzymaj przyjmowanie nowych zadań w `status --watch` i zaczekaj, aż aktywne wywołania zapiszą wyniki. Zakończ poprzedni proces przed uruchomieniem nowego. Gotowe propozycje pozostają w workspace. Dla dokumentów w trakcie ekstrakcji można jawnie dopuścić sprawdzone odpowiedzi z jednego wcześniejszego profilu. W tym celu ustaw w `genesis.models.json` profil docelowy oraz `reuse_from`.

```json
{
  "analyze.knowledge": {
    "codex": {
      "model": "gpt-6.3-astra",
      "effort": "medium",
      "reuse_from": {"model": "gpt-6.2-sol", "effort": "medium"}
    }
  }
}
```

Wznów `genesis process --provider codex` z dotychczasowym językiem i podziałem partii. Ustawienie dotyczy grupowej ekstrakcji. Działa tylko przy zgodności docelowego modelu i poziomu rozumowania. Dostawca i język muszą być wspólne. Podanie innego modelu lub poziomu rozumowania w CLI wyłącza to ustawienie.

Genesis najpierw sprawdza zapis bieżącego profilu. Następnie odtwarza identyfikator zadania dla poprzedniego profilu z tego samego dokumentu, wydania, instrukcji, schematu, kontekstu i odwołań do stron. Ponownie sprawdza poprawność odpowiedzi i cytatów. Brak zapisu oznacza zlecenie pracy bieżącemu profilowi. Uszkodzony zapis zatrzymuje wznowienie. W [metadanych przebiegu](GenesisSchemas/run/README.md) pole `reused_from` wskazuje oryginalny model i numery odzyskanych partii. Po zakończeniu ekstrakcji można usunąć ustawienie `reuse_from`.
