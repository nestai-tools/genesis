# Weryfikacja uzupełnień

Etap `knowledge.verify` w [process](../../process.md) działa wyłącznie po jawnie zleconej [kontroli między dokumentami](../crosscheck/README.md), gdy workspace ma włączone indeksy oraz wciąż otwartą propozycję objętą raportem. Weryfikacja omija identyczne wpisy w bloku, nierozpoznane końce relacji, konflikty i niejednoznaczności. Oryginalny raport zachowuje wszystkie uwagi.

Model otrzymuje `stage=crosscheck-review` oraz `items` z numerem uwagi w raporcie (od 1), jej treścią, etykietami, oryginalnym tekstem bloku i przykładami istniejących wpisów. [Odpowiedź](response.schema.json) zawiera dokładnie jeden werdykt dla każdego przekazanego numeru.

```json
{"verdicts":[{"number":7,"decision":"accept","confidence":"high","reason":"Cytat podaje wiek Alicji wprost."}]}
```

`decision` przyjmuje `accept`, `reject` albo `ambiguous`. `confidence` przyjmuje `high`, `medium` albo `low`. Akceptacja wymaga `high`. Genesis ponownie weryfikuje cytaty i referencje przy tworzeniu nowej propozycji.

Przy uzupełnieniu zapis `knowledge/superseded/<poprzednia>.json` zawiera `previous`, `next`, `patch.include` oraz `verification` z identyfikatorem raportu, propozycji, ustawieniami modelu i decyzjami. Gdy nie ma uzupełnień, audyt trafia do `knowledge/crosschecks/<raport>/verified/<propozycja>.json`. Ostateczne zatwierdzenie podlega zwykłemu [przeglądowi tożsamości](../review/README.md).
