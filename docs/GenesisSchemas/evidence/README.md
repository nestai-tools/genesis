# Evidence

[Format `genesis.evidence/v1`](schema.json) · [Przykład w delcie](../example/delta.json)

Dowód przechowuje `document_id`, `revision`, `source_sha256`, numer `fragment`, zakres `[start_byte, end_byte)` oraz dokładny `quote`. Do weryfikacji użyj bajtów UTF-8 tekstu `extraction.fragments[fragment-1].text` po zdekodowaniu JSON.

Przy zapisie nowej propozycji wiedzy Genesis odczytuje z układu dokumentu opcjonalne `section` (tytuł sekcji) i `group` (ścieżka grup nadrzędnych, np. „Wnioskodawca › Siedziba”). Jeśli przypisanie do grupy jest niejednoznaczne, pole `group` pozostaje pominięte. Podczas przeglądu Genesis sprawdza te dane względem struktury dokumentu. Starsze dowody bez obu pól zachowują ważność.

Agent podaje numer bloku i cytat. Silnik wymaga dokładnie jednego dopasowania w tym bloku i sam wyznacza zakres we fragmencie. Jeśli fraza się powtarza, potrzebny jest dłuższy cytat. Sprawdzenie cytatu potwierdza jego lokalizację, a recenzent ocenia, czy tekst uzasadnia wniosek.

[Wróć do standardu](../README.md)
