# Profile dziedzinowe i odkrywanie schematu

[Przewodnik](features.md) · [Kontrakt profilu](GenesisSchemas/profile/README.md) · [Testy procesu](../analysis/schema_workflow_test.go)

Profil podpowiada modelowi, czego szukać podczas analizy. Przykładowo `grants` uwzględnia wymagania, kryteria oceny, koszty, dokumenty i terminy. Model może zauważyć osobne wymagania dla specjalistów, zaproponować typ `SpecialistRequirement` i dodać pola stażu oraz liczby podobnych projektów. Konkretna wartość, np. pięć lat, pozostaje twierdzeniem z cytatem z właściwego naboru. Inny nabór może ustalać inny próg.

Wymagania powstają podczas ekstrakcji wiedzy. Są dostępne dla kart Markdown, zapytań i projekcji. Rozszerzenie schematu opisuje sposób zapisu. Ocena spełnienia warunków przez konkretnego wnioskodawcę wymaga dodatkowego porównania z jego danymi.

## Wybór profilu

W nowym projekcie użyj `genesis init nabor --profile grants`. W już istniejącym użyj `genesis schema use grants --workspace nabor`. Możesz połączyć profile, np. `grants,legal`. Bez wyboru profilu dotychczasowe projekty pracują tak jak wcześniej. Samo odświeżenie skilli przez `init` zachowuje ustawienia.

| Nazwa | Zakres początkowy |
| --- | --- |
| `generic` | Osoby, organizacje, przedmioty, miejsca, zdarzenia, dokumenty i wymagania. Wspólna baza profili wbudowanych. |
| `auto` | Model rozpoznaje dziedzinę i proponuje nazwy profili przy nowych typach. |
| `grants` | Kwalifikowalność, obowiązki, wyjątki, personel, punktacja, budżet i terminy. |
| `legal` | Adresaci, obowiązki, zakazy, wyjątki i podstawy prawne. |
| `technical` | Parametry, jednostki, zgodność i procedury. |
| `literature` | Postacie, sceny, dialogi i motywy. |
| `scientific` | Hipotezy, twierdzenia, dowody i wzory. |

`schema use` dodaje profile do bieżącej konfiguracji. Dodanie profilu może spowodować nowy przegląd istniejących struktur. Zmiana samej listy profili nie wysyła dokumentów do modelu.

## Próba na fikcyjnym regulaminie

Z katalogu repozytorium wykonaj polecenia z wolną nazwą projektu. Poniższe czynności są lokalne.

```bash
genesis init /tmp/proba-grants --profile grants
genesis add docs/examples/grants/zasady.md --workspace proba-grants --id regulamin
genesis schema show --workspace proba-grants
genesis plan --workspace proba-grants
```

Uruchomienie `process` z dostawcą przekazuje mu treści dokumentów, propozycje i cytaty. Zużywa limit konta oraz automatycznie rozpatruje i zatwierdza propozycje. Przykładowa próba z [fikcyjnymi zasadami](examples/grants/zasady.md) przez Codex CLI dała 3 sekcje, 9 artefaktów, 16 twierdzeń i 5 relacji. W dwóch rundach przeglądu powstał schemat v3. Model dodał m.in. wymagania dla specjalistów, stawkę jednostkową oraz limit równoczesnych projektów. To obserwacja z jednej próby. Kolejny model może inaczej pogrupować fakty.

```bash
genesis process --workspace proba-grants --provider codex --workers 2 --adaptive-batching
genesis schema show --workspace proba-grants --json
```

## Mapa wystąpień typów

W kroku 2 model podaje numery bloków, w których rozpoznał dany typ. Na przykład wpis `{"type":"Deadline","blocks":[12,37]}` wskazuje dwa miejsca z terminami. Genesis zapisuje je w `occurrences` w pliku `schemas/state.gfb`, także gdy typ jest już znany i nie wymaga zmiany profilu. Odrzuca numery spoza analizowanej partii i usuwa powtórzenia. Po zmianie struktury dokumentu stare numery tracą ważność.

W kroku 3 Genesis dobiera opisy typów osobno do każdej partii tekstu. Uwzględnia mapę, słowa z profilu, układ formularza, znane obiekty i typy nadrzędne. Dla pozostałych typów przesyła skrócony wykaz nazw, pól, dozwolonych wartości i relacji (`other_types`). Gdy dobór nie daje żadnego trafienia albo nie skraca zapytania, Genesis przesyła cały katalog.

