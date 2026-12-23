# Relation

[Format `genesis.relation/v1`](schema.json) · [Przykład w delcie](../example/delta.json)

Relacja opisuje skierowane powiązanie. `subject` i `target` są UUID artefaktów, `predicate` określa rodzaj powiązania, a `evidence` wskazuje UUID dowodu.

Kierunek ma znaczenie. „Marta spotkała Jana” prowadzi od Marty do Jana. Silnik nie dopisuje automatycznie relacji odwrotnej. Pole `predicate` jest otwarte dla słownika danej domeny.

[Wróć do standardu](../README.md)
