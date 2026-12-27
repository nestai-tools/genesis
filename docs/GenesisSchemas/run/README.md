# Run

[Format zapisu](schema.json) · [Przykład w strukturze](../example/structure.json)

`genesis.run/v1` opisuje pochodzenie wyniku. `document_id` i `revision` wskazują dokument. `source_sha256` identyfikuje bajty oryginału, a `extraction_sha256` zapis ekstrakcji. `stage` przyjmuje `structure`, `knowledge` lub `media`.

`provider` oznacza dostawcę lub nazwę przekazanego przez aplikację wykonawcy. `agent` oznacza tryb wymiany z bieżącą sesją. `model` zapisuje wybór użytkownika. Przy `default` rzeczywisty wariant ustala dostawca. `effort` i `language` dokumentują parametry zadania.

`skill_sha256` i `response_schema_sha256` identyfikują osadzone instrukcje i kontrakt odpowiedzi. Dla analizy każdy wpis `batches` to SHA-256 połączenia tekstowego identyfikatora zadania z dokładnymi bajtami zaakceptowanej odpowiedzi dla danej partii. W trybie sekwencyjnym kolejne zadanie uwzględnia skrót poprzedniej partii. Przy `knowledge revise` dochodzi wpis obliczany z identyfikatora poprzedniej propozycji i znormalizowanego JSON korekty. Zapis korekty zawiera skrót raportu.

W [ekstrakcji grupowej](../knowledge-batch/README.md) pole `simple` opisuje partie przekazane lżejszemu modelowi, a `fallback` poprawne odpowiedzi modelu zapasowego. Pole `reused_from` wskazuje partie odzyskane po [zmianie profilu](../../models.md#zmiana-modelu-podczas-ekstrakcji-wiedzy). Zachowują one oryginalne identyfikatory zadań i skróty odpowiedzi. Każde z tych opcjonalnych pól zawiera `provider`, `model`, `effort`, `language` i `batches`. Numery partii zaczynają się od 1 po podziałach i uporządkowaniu wyników według źródła. Listy są rosnące i rozłączne. Pozostałe wpisy pochodzą z modelu głównego. Odrzucone próby nie tworzą wpisów.

Przy włączonym [profilu](../profile/README.md) opcjonalne pole `domain_schema_sha256` wskazuje plik `schemas/versions/<sha256>.json` z definicjami użytymi podczas ekstrakcji. Późniejsze rozszerzenia mają własne skróty. W starszych wynikach pole może być pominięte.

W trybie sekwencyjnym lokalne odpowiedzi w `.genesis/analysis/` pozwalają wznowić przerwaną pracę. W trybie równoległym kontrakt opisuje całą tablicę odpowiedzi, a wspólny identyfikator zadania wiąże przebieg z podziałem na części. Każdy wpis `batches` odpowiada jednemu elementowi tablicy w kolejności źródłowej. Szkice przechowuje koordynator. Zmiana treści, kontekstu lub ustawień może wymagać nowej analizy. Przebieg nie zawiera danych logowania.
