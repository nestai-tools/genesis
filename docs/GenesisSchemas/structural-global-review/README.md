# Globalna recenzja hierarchii

Końcowa część [Structural Discovery](../structural-discovery/README.md) porównuje wynik wszystkich lokalnych partii. We wzorze wniosku ta sama sekcja może być raz grupą, a przy innym polu sekcją formularza. Recenzent widzi oba wystąpienia i ich rodziców. W razie wątpliwości może obejrzeć [oryginalne strony PDF](../structure/README.md#oryginalne-strony-i-układ).

## Uruchomienie

```sh
genesis knowledge structural-discovery --workspace innostart-2 --plan --json
genesis knowledge structural-discovery --workspace innostart-2 --provider codex --workers 4
genesis status --workspace innostart-2 --watch
```

Plan działa lokalnie. Gdy starszy raport zawiera decyzje lokalne, `groups=0` i `global=1` oznaczają, że Genesis przeprowadzi tylko wspólną recenzję. `items` liczy elementy hierarchii, `subjects` wcześniejsze decyzje, a `pages` dostępne strony. Po zapisaniu recenzji ponowne wykonanie korzysta z raportu, dopóki obowiązuje jego migawka. Zmiana podstawy wiedzy, raportu relacji lub aktywnego schematu może wymagać nowej analizy.

Przy nowym przebiegu pierwsze partie mogą działać równolegle. Globalna ocena obejmuje jeden wspólny kontekst. Drugi krok zależy od wyniku pierwszego. W `watch` zobaczysz liczbę elementów, proponowanych zmian i przekazanych obrazów stron. Ta ostatnia liczba może uwzględniać tę samą stronę przy kolejnej weryfikacji.

Oba zadania u dostawcy AI zachowują pełną listę elementów, również chronione przypisania, oraz te same dostępne strony PDF. Przy ponad ośmiu elementach Genesis zapisuje nazwy kolumn raz w `item_columns`, a każdy wiersz `items` zawiera wartości w tej kolejności. Krótkie identyfikatory działają w obrębie jednego zadania. Genesis przywraca UUID przed sprawdzeniem i zapisem zmian.

## Zakres zmian

1. W `structural-global-review` model widzi reguły profilu, identyfikatory, etykiety, przypisania, źródła i wybrane cytaty. Może poprosić o obrazy dostępnych stron. W [odpowiedzi](response.schema.json) zwraca podsumowanie i listę zmian. Pusta lista kończy analizę.
2. Genesis sprawdza każdą propozycję i nadaje jej stabilny identyfikator. Zmiany mogą dotyczyć ścieżek z lokalnych decyzji `accept` lub `ambiguous`. Bezpośrednie fakty katalogu, odrzucenia i ręczne decyzje są chronione.
3. Osobne wywołanie `structural-global-verify` ocenia zmiany w kontekście wyjściowej hierarchii. Dla każdej zwraca [werdykt](../temporal-review/response.schema.json). Automatyczne przyjęcie wymaga `high` oraz `accept`. Genesis sprawdza cytaty, typy, wydanie, kolejność bloków, konflikty i cykle przed publikacją.
4. Raport i widoki Markdown trafiają do wspólnej transakcji Git. Poprzednie ścieżki pozostają w `findings`. Wyniki obu globalnych wywołań są w `global_review` w [raporcie](../structural-discovery/schema.json). Zatwierdzone powiązania trafiają do widoków i włączonych indeksów jako `inferred`.

| Operacja | Znaczenie |
| --- | --- |
| `merge` | Jeden zduplikowany kontener z `subjects` zostaje scalony z `target`. Oba muszą mieć tę samą etykietę po normalizacji, blok, dokument i wydanie. Zachowujemy pełniejszą zgodną ścieżkę nadrzędną i podgrupy. |
| `reparent` | Przypisuje wskazane karty do istniejącego rodzica albo kontenera w tym samym dokumencie. Może uzupełnić brakujące poziomy na podstawie cytatów. |
| `retype` | Zmienia typ poziomu przy zachowaniu położenia nagłówka i długości ścieżki. |
| `split` | Wydziela część rodzeństwa do odrębnej grupy popartej źródłem. |
| `link` | Łączy dwa różne korzenie tego samego typu przez `corresponds_to`. Każdy zachowuje własną hierarchię i dowód. |

## Kontrola i cofnięcie

W `knowledge/structural-discovery/<sha256>/index.md` sprawdź uzasadnienia i cytaty. Liczba zaakceptowanych korekt różni się od liczby przypisanych kart, ponieważ jedna korekta może zmieniać wiele ścieżek. W [przykładzie INNOSTART](../../grantoza.md#kontrola-przynależności-pól) jedna decyzja dotyczy dwóch kolumn tabeli.

Aby wycofać korektę, użyj UUID z `global_review.changes[].id`. Przykład w powłoce Bash zakłada, że zmienna `ID` zawiera ten identyfikator.

```sh
genesis knowledge structural-discovery --workspace innostart-2 --override "$ID=reject" --reason "Przywrócenie pierwotnego przypisania po kontroli źródła"
```

Przed ręczną zmianą decyzji lokalnej objętej aktywną korektą wycofaj tę korektę. Możesz przekazać kilka opcji `--override` w jednej komendzie. Historia zachowuje autora, werdykt, datę i uzasadnienie. Pełny przebieg można odtworzyć z Git przez `genesis project validate`.
