# Ask

[Przebieg i CLI](../../ask.md) · [Schemat planu](../ask-plan/response.schema.json) · [Schemat odpowiedzi](response.schema.json)

Oba kontrakty dotyczą wymiany z modelem. Wynik wyszukiwania nie zmienia zatwierdzonych artefaktów.

## Plan

```json
{"queries":["Wierszyk o krokodylu","Piosenka „Krokodyl”"]}
```

Genesis wymaga od 1 do 16 niepustych, różnych haseł o długości do 512 bajtów każde. Przy wykrywaniu duplikatów pomija różnice wielkości liter i odstępów.

## Odpowiedź modelu

Przykład zakłada dwa bloki zawierające przytoczone słowa.

```json
{
  "status": "answered",
  "claims": [{
    "text": "Wersja śpiewnikowa zmienia spread na spreads.",
    "citations": [
      {"source": 1, "quote": "How neatly spread his claws"},
      {"source": 2, "quote": "How neatly spreads his claws"}
    ]
  }]
}
```

`source` odpowiada numerowi `number` w zestawie przekazanym modelowi. Dla `answered` i `partial` każde stwierdzenie wymaga co najmniej jednego cytatu. Dla `insufficient` lista `claims` musi być pusta. Cytat musi być unikalnym, dosłownym podciągiem tekstu bloku, z zachowaniem odstępów i interpunkcji.

## Wynik Genesis

Pole `answer` zawiera odpowiedź z odnośnikami w Markdown. Każde `claims[].sources` wskazuje numery z końcowej listy `sources`. Genesis numeruje cytaty od 1 w kolejności użycia. Jeden blok może zawierać kilka różnych cytatów. Każdy cytat otrzymuje `document_id`, `revision`, `source_sha256`, `section`, `path`, `block`, `fragment`, `start_byte`, `end_byte` oraz `quote`. Zakres bajtów UTF-8 w obrębie fragmentu jest lewostronnie domknięty. Pole `snapshot_sha256` identyfikuje stan wiedzy.

Walidacja sprawdza dosłowność i adres cytatu. Ocena, czy cytat uzasadnia wniosek, należy do modelu i czytelnika.
