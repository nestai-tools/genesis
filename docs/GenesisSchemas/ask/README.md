# Ask

[Przebieg i CLI](../../ask.md) · [Schemat planu](../ask-plan/response.schema.json) · [Schemat odpowiedzi](response.schema.json)

Kontrakty dotyczą wymiany z modelem. Wynik wyszukiwania nie zmienia zatwierdzonych artefaktów.

## Plan

```json
{"queries":["Termin przeglądu","Harmonogram konserwacji"]}
```

Genesis wymaga od 1 do 16 niepustych, różnych haseł o długości do 512 bajtów każde. Przy wykrywaniu duplikatów pomija różnice wielkości liter i odstępów.

W danych wejściowych `ask-plan` opcjonalne `source_languages` zawiera rozpoznane języki źródeł, np. `["en","pl"]`. Planista umieszcza proponowane wyrażenia w językach dokumentów bezpośrednio w `queries`.

Po przyjęciu planu Genesis może dodatkowo zwrócić w wyniku `ask` pole `source_terms`. Na każdy workspace przypadają najwyżej cztery nazwy potwierdzone cytatami i dwa trzysłowne wyrażenia znalezione w różnych blokach. To podpowiedzi do wyszukiwania. Przy składaniu odpowiedzi powtórz dokładnie pierwotne `queries`. [Przykład pytania w innym języku](../../ask.md#pytanie-po-polsku-dokument-po-angielsku)

## Odpowiedź modelu

Przykład zakłada dwa bloki zawierające przytoczone słowa.

```json
{
  "status": "answered",
  "claims": [{
    "text": "Oba dokumenty zalecają coroczny przegląd.",
    "citations": [
      {"source": 1, "quote": "Przegląd raz w roku"},
      {"source": 2, "quote": "Coroczny przegląd urządzenia"}
    ]
  }]
}
```

`source` odpowiada numerowi `number` w zestawie przekazanym modelowi. Dla `answered` i `partial` każde stwierdzenie wymaga co najmniej jednego cytatu. Dla `insufficient` lista `claims` musi być pusta. Cytat musi być unikalnym, dosłownym podciągiem tekstu bloku, z zachowaniem odstępów i interpunkcji.

## Zatwierdzone wnioski

Jeśli zadanie zawiera wyłącznie wskazówki typu `inferred`, obowiązuje [rozszerzony schemat](../ask-inferred/response.schema.json). Model zwraca dodatkową tablicę `inference_ids` z wybranymi UUID. Tablica może być pusta. Każdy identyfikator musi występować w zadaniu i może zostać wybrany raz. Genesis sam wstawia treść wniosku i komplet cytatów. Odpowiedź może opierać się wyłącznie na wniosku. Przy `insufficient` obie tablice muszą być puste.

W odpowiedzi dla użytkownika taki wpis w `claims` ma `kind=inferred` oraz `inference_id`. Markdown zawiera oznaczenie `[inferred]`. [Decyzje i ograniczenia wnioskowania](../discovery/README.md) są widoczne w raporcie.

## Chronologia i porównania

Gdy zadanie zawiera `reviewed`, [schemat odpowiedzi](../ask-reviewed/response.schema.json) wymaga obu list `review_ids` i `inference_ids`. Pierwsza wybiera zdarzenia, powiązania czasowe lub pary z Reconcile, druga służy wyłącznie do wskazywania wniosków Relation Discovery. Nieużywane listy są puste. Przy `insufficient` wszystkie trzy listy, łącznie z `claims`, muszą być puste.

Genesis wstawia treść, `review_id`, `kind` i cytaty z raportu. Dla pary źródeł zachowuje oba dowody. UUID spoza udostępnionego zestawu, powtórzenie lub wpis w niewłaściwej liście powodują odrzucenie odpowiedzi.

## Wynik Genesis

Pole `answer` zawiera odpowiedź z odnośnikami w Markdown. Każde `claims[].sources` wskazuje numery z końcowej listy `sources`. Genesis numeruje cytaty od 1 w kolejności użycia. Jeden blok może zawierać kilka różnych cytatów. Każdy cytat otrzymuje `document_id`, `revision`, `source_sha256`, `section`, `path`, `block`, `fragment`, `start_byte`, `end_byte` oraz `quote`. Zakres bajtów UTF-8 w obrębie fragmentu jest lewostronnie domknięty. Pole `snapshot_sha256` identyfikuje stan wiedzy.

Walidacja sprawdza dosłowność i adres cytatu. Ocena, czy cytat uzasadnia wniosek, należy do modelu i czytelnika.
