# Reconcile · genesis.reconcile/v1

[Raport](schema.json) · [Odpowiedź modelu](response.schema.json) · [Skill](../../../skills/genesis-reconcile/SKILL.md)

[Pełne porównanie na żądanie](../../process.md#opcjonalny-reconcile) można uruchomić osobno lub w ramach `process --reconcile`. Zwykły `process` pomija ten etap. Przed uruchomieniem sprawdź koszt przez `genesis plan --workspace demo2 --reconcile`.

```bash
genesis knowledge reconcile --workspace demo2 --workers 8
genesis knowledge reconcile --workspace demo2 --json
genesis knowledge reconcile --workspace demo2 --override "$case_id=compatible" --reason "1782 oznacza rocznik, a 1785 rok publikacji."
```

Genesis porównuje aktualne twierdzenia, relacje wychodzące i przyjęte [zdarzenia](../temporal/README.md) o tym samym podmiocie w różnych dokumentach. Wspólny UUID wynika z przeglądu tożsamości. Same wzmianki i relacje `inferred` są pomijane. Porównanie kolejnych rewizji jednego dokumentu obsługuje [Knowledge delta](../knowledge-delta/README.md).

Dla każdej pary dokumentów i wspólnego podmiotu Genesis tworzy grupy po maksymalnie 12 rekordów z każdej strony. Różnice słownictwa predykatów nie wykluczają porównania. Model dostaje treść, rodzaj i cytaty z obu dokumentów. Dla każdego lewego rekordu zwraca dokładnie jedną ocenę w `assessments`. Każdy porównywalny prawy rekord może wystąpić w danej ocenie raz. Pusta lista `matches` oznacza brak dopasowań. Licznik porównań w raporcie obejmuje zapisane pary.

| Decyzja | Znaczenie |
| --- | --- |
| `equivalent` | Źródła mówią to samo |
| `compatible` | Różne informacje o tej samej kwestii mogą być prawdziwe jednocześnie |
| `changed` | Źródła dokumentują zmianę w czasie albo różne okresy obowiązywania |
| `conflict` | Stwierdzenia dotyczące tego samego zakresu i czasu wzajemnie się wykluczają. Werdykt AI wymaga wysokiej pewności |
| `ambiguous` | Kontekst pozostawia kilka możliwych interpretacji |
| `unrelated` | Ręczne wycofanie błędnego zestawienia |

## Kiedy zachodzi konflikt

Przed oznaczeniem `conflict` trzeba wskazać dwa twierdzenia, które nie mogą być jednocześnie prawdziwe. Sprawdź podmiot, cechę, znaczenie słów, czas i autora każdej wypowiedzi. Wczorajszy zakup rzeczy jest możliwy niezależnie od jej wieku. Dwa źródła mogą też wiernie przytoczyć przeciwstawne oceny różnych osób. Wtedy właściwe jest `compatible` z opisem różnicy zdań. Jeśli kontekst nie pozwala ustalić, czyje stanowisko przytoczono lub co oznacza dana cecha, wybierz `ambiguous`. Jeśli kwestie są odrębne, pomiń parę.

[Skill](../../../skills/genesis-reconcile/SKILL.md) przekazuje te zasady modelowi. Walidator sprawdza strukturę, identyfikatory, obecność uzasadnienia i wysoką pewność dla konfliktu. Trafność interpretacji zależy od oceny cytatów.

## Kontrola wyniku

Każdy wpis `cases` przechowuje UUID porównania, podmiotu i obu rekordów, pewność oraz historię decyzji. `knowledge/reconcile/<snapshot_sha256>/index.md` zawiera oba cytaty i odsyłacze do źródeł, a obok znajduje się `report.json`. Wynik CLI `--json` udostępnia też słownik `facts`. W `projections/reconcile/index.md` widać aktualne decyzje z pominięciem `unrelated`. [Ask](../../ask.md) może cytować obie strony wraz z oznaczeniem decyzji.

Korekta `--override` używa UUID porównania i wymaga `--reason`. Zachowuje obie wersje źródłowe i wcześniejsze decyzje. Genesis wybiera raport według stanu zatwierdzonej wiedzy i zbioru przyjętych zdarzeń. Gdy stan się zmieni, `process --reconcile` ponownie sprawdza potrzebę porównań. Przy braku par komenda samodzielna zwraca `no_candidates`. Zadania dla zewnętrznego agenta obsługują `--prepare` oraz `--submit odpowiedz.json --ticket TOKEN`.
