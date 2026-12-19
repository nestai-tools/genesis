# Structural Discovery

Ten etap odpowiada na pytanie „do czego należy ta karta?”. Wykorzystuje [reguły hierarchii profilu](../profile/README.md#hierarchia), układ sekcji Markdown i cytaty z aktywnego wydania. W profilu `grants` pole może należeć do grupy, sekcji, formularza lub załącznika. Własny profil może np. połączyć procedurę z rozdziałem podręcznika.

## Uruchomienie

```sh
genesis knowledge discover --workspace innostart-2 --plan --json
genesis knowledge structural-discovery --workspace innostart-2 --plan --json
genesis knowledge structural-discovery --workspace innostart-2 --workers 4
genesis status --workspace innostart-2 --watch
```

Pierwszy plan pokazuje ogólny bilans hierarchii i braki. Drugi podaje liczbę kart, dokumentów, grup i szacunkową liczbę tokenów danych wejściowych pierwszego przebiegu. Każda grupa wymaga jeszcze recenzji. Oba plany działają lokalnie. Trzecie polecenie wysyła partie do skonfigurowanego dostawcy AI. Podgląd można uruchomić w drugim terminalu.

Pełny `genesis process` sam dodaje ten krok po [Relation Discovery](../discovery/README.md), gdy pozostały karty bez rodzica. Plan jest przeliczany po publikacji relacji. Profil bez reguł hierarchii nie tworzy zadań. Ręczne odrzucenie lub oznaczenie niepewności w starszym raporcie hierarchii z Relation Discovery wyłącza kartę z automatycznej analizy.

## Dane i decyzje

1. Genesis wybiera aktywną wzmiankę albo twierdzenie dla karty. Grupuje do ośmiu kart z jednej sekcji. Każda partia zawiera uporządkowany spis wszystkich sekcji tego dokumentu, numery bloków oraz początki sekcji. Model otrzymuje tekst lokalnych bloków, a w dużej sekcji okno wokół analizowanych kart. Do każdej karty dołączane są dostępne kandydatury rodziców z cytatami z tego samego wydania.
2. [Skill](../../../skills/genesis-structural-discovery/SKILL.md) oddaje jedną [propozycję](response.schema.json) na kartę. Pole `subject` wskazuje kartę. `parent` wskazuje istniejącego rodzica, a `containers` opisuje brakujące poziomy od najbardziej zewnętrznego do najbliższego karcie. Każdy nowy poziom wymaga typu, etykiety, numeru bloku i unikalnego dosłownego cytatu zawierającego etykietę. Etykieta wygenerowana w spisie sekcji sama nie wystarcza.
3. Brak `parent` i niepusta lista poziomów oznaczają propozycję utworzenia całej ścieżki, łącznie z korzeniem. Pusty ciąg w `parent` i pusta lista oznaczają brak rozstrzygnięcia. Genesis nie publikuje wtedy połączenia.
4. Osobne wywołanie recenzenta ocenia każdą ścieżkę i zwraca [werdykt z uzasadnieniem](../temporal-review/response.schema.json). Automatyczna akceptacja wymaga wysokiej pewności. Genesis sprawdza jeszcze zgodność typów, kolejność bloków, cytaty, powtórzenia, wielu rodziców i cykle między partiami. Konflikty trafiają do raportu jako `ambiguous`.
5. [Globalna recenzja](../structural-global-review/README.md) porównuje całą hierarchię z wielu dokumentów, w tym zaakceptowane wcześniej powiązania. Model może sprawdzić [oryginalne strony](../structure/README.md#oryginalne-strony-i-układ). Osobne wywołanie weryfikuje proponowane zmiany.
6. Genesis publikuje [raport](schema.json) i widoki Markdown w jednej transakcji Git. Nowe karty powstają w `knowledge/structural-discovery/<sha256>/`. Wspólna sekcja ma jedno UUID w obrębie tego samego dokumentu, wydania, bloku, typu i znormalizowanej etykiety. Źródłowe karty zachowują własne UUID. Powiązania mają typ `inferred` i wskazują raport w `structural_index`. Polecenie CLI odświeża włączone indeksy oraz projekcje automatyczne.

## Kontrola i korekta

Otwórz `index.md` ze ścieżki zwróconej przez polecenie. Przy każdej decyzji znajdziesz ścieżkę, cytaty i historię ocen. W `report.json` identyfikatorem lokalnej decyzji jest `findings[].id`, a globalnej korekty `global_review.changes[].id`. Przykład wycofania powiązania wykorzystuje zmienną powłoki z tym UUID.

```sh
genesis knowledge structural-discovery --workspace innostart-2 --override "$ID=reject" --reason "Pole należy do odrębnego oświadczenia"
```

Dostępne decyzje to `accept`, `reject` i `ambiguous`. Można skorygować ocenę istniejącej ścieżki. Akceptacja pustej ścieżki jest zablokowana. Sekcja pozostaje widoczna, dopóki korzysta z niej choć jedna przyjęta ścieżka. Kolejne uruchomienie z tym samym stanem wiedzy, raportem relacji i profilem korzysta z zapisanego wyniku. Zmiana podstawy unieważnia bieżący wynik. Dawny raport pozostaje dostępny w historii.

W SDK odczytaj `entities`, `cards` i `relations` lub użyj selektora `structural_discovery` do audytu wszystkich decyzji. W trybie agentowym dostępne są akcja `knowledge.structural-discovery`, `--prepare` oraz `--submit FILE --ticket TOKEN`. [Przykład z INNOSTART](../../grantoza.md#kontrola-przynależności-pól) pokazuje dwa pola o tej samej nazwie.
