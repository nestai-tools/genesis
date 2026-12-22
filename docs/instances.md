# Instancje projekcji w Genesis

[CLI](cli.md#instancje-projekcji) · [Schemat v1](GenesisSchemas/instance/README.md) · [Kod Go](../instance/types.go) · [Skill](../skills/genesis-instance/SKILL.md) · [Test CLI](../internal/adapters/cli/instance_test.go)

Projekcja opisuje wspólny wzór. Instancja przechowuje konkretny sposób jego użycia. Z jednej publikacji można utworzyć tysiące osobnych wniosków, sesji czytania lub rozwiązań zadań. Odpowiedzi pozostają w instancji. Zapis pola nie przebudowuje Markdown, Neo4j ani pgvector.

## Graf rozszerzeń instancji

Instancja może dopisywać obiekty, relacje i adnotacje do opublikowanego grafu. Każda zmiana zwiększa rewizję. Inne instancje tej samej projekcji mają osobny stan.

### Osobne repozytorium instancji

CLI i Go domyślnie tworzą instancję w `instances/<id>/` z własnym repozytorium Git. Git workspace pomija cały katalog `instances/`. Użyj `--no-git`, żeby utworzyć instancję bez repozytorium. Także wtedy jej stan jest wyłączony z Git workspace. Własny magazyn danych możesz podłączyć przez `instance.Store`.

Przykład w Bash uruchom z katalogu workspace po [opublikowaniu katalogu](projection-sdk.md#projekcje-w-repozytorium-workspace).

```bash
genesis instance create szkic --projection katalog
genesis instance list
genesis instance graph read szkic --view base
genesis instance graph add-node szkic --id uwaga --type Note --label "Do sprawdzenia" --revision 1
genesis instance graph export szkic --view merged --format html --out instances/szkic/widok.html
git -C instances/szkic add .gitattributes .gitignore instance.json
git -C instances/szkic commit -m "Zapisz prywatny szkic"
```

Poza workspace podaj `--workspace NAZWA`. Genesis znajduje lokalne projekcje i instancje po identyfikatorach. Dla niezależnych katalogów dostępne są `--instance-dir` oraz `--project-dir`. Starsze pliki `.genesis/instances/<id>.json` są nadal widoczne i edytowane w dotychczasowym miejscu.

`instance.json` zawiera przypięty manifest publikacji, historię, formularz i dodatki. Repozytorium instancji wymaga osobnej kopii zapasowej. Genesis inicjuje Git, a wybór treści commitów i ewentualnego udostępnienia pozostawia użytkownikowi.

`genesis instance migrate szkic` pokazuje plan przejścia na nowszą generację. Przejrzyj go, a następnie użyj `--apply --revision NUMER --migration TOKEN`. Publikacja nowej wersji sama nie zmienia instancji.

| Widok | Treść |
| --- | --- |
| `base` · Projekcja | Obiekty i relacje przypiętej publikacji, wraz z opublikowanymi dowodami. |
| `extension` · Rozszerzenia | Obiekty, relacje i adnotacje instancji. `base_refs` zawiera ID użytych obiektów bazowych. |
| `merged` · Razem | Domyślny widok obu warstw. `origin` oznacza `base` lub `instance`. Dodatki mają autora `created_by` i rewizję utworzenia. |

HTML działa offline. Eksport `merged` zawiera obie warstwy i przełącznik widoków. W zakładce rozszerzeń widać także nazwy połączonych obiektów źródłowych. Aby przekazać samą projekcję bez dodatków, wyeksportuj `--view base`. Plik HTML pokazuje stan z chwili eksportu.

### Zmiany w grafie

- Nowy element bez `--id` dostaje UUID zwracany jako `element_id`. Każde ID musi być unikalne w obu warstwach. Obowiązuje ten sam format co dla ID pola.
- Relacja może łączyć dowolne dwa istniejące obiekty widoczne w instancji. Adnotacja dodaje osobny tekst do jednego obiektu, nawet jeśli jej klucz brzmi `description`. Usunięcie obiektu wymaga wcześniejszego usunięcia zależnych relacji i adnotacji. Historia zachowuje usunięte dodatki.
- Zmiany grafu i formularza mają wspólną rewizję. Po konflikcie odczytaj najnowszy stan. `--actor ai` opisuje autora gotowego tekstu. Żadne z tych poleceń nie wywołuje modelu.
- Przy migracji brak obiektu źródłowego albo kolizja ID blokuje przejście na nową publikację. Plan wskaże zależne elementy w `migration.blocked` jako `graph/<id>`. Usuń lub odtwórz je z poprawionymi odwołaniami i ponownie pobierz plan.

### Skąd pochodzą dane

Genesis sprawdza sumy kontrolne plików przypiętej publikacji. Pierwszeństwo ma `graph.json` lub `graf.json` z tablicami `nodes` i `edges`. Obiekt ma `id`, `label` i opcjonalnie `type`, `description` oraz `properties`. Pole `metadata` może zawierać dodatkowe dane JSON z projekcji. Relacja ma `from`, `to` i `predicate`. Przy braku takiego pliku Genesis łączy opublikowane wiersze z `id` i `label`, relacje, `facts` oraz `inferred`. Powtórzone ID łączą dane z kilku tabel. W grafie zostają relacje z oboma końcami w wybranym zakresie. Instancja nie doczytuje brakujących kart z aktualnej wiedzy projektu.

Nowe publikacje receptur zapisują w manifeście zakres grafu oraz źródło i stały typ tabeli. Dla wcześniejszych publikacji dostępne są tylko informacje z plików. Aby wykorzystać nowe metadane, uruchom ponownie `project build` i przejrzyj plan migracji rozpoczętych instancji.

### Go, HTTP i Neo4j

W [Go](../instance/extension.go) użyj `instance.Engine.Run` z nazwą operacji bez prefiksu `instance.`. Przykładowy odczyt zwraca graf w `result.Graph`.

```go
engine := instance.Engine{Root: root}
result, err := engine.Run(ctx, "graph.read", instance.Request{
    ID: "szkic", Options: instance.Options{View: "merged"},
})
```

W [HTTP](serve.md) i `genesis.Invoke` użyj akcji `instance.graph.read`, `instance.graph.export`, `instance.graph.add-node`, `instance.graph.add-edge`, `instance.graph.annotate`, `instance.graph.remove` oraz `instance.graph.sync`. Podaj obiekt `node`, `edge` lub `annotation`, a przy usuwaniu `element_id`. Eksport `"format":"html"` zwraca tekst w polu `html`. Ścieżki lokalne są dostępne przez CLI i Go. HTTP obsługuje magazyn workspace. Przykład dla istniejącego obiektu `uwaga` w instancji z tego magazynu można wysłać do `POST /v1/workspaces/demo/actions`.

```json
{
  "action": "instance.graph.annotate",
  "input": {
    "id": "szkic",
    "revision": 2,
    "annotation": {"target": "uwaga", "key": "priorytet", "value": "wysoki"}
  }
}
```

Odczyt i edycja działają lokalnie bez bazy. `genesis instance graph sync szkic --workspace demo` synchronizuje dodatki z [Neo4j](indexes.md). Możesz też podać `--neo4j` przy konkretnej zmianie. Kopia w bazie przechowuje tylko dodatki i identyfikatory źródłowe. `graph_index.scope` rozdziela kopie projektu, projekcje i instancje. Liczniki `written`, `removed` i `reused` dotyczą rekordów bazy. Przy awarii po zapisie lokalnym zobaczysz `graph_index.status=pending`. Ponów samo `graph sync`. Po zmianach bez tej opcji lub migracji również użyj `sync`, aby odświeżyć kopię. Dostęp do bazy może ujawnić treści instancji.

## Próba lokalna z dwoma zadaniami

Uruchom w katalogu repozytorium. Przykład używa [fikcyjnego dokumentu](examples/grants/zasady.md), [gotowej definicji](examples/grants/instance.json) oraz [danych testowych](examples/grants/values.json). Wystarczy Genesis i Git. Przykład sprawdza sam mechanizm instancji. Przygotowany formularz jest ilustracją, nie wynikiem automatycznej ekstrakcji wymagań naboru.

```sh
genesis init demo-grant
genesis add docs/examples/grants/zasady.md --workspace demo-grant --id rules
genesis project build knowledge --workspace demo-grant
genesis instance create grant --workspace demo-grant --projection knowledge --schema docs/examples/grants/instance.json
genesis instance update grant --workspace demo-grant --revision 1 --values docs/examples/grants/values.json --complete
genesis instance impact grant --workspace demo-grant --path task/t1
genesis instance context grant --workspace demo-grant --path summary
genesis instance validate grant --workspace demo-grant
```

Pierwszy zapis daje rewizję 2, kolejkę 13 odpowiedzi i poprawną sumę 1500. Zmiana `task/t1` wpływa na `result/t1` i `summary`. Wynik drugiego zadania pozostaje aktualny. Streszczenie korzysta z wyników obu zadań. Poniższe polecenia w Bash lub PowerShell wprowadzają celowy błąd.

```sh
genesis instance update grant --workspace demo-grant --revision 2 --set '{"total":2000}'
genesis instance validate grant --workspace demo-grant --path total
genesis instance history grant --workspace demo-grant --offset 1
```

Walidator zwróci `issues`, przyczynę `sum rule failed for total` i ścieżki `total`, `cost/t1`, `cost/t2`. Stan można poprawić w kolejnej rewizji. Do danych poufnych używaj pliku `--values` lub API, aby treść nie pojawiła się w historii powłoki.

## Co robią poszczególne elementy

| Etap | Zachowanie |
| --- | --- |
| A · instancja | `create` przypina UUID projektu, nazwę, wersję, generację publikacji, manifest i skrót definicji. Każda instancja ma własne ID. |
| B · stan i historia | `update` wykonuje jedną zmianę wielu pól. `record` dodaje zdarzenia aplikacji, np. wybór sceny. `read` zwraca bieżący stan, `history` zwraca kolejne zdarzenia, autorów, czas i zmiany. |
| C · kontekst | `context` składa dane dla wskazanego pola, przeznaczenia i limitu. Zwraca użyte elementy oraz pominięcia. |
| D · zależności | `impact` przechodzi od zmienianego pola do pól zależnych. Reguły tworzą dodatkowe zależności. Powiązania z deklaracji AI działają w obu kierunkach. |
| E · walidacja lokalna | Zapis sprawdza typ i ograniczenia pojedynczego pola. `validate` sprawdza także kompletność, warunki, sumy, zgodność wartości i kolejność dat. |
| F · wiedza pochodna | `extract` przetwarza tylko odpowiedzi bez aktualnej ekstrakcji. Zachowuje deklarację, cytat, ścieżkę, rewizję pola, SHA-256 i powiązania. |
| G · spójność semantyczna | `validate --semantic` sprawdza wybrane pole z kontekstem lub całą widoczną instancję. Wynik wskazuje pola i uzasadnienie. Zmiana danych unieważnia powiązane oceny. |

Zatwierdzona wiedza bazowa pozostaje wspólna dla instancji. Sugestie i deklaracje użytkownika nie zmieniają jej automatycznie. Osobny [etap H](refinement.md) może wrócić do publicznego źródła pola przez `refine discover --instance ID --path FIELD`.

## Definicja i wersje

1. Jeżeli zestaw opublikowany przez SDK zawiera `instance.json`, Genesis używa tej definicji i odrzuca zewnętrzne nadpisanie.
2. Przy braku tego pliku można wskazać `--schema` lub przesłać `input.definition` w API. Definicję można przygotować ręcznie lub z agentem zgodnie ze [schematem](GenesisSchemas/instance/schema.json). Genesis zapisuje jej kopię przy tworzeniu instancji.
3. Dla [projekcji grants.fields](GenesisSchemas/projection-definition/projection.json) bez jawnej definicji Genesis odczyta tablicę `fields.json` z kolumnami `id` i `label`. Każdy wiersz staje się polem tekstowym z odsyłaczem do wiersza. Limity, warunki, grupy i wyliczenia wymagają pełnej definicji. Osobnym zadaniem jest [pełny eksport formularza Grantozy](grantoza.md).
4. Gdy nie ma definicji ani tabeli pól, publikacja z obiektami grafu pozwala utworzyć instancję bez formularza. Opcja `graph_only` opisuje ten wariant.

ID instancji zaczyna się od małej litery ASCII lub cyfry. Dozwolone są również `-` i `_`, łącznie do 96 znaków. Obowiązują wykluczenia nazw urządzeń Windows. Dla pola powtarzalnego używaj stabilnego identyfikatora wiersza, np. `cost/t1`. Przestawienie kolejności zadań nie zmienia adresu.

`update` i `record` wymagają numeru odczytanej rewizji. `null` usuwa wartość. Identyczny zapis bez `--complete` zwraca `unchanged`. Zmiana, rejestracja zdarzenia, zakończona ekstrakcja, zapisana ocena AI i migracja zwiększają rewizję. W razie kolizji ponownie odczytaj dane i świadomie połącz zmiany. Ten sam warunek obowiązuje po długim oczekiwaniu na model.

Nowa publikacja nie zmienia rozpoczętej pracy. Aby przejść na aktualną generację, najpierw obejrzyj plan. Jeśli definicja jest zewnętrzna, podaj ją w obu wywołaniach.

```sh
genesis instance migrate grant --workspace demo-grant --schema next.json
genesis instance migrate grant --workspace demo-grant --schema next.json --apply --revision 3 --migration TOKEN
```

Podstaw `revision` i `migration.token` z aktualnego podglądu. Plan pokazuje zmiany pól, skróty, nowe braki i ścieżki blokujące. Genesis blokuje usunięcie pola z odpowiedzią, zmianę jego grupy lub typu oraz niezgodność zapisanej wartości z nowymi limitami. Zmiana instancji, definicji albo publikacji unieważnia zgodę na poprzedni plan. Po migracji poprzednie deklaracje trafiają do historii, a recenzje dostają `stale`. Zachowuj przypięte katalogi `projections/runtime/<nazwa>/sets/<generacja>`, ponieważ zawierają źródła kontekstu.

## Kontekst i spójność

- `static` pobiera opis pola, obowiązujące reguły, aktualną odpowiedź, wskazane fragmenty publikacji, zależne dane wejściowe oraz aktualne deklaracje.
- `hybrid` rozszerza kontekst przez wyszukiwanie Genesis po etykiecie. Korzysta z dostępnych indeksów i mechanizmu wyszukiwania w plikach. Wynik z innego stanu wiedzy zostaje pominięty z ostrzeżeniem.
- `agentic` daje agentowi zadanie zaplanowania od jednego do czterech zapytań. Wyszukiwanie i sprawdzanie zgodności stanu wykonuje Genesis.

`--intent` opisuje cel, `--exclude` pomija całe pole lub konkretny wiersz. `--include-history` dołącza informacje o zmianach i notatki interakcji. Treść notatek jest swobodna. Nie zapisuj w nich danych, których nie wolno przekazać agentowi. `private: true` wyklucza pole z kontekstu i pracy AI. Reguły lokalne nadal dotyczą wszystkich pól.

Domyślny budżet kontekstu to 4000 szacowanych tokenów. Globalna walidacja semantyczna i ekstrakcja używają domyślnie 24 000. Estymator liczy elementy danych, bez instrukcji modelu, schematu odpowiedzi i kosztu samej odpowiedzi. Pakiet pokazuje `estimated_tokens` i `omitted`. Jeśli cel i jego reguły się nie mieszczą, Genesis zwraca błąd. Recenzja semantyczna wymaga pełnych danych w wybranym zakresie. Można zwiększyć budżet lub zawęzić analizę do pola. Tryb hybrydowy recenzji wymaga `--path`.

Wynik `consistent` oznacza spójność w zbadanym zakresie. Przy uwagach wynik ma status `issues`. Poszczególne ustalenia rozróżniają `consistent`, `conflict`, `ambiguous`, `missing` i `unverified`. Różne opisy mogą dotyczyć innych okresów lub grup. Agent ma uznać je za konflikt tylko przy rzeczywistej niezgodności. Genesis kontroluje format, wskazane ścieżki i pokrycie oceną. Trafność interpretacji zależy od modelu. `read` zwraca ostatnie oceny pod kluczami pól i `*` dla całości, wraz z rewizjami wejściowymi.

## Kiedy pracuje AI

Zwykły zapis działa lokalnie. Polityka `extraction` w definicji określa, które zmienione pola czekają na przetworzenie.

| Wartość | Działanie |
| --- | --- |
| `off` | Ekstrakcja wyłączona. |
| `on-demand` | Domyślna. Wywołaj `extract`, gdy potrzebujesz deklaracji. |
| `on-complete` | `update --complete` kolejkuje nieprzetworzone odpowiedzi z całej instancji. |
| `background` | Po zapisie kolejka zawiera bieżące rewizje zmienionych odpowiedzi. |

Kolejka jest trwała. Zmiana oczekującej wartości zastępuje starą pracę, a usunięcie pola wycofuje ją. Przy `on-complete` kolejna edycja wymaga ponownego sygnału zakończenia. Domyślna partia obejmuje maksymalnie 32 odpowiedzi. `partial` oznacza kolejną partię. Puste wyniki ekstrakcji również zapamiętują rewizję. Genesis wymaga dosłownego cytatu z każdej deklaracji i dozwolonych adresów w `related`. Status `declared` opisuje twierdzenie użytkownika.

Bez uruchamiania dostawcy można otrzymać zadanie do wykonania przez bieżącego agenta. Zachowaj parametry pierwotnego wywołania, uzupełnij `--ticket` z `task.ticket` i dostarcz odpowiedź zgodną z `task.schema`. `--prepare` nie zapisuje wyniku.

```sh
genesis instance extract grant --workspace demo-grant --pending-only --prepare
genesis instance extract grant --workspace demo-grant --pending-only --ticket TOKEN --submit answer.json
genesis instance validate grant --workspace demo-grant --semantic --prepare
```

Poniższe warianty mogą przekazać dane dostawcy i zużyć limit konta. Uruchom jeden proces `--watch` na instancję, jeśli aplikacja ma obsługiwać kolejkę automatycznie. Proces działa w terminalu do Ctrl+C. Błąd dostawcy pozostawia dane w kolejce. Sam `genesis process` nie uruchamia tej pracy.

```sh
genesis instance extract grant --workspace demo-grant --pending-only --ai
genesis instance extract grant --workspace demo-grant --watch --ai
genesis instance context grant --workspace demo-grant --path summary --mode agentic --ai
genesis instance validate grant --workspace demo-grant --semantic --ai
```

## Aplikacja i prywatność

[Serwer HTTP](serve.md) obsługuje te same akcje pod `POST /v1/workspaces/{workspace}/actions` i przez zadania `/runs`. Przykład edycji po odczycie rewizji 3 można wysłać z backendu aplikacji.

```json
{
  "action": "instance.update",
  "input": {
    "id": "grant",
    "revision": 3,
    "actor": "editor-12",
    "values": {"total": 1500}
  }
}
```

Użyj `instance.list`, `instance.read`, `instance.history`, `instance.impact`, `instance.context`, `instance.graph.read` i `instance.graph.export` do odczytu. Pozostałe akcje wymagają serwera `--write`. Wywołanie dostawcy wymaga dodatkowo `--allow-ai` i `"ai":true`. Przy tworzeniu `input.name` to nazwa publikacji. Katalog `GET /v1/actions` zawiera dostępne argumenty. Serwer przyjmuje treść definicji i odpowiedzi, bez ścieżek do plików klienta. Synchroniczny konflikt rewizji zwraca HTTP 409, brak instancji 404.

W Go użyj `genesis.Invoke` albo [instance.Engine](../instance/engine.go) z własnym `Store`. Magazyn dostarcza odizolowaną kopię stanu, listę identyfikatorów oraz atomowy zapis stanu z historią po sprawdzeniu rewizji. Rewizja 0 oznacza utworzenie. Host może przekazać model przez `Generate`.

[Magazyn lokalny](../instance/local.go) przechowuje stan, kolejkę i historię razem w `instances/<id>/instance.json`. Zapis używa blokady, sumy kontrolnej i atomowej podmiany pliku. Usunięcie wartości przez `null` zachowuje poprzednie odpowiedzi w historii. Pliki nie są szyfrowane. Kopiowanie całego workspace przez system plików przenosi również prywatne instancje. Klon Git workspace obejmuje tylko wspólne pliki.

HTTP korzysta z [magazynu serwera](../instance/store.go) w `.genesis/instances/`. Token daje dostęp do instancji w tym magazynie, w tym ich historii i pól prywatnych. Osobne katalogi `instances/<id>/` są poza zakresem API. `actor` to opis podany przez klienta. Autoryzację użytkowników, filtrowanie odpowiedzi, politykę retencji i separację klientów zapewnia aplikacja. Przy wielu klientach stosuj odrębne granice dostępu lub własny magazyn transakcyjny.

## Ten sam mechanizm w innych projektach

- **Grantoza** może zapisywać pola wniosku, wskazać zależne sekcje przy zmianie zadania i dopiero na końcu uruchomić recenzję semantyczną.
- **Interaktywna książka** może przechowywać aktualną scenę i historię wyborów czytelnika. Zmiana sceny wpływa na dostępne dialogi. [Test sesji](../instance/ai_test.go) sprawdza unieważnienie oceny po kolejnym zdarzeniu.
- **Podręcznik fizyki** może zapamiętać odpowiedzi ucznia i jednostki, powiązać wynik z danymi zadania i dostarczyć agentowi właściwe źródła. Zaawansowane obliczenia symboliczne wymagają oddzielnego narzędzia.
