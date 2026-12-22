# Relation Discovery · genesis.discovery/v1

[Raport](schema.json) · [Odpowiedź analityka](response.schema.json) · [Odpowiedź recenzenta](../discovery-review/response.schema.json) · [Skill](../../../skills/genesis-discover/SKILL.md)

Genesis lokalnie wykrywa [braki w hierarchii](#hierarchia-obiektów). AI analizuje tutaj wnioski wymagające zestawienia co najmniej dwóch dokumentów. W [przykładzie z Todhuntera](../../demo2-tex.md#relation-discovery) tom I podaje okres publikacji trzech pierwszych rozpraw, a tom II podaje rok publikacji czwartej. Można porównać daty. Same daty nie dowodzą wpływu wcześniejszych prac na późniejszą.

Pole `model` wskazuje podstawowy profil przebiegu. Jeśli Genesis wykorzystał odpowiedź modelu zapasowego przy tworzeniu lub recenzji wniosków, raport podaje też `fallback` oraz `fallback_groups` z numerami pierwotnych grup od 1. Dotyczy to również wyników odtworzonych z pamięci podręcznej. [Podział grup i ponawianie](../../process.md#wznowienie-relation-discovery).

## Uruchomienie

```bash
genesis plan --workspace library
genesis knowledge discover --workspace library --provider codex --workers 4
genesis status --workspace library --watch
```

`process` sam dopisuje `knowledge.discover` do planu po uzgodnieniu tożsamości, gdy istnieją odpowiednie grupy. Osobna komenda wymaga zatwierdzonej wiedzy i co najmniej jednego dokumentu tekstowego. Przy braku grup i raportu zwraca `no_candidates`. W trybie dostawcy do modelu trafiają etykiety, relacje i cytaty. Jeżeli istnieje pasujący raport, Genesis dołącza uwagi z kontroli do grup międzydokumentowych. Każda grupa może wymagać dwóch wywołań. Plan szacuje dane wejściowe pierwszego przebiegu.

Alternatywnie użyj `genesis knowledge discover --prepare` i przekazuj `--submit reply.json --ticket TOKEN` aż do otrzymania `complete`. W Go odpowiada temu `analysis.Discover` lub `genesis.Invoke` z akcją `knowledge.discover`. Zadania zawierają schemat oraz instrukcje. Zachowaj te same ustawienia i tę samą komendę przez cały przebieg.

## Hierarchia obiektów

```bash
genesis knowledge discover --workspace innostart-2 --plan
genesis knowledge discover --workspace innostart-2 --plan --json
```

Oba polecenia działają lokalnie. `hierarchy.gaps` wylicza brakujące powiązania z nazwą, typem, UUID dziecka, predykatem i listą UUID kandydatów. Audyt uwzględnia bezpośrednie i zatwierdzone powiązania. Wskaźnik `no_candidate` obejmuje karty bez znanego kandydata. [Structural Discovery](../structural-discovery/README.md) analizuje wszystkie luki, także takie, które wymagają utworzenia nowego kontenera. Liczbę zadań tego etapu pokazuje `genesis knowledge structural-discovery --plan`.

Starsze raporty mogą zawierać `hierarchy.schema_sha256` i propozycje `kind=hierarchy`. Genesis nadal sprawdza je względem zapisanej wersji schematu, respektuje ręczne decyzje i pozwala je korygować.

## Grupowanie porównań

W `--plan --json` pole `comparisons` oznacza liczbę porównań, a `pending_groups` liczbę zadań pierwszego przebiegu. W nowym raporcie odpowiadają im `comparisons` i `groups`. Genesis łączy od dwóch do czterech kolejnych porównań z tym samym `via`. Łączny budżet to 24 000 bajtów JSON. Dla każdego porównania Genesis bierze większą z dwóch wielkości, rozmiar danych z pełnymi UUID i cytatami przed usunięciem powtórzeń albo rozmiar skróconego zapytania z kontekstem źródła. Pomija przy tym opcjonalne podpowiedzi indeksu. Większe porównanie dostaje własne zadanie. Liczba relacji w dokumencie nie ogranicza już sama w sobie łączenia porównań.

Dostawca AI używa krótkich identyfikatorów lokalnych, np. `#1`. Pierwsze wystąpienie `source.id` w danym zadaniu zawiera dosłowny cytat i dokument oraz dostępne pola `section` i `group`. Kolejne wystąpienia tego samego dowodu wskazują jego identyfikator. Przy odbiorze odpowiedzi Genesis przywraca UUID, sprawdza dowody każdego porównania i odtwarza kolejność wyników. Protokół `--prepare` / `--submit` i opublikowany raport zachowują pełne UUID.

W połączonym zadaniu `comparisons[].premise_indices` wskazują pozycje w `premises` numerowane od 1. Przykład poprawnej odpowiedzi dla dwóch porównań bez nowych wniosków wygląda tak.

```json
{"comparisons":[{"id":1,"answer":{"proposals":[]}},{"id":2,"answer":{"proposals":[]}}]}
```

Każde porównanie wymaga własnego wyniku. Genesis sprawdza cytaty wyłącznie w przypisanym zestawie, przywraca kolejność porównań i usuwa duplikaty przed osobną recenzją. Dla pojedynczego porównania model nadal zwraca obiekt z tablicą `proposals`.

### Ponowne użycie porównań

Genesis odrzuca zestawy bez dwóch różnych obiektów końcowych popartych różnymi dowodami z co najmniej dwóch dokumentów. Istniejąca relacja sama w sobie nie wyklucza innego powiązania między tą samą parą.

W trybie z dostawcą AI Genesis zapisuje w `.genesis/analysis/` sprawdzone wyniki poszczególnych porównań, także puste. Przy zmianie katalogu lub składu grupy odtwarza pasujące wyniki i ponownie sprawdza powiązanie dowodów z obiektami. Tożsamość porównania zależy od danych źródeł, ich adresów i kontekstu, etykiet, relacji, uwag z kontroli, wskazówek indeksu, instrukcji, schematu odpowiedzi i ustawień modelu. Po użyciu modelu zapasowego Genesis zachowuje wyniki w zapisach partii z informacją o modelu.

Identyfikatory proponowanych relacji powstają na nowo dla bieżącego stanu wiedzy. Niezależna recenzja obejmuje całą grupę po usunięciu duplikatów. Zmiana konkurencyjnych propozycji lub kontekstu grupy wymaga ponownego sprawdzenia jej przez recenzenta. Plik raportu powstaje po sprawdzeniu kompletności recenzji i aktualności źródeł.

## Relacje między dokumentami

1. Genesis wyszukuje wspólny artefakt `via` w zatwierdzonych relacjach z różnych dokumentów. Oba pozostałe końce muszą być różnymi artefaktami. Każda strona może być źródłem lub celem relacji. Same wzmianki, dowody archiwalne i wcześniejsze wnioski nie tworzą kandydatów.
2. Dla każdej pary dokumentów Genesis zestawia okna po maksymalnie 12 relacji na stronę. Docelowy limit tekstu cytatów na stronę wynosi 16 000 bajtów. Dłuższy pojedynczy cytat zostaje w całości. Model widzi też bezpośrednie powiązania między kandydatami i ewentualne uwagi z [kontroli krzyżowej](../crosscheck/README.md) po przeliczeniu UUID. Uwagi pozostają wskazówkami do weryfikacji.
3. AI musi podać przesłanki i uzasadnić kierunek wnioskowania. Może zwrócić zero propozycji. Genesis sprawdza UUID dowodów, ich powiązanie z obydwoma końcami przez `via` i obecność co najmniej dwóch dokumentów. Dla danej wersji grafu ta sama skierowana trójka otrzymuje jeden UUID. Porównanie predykatów pomija wielkość liter i nadmiarowe odstępy. Przy powtórzeniu trójki pozostaje pierwsza propozycja w ustalonej kolejności grup.
4. Osobne wywołanie AI dla każdej grupy z propozycjami sprawdza cytaty, tożsamość, możliwe sprzeczności, duplikaty oraz wnioskowanie. Każdy UUID wymaga jednej decyzji z uzasadnieniem. Publikacja następuje dopiero po ukończeniu wszystkich grup i powtórnym sprawdzeniu stanu wiedzy.

| Decyzja | Skutek |
| --- | --- |
| `accept` | Publikacja z etykietą `inferred`. Automatyczna akceptacja wymaga `high`. |
| `reject` | Uzasadnienie odrzucenia pozostaje w historii. |
| `ambiguous` | Raport zachowuje niejednoznaczność do przeglądu. |
| `explicit` | Źródło wyraża relację wprost. Sprawdź ją w ramach ekstrakcji i kontroli źródła. |

## Zapis i korekty

[Relacja v1](../relation/README.md) nadal wskazuje jeden dowód. Oddzielny raport `knowledge/discoveries/<snapshot_sha256>/report.json` przechowuje identyfikator stanu zatwierdzonej wiedzy, ustawienia modelu, liczbę grup i `proposals`. Opcjonalne pole `crosscheck_sha256` występuje tylko przy użyciu raportu kontroli. Wtedy Genesis nadal sprawdza jego skrót. Każdy wpis międzydokumentowy zawiera `id`, `kind=inferred`, `subject → predicate → target`, `via`, `reason`, `confidence`, listę UUID `evidence` oraz `history`. Każdy UUID dowodu prowadzi do `knowledge/evidence/<uuid>.json` z cytatem, dokumentem, rewizją i zakresem bajtów.

`index.md` w tym samym katalogu zawiera również propozycje odrzucone i niejednoznaczne. Korekta dopisuje wpis z `actor=manual`. Obowiązuje ostatnia decyzja. Użyj UUID propozycji z raportu.

```bash
genesis knowledge discover --workspace library --override "$UUID=reject" \
  --reason "Daty nie potwierdzają zależności przyczynowej."
```

Korekta obsługuje `accept`, `reject` i `ambiguous`. Bezpośredniego powiązania ani braku wymaganych dowodów nie można ominąć przez `--override`. Raport, karty i projekcje aktualizują się w jednej transakcji. Powtórzenie komendy na tym samym grafie zwraca istniejący wynik bez modelu. Po zmianie źródła wpływającej na graf poprzedni raport pozostaje w historii.

## Odczyt

- `genesis relations <uuid> --json` zwraca `kind=inferred` i `sources[]` dla wniosków. Relacje bezpośrednie zachowują pojedyncze `source`.
- Karty obu końców i `projections/relationships/` pokazują uzasadnienie oraz wszystkie cytaty. `ask` może wskazać zatwierdzony wniosek [identyfikatorem](../ask/README.md), gdy wszystkie przesłanki mieszczą się w budżecie.
- `status --json` podaje `discovery_groups`, `discovery`, `inferred` i `ambiguous_relations`. Licznik `counts.relations` nadal dotyczy relacji źródłowych. W czasie weryfikacji `progress.tasks[].discovery` pokazuje liczbę propozycji i decyzji według rodzaju.
