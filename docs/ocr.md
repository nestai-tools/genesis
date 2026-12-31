# Odczyt skanów przez OCR

Domyślnie Genesis zapisuje oryginał i wyciąga dostępny tekst. Dla skanów PDF
oraz osobnych plików PNG, JPG i JPEG możesz włączyć OCR podczas importu lub
przed budową struktury. W PDF Genesis zachowuje strony z czytelnym tekstem.
Obrazy osadzone w dokumentach biurowych pozostają w [mediach](media.md).

## Konfiguracja

Zapisz plik JSON poza projektem, np. w `~/.config/genesis/ocr.json`. Przykład
dla zainstalowanego Tesseracta z językami widocznymi w `tesseract --list-langs`

```json
{
  "schemaVersion": 1,
  "useForDocumentAnalysis": true,
  "pages": "scans",
  "engine": "tesseract",
  "languages": "pol+eng"
}
```

Dla lokalnej usługi PaddleOCR ustaw `"engine": "local"`, podaj `localUrl`
(np. `http://127.0.0.1:8006`), `localModel` i opcjonalnie `layoutModel`.
Serwer wybiera model. Pola z nazwami służą do oznaczania wyników.
Genesis przesyła każdą stronę oddzielnie do `POST /layout-parsing` i odczytuje
Markdown. Użyj zaufanej sieci lokalnej. Do PDF potrzebujesz narzędzi Poppler
`pdftotext`, `pdfimages` i `pdftoppm`.

W Grantozie służy do tego **Ustawienia Grantozy → OCR**. Panel przekazuje
własny plik `.panel/ocr.json` przy budowie struktury. Sam import oraz podgląd
planu w panelu pozostają wolne od wywołań OCR.

## Kiedy odczytać tekst

Poniższy przykład zakłada zainicjowany projekt i skonfigurowanego dostawcę
do budowy struktury. Podaj bezwzględną ścieżkę do zaufanego pliku ustawień.

```sh
config="$HOME/.config/genesis/ocr.json"
genesis add skan.pdf --id skan --ocr-config off
genesis process --until structure --ocr-config "$config" --dry-run --json
genesis process --until structure --ocr-config "$config"
```

Plan zwraca w polu `ocr.documents` numery stron liczone od 1. Nie uruchamia
rozpoznawania. Przy wykonaniu Genesis sprawdza strony bez czytelnej warstwy
tekstowej i pomija całkowicie białe obrazy. Tekst trafia do ekstrakcji oraz
`sources/skan/content.md`. Sekcje tworzy następnie [Docling z HybridChunker](docling.md) lub model tekstowy. Etap
`--until structure` kończy się na Markdown i indeksie SQLite. Zawartość skanów
może więc trafić do dostawcy analizy nawet po wykonaniu OCR lokalnie.

Aby już przy imporcie uzyskać tekst źródłowy, użyj
`genesis add skan.pdf --id skan --ocr-config "$config"`. Można tak samo
ponownie wskazać wcześniej dodany plik. W razie błędu OCR oryginał pozostaje
zaimportowany. Import z OCR nie uruchamia analizy struktury.

Zmienna `GENESIS_OCR_CONFIG` ustawia domyślną ścieżkę dla `add`, `plan`
i `process`. Flaga `--ocr-config off` lub pole `useForDocumentAnalysis`
ustawione na `false` wyłącza rozpoznawanie. Dla `--next` i trybu agenta
przeprowadź OCR wcześniej przez `add`, a potem wyłącz go dla `process`.

## Zewnętrzny OCR

Dla usługi zgodnej z [Mistral OCR](https://docs.mistral.ai/api/endpoint/ocr)
użyj `"engine": "external"`, `externalUrl` z pełną ścieżką HTTPS oraz
`externalModel`. Klucze są przechowywane przez Grantozę w `.env` obok pliku
JSON. Nazwa wpisu to `GRANTOZA_OCR_KEY_` i skrót SHA-256 ciągu
`<silnik>:<zapisany adres>` w zapisie szesnastkowym wielkimi literami.
Dla serwera lokalnego klucz jest opcjonalny.

Zacznij od lekkiego importu i sprawdź adres, model oraz strony w planie
`--dry-run`. Przy uruchomieniu dodaj `--approve-ocr <wartość pola ocr.approval>`
tylko wtedy, gdy chcesz przesłać te strony. Zmiana zakresu wymaga ponownego
potwierdzenia. Awaria silnika lokalnego zatrzymuje etap bez wysyłki do chmury.

## Wznowienie

Wyniki ukończonych stron są zapisane lokalnie w `.genesis/ocr/` poza Git.
Po przerwaniu powtórz polecenie z tymi samymi ustawieniami. Genesis publikuje
ekstrakcję po ukończeniu dokumentu, zachowując oryginał i numery stron.
Zmiana silnika lub opisu modelu może powtórzyć OCR i odświeżyć strukturę
zmienionego dokumentu. Jeśli wydanie ma już zatwierdzoną wiedzę lub oczekujące
propozycje, dodaj nowe wydanie z warstwą tekstową.

Przy błędzie odczytu sprawdź wskazaną stronę. Skan ze śladami na pustej
stronie może wymagać kontroli. Porównaj rozpoznane kwoty i daty z oryginałem.
