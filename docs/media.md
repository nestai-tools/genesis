# Obrazy w dokumentach Genesis

## Zapis przy imporcie

`genesis add` zachowuje osadzone obrazy lokalnie obok widoku dokumentu. Możesz otworzyć spis jeszcze przed analizą struktury. Domyślnie import działa lokalnie, bez AI. [OCR](ocr.md) wymaga osobnego włączenia. Pomija MIDI i MusicXML. Kopia oryginalnego dokumentu w `sources/` pozostaje kompletna.

```bash
genesis add ./scan.pdf --workspace library --id scan
genesis project media scan --workspace library --json
```

Druga komenda przydaje się przy wcześniejszych importach lub po utracie kopii obrazu. Czyta bieżący oryginał, weryfikuje SHA-256 i odtwarza spis bez zmiany numeru rewizji, tekstu, adresów cytatów ani decyzji o wiedzy. W interfejsie aplikacji odpowiada jej `project.media` z `root` i `id`. Jeśli wynik zawiera zero obrazów, Genesis nie tworzy pustego spisu.

| Plik w `documents/<id>/media/` | Przeznaczenie |
| --- | --- |
| `index.md` | Odsyłacze do plików w kolejności wystąpień |
| `manifest.gfb` | [Pochodzenie i SHA-256 obrazów](GenesisSchemas/media/README.md) |
| `<sha256>.jpg`, `<sha256>.png` i pozostałe formaty rastrowe | Jedna kopia danego zestawu bajtów w dokumencie |
| `context.md` i `context.gfb` | [Opcjonalne przypisania tekstowe](GenesisSchemas/media-context/README.md) i uzasadnienia |

W starszych projektach `genesis project media` odczytuje także `manifest.json` i `context.json`. Jeśli źródło, obrazy i ich wystąpienia są identyczne, przenosi przypisania do [FlatBuffers](flatbuffers.md) i aktualizuje odsyłacze oraz sumy kontrolne bez wywoływania modelu. Pliki Markdown z katalogu mediów trafiają do [lokalnego indeksu SQLite](markdown.md). Dotyczy to również spisu ze skanu bez warstwy tekstowej.

## Obsługiwane źródła

- PDF wymaga `pdftotext` i `pdfimages` z Popplera. Genesis zachowuje strumienie JPEG, a pozostałe rastry zapisuje jako PNG. Zapisuje numer strony i typ, w tym maski. Nie renderuje całych stron ani grafiki wektorowej. Strona złożona z kilku obrazów zachowa kilka wpisów. PDF bez warstwy tekstowej można zaimportować i odtworzyć. Przy wyłączonym OCR `process` pomija dokument bez tekstu. `status` oznacza go jako `no_text`.
- EPUB, DOCX, XLSX, XLSM, ODT i ODS zachowują pliki JPEG, PNG, GIF, WebP, BMP i TIFF w oryginalnym kodowaniu. W EPUB Genesis śledzi `img` i `image` w HTML lub XHTML w kolejności czytania. Dla pozostałych plików zachowuje ścieżkę w pakiecie. Nie rozwija adresów internetowych, danych `data:` ani grafiki SVG. Starszy binarny DOC obsługuje wyłącznie ekstrakcję tekstu.
- Na dokument obowiązuje limit 10 000 wystąpień i 1 GiB wyodrębnionych danych obrazów przed usunięciem duplikatów. W PDF obowiązują też limity 100 mln pikseli na obraz, 4 mld łącznie oraz 5 minut na pracę `pdfimages`. Niebezpieczna ścieżka w archiwum, nieznana sygnatura pliku o obsługiwanym rozszerzeniu lub przekroczenie limitu przerywa operację przed publikacją.
- Zmiana wydania usuwa z bieżącego widoku zarządzane pliki poprzedniej wersji. Git przechowuje wcześniejsze obrazy razem z dokumentem. Genesis zachowuje prywatne notatki w katalogu i zgłasza konflikt, jeśli doszło do ręcznej edycji obrazu. Przed udostępnieniem repozytorium uwzględnij zawartość skanów.

## Opcjonalne dopasowanie przez AI

Poproś agenta o użycie `genesis-media` dla wybranej książki. Możesz też uruchomić oddzielny proces dostawcy przez `genesis analyze book --stage media --workspace library --provider codex`. Dostawca otrzymuje tekst w partiach do 16 wystąpień. W EPUB są to sąsiednie nagłówki, `title` i `alt`. W PDF jest to do 1200 początkowych znaków tekstu z tej samej strony. Agent nie dostaje obrazu. Jeśli żadne wystąpienie nie ma odpowiedniego kontekstu, wynik `no_context` wskazuje spis i nie wymaga wywołania modelu.

```bash
genesis analyze book --stage media --workspace library --prepare
genesis analyze book --stage media --workspace library --submit answer.json --ticket "<ticket>"
```

W bieżącej sesji korzystaj z [wymiany zadań](agents.md#analiza-w-bieżącej-sesji) aż do `complete` lub `no_context`. Wyniki pozostają sugestiami opartymi na tekście. Wartość `field=unresolved` oznacza brak podstaw do dopasowania. Brak przypisania nie usuwa obrazu. Ten etap nie tworzy artefaktów ani twierdzeń o zawartości obrazu.

## Jak sprawdzić przypisanie obrazu

Przejdź ze spisu do `media/context.md` i porównaj podpis z nagłówkami przed obrazem i po nim. Ilustracja na początku rozdziału może poprzedzać jego tytuł. W takiej sytuacji najbliższy wcześniejszy nagłówek należy jeszcze do poprzedniego rozdziału.

Rozróżniaj plik osadzony w dokumencie, odsyłacz do pliku zewnętrznego i sam napis. Na przykład podpis „Pobierz PDF” bez adresu w EPUB nie potwierdza, że wydawca dołączył drugi dokument. Dodatkowe materiały importuj osobno, zachowując pochodzenie i datę pozyskania.

## Możliwe rozszerzenia w przyszłości

Jeden plik może mieć wiele wystąpień. Jedna partytura może mieć kilka stron. Dwa różne rozmiary tej samej ilustracji mają różne skróty plików i mogą opisywać jedno dzieło. Ewentualna analiza obrazu wymagałaby osobnego rodzaju dowodu, który wskazuje konkretne wystąpienie i, w razie potrzeby, obszar obrazu. Obecny schemat `evidence/v1` wymaga tekstu i pozycji bajtowych.
