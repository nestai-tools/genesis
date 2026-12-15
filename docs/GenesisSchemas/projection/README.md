# Enhanced Document Projection

## Projekcje wiedzy w workspace

`genesis project knowledge` tworzy `projections/index.md` oraz `projections/manifest.json` w formacie `genesis.projections/v1`. Dane pochodzą z zatwierdzonych artefaktów, dowodów, decyzji i struktury dokumentów mających aktualne cytaty. Dla każdej strony w `resources` kluczem jest względna ścieżka Markdown. [Przykłady użycia i rozszerzenia](../../navigation.md).

| Pole | Znaczenie |
| --- | --- |
| `snapshot_sha256` | Skrót danych wejściowych, możliwy do porównania z wynikami poleceń odczytu |
| `measurement`, `estimator` | Pomiar szacunkowy `estimated`, metoda `unicode-runes-div-4/v1` |
| `version`, `input_sha256` | Wersja transformacji oraz skrót wejścia obejmujący zależności i metodę liczenia |
| `depends_on` | Strony potrzebne do budowy bieżącej strony. Silnik wykrywa cykle i brakujące zależności |
| `sha256` | Skrót dokładnych bajtów wynikowego pliku |
| `self_tokens`, `total_tokens` | Szacunkowy koszt własny oraz suma z unikalnymi zależnościami przechodnimi. Zwykłe linki Markdown pozostają poza tą sumą |

Katalogi `entities/`, `relationships/`, `timeline/`, `topics/` i `context/` mają własne indeksy. Widoki kontekstu łączą skrót artefaktu i decyzje z kosztami rozwinięcia relacji i kolejności wystąpień. Własne pliki można trzymać obok stron generowanych. Genesis sprawdza poprzedni manifest i zachowuje lokalne edycje, zatrzymując publikację przy konflikcie.

## Widok pojedynczego dokumentu

`genesis project markdown <id>` odtwarza widok z bieżącej rewizji i sprawdzonej [struktury](../structure/README.md). Działa lokalnie, również przy niedostępnym modelu.

Otwórz `documents/<id>/index.md` w katalogu workspace. Pole `index` w wyniku akcji zawiera tę samą ścieżkę. Podczas analizy Genesis zapisuje strukturę i widok w jednej operacji. Po aktualizacji starszego projektu uruchom `genesis project markdown <id>`, aby utworzyć widoczny katalog na podstawie zapisanej struktury.

| Plik | Zawartość |
| --- | --- |
| `index.md` | Tytuły, opisy, tematy, zakresy, koszt odczytu i linki do sekcji, pełnego tekstu, `structure.json`, manifestu oraz raportu |
| `sections/0001.md` | Fragmenty tekstu z adresami i linkiem do znormalizowanego źródła |
| `content.md` albo `extraction.json` | Lokalna kopia tekstu właściwego wydania dla linków z sekcji po zmianie aktywnej rewizji |
| `manifest.json` | `genesis.edp/v1`, przebieg, skrót struktury, bloki, sekcje z polami `path` oraz `estimated_tokens` i mapa `files` ze skrótami SHA-256 pozostałych wygenerowanych plików |
| `validation.json` | Pokrycie tekstu, liczba bloków, sekcji i fragmentów oraz SHA-256 struktury |

Koszt jest przybliżony. Genesis dzieli liczbę znaków Unicode w pliku sekcji przez cztery i zaokrągla w górę. Oszacowanie może różnić się od wyniku tokenizera konkretnego modelu. Pliki widoku można odtworzyć bez wywoływania dostawcy.

Nowe wydanie źródła wycofuje poprzedni widok do historii Git. Ponowna analiza zastępuje widok i usuwa nieaktualne sekcje. Dodanie tagów zachowuje indeks. Własne notatki można umieścić obok plików generowanych, np. w `notes.md`. Jeśli zmienisz wygenerowaną sekcję, Genesis zatrzyma próbę jej zastąpienia i wskaże plik do zachowania lub przywrócenia.
