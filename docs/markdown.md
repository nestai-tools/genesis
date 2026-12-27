# Wyszukiwanie i zależności Markdown

Genesis zapisuje źródła i czytelne pliki Markdown w projekcie. Plik `.genesis/markdown.sqlite` to odbudowywalna projekcja lokalna. Można pytać o opublikowane sekcje, gdy pozostałe dokumenty są jeszcze przetwarzane.

## Pierwsze użycie

W istniejącym projekcie z sekcjami wykonaj synchronizację w jego katalogu.

```bash
genesis project sqlite
genesis project sqlite --status --json
genesis rg --engine rg -- "termin składania"
genesis rg --engine sqlite -- "termin składania"
genesis retrieve --markdown --limit 5 --json -- "Kiedy upływa termin składania wniosków?"
```

Dla nowego dokumentu publikacja struktury w `process --until structure` tworzy bazę wraz z sekcjami. Ten etap może wymagać AI do rozpoznania struktury źródła. Sama budowa bazy ani przeszukiwanie nie uruchamiają modelu, Dockera ani Neo4j. W katalogu bez opublikowanych sekcji można już używać `genesis rg --engine rg` do odczytu dostępnych plików.

## Którego polecenia użyć

| Potrzeba | Polecenie i zakres |
| --- | --- |
| Dosłowna fraza w bieżących plikach | `genesis rg "art. 12"` uruchamia ripgrep z dopasowaniem stałego tekstu bez rozróżniania wielkości liter. Gdy brakuje `rg`, tryb `auto` wybiera skaner Go. `--engine rg` wymaga programu ripgrep w `PATH`. |
| Powtarzane wyszukiwanie dosłowne | `genesis rg --engine sqlite -- "GRIEG BIS"` wybiera przedziały wierszy przez FTS5, odczytuje plik, sprawdza jego SHA-256 i potwierdza pełną frazę. Wyniki zawierają ścieżkę, numer wiersza i tekst. |
| Nagłówki i zależności | `genesis outline documents/manual/index.md --json` pokazuje `headings`, `parent_line`, `incoming`, `outgoing` i kotwice. Podaj względną ścieżkę z wyników `rg`. |
| Fragmenty źródeł z adresami | `genesis retrieve "koszty dojazdu" --markdown --limit 5` szereguje bloki dokumentów, w tym robocze. Zwraca m.in. wydanie, blok, fragment, zakres bajtów i dostępny numer strony. |
| Materiał do konkretnego pytania | `genesis context "koszty dojazdu" --markdown --budget 1200` ogranicza cytaty budżetem. `genesis ask "Kiedy złożyć raport?" --markdown --prepare` przygotowuje jedno zadanie na podstawie maksymalnie 64 kandydatów. |
| Odpowiedź dostawcy | `genesis ask "Kiedy złożyć raport?" --markdown` może wysłać wybrane fragmenty do skonfigurowanego modelu. Po odpowiedzi Genesis sprawdza wydania i cytaty. |

