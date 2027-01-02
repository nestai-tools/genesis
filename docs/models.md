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
Dla Mistral 5 Nano opcja `--effort` wybiera profil `fast`, `low`, `medium`, `high` lub `extreme`.
Domyślny profil Nano to `medium`. Genesis ustawia limit generowania jako sumę
budżetu rozumowania i rezerwy na odpowiedź. Liczba równoległych zadań zależy od zasobów serwera.

Genesis wysyła do `POST /chat/completions` instrukcję, schemat JSON i treść zadania.
Wspólny adapter API sprawdza obsługę Structured Outputs dla każdego modelu i stosuje wynik we wszystkich etapach.
Gdy serwer ją obsługuje, schemat trafia wyłącznie do `response_format`.
Odczyt obrazów stron wymaga modelu obsługującego obrazy. Genesis sprawdza wynik
przed zapisem. Odrzuca urwane odpowiedzi i próby wywołania narzędzi.
Zasady [podziału partii](process.md#grupowanie-sekcji-i-korekta-cytatów-przez-ai)
określają dalsze postępowanie.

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
| Decyzje o tożsamości (`knowledge.review`) i sprawdzanie źródeł (`knowledge.verify`, także zapasowy model dla Relation Discovery) | gpt-6.3-astra · medium | opus · medium |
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

1. Jawne flagi `--model` i `--effort`. Każda zmienia tylko swoje pole. W `process` obejmują wszystkie zwykłe profile. Opcjonalny profil System One zachowuje własne ustawienia.
2. Wpis dla etapu i dostawcy w `genesis.models.json`.
3. Konkretny model przypięty w `genesis.init.json` w polu `ai.model` dla `ai.provider` wraz z jego poziomem `ai.effort`. Ogólne `"model": "default"` pozwala używać ustawień etapów.
4. Ustawienia wbudowane.

Dostawcę wybiera `--provider` lub `ai.provider`. Pole `ai.language` ustala język. W pliku etapów dozwolone wartości `effort` to `default`, `low`, `medium`, `high` i `xhigh`. Adaptery `claude` i `api` obsługują również `max`, gdy model go udostępnia. Genesis wczytuje listę przy starcie komendy. Zmiana pliku w trakcie pracy dotyczy kolejnego uruchomienia. Model określony dla etapu obejmuje też jego wewnętrzne rundy i recenzje. Profil `knowledge.verify` dostarcza zapasowy model dla `--discovery-fallback`.

`process` i samodzielne polecenia używają tych samych profili. `status --watch` pokazuje ustawienia aktywnego etapu, jeśli zapisał je uruchomiony proces i pozwala na to szerokość terminala. `ai.models` udostępnia zestawienie hostowi przez `genesis.Invoke`. Własny host może przekazać pary ustawień i funkcji generowania przez `Input.Providers` razem z główną funkcją generowania.

## Adaptacyjny poziom rozumowania

W trybie dostawcy `genesis process` domyślnie stosuje `--adaptive-effort` i `--prefer-low`. Użyj `--prefer-low=false`, żeby wrócić do ostrożniejszej klasyfikacji, lub `--adaptive-effort=false`, żeby wyłączyć obie opcje. W HTTP odpowiadają im pola `prefer_low` i `adaptive_effort` wywołania `process` z `ai=true`. Nie zmienia to trybu przekazywania zadań agentowi. Przed wysłaniem dokumentów polecenie sprawdza możliwości konkretnego modelu. Żeby je podejrzeć, użyj `genesis ai efforts --provider api --model NAZWA --json`.

W przypadku API pierwszeństwo ma lista poziomów dla dokładnego identyfikatora w `/models`, również w polu `capabilities`. Pusta lista oznacza brak dostępnych poziomów. Jeżeli serwer nie podaje listy albo korzystasz z lokalnego CLI, możesz zapisać ustawienia w `genesis.efforts.json` w katalogu naboru. Przykład dla dwóch różnych modeli API poniżej.

```json
{
  "api": {
    "model-a": ["low", "high", "max"],
    "model-b": ["low", "medium", "high", "extrahigh"]
  }
}
```

### Mistral 5 Nano w Grantozie

Dla `nemochonk-nano` i `mistral-5-nano` z katalogu API Genesis stosuje pięć profili aplikacji. Przy automatycznych rolach oraz włączonych opcjach `--smart-grouping`, `--adaptive-effort` i `--prefer-low` planowanie ekstrakcji korzysta ze spisu sekcji. W tym samym wywołaniu model podaje granice grup, rodzaj treści, trudność i przewidywane liczby faktów, relacji i cytowań. Zapisane granice starszych analiz pozostają w mocy. Gdy brakuje oszacowań, Genesis wykorzystuje treść bieżącego fragmentu. Ustawienie `--prefer-low=false` przywraca ostrożniejszy dobór profilu. Własne przypisania ról mają pierwszeństwo.

| Profil | Typowy materiał | Limit rozumowania |
|---|---|---:|
| FAST | Same nagłówki | 307 |
| LOW | Prosta lista, definicja, dane kontaktowe, pojedyncza kwota lub data | 1229 |
| MEDIUM | Zwykła treść i proste tabele | 4915 |
| HIGH | Reguły zależne od siebie, warunki, wyjątki i uzupełnianie braków | 14400 |
| EXTREME | Sprzeczności oraz naprawy, gdy dostępna jest rola ratunkowa | 38400 |

Profil `grants` uwzględnia dodatkowo m.in. punktację, wykluczenia i nakładające się ograniczenia finansowe. Żaden profil nie ma narzuconego udziału w całej analizie.

Rezerwa odpowiedzi zaczyna się od 1500 tokenów dla krótkich danych, 4000 dla zwykłej treści, 8000 dla długich list i 10000 dla tabel. Genesis podnosi ją na podstawie prognozy i wcześniejszych przekroczeń. Dzieli partie oszacowane na ponad 10000 tokenów, jeśli istnieje bezpieczna granica sekcji, bloku albo wiersza. Adapter dodaje rezerwę do limitu rozumowania i przed generowaniem sprawdza okno kontekstu. W `status --json` aktywne wywołanie pokazuje `effort` oraz indywidualną rezerwę `answer_tokens`. Liczniki `fast_calls` i `light_calls` dotyczą FAST i LOW.

Przy włączonej weryfikacji i dostępnym audytorze Genesis sprawdza lokalnie m.in. kwoty, daty i adresy kontaktowe w tekstowych partiach. Około 10% partii FAST, LOW i MEDIUM trafia do dodatkowej kontroli kompletności przez HIGH lub skonfigurowany System One. Wybór próbki jest powtarzalny. Zapisane poprawne fakty pozostają w szkicu. Model uzupełnia wskazane bloki, o ile błąd można do nich przypisać. Weryfikacja źródłowa po ekstrakcji nadal obejmuje całość.

Błędy i potwierdzone pominięcia podnoszą poziom kolejnych partii tego samego rodzaju. Przekroczenia długości zwiększają rezerwę. Trzy czyste kontrole pozwalają wycofać jedno podwyższenie. Historia tych decyzji istnieje tylko w pamięci danego przebiegu. W postępie widać `sample_checks`, `promoted` i `partial_repairs`. Zapisane odpowiedzi, naprawy i podziały można wykorzystać po wznowieniu.

### Standardowe role dla pozostałych konfiguracji


Pole `roles` w wyniku `genesis ai efforts` pokazuje nazwy poziomów wysyłane do dostawcy. `source` oznacza źródło listy, a `roles_source` źródło przypisania. Lista zależy od pary dostawcy i identyfikatora modelu. Role dotyczą ekstrakcji wiedzy i jej pomocniczych wywołań.

| Rola | Zadanie | Domyślny wybór |
|---|---|---|
| `helper` | Plan grupowania, kontrola kompletności i pierwsza weryfikacja bez System One | Jak `easy` |
| `easy` | Proste paczki oraz tekst objęty dodatkową kontrolą | `low`, w razie braku najniższy dostępny poziom z rozumowaniem |
| `normal` | Zwykła ekstrakcja | `medium` lub wyżej |
| `hard` | Trudne paczki, uzupełnianie braków i ponowienie po błędzie `easy` | `high` lub wyżej |
| `rescue` | Ostatnia próba, jeśli nie wskazano osobnego modelu zapasowego | Najwyższy dostępny poziom |

Przykład konfiguracji `genesis.efforts.json` z nadpisaniem tylko roli pomocniczej i drugim modelem o własnych nazwach poziomów.

```json
{
  "api": {
    "model-c": {
      "levels": ["none", "minimal", "low", "medium", "high", "xhigh"],
      "roles": {"helper": "minimal"}
    },
    "model-d": {
      "levels": ["fast", "regular", "deep", "full"],
      "roles": {"helper": "fast", "easy": "fast", "normal": "regular", "hard": "deep", "rescue": "full"}
    }
  }
}
```

Przy niestandardowych nazwach w adapterze `api` podaj poziomy od najniższego do najwyższego oraz role `easy`, `normal`, `hard` i `rescue`. Nazwy muszą zaczynać się literą ASCII i zawierać do 48 liter ASCII, cyfr, łączników lub podkreśleń. Obowiązuje kolejność `helper ≤ easy ≤ normal ≤ hard ≤ rescue`. Serwer może ograniczyć listę. Sprzeczne przypisanie zatrzymuje start przed ekstrakcją. Bez jawnego przypisania Genesis nie interpretuje obcych nazw i nie wybiera automatycznie `none`. Adaptery CLI obsługują własne dozwolone wartości. Dla Codex poziomy adaptacyjne `max` i `ultra` wymagają jawnej deklaracji dla modelu.

Podstawowa klasyfikacja przed zastosowaniem `--prefer-low` wygląda następująco.

| Materiał | Dobór poziomu |
|---|---|
| Krótkie opisy, pola, etykiety i proste definicje | `low`, a przy jego braku najniższy dostępny poziom |
| Zwykła treść | `medium` lub kolejny wyższy dostępny poziom |
| Tabele, kwoty i progi, kryteria, wyjątki i długie fragmenty | `high` lub kolejny wyższy dostępny poziom |
| Nierozstrzygnięte przypadki | Oddzielny model zapasowy, a przy jego braku najwyższy dostępny poziom tego modelu, jeśli różni się od bieżącego |

Jeśli nie ma wyższego poziomu, Genesis wybiera najwyższy dostępny. Zachowuje pisownię poziomu podaną przez API, np. `extrahigh` lub `xhigh`. Opcja `--fallback-model off` wyłącza dodatkową próbę ratunkową. Odrębny model dla prostych zadań, jeśli jest ustawiony, ma pierwszeństwo dla prostych pól spełniających jego warunki. Przy wznowieniu Genesis sprawdza wcześniejsze wyniki i podziały przed zmianą poziomu. Krótki opis może trafić na `low`, nawet gdy nagłówek wymienia budżet lub dofinansowanie. Dla zwykłego opisu limit wynosi 1600 znaków i 16 bloków, z maksymalnie 480 znakami w bloku. Dla list krótkich etykiet limit wynosi 3500 znaków. Proste instrukcje wypełnienia pól mogą również trafić na `low`, jeśli zawierają co najwyżej dwa polecenia i nie dotyczą terminów, wyjątków ani warunków finansowych. Samo słowo „należy” w poleceniu podania nazwy nie wymusza `high`. Warunki, wyjątki, kwoty i tabele mają pierwszeństwo. Podczas ponowienia odrzuconej prostej odpowiedzi Genesis używa poziomu dla trudnych zadań, jeśli jest inny. Liczba prób pozostaje bez zmian. Zapis wyniku uwzględnia rzeczywiście wykorzystany poziom.

W `status --json` liczniki `easy_calls`, `normal_calls`, `hard_calls` i `rescue_calls` rosną dopiero po przydzieleniu workera. Pola `easy_stats`, `normal_stats`, `hard_stats` i `rescue_stats` rozróżniają oczekujące próby (`queued`), aktywne (`active`), zapisane po walidacji (`validated`), nieudane (`failed`, w tym `timeouts`) oraz anulowane po starcie (`cancelled`). `elapsed_ms` obejmuje zakończone i nieudane próby od przydzielenia workera do walidacji i zapisu. Średnia `avg` pomija czas spędzony w kolejce. Próba może obejmować pobranie obrazu strony. W `active` przy workerze widać klasę `difficulty` i poziom `effort`. Walidacja paczki w trybie roboczym poprzedza osobny etap weryfikacji wiedzy.

Domyślna opcja `--prefer-low` działa, gdy role `easy` i `hard` mają różne poziomy. Do `easy` mogą też trafić krótkie instrukcje i proste warunki (do 3500 znaków i 48 bloków). Reguły wykluczają z tego rozszerzenia m.in. tabele, diagramy, rozpoznane wyjątki, progi finansowe i wielokrotne odwołania do przepisów. Zachowane wyniki i podziały mają pierwszeństwo.

### Kontrola kompletności

Gdy działa późniejsza weryfikacja, a Genesis ma do dyspozycji model pomocniczy, domyślne `--prefer-low` rozszerza pierwszą próbę `easy` również na trudniejszy tekst. Limit dla tego rozszerzenia to 48 bloków, 2200 znaków w każdym i 4500 znaków łącznie. Tabele, diagramy i zadania z obrazem strony pozostają przy poprzedniej klasyfikacji.

1. Genesis zapisuje poprawną strukturalnie odpowiedź `easy`. Błąd formatu może nadal wymagać ponowienia całej paczki na `hard`.
2. System One, a przy jego braku profil `helper`, porównuje tekst bloków z faktami, relacjami i wzmiankami. Sama obecność cytatu nie potwierdza zapisania reguły. Dodatkowe lokalne kontrole wskazują m.in. brakujące adresy URL i wybrane zakazy uzupełniania wniosków.
3. Jeżeli są braki, `hard` dostaje tylko wskazane bloki, powiązane fakty i znane identyfikatory. Może dopisać brakujące dane lub uzasadnić odrzucenie wskazania. Nie może nadpisać pierwotnych danych. W razie błędu uzupełnienia Genesis może użyć osobnego modelu zapasowego lub roli `rescue`.
4. Po ekstrakcji zwykła weryfikacja nadal obejmuje połączone wyniki. Kontrola kompletności może przeoczyć brak lub błędnie go zgłosić.

Kontrola oznacza dodatkowe wywołania. Genesis osobno zapisuje udane kontrole i uzupełnienia. Przy wznowieniu może po raz pierwszy sprawdzić wcześniejsze szkice `easy`, bez ponownej ekstrakcji. Opcja `--prefer-low=false` wyłącza to rozszerzenie. Bez System One opcja `--skip-verify-low` wyłącza kontrolę modelową i poszerzenie zakresu. Przy braku pomocnika i aktywnej weryfikacji pozostaje lokalna kontrola nowych prostych odpowiedzi z ponowieniem paczki w razie wykrycia braków.

W `status --json` sekcja `extraction` podaje liczbę wywołań pomocnika (`coverage_calls`), ich statystyki (`coverage_stats`), sprawdzone szkice (`checked_drafts`), kontrole odczytane z pamięci (`coverage_reused`), wskazane bloki (`gap_blocks`), dodane fakty i relacje (`supplemental_facts`) oraz odrzucone wskazania (`dismissed_blocks`).

## System One i weryfikacja wiedzy

W trybie dostawcy `genesis process` sprawdza po ekstrakcji zgodność wzmianek, faktów i relacji z ich źródłami. Opcjonalny profil `knowledge.verify.system-one` służy do pierwszej oceny. Wybierz model obsługujący odpowiedzi JSON zgodne ze schematem. Genesis korzysta z istniejącego adaptera tego samego dostawcy co podczas ekstrakcji. Profil nie wymaga osobnego serwera ani dodatkowych poświadczeń.

Przykład wpisów w `genesis.models.json` dla dostawcy `api`. Wstaw nazwy modeli dostępnych u swojego dostawcy.

```json
{
  "knowledge.verify.system-one": {"api": {"model": "MODEL_SZYBKI", "effort": "low"}},
  "knowledge.verify": {"api": {"model": "MODEL_WERYFIKUJACY", "effort": "high"}}
}
```

Bez pierwszego wpisu `process` zaczyna od roli `helper` modelu ekstrakcji, jeśli jest dostępna i różni się od `hard`. W przeciwnym razie używa zwykłego weryfikatora. Flaga `--skip-verify-low` pomija tę rundę bez wpływu na grupowanie i jawny profil System One. Gdy `knowledge.verify` już używa tego samego modelu i poziomu co `helper`, Genesis wykonuje tylko jedną rundę. Profil `knowledge.verify` podlega zwykłym nadpisaniom przez `--model` i `--effort`. Jawny profil System One zachowuje własną nazwę i poziom rozumowania. Decyzje negatywne i niepewne z System One albo z pierwszej rundy `helper` przechodzą do zwykłego weryfikatora. Nierozstrzygnięte pozycje może ocenić dostępny profil `analyze.knowledge.fallback`. `--fallback-model off` wyłącza tę dodatkową eskalację. Genesis pomija identyczne konfiguracje modeli.

## Model dla prostych partii

Przy [grupowej ekstrakcji](process.md#wartości-i-kolejne-wersje-dokumentu) Genesis lokalnie sprawdza każdą partię. Do lżejszego modelu kieruje krótkie partie, w których co najmniej jedna trzecia bloków zawiera pole formularza lub rozpoznaną wartość. Limit wynosi 6000 bajtów tekstu łącznie i 400 bajtów na blok. Tabele, schematy graficzne i wybrane sygnały wyjątków lub odniesień prawnych, np. „chyba że” i „art.”, kierują partię do modelu głównego. To reguły orientacyjne, które mogą nie wykryć trudnego fragmentu.

Flaga `--model` przypina jeden model dla zwykłej i prostej ekstrakcji. Jeśli w `genesis.models.json` ustawisz `analyze.knowledge` dla dostawcy, Genesis użyje go również przy prostych partiach, chyba że podasz osobny wpis `analyze.knowledge.simple` dla tego samego dostawcy. Własny host może przekazać oba modele w `Input.Providers`. Obowiązują wspólny dostawca, język i limit pracowników.

## Model zapasowy dla ekstrakcji

Przy [grupowej ekstrakcji](process.md#wznowienie-ekstrakcji-artefaktów) `process` może raz użyć modelu `analyze.knowledge.fallback` dla części, której nie udało się podzielić ani poprawić. Oba modele korzystają z tego samego dostawcy, języka i wspólnego limitu `--workers`. Każda próba zużywa limit konta. Model zapasowy można zmienić w `genesis.models.json`. Główny model wskazany przez `--model` pozostaje oddzielny od profilu zapasowego. Zobacz [wybór profilu i opcję --fallback-model](process.md#automatyczne-wznowienie-po-blokadzie).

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
