# Lokalny podział dokumentów w Genesis

Przy budowie struktury przez `genesis process --until structure` Genesis może
korzystać z lokalnego Docling i HybridChunker. Tak działa również przycisk
**Zbuduj strukturę** w Grantozie. Wymaga to binarki z wbudowanym skryptem
i środowiska opisanego poniżej. Sam import, plan, tryb agenta i pełny proces
uruchomiony bez tej granicy zachowują dotychczasową ścieżkę. Genesis wykorzystuje
już opublikowaną strukturę podczas późniejszej pełnej analizy.

## Instalacja w Linux

Dla binarki `~/.local/bin/genesis` można zainstalować osobne środowisko
w katalogu wykrywanym automatycznie. Polecenia instalacyjne pobierają pakiety
i słownik. Przetwarzanie dokumentu przez skrypt Docling odbywa się offline.

```sh
runtime="$HOME/.local/share/genesis/docling-hybrid"
uv venv --python 3.12 "$runtime"
uv pip install --python "$runtime/bin/python" 'docling-slim[format-docx]==2.159.2' 'docling-core[chunking-openai]==2.110.0' 'tokenizers==0.23.3'
TIKTOKEN_CACHE_DIR="$runtime/vocab" "$runtime/bin/python" -I -c 'import tiktoken; tiktoken.get_encoding("cl100k_base")'
```

Przy innym układzie katalogów ustaw `GENESIS_DOCLING_PYTHON` na bezwzględną
ścieżkę do interpretera tego środowiska. Wartość `off` przywraca poprzednią
metodę. Gdy nie ma instalacji ani podanej ścieżki, Genesis używa poprzedniej
metody. Błąd skonfigurowanego czytnika zatrzymuje etap. Sprawdź instalację
i wznów proces. Genesis nie przekazuje z tego powodu całej paczki do AI.

## Zakres i kontrola źródeł

1. Genesis stosuje [dotychczasowe ustawienia OCR](ocr.md). Strony PDF z
   tekstem zachowują swoją zawartość. Skany i obrazy mogą trafić do wskazanego
   silnika. Grantoza nadal wymaga potwierdzenia wysyłki do zewnętrznego OCR.
2. Dla Worda lokalny czytnik Docling otwiera oryginał. Genesis dopasowuje
   nagłówki i tabele do bloków z ekstrakcji. Przy rozbieżności kolejności
   tabel skrypt dzieli tekst z ekstrakcji i zachowuje dodatkowo natywne drzewo.
   Dla PDF, obrazów i pozostałych formatów Genesis buduje DoclingDocument
   z już odczytanych bloków. Nie uruchamia drugiego OCR ani modelu układu PDF.
3. HybridChunker łączy małe fragmenty, powtarza nagłówki rozdzielonych tabel
   i uwzględnia limit 2048 tokenów z kontekstem. Standardowo liczy tokeny
   przez lokalny `cl100k_base`. Zmienna `GENESIS_DOCLING_TOKENIZER` może wskazywać
   pełną ścieżkę do zgodnego z biblioteką tokenizers pliku `tokenizer.json`.
   Różne modele mogą inaczej dzielić ten sam tekst.
4. Genesis wykorzystuje granice fragmentów i nagłówki do budowy sekcji.
   Skróty lokalne to wycinki źródła. Niejednoznaczne bloki, np. samodzielny
   pogrubiony tekst lub niedopasowane pola Worda, mogą trafić do skonfigurowanego
   dostawcy AI. Genesis sprawdza ciągłość i pokrycie wszystkich bajtów ekstrakcji.
   Zachowuje źródłowy Markdown, numery bloków oraz adresy cytatów. Kilka fragmentów
   długiej tabeli może wskazywać ten sam zakres bloków źródłowych.

## Weryfikacja niejednoznacznych bloków

Genesis wysyła do modelu tylko bloki wymagające interpretacji. Jedna paczka
zawiera do 12 bloków z jednego dokumentu. Limit 12 000 bajtów dotyczy tablicy
bloków zapisanej w JSON. Jeśli pojedynczy blok przekracza ten limit, trafia do
osobnego zapytania w całości. Ten podział jest niezależny od limitu tokenów
HybridChunkera.

Każdy blok ma własny numer, opis i układ. Genesis sprawdza kolejność, kompletność
odpowiedzi i zgodność etykiet z tekstem źródłowym. Paczki korzystają ze wspólnego
limitu wywołań modelu. Po weryfikacji Genesis składa sekcje w kolejności źródłowej,
dzięki czemu rozpoznane nagłówki zachowują swój zakres.

Przy wznowieniu z tymi samymi ustawieniami Genesis odtwarza zapisane odpowiedzi
poprzedniej wersji aż do pierwszego brakującego wyniku. Nowe paczki mają niezależne
punkty zapisu. Jeśli model dwukrotnie zwróci błędną odpowiedź lub przekroczy
czas oczekiwania, Genesis dzieli problematyczną paczkę na dwie mniejsze.
Zapamiętuje podział oraz poprawnie sprawdzone odpowiedzi. Jeśli walidacja
pojedynczego bloku nadal się nie powiedzie, dokument czeka na naprawę.
Licznik postępu dokumentu obejmuje lokalne przygotowanie oraz paczki weryfikacji AI.

## Ponowny podział

W prywatnym katalogu `.genesis/docling/<id>/r<n>/<skrót-ekstrakcji>/` znajdują
się `document.json` z obiektem DoclingDocument i powiązaniami źródłowymi
oraz `chunks.json` z fragmentami, licznikami, odnośnikami i numerami stron.
Te pliki zawierają treść dokumentów. Pozostają poza Git. Zmiana budżetu
na potrzeby innego odbiorcy nie wymaga ponownego odczytu ani OCR.
Z katalogu kodu Genesis uruchom polecenie z ustawionymi ścieżkami
`runtime` i `document` do środowiska i zapisanego `document.json`.

```sh
"$runtime/bin/python" -I analysis/docling.py --rechunk "$document" --limit 1024 > chunks-1024.json
```

Eksport tworzy oddzielną listę fragmentów. Nie zmienia zatwierdzonej
struktury, źródeł ani indeksu. Do eksportu można dodać `--tokenizer`
ze ścieżką do lokalnego słownika.

## Pojedynczy załącznik

`genesis add dokument.pdf --attachment --ocr-config /ścieżka/ocr.json --json`
zwraca odczyt stron w Markdown, ich numery i metodę odczytu, sumę SHA-256
oraz liczbę fragmentów Doclinga. Można też użyć `--flatbuffers`.
Tryb działa na prywatnej kopii tymczasowej. Nie wymaga workspace,
nie dopisuje źródeł do naboru i nie uruchamia modelu do rozpoznawania
pojęć, ekstrakcji wiedzy ani budowania grafu. Brak Doclinga pozostawia
podstawowy Markdown. Błąd podziału sygnalizuje pole `warning`.

OCR działa po włączeniu `useForDocumentAnalysis`, chyba że
`useForAttachmentAnalysis` ma wartość `false`. Opcja `--ocr-config off`
wyłącza OCR dla danego importu. Dla usługi zewnętrznej sprawdź najpierw
plan w polu `approval`. Po zatwierdzeniu zakresu ponów polecenie z
`--approve-ocr` i wartością `approval.approval`. Zmiana pliku, stron,
modelu lub adresu usługi wymaga nowej decyzji.
