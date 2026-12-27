# Instancje projekcji w Genesis

[CLI](cli.md#instancje-projekcji) · [Schemat v1](GenesisSchemas/instance/README.md) · [Kod Go](../instance/types.go) · [Skill](../skills/genesis-instance/SKILL.md) · [Test CLI](../internal/adapters/cli/instance_test.go)

Projekcja opisuje wspólny wzór. Instancja przechowuje konkretny sposób jego użycia. Z jednej publikacji można utworzyć tysiące osobnych wniosków, sesji czytania lub rozwiązań zadań. Odpowiedzi pozostają w instancji. Zapis pola nie przebudowuje Markdown ani grafu projektu w Neo4j.

## Graf rozszerzeń instancji

[Od dokumentu do własnej instancji](korzystanie-z-wiedzy.md) wyjaśnia, kiedy wystarczy pytanie do źródeł, a kiedy potrzebne są prywatne dodatki lub formularz.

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
git -C instances/szkic add .gitattributes .gitignore instance.gfb
git -C instances/szkic commit -m "Zapisz prywatny szkic"
```

Poza workspace podaj `--workspace NAZWA`. Genesis znajduje lokalne projekcje i instancje po identyfikatorach. Dla niezależnych katalogów dostępne są `--instance-dir` oraz `--project-dir`. Starsze pliki `.genesis/instances/<id>.gfb` są nadal widoczne i edytowane w dotychczasowym miejscu.

`instance.gfb` zawiera przypięty manifest publikacji, historię, formularz i dodatki. Repozytorium instancji wymaga osobnej kopii zapasowej. Genesis inicjuje Git, a wybór treści commitów i ewentualnego udostępnienia pozostawia użytkownikowi.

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

W [HTTP](serve.md) i `genesis.Invoke` użyj akcji `instance.graph.read`, `instance.graph.export`, `instance.graph.add-node`, `instance.graph.add-edge`, `instance.graph.annotate`, `instance.graph.remove` oraz `instance.graph.sync`. Podaj obiekt `node`, `edge` lub `annotation`, a przy usuwaniu `element_id`. Eksport `"format":"html"` zwraca tekst w polu `html`. Ścieżki lokalne są dostępne przez CLI i Go. HTTP obsługuje magazyn workspace. Przykład dla istniejącego obiektu `uwaga` w instancji z tego magazynu można wysłać do `POST /v1/workspaces/<alias>/actions`.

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

Odczyt i edycja działają lokalnie bez bazy. `genesis instance graph sync szkic` synchronizuje dodatki z [Neo4j](indexes.md). Możesz też podać `--neo4j` przy konkretnej zmianie. Kopia w bazie przechowuje tylko dodatki i identyfikatory źródłowe. `graph_index.scope` rozdziela kopie projektu, projekcje i instancje. Liczniki `written`, `removed` i `reused` dotyczą rekordów bazy. Przy awarii po zapisie lokalnym zobaczysz `graph_index.status=pending`. Ponów samo `graph sync`. Po zmianach bez tej opcji lub migracji również użyj `sync`, aby odświeżyć kopię. Dostęp do bazy może ujawnić treści instancji.

## Odpowiedzi i zależności w formularzu

W formularzu opis zadania może wpływać na oczekiwany rezultat, a wyniki kilku zadań na wspólne streszczenie. Do pola w powtarzalnej grupie odwołujesz się przez nazwę i identyfikator wiersza. Jeśli opis ma ścieżkę `task/t1`, zmiana tego opisu może wymagać ponownego sprawdzenia `result/t1` oraz `summary`. Wynik innego, niezależnego zadania zachowuje ważność. Zakres zależy od [definicji formularza](GenesisSchemas/instance/README.md).

Poniżej `ID` oznacza istniejącą instancję, `POLE` ścieżkę z jej definicji, a `N` odczytaną rewizję. Plik `odpowiedzi.json` zawiera wartości według identyfikatorów pól. Użyj pliku przechowywanego poza wspólnym repozytorium, aby dane nie trafiły do historii poleceń.

```sh
genesis instance read ID
genesis instance impact ID --path POLE
genesis instance context ID --path POLE
genesis instance update ID --revision N --values odpowiedzi.json
genesis instance validate ID
genesis instance history ID
```

Zapis sprawdza poprawność pojedynczych wartości. Walidacja całej instancji wykrywa także rozbieżności między nimi. Na przykład dwie pozycje o wartościach 1250,10 i 249,90 spełniają regułę sumy 1500. Jeśli wpiszesz 2000 jako sumę, wynik `issues` wskaże pole sumy i obie pozycje. Zapisane dane pozostaną dostępne do poprawy w kolejnej rewizji.

### Zmiana w Go i aplikacjach

Wydanie z [FlatBuffers](flatbuffers.md) zmienia typy `instance.Options.Values`, `Rule.Equals`, `Value.Data` i `Event.Changes`. Każda wartość ma typ `instance.Scalar`. Metoda `Value()` zwraca wartość z jej typem, a `String()` daje tekst do wyświetlenia. Bezpośrednie przypisanie dawnych bajtów JSON wymaga zmiany po stronie aplikacji. Pole `Draft` w `GenerationPlan` i metadane węzła korzystają z typu `protocol.Record`. Przy ręcznej synchronizacji grafu pole `indexes.InstanceItem.Data` ma teraz typ `[]byte` z ramką GNS1. Pierwsze wywołanie `graph sync` po zmianie formatu może ponownie zapisać istniejące elementy prywatnego grafu.

```go
amount, err := instance.NewScalar(json.Number("1250.10"))
if err != nil { return err }
values := map[string]instance.Scalar{
    "kwota": amount,
    "stary_opis": {}, // usuń wartość
}
body, err := protocol.Marshal(values)
if err != nil { return err }
return os.WriteFile("odpowiedzi.gfb", body, 0600)
```

Przekaż ten plik przez `genesis instance update ID --revision N --values odpowiedzi.gfb --flatbuffers`. Brak klucza oznacza brak zmiany. Zerowy `Scalar` (wartość `null`) usuwa odpowiedź. Wartości liczbowe równe zero i logiczne `false` pozostają zapisane.

## Co robią poszczególne elementy

| Etap | Zachowanie |
| --- | --- |
| instancja | `create` przypina UUID projektu, nazwę, wersję, generację publikacji, manifest i skrót definicji. Każda instancja ma własne ID. |
| stan i historia | `update` wykonuje jedną zmianę wielu pól. `record` dodaje zdarzenia aplikacji, np. wybór sceny. `read` zwraca bieżący stan, `history` zwraca kolejne zdarzenia, autorów, czas i zmiany. |
| kontekst | `context` składa dane dla wskazanego pola, przeznaczenia i limitu. Zwraca użyte elementy oraz pominięcia. |
| zależności | `impact` przechodzi od zmienianego pola do pól zależnych. Reguły tworzą dodatkowe zależności. Powiązania z deklaracji AI działają w obu kierunkach. |
| walidacja lokalna | Zapis sprawdza typ i ograniczenia pojedynczego pola. `validate` sprawdza także kompletność, warunki, sumy, zgodność wartości i kolejność dat. |
| wiedza pochodna | `extract` przetwarza tylko odpowiedzi bez aktualnej ekstrakcji. Zachowuje deklarację, cytat, ścieżkę, rewizję pola, SHA-256 i powiązania. |
| spójność semantyczna | `validate --semantic` sprawdza wybrane pole z kontekstem lub całą widoczną instancję. Wynik wskazuje pola i uzasadnienie. Zmiana danych unieważnia powiązane oceny. |

Zatwierdzona wiedza bazowa pozostaje wspólna dla instancji. Sugestie i deklaracje użytkownika nie zmieniają jej automatycznie. Osobny [etap H](refinement.md) może wrócić do publicznego źródła pola przez `refine discover --instance ID --path FIELD`.

## Definicja i wersje

1. Jeżeli zestaw opublikowany przez SDK zawiera `instance.gfb` lub `instance.json`, Genesis używa tej definicji i odrzuca zewnętrzne nadpisanie.
2. Przy braku tego pliku można wskazać `--schema` lub przesłać `input.definition` w API. Definicję można przygotować ręcznie lub z agentem zgodnie ze [schematem](GenesisSchemas/instance/schema.json). Genesis zapisuje jej kopię przy tworzeniu instancji.
3. Dla [projekcji grants.fields](GenesisSchemas/projection-definition/projection.json) bez jawnej definicji Genesis odczyta tablicę `fields.json` z kolumnami `id` i `label`. Każdy wiersz staje się polem tekstowym z odsyłaczem do wiersza. Limity, warunki, grupy i wyliczenia wymagają pełnej definicji. Osobnym zadaniem jest [pełny eksport formularza Grantozy](grantoza.md).
4. Gdy nie ma definicji ani tabeli pól, publikacja z obiektami grafu pozwala utworzyć instancję bez formularza. Opcja `graph_only` opisuje ten wariant.

ID instancji zaczyna się od małej litery ASCII lub cyfry. Dozwolone są również `-` i `_`, łącznie do 96 znaków. Obowiązują wykluczenia nazw urządzeń Windows. Dla pola powtarzalnego używaj stabilnego identyfikatora wiersza, np. `cost/t1`. Przestawienie kolejności zadań nie zmienia adresu.

`update` i `record` wymagają numeru odczytanej rewizji. `null` usuwa wartość. Identyczny zapis bez `--complete` zwraca `unchanged`. Zmiana, rejestracja zdarzenia, zakończona ekstrakcja, zapisana ocena AI i migracja zwiększają rewizję. W razie kolizji ponownie odczytaj dane i świadomie połącz zmiany. Ten sam warunek obowiązuje po długim oczekiwaniu na model.

Nowa publikacja nie zmienia rozpoczętej pracy. Aby przejść na aktualną generację, najpierw obejrzyj plan. Jeśli definicja jest zewnętrzna, podaj ją w obu wywołaniach.

```sh
genesis instance migrate ID --schema next.json
genesis instance migrate ID --schema next.json --apply --revision N --migration TOKEN
```

Podstaw `revision` i `migration.token` z aktualnego podglądu. Plan pokazuje zmiany pól, skróty, nowe braki i ścieżki blokujące. Genesis blokuje usunięcie pola z odpowiedzią, zmianę jego grupy lub typu oraz niezgodność zapisanej wartości z nowymi limitami. Zmiana instancji, definicji albo publikacji unieważnia zgodę na poprzedni plan. Po migracji poprzednie deklaracje trafiają do historii, a recenzje dostają `stale`. Zachowuj przypięte katalogi `projections/runtime/<nazwa>/sets/<generacja>`, ponieważ zawierają źródła kontekstu.

## Pytania do grafu instancji

`graph-context` pokazuje lokalnie, jakie elementy zobaczy model. Podaj identyfikator obiektu przez `--target`, aby objąć go wraz z bezpośrednimi sąsiadami. Powtórz opcję dla kilku obiektów. Bez niej Genesis szereguje elementy według treści pytania, nazw, aliasów i sąsiedztwa. Domyślny budżet to 12 000 szacowanych tokenów. `omitted` podaje liczbę elementów pominiętych w tym zakresie.

Podstaw `ID` z `genesis instance list` oraz `OBIEKT` z `graph.nodes[].id` w wybranym widoku. Poniższe polecenia umożliwiają porównanie tego, co trafi do odpowiedzi w dwóch zakresach.

```sh
genesis instance graph read ID --view base
genesis instance graph-context ID --target OBIEKT --view base
genesis instance graph-context ID --target OBIEKT --view merged
genesis ask "Jakie uwagi dopisano do tego obiektu?" --instance ID --target OBIEKT --view merged --prepare
```

Usuń `--prepare`, aby wysłać pytanie i wybrane dane do dostawcy. Domyślny widok `merged` obejmuje również prywatne dodatki. `base` ogranicza dowody do przypiętej publikacji, a `extension` do dodatków wraz z ID ich powiązań. Genesis sprawdza parę ID i dosłownego cytatu z elementu grafu. Z zapisanego elementu pobiera `origin`, autora i rewizję. Jeśli opis w projekcji jest streszczeniem, sprawdź brzmienie oryginału przez [pytanie do dokumentów](ask.md).

`genesis instance ask ID --query "Jakie uwagi dopisano?"` domyślnie przygotowuje zadanie w JSON. Dodaj `--ai` dla dostawcy lub prześlij odpowiedź przez `--submit odpowiedz.json --ticket TOKEN`. Zmiana rewizji unieważnia zadanie.

## Generowanie dodatków i odpowiedzi

Użyj `generate`, gdy chcesz najpierw obejrzeć propozycję i jej ocenę. Zacznij od jednego obiektu. Poniższy przykład w Bash wyświetla zadanie w terminalu, a wynik wywołania dostawcy w pliku tymczasowym. Plik może zawierać dane prywatne.

```bash
genesis instance generate ID --target OBIEKT --intent "Dodaj krótką notatkę o brakujących danych" --prepare
```

Jeśli wybrany kontekst jest właściwy, zleć przygotowanie i recenzję propozycji.

```bash
plan=$(mktemp)
genesis instance generate ID --target OBIEKT \
  --intent "Dodaj krótką notatkę o brakujących danych" --ai > "$plan"
cat "$plan"
```

1. Zakres można poszerzyć, powtarzając `--target`. Opcja `--target-type TYP --limit 3` wybiera trzy obiekty danego typu z publikacji, w kolejności ID. Dla następnych trzech dodaj `--offset 3`. Bez selektora zakresem jest cały graf. Przy zbyt małym budżecie generowanie zatrzyma się przed wywołaniem modelu. Zmniejsz partię lub zwiększ `--budget`.
2. Pierwsze wywołanie proponuje obiekty, relacje i adnotacje. Genesis sprawdza identyfikatory, połączenia, powtórzenia i pokrycie wskazanych celów. Drugie wywołanie tego samego dostawcy ocenia zgodność z udostępnionym kontekstem. Każdy element wymaga oceny. `issues` blokuje zapis. Przy `planned` przeczytaj `generation_plan.draft` i `generation_plan.findings`.
3. Po sprawdzeniu zastosuj plan. Wstaw numer z pola `revision` zamiast `N`. Genesis ponownie weryfikuje plan i zapisuje całą partię w jednej rewizji z historią. Zmiana planu, instancji lub przypiętej generacji wymaga ponownej oceny. Zapis działa bez dostawcy.

```bash
genesis instance generate ID --plan "$plan" --apply --revision N
```

Zachowaj cały wynik aż do zatwierdzenia, po czym usuń plik tymczasowy. Dla formularza zmień cel na pole. Polecenie `genesis instance generate ID --path POLE --intent "Przygotuj streszczenie" --ai` wykorzysta kontekst pola, reguły i zależności. Model zwraca jedną propozycję wartości. Obowiązują typ, limity, wyłączenia `--exclude` oraz `private`. Zapis aktualizuje zależności tak jak zwykłe `update`.

Przy pracy przez agenta użyj `--prepare` zamiast `--ai`. Powtórz parametry z `--submit szkic.json --ticket TOKEN1`. Zapisz cały wynik jako `etap2.json`. Zawiera szkic i zadanie recenzji. Wywołaj `genesis instance generate ID --plan etap2.json --submit ocena.json --ticket TOKEN2`. Zachowaj ten sam język. Plik zwrócony przez ostatnie polecenie służy do zatwierdzenia. Przekazuj wyłącznie zaufane plany, tak jak pliki z odpowiedziami.

## Wpływ nowej publikacji

```bash
genesis instance impact --projection PROJEKCJA
genesis instance impact ID
genesis instance impact ID --semantic --prepare
```

Raport porównuje przypięte pliki z aktualnie opublikowaną generacją. `publication_status=stale` oznacza, że trzeba najpierw odświeżyć projekcję, aby uwzględnić ostatnie zmiany wiedzy. `unknown` oznacza brak potwierdzenia aktualności. Dla zewnętrznego formularza wskaż następną definicję przez `--schema`. W trybie zbiorczym raporty zawierają adresy zmian, bez tekstów odpowiedzi i dodatków.

| Status w `reports` | Znaczenie |
|---|---|
| `unchanged` | Generacja i definicja są identyczne. |
| `unaffected` | Publikacja się zmieniła. Brak wykrytego wpływu na zapisane dane i nowych naruszeń. |
| `review` | Sprawdź `affected`, `changes` oraz `new_findings`. Zależność od zmienionego źródła jest powodem do weryfikacji. |
| `blocked` | Zmiana unieważniłaby wartości lub powiązania wskazane w `blocked`. |

Genesis śledzi zmiany reguł, pól, wskazanych plików i wierszy oraz przechodzi przez zależne odpowiedzi. Zmiana obiektu lub jego relacji wskazuje powiązane prywatne dodatki. Dla jednej instancji z wynikiem `review` opcja `--semantic --ai` oceni widoczne dane w świetle nowej publikacji. Ocena pozostaje w wyniku. Polecenie nie migruje instancji. Dotychczasowe `impact ID --path FIELD` nadal pokazuje zależności wewnątrz formularza.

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
genesis instance extract ID --pending-only --prepare
genesis instance extract ID --pending-only --ticket TOKEN --submit answer.json
genesis instance validate ID --semantic --prepare
```

Poniższe warianty mogą przekazać dane dostawcy i zużyć limit konta. Uruchom jeden proces `--watch` na instancję, jeśli aplikacja ma obsługiwać kolejkę automatycznie. Proces działa w terminalu do Ctrl+C. Błąd dostawcy pozostawia dane w kolejce. Sam `genesis process` nie uruchamia tej pracy.

```sh
genesis instance extract ID --pending-only --ai
genesis instance extract ID --watch --ai
genesis instance context ID --path POLE --mode agentic --ai
genesis instance validate ID --semantic --ai
```

## Testy rozszerzeń

Z katalogu repozytorium można odtworzyć próby na małych danych lokalnych. Testy korzystają z kontrolowanych odpowiedzi, dzięki czemu sprawdzają zapis i walidację niezależnie od dostępności dostawcy.

```bash
go test -count=1 ./instance -run 'TestGenerate|TestPublicationImpact|TestImpact'
go test -count=1 ./analysis -run TestLinkedKnowledge
go test -count=1 ./internal/adapters/... -run 'TestInstanceActions|TestWorkspaceLinks|TestInstanceCLI'
```

[Próby instancji](../instance/generate_test.go) obejmują zmianę rewizji, odrzucenie fałszywego cytatu i powtórzonej propozycji, dostęp do prywatnych pól, zmianę źródeł i konflikt po aktualizacji miejsca. [Próba łączenia workspace](../analysis/linked_test.go) używa takich samych identyfikatorów dokumentów i różnych treści. Sprawdza cytaty i utratę dostępu w trakcie zapytania.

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

Przy pytaniach i generowaniu w Go lub HTTP wybierz `instance.graph-context`, `instance.ask`, `instance.generate` lub `instance.impact`. Argument `targets` przyjmuje listę ID. Dla `instance.generate` można zamiast niej wskazać `type`, `limit` i `offset` w `genesis.Input`. Do zatwierdzenia podaj `id`, `revision`, `apply: true` i obiekt `generation_plan` z podglądu. Raport zbiorczy `instance.impact` wybiera projekcję argumentem `name`.

Użyj `instance.list`, `instance.read`, `instance.history`, `instance.impact`, `instance.context`, `instance.graph.read` i `instance.graph.export` do odczytu. Pozostałe akcje wymagają serwera `--write`. Wywołanie dostawcy wymaga dodatkowo `--allow-ai` i `"ai":true`. Przy tworzeniu `input.name` to nazwa publikacji. Katalog `GET /v1/actions` zawiera dostępne argumenty. Serwer przyjmuje treść definicji i odpowiedzi, bez ścieżek do plików klienta. Synchroniczny konflikt rewizji zwraca HTTP 409, brak instancji 404.

W Go użyj `genesis.Invoke` albo [instance.Engine](../instance/engine.go) z własnym `Store`. Magazyn dostarcza odizolowaną kopię stanu, listę identyfikatorów oraz atomowy zapis stanu z historią po sprawdzeniu rewizji. Rewizja 0 oznacza utworzenie. Host może przekazać model przez `Generate`.

[Magazyn lokalny](../instance/local.go) przechowuje stan, kolejkę i historię razem w `instances/<id>/instance.gfb`. Zapis używa blokady, sumy kontrolnej i atomowej podmiany pliku. Usunięcie wartości przez `null` zachowuje poprzednie odpowiedzi w historii. Pliki nie są szyfrowane. Kopiowanie całego workspace przez system plików przenosi również prywatne instancje. Klon Git workspace obejmuje tylko wspólne pliki.

HTTP korzysta z [magazynu serwera](../instance/store.go) w `.genesis/instances/`. Token daje dostęp do instancji w tym magazynie, w tym ich historii i pól prywatnych. Osobne katalogi `instances/<id>/` są poza zakresem API. `actor` to opis podany przez klienta. Autoryzację użytkowników, filtrowanie odpowiedzi, politykę retencji i separację klientów zapewnia aplikacja. Przy wielu klientach stosuj odrębne granice dostępu lub własny magazyn transakcyjny.

## Ten sam mechanizm w innych projektach

- **Grantoza** może zapisywać pola wniosku, wskazać zależne sekcje przy zmianie zadania i dopiero na końcu uruchomić recenzję semantyczną.
- **Interaktywna książka** może przechowywać aktualną scenę i historię wyborów czytelnika. Zmiana sceny wpływa na dostępne dialogi. [Test sesji](../instance/ai_test.go) sprawdza unieważnienie oceny po kolejnym zdarzeniu.
- **Podręcznik fizyki** może zapamiętać odpowiedzi ucznia i jednostki, powiązać wynik z danymi zadania i dostarczyć agentowi właściwe źródła. Zaawansowane obliczenia symboliczne wymagają oddzielnego narzędzia.
