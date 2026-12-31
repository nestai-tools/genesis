# Artefakty i łączenie wiedzy między dokumentami

Otwórz `knowledge/index.md`. Indeks rozdziela propozycje, raporty, decyzje i zatwierdzone karty. Karty zawierają opis, aliasy, wzmianki, twierdzenia, relacje przychodzące i wychodzące, cytaty i odnośniki do sekcji dokumentu. [Standard v1](GenesisSchemas/README.md) opisuje rekordy źródłowe.

## Łączenie dokumentów

Import przez `genesis add` zachowuje tekst źródłowy. Po `genesis process --until structure` można przeszukiwać sekcje przez `retrieve --markdown`. Jeśli chcesz obejrzeć propozycje przed ich zatwierdzeniem, uruchom `genesis process --until knowledge`. Pełny `genesis process` wykona wszystkie brakujące kroki i automatycznie zatwierdzi aktualne propozycje w projekcie. [Jak wybrać zakres pracy](process.md#dodawanie-dokumentów).

Załóżmy, że w instrukcji występuje drukarka Orion P4, a w nowym protokole pojawia się jej numer seryjny. Jak te informacje trafiają na jedną kartę?

1. Podczas ekstrakcji z dostawcą AI Genesis podpowiada modelowi do 40 znanych obiektów na partię. Pierwszeństwo mają nazwy i aliasy występujące w tekście. Model może od razu użyć istniejącego UUID.
2. Jeśli powstanie propozycja nowego obiektu, Genesis szuka zgodnych nazw i aliasów w całym katalogu i w tej samej propozycji. Wspólna nazwa modelu nie wystarcza do ustalenia, czy chodzi o ten sam egzemplarz. Recenzent sprawdza kontekst i cytaty. Automatyczne scalenie wymaga wysokiej pewności.
3. Po potwierdzeniu tożsamości karta łączy wzmianki, zachowując osobne cytaty z instrukcji i protokołu. Gdy brakuje podstaw do scalenia, obiekty pozostają osobno. Po zatwierdzeniu możesz [sprawdzić lub poprawić decyzję](#sprawdzenie-i-zmiana-decyzji).
4. [Relation Discovery](GenesisSchemas/discovery/README.md) szuka dodatkowych relacji na podstawie zatwierdzonych relacji ze wspólnym obiektem w różnych dokumentach. Każdy opublikowany wniosek wymaga dowodów z obu źródeł i osobnej recenzji. Przy braku odpowiednich powiązań Genesis pomija ten etap.

## Od dokumentu do propozycji artefaktów

Po ukończeniu `structure` uruchom [genesis-knowledge](../skills/genesis-knowledge/SKILL.md) w sesji agenta. W aplikacji Go służy do tego akcja `analyze.knowledge`. Dla analizy równoległej użyj pustego callbacku i `Parallel: true`. W terminalu w katalogu workspace odpowiednikiem jest poniższy przebieg. Pliki planów i odpowiedzi przechowuj w prywatnym katalogu tymczasowym poza repozytorium.

```bash
genesis analyze book --stage knowledge --parallel --prepare
genesis analyze book --stage knowledge --parallel --submit drafts.json --ticket "<ticket>" --validate-only
genesis analyze book --stage knowledge --parallel --submit drafts.json --ticket "<ticket>"
```

Plan zawiera `task.known` z dotychczasowymi tożsamościami oraz `task.parts` z sekcjami i numerowanymi blokami źródłowymi. Przy długich sekcjach osobne części zachowują wspólny kontekst. Podział pracy między agentów obsługuje sesja. Każda część ma jeden [obiekt odpowiedzi](GenesisSchemas/delta/response.schema.json), nawet gdy wszystkie cztery tablice są puste. Koordynator uzgadnia nazwy i układa obiekty w tablicę w kolejności planu. Nowy klucz lokalny deklaruje raz, w części z pierwszą wzmianką. Kolejne części mogą go użyć ponownie. Przy zgodności z istniejącym artefaktem od razu używa jego UUID.

Genesis sprawdza aktualność planu, identyfikatory, odwołania, granice partii i unikalność dosłownych cytatów. Wspólne zakresy tekstu mogą być dowodem dla wielu stwierdzeń. Identyczne rekordy z tym samym dowodem są zapisywane raz. Odrębne wystąpienia zachowują własne źródła.

## Automatyczny przegląd i publikacja

Po analizie i ewentualnych korektach wybierz końcową propozycję. Jej identyfikator to nazwa pliku w `knowledge/changes/` bez rozszerzenia. Samo `review` służy do odczytu. Dodanie `--auto` zleca AI rozstrzygnięcie wszystkich kolizji tożsamości i **zatwierdza całą propozycję** po sprawdzeniu odpowiedzi.

```bash
genesis knowledge review "$change" --auto
genesis knowledge review "$change"
```

Pierwsze polecenie używa ustawień AI z `genesis.init.json`. Można je zmienić przez `--provider codex|claude`, `--model`, `--effort` i `--language`. Genesis przekazuje dostawcy pasujące nazwy, opisy i do czterech cytatów na obiekt. Jedna partia obejmuje maksymalnie 12 przychodzących UUID i wszystkich ich kandydatów. Dopiero komplet prawidłowych odpowiedzi pozwala zapisać zmiany. Przy braku kolizji Genesis zatwierdza propozycję bez wywołania modelu.

Możesz też zlecić [genesis-review](../skills/genesis-review/SKILL.md) automatyczny przegląd i zatwierdzenie w bieżącej sesji. Agent korzysta z poniższych poleceń, z tym samym workspace, językiem i modelem w obu krokach. W Go wywołaj `knowledge.review` z `Auto: true` i callbackiem modelu albo wykorzystaj `Ticket` i `Answer` z pustym callbackiem.

```bash
genesis knowledge review "$change" --auto --prepare
genesis knowledge review "$change" --auto --submit answer.json --ticket "$ticket"
```

`--prepare` zwraca zadanie bez publikacji. [Odpowiedź](GenesisSchemas/review/README.md) musi zawierać jedną decyzję dla każdego spornego UUID. AI podaje cel, powód i pewność. Wspólna nazwa może dotyczyć dwóch obiektów, np. zegarków różnych właścicieli. Przy wątpliwościach AI zachowuje je oddzielnie. Scalenie przez AI wymaga wysokiej pewności. Genesis ponownie weryfikuje źródło, stan bazy, dozwolone cele, typy i spójność relacji. Automatyczny przegląd rozstrzyga tożsamości. [Reconcile](process.md#opcjonalny-reconcile) pozwala osobno porównać twierdzenia o tym samym obiekcie w różnych źródłach.

### Równoległa kontrola scaleń

W `genesis process` i `genesis knowledge review --auto` z dostawcą AI przegląd korzysta z poniższych reguł domyślnie. Opcja `process --workers 8` pozwala oceniać do ośmiu niezależnych partii naraz.

1. Genesis wyklucza kandydatów innego typu (ignoruje wielkość liter) oraz scalenia obu końców tej samej relacji. Jeśli żaden cel nie pozostaje, zachowuje obiekt osobno i zapisuje powód bez pytania do AI. Zbieżność nazwy i typu nigdy sama nie wystarcza do scalenia.
2. Model dostaje krótkie identyfikatory i wspólne listy cytatów oraz źródeł. Przy nowych propozycjach widzi również [sekcję i grupę nadrzędną](GenesisSchemas/evidence/README.md), gdy da się je ustalić z układu dokumentu. Pozwala to odróżnić np. pole „Telefon” w grupie „Siedziba” od pola o tej samej nazwie w grupie „Zespół”. Historia przeglądu zachowuje UUID, pierwotne dopasowania i pełne cytaty.
3. Przy wznowieniu Genesis sprawdza każdą pierwszą ocenę osobno. Może ją wykorzystać po zmianie podziału na partie albo niezwiązanej części katalogu. Zmiana listy kandydatów, profili, cytatów, ich kontekstu, bezpośrednich relacji propozycji, ustawień modelu lub instrukcji wymaga zgodnego wyniku dla nowych danych.

Następnie Genesis buduje w pamięci graf zależności decyzji w obrębie jednej propozycji. Uwzględnia wszystkich wcześniejszych kandydatów na cel scalenia i wcześniejsze końce relacji. Dzięki temu wybór alternatywnego celu zależy od tych samych ocen, co w przebiegu sekwencyjnym.

Gdy decyzja pozwalałaby scalić artefakt z już scalonym obiektem albo połączyć oba końce jednej relacji, Genesis ogranicza listę celów. Jeżeli pozostała tylko możliwość zachowania obiektu osobno, zapisuje tę decyzję lokalnie. W pozostałych przypadkach kieruje do AI tylko tę jedną tożsamość. Po każdej odpowiedzi ruszają kolejne gotowe zadania. Blokada w jednej gałęzi wstrzymuje jej zależne decyzje, a pozostałe gałęzie mogą zakończyć pracę. Genesis publikuje dopiero komplet zwalidowanych decyzji w pierwotnej kolejności. Po wznowieniu z innym limitem pracowników ponownie sprawdza pasujące zapisane odpowiedzi. [Liczniki w statusie](process.md#liczniki-wiedzy) pokazują postęp kontroli.

## Sprawdzenie i zmiana decyzji

Po zatwierdzeniu `review` nadal pokazuje pierwotne dopasowania, fragmenty źródeł, bieżące decyzje i historię. W `knowledge/index.md` otwórz wpis w sekcji „Decyzje po zatwierdzeniu”. Ścieżkę do tego pliku zwraca pole `audit`. Ponowne `--auto` dla przyjętej propozycji zwraca zapisane decyzje, w tym ręczne korekty.

Użyj `incoming` i `candidate` z jednego wpisu `matches`. Poniższe polecenia pokazują scalenie, a następnie jego cofnięcie.

```bash
genesis knowledge review "$change" --override "$incoming=$candidate" --reason "Ten sam numer seryjny w obu protokołach."
genesis knowledge review "$change" --override "$incoming=separate" --reason "Numer dotyczy całej serii urządzeń."
```

Możesz podać kilka `--override` z jednym uzasadnieniem. Pozostałe decyzje zachowują swoje wartości. Genesis odtwarza rekordy z przyjętych propozycji, aktualizuje odwołania i karty oraz zapisuje historię zmiany. Po rozdzieleniu odzyskuje identyfikatory i dowody z pierwotnych propozycji. Późniejsze wzmianki, w których autor wskazał już wspólny UUID, pozostają przy tym UUID. Niedozwolone scalenie, rozbieżność z zapisanymi rekordami albo lokalne edycje zastępowanych plików przerywają zapis. Propozycje i raporty pozostają w historii.

## Korekta i ręczne zatwierdzenie

```bash
genesis knowledge review "<change-sha256>"
genesis knowledge accept "<change-sha256>" --decisions decisions.json
```

1. Identyfikator propozycji to nazwa pliku w `knowledge/changes/` bez rozszerzenia. `review` sprawdza pochodzenie, cytaty i odwołania, wylicza możliwe zbieżności nazw z aliasami i wskazuje podgląd kart.
2. Tylko w projektach z zachowanym raportem weryfikacji możesz skorygować propozycję przez `genesis knowledge revise "<change-sha256>" --patch patch.json`. Do dalszego przeglądu i akceptacji użyj nowego identyfikatora. Polecenie przyjmuje `patch.json` z polem `report` równym nazwie katalogu raportu. Pole `include` to tablica wybranych numerów uwag z raportu, liczonych od 1. Można włączyć tylko wzmianki, twierdzenia i relacje z tego samego dokumentu, odnoszące się do tożsamości dostępnych w danej propozycji lub już zaakceptowanych. Dla innego dokumentu opracuj jego własną propozycję. Pole `corrections` mapuje UUID proponowanego artefaktu na poprawiony opis, UUID twierdzenia na poprawioną wartość lub UUID relacji na poprawiony predykat. Cytaty pozostają oryginalne. Nowa wersja zastępuje poprzednią na liście oczekujących.
3. Po decyzji recenzenta `accept` weryfikuje aktualność źródła i zapisuje pełną zmianę w jednej operacji. `decisions.json` mapuje każdy sporny przychodzący UUID na docelowy UUID. Wskazanie siebie zachowuje odrębny obiekt. Przy scaleniu zgodnych typów Genesis przepisuje odwołania, zachowuje aliasy i dołącza dowody. Brak decyzji przy kolizji, łańcuchy podstawień i scalenia prowadzące do przypadkowej relacji obiektu z samym sobą są odrzucane. Przy braku kolizji plik można pominąć.
4. Informację o zatwierdzeniu zawiera `knowledge/accepted/<sha>.gfb`. Pierwotna propozycja zachowuje `status=proposed` jako zapis wejścia. Ponowienie zatwierdzenia nie tworzy duplikatów. Git przechowuje wcześniejsze stany.

## Ścieżki i API

Po zatwierdzeniu skorzystaj z [nawigacji po wiedzy](navigation.md) w `projections/index.md` lub z akcji `search`, `artifact`, `relations`, `timeline` i `context`.

| Ścieżka w `knowledge/` | Zawartość |
| --- | --- |
| `index.md` | Indeks workspace |
| `changes/<sha>.gfb` | Niezmienna propozycja |
| `reviews/<sha>/index.md` i `artifacts/*.md` pod tym samym katalogiem | Podgląd do oceny |
| `superseded/<sha>.gfb` | Powiązanie poprzedniej i nowej propozycji z zastosowanymi korektami |
| `accepted/<sha>.gfb` i `accepted/<sha>.md` | [Decyzje o tożsamościach i ich historia](GenesisSchemas/review/README.md) |
| `artifacts/<uuid>.gfb` i `artifacts/<uuid>.md` | Zatwierdzony artefakt i karta |
| `mentions/`, `assertions/`, `relations/`, `evidence/` | Rekordy JSON według UUID |

`genesis.Invoke` obsługuje `knowledge.review`, `knowledge.revise` i `knowledge.accept`. Pola akcji są wymienione w `genesis skills --json`. Dla wywołań spoza projektu dodaj w CLI `--workspace <alias>`. W aplikacji Go przekaż wybrany katalog jako `Root`.
