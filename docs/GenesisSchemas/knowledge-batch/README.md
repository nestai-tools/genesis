# Słownik cytatów w partii wiedzy

[Model odpowiedzi](response.schema.json) dotyczy niezależnych partii dostawcy w `genesis process`. Pole `evidence` na poziomie odpowiedzi zawiera pary `block` i `quote`. Wzmianka, twierdzenie lub relacja wskazuje cytat przez pozycję w tablicy, liczoną od zera. Każda odpowiedź ma własny słownik.

```json
{
  "evidence": [{"block": 7, "quote": "Marta spotkała Jana."}],
  "artifacts": [
    {"key": "a", "type": "Person", "label": "Marta", "aliases": [], "description": "Uczestniczka spotkania."}
  ],
  "mentions": [{"artifact": "a", "name": "Marta", "evidence": 0}],
  "assertions": [{"subject": "a", "predicate": "spotkała", "value": "Jana", "evidence": 0}],
  "relations": []
}
```

Genesis rozwija indeksy i sprawdza [zwykłą odpowiedź](../delta/response.schema.json). Numer bloku jest adresem w dokumencie, liczonym od 1. Cytat musi wystąpić dokładnie raz w przydzielonym bloku, a nazwa wzmianki musi być dosłowną częścią cytatu. Publikowana [propozycja v1](../delta/README.md) używa UUID dowodów i dokładnych adresów źródłowych.

Przy podziale tabeli pole wejściowe `table_part` opisuje zakres `first_row`–`last_row` (od 1, włącznie), liczbę wierszy `total_rows` i kontekst `header`. Model cytuje wyłącznie tekst przekazany w `blocks`. Cytat musi być unikalny w całym oryginalnym bloku i mieścić się w bajtach przypisanych do tej części. Powtórzenie nagłówka w kontekście nie uprawnia do cytowania go w kolejnych częściach.

Jedna partia na mapie może po podziale odpowiadać kilku wpisom w `run.batches`. Początek listy może pochodzić z odtworzonego przebiegu sekwencyjnego. Podział i wyniki walidacji pozostają w lokalnej pamięci podręcznej.

## Potwierdzanie wartości

Genesis rozpoznaje w tekście daty kalendarzowe w formacie `RRRR-MM-DD` lub `D.M.RRRR`, procenty, wybrane kwoty i limity. Pole `values` grupuje je według numeru bloku w kolejności tekstu. Dla bloku 7 z tekstem „Min. 500 do maks. 1000 znaków” wejście zawiera `"values":{"7":["500","1000"]}`.

Model może potwierdzić drugą wartość jako `{"s":"a","p":"maximum_characters","i":1,"e":0}` w tablicy `assertions`. Pole `s` wskazuje obiekt, `p` nazwę pola, `e` cytat w tablicy `evidence`, a `i` wartość w bloku wskazanym przez cytat. Oba indeksy zaczynają się od zera. Cytat musi obejmować rozpoznane wyrażenie. Samo wykrycie liczby nie tworzy twierdzenia. Nadal można przekazać pełne twierdzenie i dodatkowe fakty, np. warunki zastosowania limitu.

Wpis `{"block":7,"quote":"@full"}` pozwala zacytować cały krótki blok. Genesis pobiera tekst z przydzielonego zakresu i pomija białe znaki na brzegach. Limit wynosi 600 bajtów UTF-8. Gdy tekst źródłowy zawiera sam ciąg `@full`, jest on traktowany dosłownie. W zapisie końcowym pozostają pełne cytaty i zwykłe wartości.
