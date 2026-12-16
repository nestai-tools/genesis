# Knowledge delta

[Raport `genesis.knowledge-delta/v1`](schema.json) opisuje różnice między zatwierdzonymi wydaniami dokumentu. [Propozycja `genesis.delta/v1`](../delta/README.md) jest wynikiem wcześniejszego etapu analizy. [Obsługa w CLI](../../process.md) opisuje wybór wydań.

`document_id`, `from`, `to` oraz skróty źródeł identyfikują dwa zatwierdzone wydania tego samego dokumentu. Jeśli brakuje wcześniejszego zatwierdzenia, `process` pomija ten krok, a samodzielna komenda zwraca `no_previous_revision` bez zapisu raportu. `snapshot_sha256` obejmuje wybraną parę wydań z ich twierdzeniami, relacjami i dowodami. `model` opisuje konfigurację dla zadań AI, `batches` liczy zadania. SHA-256 bajtów raportu wyznacza katalog w `knowledge/deltas/`.

`counts` podsumowuje `operations`. Każda strona porównania zawiera identyfikator rekordu, podmiot, predykat, wartość lub cel oraz listę [dowodów](../evidence/README.md). Identyczne fakty zachowują wszystkie dowody. UUID pochodzą z katalogu po zastosowaniu decyzji o tożsamości.

| Operacja | Znaczenie |
| --- | --- |
| `AssertionAdded`, `RelationCreated` | Nowe twierdzenie lub relacja |
| `AssertionChanged` | Jedno twierdzenie zastąpiło inne |
| `AssertionInvalidated`, `RelationRemoved` | W analizowanym zakresie zabrakło potwierdzenia. Historia pozostaje dostępna |
| `Reworded` | Zmieniło się sformułowanie przy zachowanym znaczeniu |
| `ReviewRequired` | Wynik niejednoznaczny lub kilka możliwych przypisań. Uzasadnienie jest w `reason` |

Dla tego samego podmiotu i rodzaju faktu AI porównuje usunięte i dodane fakty w partiach po maksymalnie osiem pozycji na stronę. [Odpowiedź](response.schema.json) wymaga oceny każdego lewego ID tylko raz. `equivalent` oznacza równoważność, `changed` zastąpienie twierdzenia, a `uncertain` niepewność. Brak dopasowania oznacza pustą tablicę `matches`. Genesis sprawdza ID, zgodność operacji i kompletność. Raport nie modyfikuje katalogu ani decyzji.

Historyczne raporty v1 pozostają czytelne. Mogą zawierać `from=0`, `other_support`, `EvidenceAdded`, `EvidenceRemoved` oraz `ConflictDetected`. Nowe raporty pomijają dane innych źródeł. Porównanie różnych dokumentów można jawnie uruchomić przez [Reconcile](../reconcile/README.md).