Model nadal dostaje wszystkie bloki i może znaleźć pominięte typy. Wskazówki `block_hints` nie zastępują cytatów. Genesis sprawdza wyniki według pełnego profilu. W starszych projektach bez mapy korzysta także z zapisanych miejsc zgłoszenia propozycji.

[Test na 10 stronach](../analysis/schema_focus_pdf_test.go) łączy przykładowe pliki PDF z obu wersji językowych biblioteki. Sprawdza przekazanie całego tekstu i przypisanie cytatów do stron. Wymaga narzędzi Poppler i używa symulowanych odpowiedzi modelu. Uruchom go poleceniem `go test ./analysis -run '^TestTenPageExtraction$' -v -count=1`.

## Kiedy powstaje nowa wersja

1. W `process` przy zgodnych ustawieniach modelu dla struktury i wykrywania schematu AI od razu dzieli tekst na sekcje i proponuje rozszerzenia profilu. Obowiązuje limit 24 000 bajtów zapisanego katalogu i 24 propozycji na partię. Wymagany jest jednoznaczny cytat z przydzielonego bloku. `schema.discover` zbiera kompletne wyniki z [analizy struktury](GenesisSchemas/structure/README.md#wspólny-odczyt-struktury-i-schematu). Ponownie sprawdza tylko niepokryte zakresy i nowe wskazówki ze szkiców. Zmiana profilu unieważnia użycie wyników poprzedniej wersji.
2. Genesis łączy identyczne definicje zaproponowane na tej samej wersji i zachowuje ich źródła. `schema.review` najpierw sprawdza dowody w partiach do 20 propozycji, a następnie wykonuje [globalny przegląd](#globalny-przegląd-w-schema-review). Może przyjąć propozycję, scalić nazwy przez alias, odrzucić propozycję lub oznaczyć ją jako niejednoznaczną. Genesis sprawdza poprawność typów, dziedziczenia, pól i zgodność z bieżącymi szkicami. Konflikt zachowuje decyzję AI oraz przyczynę wstrzymania zmiany.
3. Po zmianie aktywnych definicji rośnie numer wersji. `analyze.knowledge` otrzymuje aktualne typy i zapisuje skrót wersji w wyniku. Nieznane typy i predykaty mogą uruchomić dodatkową rundę wykrywania. Obejmuje ona bloki z dowodami nowego szkicu, najwyżej raz na dany szkic.
4. `schema.enrich` wybiera z wcześniej zatwierdzonych dokumentów sekcje powiązane z rozszerzeniem. Sprawdza nazwy, frazy i treść sekcji oraz wcześniejsze cytaty dla zmienionych typów w tym samym wydaniu dokumentu. Dobór sekcji działa bez serwera wyszukiwania i bez udziału modelu. Uzupełnienia wymagają cytatów i przechodzą zwykły [przegląd wiedzy](knowledge.md). Selekcja może pominąć istotną sekcję, szczególnie gdy źródła używają różnych określeń.
5. `genesis plan` aktualizuje kolejkę po każdym etapie. Przewidywana liczba kroków i koszt wejścia mogą się zmieniać. `genesis status --watch` pokazuje etap, partie i pracowników.

Osobne `analyze --stage structure`, `process --until structure`, różne ustawienia modeli, duży profil lub oczekująca recenzja zachowują osobne wykrywanie. Starsze struktury nadal działają. Przy pełnym pokryciu i braku szkiców `plan --json` oznacza zbieranie propozycji przez `local: true`, a `process --next` wykonuje je razem ze strukturą.

## Globalny przegląd w schema review

```bash
genesis schema review --workspace proba-grants --workers 8
genesis schema show --workspace proba-grants
```

Pierwsze polecenie wysyła zadania do skonfigurowanego dostawcy. Dla Codex i Claude pojedyncza partia do 20 propozycji razem z katalogiem i kontekstem ochrony może zmieścić się w 24 000 bajtów. Wtedy jedno zadanie obejmuje decyzje o propozycjach i ocenę całego katalogu po tych decyzjach. Genesis odtwarza wynik i sprawdza listę wszystkich typów. Jeśli lista jest błędna lub Genesis wstrzymał scalenie, uruchamia osobno ocenę globalną i zachowuje decyzje lokalne.

Przy większym zakresie, otwartych szkicach, zaległym przeglądzie lub w trybie agentowym i przy domyślnym dostawcy `host` przegląd globalny pozostaje osobnym zadaniem. Po ocenach poszczególnych partii Genesis przekazuje modelowi cały roboczy katalog. Model widzi również nazwy chronionych typów oraz definicje i cele wcześniej zablokowanych scaleń z tej rundy. Zadanie globalne pomija cytaty, oryginały, identyfikatory źródeł i historię uzasadnień. Same definicje i frazy mogą zawierać słowa pochodzące z dokumentów.

Przy 256 propozycjach powstaje 13 partii lokalnych i jedno zadanie globalne. W projekcie po starszym `schema review` z zachowanymi decyzjami wystarczy ponownie wykonać tę samą komendę. `genesis schema show --json` pokaże `global_pending: true` nawet przy zerowej liczbie nieocenionych propozycji. W takim przypadku Genesis wykonuje wyłącznie przegląd globalny. Osiem workerów przyspiesza niezależne partie. W końcowym zadaniu pracuje jeden model z ustawieniami `schema.review`.

Model porównuje klasy, dziedziczenie, znaczenia pól oraz relacji w całym katalogu. Zbliżone nazwy nie przesądzają o tożsamości. Przykładowo członek zespołu i udział osoby w konkretnym projekcie mogą wymagać dwóch różnych typów. Genesis wymaga zwrócenia listy wszystkich ocenianych typów bez braków i powtórek. Sprawdza każdą [operację](GenesisSchemas/profile/README.md#operacje-globalne). Konflikty zachowuje wraz z przyczyną. Przegląd może zakończyć się bez zmiany liczby typów.

Obie części mają wspólny zapis. Po przerwaniu powtórz komendę z tymi samymi ustawieniami. Poprawne odpowiedzi z pamięci podręcznej zostaną wykorzystane ponownie. W trybie agenta kontynuuj `--prepare` i `--submit`, aż polecenie zwróci `complete`. Po ukończeniu rundy kolejne wywołanie bez nowych propozycji pomija model. Późniejsze rozszerzenia uruchomią kolejną rundę.

Wynik znajdziesz w `schemas/index.md` i `schemas/global-reviews/0001.gfb`. `last_global` w odpowiedzi JSON podaje liczbę typów przed oraz po ocenie, liczbę zastosowanych operacji i niejednoznaczności. Oceny cząstkowe pozostają w historii, nawet jeśli globalna operacja przywróciła jedno z pól zablokowanej propozycji.

## Kontrola i poprawki

Otwórz `schemas/index.md` lub użyj `genesis schema show`. Identyfikator propozycji to pełny SHA-256. W przykładzie zmienna `ID` zawiera identyfikator odczytany z listy.

```bash
genesis schema override "$ID=reject" --reason "To jednorazowy warunek umowy" --workspace proba-grants
```

Ręczne decyzje to `accept`, `reject` i `ambiguous`. Historia pozostaje dostępna. Genesis sprawdza aktualność źródła przy akceptacji i chroni zależności definicji. Korekta schematu pozostawia zatwierdzone fakty i ich dotychczasowe źródła. Do korekty tożsamości służy `knowledge review`.

Agent może użyć `genesis process --prepare` lub polecenia dla bieżącego etapu, np. `genesis schema discover --prepare`. Zwróć odpowiedź przez to samo polecenie z `--submit odpowiedz.json --ticket TOKEN`. Zachowaj katalog i ustawienia. Zmiana dokumentów lub schematu podczas pracy może wymagać ponownego przygotowania. [Instrukcje dla agenta](../skills/genesis-schema/SKILL.md) i [konfiguracja modeli](models.md) są wspólne dla CLI oraz integracji z aplikacjami.

## Ponowne wykorzystanie

```bash
genesis schema export --workspace proba-grants > profil.json
genesis init /tmp/kolejny-nabor
genesis schema import profil.json --workspace kolejny-nabor
```

Eksport obejmuje wskazówki, definicje, słowniki, frazy i aliasy. Cytaty, historia decyzji i identyfikatory źródeł pozostają w projekcie. Przed udostępnieniem sprawdź opisy i frazy wyszukiwania, bo mogą zawierać nazwy z dokumentów. Import przyjmuje dane JSON. Odrzuca niezgodne definicje i obce właściwości.