Użyj `--` przed frazą zaczynającą się od myślnika. `rg` przyjmuje pojedynczy wiersz bez wyrażeń regularnych. Domyślnie zwraca do 50 wyników, maksymalnie 1000. Dla zapytań krótszych niż trzy znaki nie ma pełnego trigramu. Genesis odczytuje wtedy wiersze lub używa `instr` dla bloków. [Dokumentacja tokenizera trigram](https://sqlite.org/fts5.html#the_trigram_tokenizer) opisuje to ograniczenie.

Wyszukiwanie bloków uwzględnia fragmenty słów, frazy i sąsiednie wartości tabel. Może przeoczyć parafrazę, która nie ma wspólnych słów z tekstem. Pytanie o nazwę własną, symbol, datę albo fragment regulaminu zwykle dobrze zawęża zakres. Wyszukiwanie wierszy i ranking bloków rozwiązują różne zadania.

## Co trafia do SQLite

| Tabele | Zawartość |
| --- | --- |
| `documents`, `sections` | Bieżące wydanie, skróty źródła, ekstrakcji, struktury i manifestu, akceptacja, tytuł, rodzaj sekcji i zakres bloków. |
| `blocks`, `block_fts` | Adres [GMB1](flatbuffers.md), skrót tekstu i znormalizowana treść bloków do rankingu FTS5. Wynik jest sprawdzany względem ekstrakcji i pliku sekcji. |
| `files`, `file_ranges`, `file_fts` | Ścieżki, skróty, rozmiary i zakresy z numerem pierwszego wiersza. Indeks trigramów obejmuje całą treść plików. Jest beztreściowy, więc nie wymaga drugiej pełnej kopii wszystkich stron. |
| `headings` | Tytuł nagłówka, poziom, numer wiersza i wiersz nadrzędny. |
| `edges`, `targets`, widok `links` | Położenie odsyłacza, rozstrzygnięta ścieżka lokalna, kotwica i indeksy w obu kierunkach. |

Indeks obejmuje zwykłe pliki `.md` w `documents/`, `knowledge/`, `notes/`, `projections/` i `schemas/`. Pomija ukryte katalogi, dowiązania, Git, prywatne załączniki oraz instrukcje agenta w katalogu głównym. Parser Markdown rozróżnia linki od przykładów w kodzie i cytowanego materiału źródłowego. Zależności z plików wynikowych i notatek służą do nawigacji. `ask --markdown` czerpie cytaty z bloków dokumentów.

Przykład zapytania o wszystkie strony wskazujące na jeden dokument, w kliencie SQLite otwartym w trybie odczytu.

```sql
SELECT f.path, l.line, l.fragment
FROM links AS l JOIN files AS f ON f.id = l.file
WHERE l.target = 'documents/manual/index.md'
ORDER BY f.path, l.line;
```

## Aktualizacje

1. Genesis zapisuje strukturę, sprawdza pokrycie tekstu i publikuje pliki sekcji. Następnie aktualizuje ich wpisy w SQLite pod tą samą blokadą projektu.
2. Ekstrakcja wiedzy, przeglądy, odkrywanie powiązań i chronologia pracują na oryginalnych blokach i rekordach. Nie pytają wyszukiwarki o treść do pominięcia. Publikacja aktualizuje zmienione strony i usuwa wycofane wpisy.
3. Po zastąpieniu dokumentu jego poprzednie bloki wypadają z bieżącego indeksu. Pod tą samą blokadą Genesis aktualizuje też zmienione karty wiedzy, strony widoków i spisy obrazów. Spis obrazów można wyszukać już po imporcie, również dla skanu bez tekstu. Historię wydań można odczytać z Git.
4. Po ręcznej edycji Markdown, zmianie gałęzi lub przerwanym zapisie uruchom `genesis project sqlite`. To polecenie skanuje wszystkie objęte pliki, porównuje skróty i przetwarza zmiany. W razie uszkodzenia lub niezgodnego formatu bazy użyj `genesis project sqlite --rebuild`. Genesis przygotuje nową bazę i zastąpi poprzednią po udanej odbudowie.

Jeśli wynik `add` zawiera `index_warning`, źródło zostało już zapisane. Odśwież projekcję według wskazówki w komunikacie. Nie trzeba ponawiać importu.

Zmiany wykonane innym programem, w tym nowe pliki, mogą pozostawać niewidoczne dla SQLite do synchronizacji. Użyj `--engine rg` do doraźnej kontroli dysku. Plik bazy zawiera dane źródłowe. Chroń go tak jak dokumenty i nie dołączaj do repozytorium.

## Kontrola wydania

`project sqlite --status` zwraca `total` dla źródeł, `documents` dla opublikowanych struktur i `source_set_sha256` dla zestawu źródeł. W przypadku niepełnej paczki pytanie bez ograniczenia może korzystać z już gotowych dokumentów. Aplikacja mająca wymagać całej paczki przekazuje `ask --markdown --expect-sources <sha256>` lub [`ask --hybrid --expect-sources <sha256>`](ask.md#pytanie-z-planem-i-grafem). Podpis to SHA-256 z uporządkowanych według ID wierszy `ID\tSHA256_ŹRÓDŁA\n` w UTF-8. Genesis wymaga wtedy zgodności wszystkich wydań i ponawia sprawdzenie po odpowiedzi.

Grantoza używa [protokołu FlatBuffers](flatbuffers.md). Po przygotowaniu struktury uruchamia synchronizację, sprawdza pokrycie i zapisuje lokalne potwierdzenie. Do samego odświeżenia istniejącej struktury służy tryb `--sqlite-only` skryptu `genesis_structure.py`. [Wyniki testów](../benchmarks/markdown/README.md) rozdzielają koszt budowy, zapytań i kodowania.
