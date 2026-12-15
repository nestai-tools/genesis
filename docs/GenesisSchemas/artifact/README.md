# Artifact

[Format `genesis.artifact/v1`](schema.json) · [Przykład w delcie](../example/delta.json)

Artefakt oznacza obiekt domenowy, np. postać, miejsce, wymaganie lub urządzenie. `type` pozwala używać własnych typów. `label` jest nazwą do wyświetlenia, `aliases` zawiera warianty nazwy, a `description` pomaga odróżnić podobne obiekty.

Nowa propozycja wymaga co najmniej jednej wzmianki. ID powstaje jako UUID v5 powiązany z zadaniem, odpowiedzią i pozycją. Powtórzenie zapisanego przebiegu zachowuje identyfikator. Przy kolejnych analizach można jawnie wskazać znany UUID z `knowledge/artifacts/<uuid>.json` lub wcześniejszej partii. Podobieństwo nazwy samo nie powoduje scalenia.

[Wróć do standardu](../README.md)
