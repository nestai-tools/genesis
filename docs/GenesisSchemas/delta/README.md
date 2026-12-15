# Knowledge Delta

[Format zapisu](schema.json) · [Odpowiedź modelu](response.schema.json) · [Przykład](../example/delta.json)

`genesis.delta/v1` grupuje `artifacts`, `mentions`, `evidence`, `assertions` oraz `relations`. Każda z tablic może być pusta. `run` opisuje przebieg, `structure_sha256` wskazuje dokładny plik struktury, a `status` ma wartość `proposed`.

W trybie sekwencyjnym agent otrzymuje tekst, kontekst sekcji i do 40 kandydatów tożsamości. W trybie równoległym koordynator otrzymuje plan wszystkich części i listę zatwierdzonych artefaktów. Może używać UUID oraz lokalnych kluczy deklarowanych przy pierwszej wzmiance. Genesis weryfikuje odwołania, wylicza adresy cytatów i scala identyczne dowody. Brak rozpoznanej encji wśród kandydatów nie przesądza o jej nieistnieniu.

Plik `knowledge/changes/<sha256>.json` powstaje po sprawdzeniu wszystkich partii. Przed przyjęciem propozycji trzeba sprawdzić tożsamości, adekwatność dowodów, sprzeczności i aktualność źródła. `knowledge review` zwraca kolizje nazw. `knowledge revise` zachowuje poprzednią propozycję i zapisuje korekty w kolejnej. `knowledge accept` stosuje decyzje recenzenta do tożsamości i odwołań. [Instrukcja oraz ścieżki zapisów](../../knowledge.md).
