# Media

[Format manifestu](schema.json) · [Import i odbudowa](../../media.md)

`genesis.media/v1` to lokalny spis obrazów w `documents/<id>/media/manifest.json`. Pola `document_id`, `revision`, `source_sha256` i `format` wskazują [wydanie](../source/README.md). `index_sha256` identyfikuje zapisany obok `index.md`.

- `images` ma po jednym wpisie na zestaw bajtów. `sha256` odnosi się do pliku zapisanego w `file`, `bytes` podaje rozmiar, a `mime` wynika z sygnatury. Nazwę tworzy Genesis ze skrótu i rozszerzenia.
- `occurrences` numeruje wystąpienia od 1. `sha256` wskazuje plik w `images`. Dla PDF `page` to numer strony od 1, `kind` określa rodzaj obiektu zwrócony przez Poppler. Dla pakietu `source` oznacza ścieżkę w archiwum.
- W EPUB `chapter` to ścieżka rozdziału, a `position` to numer elementu obrazu od 1 w obrębie rozdziału. `alt`, `title`, `heading_before` i `heading_after` pochodzą z HTML. Genesis normalizuje białe znaki i zachowuje do 400 znaków każdego pola. Pozostałe pliki pakietu mają po jednym wpisie na ścieżkę.

[Etap przypisywania kontekstu](../media-context/README.md) jest niezależny od ekstrakcji tekstu i budowy struktury semantycznej.
