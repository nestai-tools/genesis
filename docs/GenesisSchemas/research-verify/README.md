# Research verification

Etap `research-verify` [agenta badawczego](../../research.md) otrzymuje wybrane bloki, ewentualne zatwierdzone wnioski oraz ponumerowane propozycje twierdzeń ze sprawdzonymi cytatami. [Schemat odpowiedzi](response.schema.json) przewiduje wyłącznie decyzje recenzenta.

```json
{"complete":false,"verdicts":[{"claim":1,"decision":"supported"},{"claim":2,"decision":"uncertain"}]}
```

Każdy numer twierdzenia od 1 wymaga dokładnie jednej decyzji. `supported` oznacza, że cytaty uzasadniają pełną treść. `unsupported` oznacza brak podstaw, a `uncertain` pozostawia wątpliwość. Tylko pierwsza decyzja zachowuje twierdzenie. Recenzent określa też przez `complete`, czy pozostałe twierdzenia pokrywają pytanie.

Brak zaakceptowanych twierdzeń oznacza `insufficient`. Odrzucenie części lub niepełne pokrycie daje `partial`. Genesis sam buduje końcowe odnośniki. Zmiana wersji wiedzy podczas badania lub niezgodność cytowanych bloków Markdown z ekstrakcją przerywa operację.
