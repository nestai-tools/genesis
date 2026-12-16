# Słownik cytatów w partii wiedzy

[Model odpowiedzi](response.schema.json) dotyczy niezależnych partii dostawcy w `genesis process`. Pole `evidence` na poziomie odpowiedzi zawiera pary `block` i `quote`. Wzmianka, twierdzenie lub relacja wskazuje cytat przez pozycję w tablicy, liczoną od zera. Każda odpowiedź ma własny słownik.

```json
{
  "evidence": [{"block": 7, "quote": "Alicja spotkała Kota."}],
  "artifacts": [
    {"key": "a", "type": "Person", "label": "Alicja", "aliases": [], "description": "Bohaterka."}
  ],
  "mentions": [{"artifact": "a", "name": "Alicja", "evidence": 0}],
  "assertions": [{"subject": "a", "predicate": "spotkała", "value": "Kota", "evidence": 0}],
  "relations": []
}
```

Genesis rozwija indeksy i sprawdza [zwykłą odpowiedź](../delta/response.schema.json). Numer bloku jest adresem w dokumencie, liczonym od 1. Cytat musi wystąpić dokładnie raz w przydzielonym bloku, a nazwa wzmianki musi być dosłowną częścią cytatu. Publikowana [propozycja v1](../delta/README.md) używa UUID dowodów i dokładnych adresów źródłowych.

Przy podziale tabeli pole wejściowe `table_part` opisuje zakres `first_row`–`last_row` (od 1, włącznie), liczbę wierszy `total_rows` i kontekst `header`. Model cytuje wyłącznie tekst przekazany w `blocks`. Cytat musi być unikalny w całym oryginalnym bloku i mieścić się w bajtach przypisanych do tej części. Powtórzenie nagłówka w kontekście nie uprawnia do cytowania go w kolejnych częściach.

Jedna partia na mapie może po podziale odpowiadać kilku wpisom w `run.batches`. Początek listy może pochodzić z odtworzonego przebiegu sekwencyjnego. Podział i wyniki walidacji pozostają w lokalnej pamięci podręcznej.
