# Obrazy w dokumentach Genesis

## Zapis przy imporcie

`genesis add` zachowuje osadzone obrazy lokalnie obok widoku dokumentu. Możesz otworzyć spis jeszcze przed analizą struktury. Import nie uruchamia AI, OCR ani pobierania plików z sieci. Pomija MIDI i MusicXML. Kopia oryginalnego dokumentu w `sources/` pozostaje kompletna.

```bash
genesis add ./scan.pdf --workspace library --id scan
genesis project media scan --workspace library --json
```

Druga komenda przydaje się przy wcześniejszych importach lub po utracie kopii obrazu. Czyta bieżący oryginał, weryfikuje SHA-256 i odtwarza spis bez zmiany numeru rewizji, tekstu, adresów cytatów ani decyzji o wiedzy. W interfejsie aplikacji odpowiada jej `project.media` z `root` i `id`. Jeśli wynik zawiera zero obrazów, Genesis nie tworzy pustego spisu.

| Plik w `documents/<id>/media/` | Przeznaczenie |
| --- | --- |
| `index.md` | Odsyłacze do plików w kolejności wystąpień |
| `manifest.json` | [Pochodzenie i SHA-256 obrazów](GenesisSchemas/media/README.md) |
| `<sha256>.jpg`, `<sha256>.png` i pozostałe formaty rastrowe | Jedna kopia danego zestawu bajtów w dokumencie |
| `context.md` i `context.json` | [Opcjonalne przypisania tekstowe](GenesisSchemas/media-context/README.md) i uzasadnienia |

## Obsługiwane źródła

- PDF wymaga `pdftotext` i `pdfimages` z Popplera. Genesis zachowuje strumienie JPEG, a pozostałe rastry zapisuje jako PNG. Zapisuje numer strony i typ, w tym maski. Nie renderuje całych stron ani grafiki wektorowej. Strona złożona z kilku obrazów zachowa kilka wpisów. PDF bez warstwy tekstowej można zaimportować i odtworzyć. Analiza tekstu wymaga tekstu, a `knowledge crosscheck` pomija skany i wypisuje powód.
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

## Co pokazały trzy EPUB-y

| Dokument | JPEG | Obserwacja |
| --- | ---: | --- |
| `alice-in-wonderland` | 1 | Okładka |
| `through-the-looking-glass` | 2 | Okładka i diagram pozycji szachowej |
| `songs-from-through-the-looking-glass` | 59 | 26 obrazów z oznaczeniem `music` przy 19 utworach oraz 33 pozostałe pliki, w tym ilustracje w różnych rozdzielczościach |

W EPUB-ie śpiewnika 19 zestawów etykiet `Listen`, `XML` i `PDF` występuje bez `href`. W archiwum nie ma MIDI, MusicXML ani PDF. [Wydanie HTML w Project Gutenberg](https://www.gutenberg.org/files/36308/36308-h/36308-h.htm) ma działające odsyłacze do materiałów towarzyszących. [Katalog muzyki](https://www.gutenberg.org/files/36308/36308-h/music/) wymienia 19 plików MIDI i 19 XML. Takie uzupełnienie powinno mieć własne pochodzenie i datę pozyskania. Sam napis „Listen” nie jest dowodem osadzenia nagrania.

## Możliwe rozszerzenia w przyszłości

Jeden plik może mieć wiele wystąpień. Jedna partytura może mieć kilka stron. Dwa różne rozmiary tej samej ilustracji mają różne skróty plików i mogą opisywać jedno dzieło. Ewentualna analiza obrazu wymagałaby osobnego rodzaju dowodu, który wskazuje konkretne wystąpienie i, w razie potrzeby, obszar obrazu. Obecny schemat `evidence/v1` wymaga tekstu i pozycji bajtowych.

## Przykład z krokodylem

W powieści Alicja recytuje wierszyk. W śpiewniku występuje wariant tekstu z muzyką Lucy E. Broadwood. Z tego wynikają różne pytania o autorstwo tekstu, muzykę i wizualizację.

```text
Wierszyk o krokodylu
  ← wykorzystuje tekst · Piosenka o krokodylu
      ← zapisuje · Partytura
          ├── skan strony w EPUB
          ├── PDF z wydania HTML
          └── MusicXML z wydania HTML
      ← realizuje muzycznie · Sekwencja MIDI
      ← ilustruje · Ilustracja krokodyla
```

Powiązania między wydaniami wymagają potwierdzenia. W realnym EPUB-ie ilustracja krokodyla jest przed nagłówkiem piosenki, a nuty po nim. Sam poprzedni nagłówek nie wystarczy do prawidłowego przypisania. Skan nut zawiera też dekorację, tekst i oznaczenia wykonawcze. W jednym obrazie można wskazać kilka obszarów z różnymi rolami.

Na tym etapie śpiewnik daje 59 zachowanych plików. Powiązania można sprawdzić w `media/context.md`. Podpis „The Little Crocodile” i następujący po nim tytuł pomagają połączyć ilustrację oraz pozycję z etykietą „music” z tym samym utworem. Same obrazki pozostają nieprzeanalizowane.
