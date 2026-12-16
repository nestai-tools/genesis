# Document, DocumentRevision i SourceFragment

`sources/<id>/metadata.json` zawiera `id`, wspólne dla dokumentu `tags` oraz obiekt bieżącego wydania `revision`. Dla tej samej książki kolejne wydania mogą zachować ID. Niezależne dokumenty powinny mieć różne ID. Ponowny import identycznego SHA-256 pod tym samym aktywnym ID zwraca numer znanego wydania i zachowuje aktualną rewizję.

Rewizja wskazuje `original.<format>`, `extraction.json` i, dla nowych importów, `content.md` w katalogu `sources/<id>/`. Pole `number` identyfikuje wydanie w obrębie ID. Format i wersję konwertera można odczytać z `extraction.json`. Wcześniejsze wersje przechowuje [lokalne repozytorium Git](../../git.md).

Element `fragments[i]` zawiera `text` i opcjonalnie numer strony `page`, nazwę sekcji `section` lub ścieżkę źródłową `source`, np. wpis pakietu EPUB. W danych importu PDF zakres dotyczy tekstu strony. Dla pozostałych formatów wskazuje `content.md`. [Bloki](../structure/README.md) i [dowody](../evidence/README.md) v1 zawsze adresują bajty pola `text` wybranego fragmentu.

`genesis init` przenosi starsze tablice `revisions` do historii Git. Aby sprawdzić cytat historyczny, odczytaj `genesis show <id> --revision <n> --sha256 <source_sha256> --part extraction` i użyj wskazanego numeru fragmentu oraz zakresu bajtów.

## TeX i PDF z plikiem TeX

Samodzielny TeX ma `format=tex` i oryginał `original.tex`. [Para PDF i TeX](../../tex.md) zachowuje `format=pdf`, `original.pdf` i dodatkowy plik `tex` o ścieżce `sources/<id>/source.tex`. Skróty obu oryginałów to `original_sha256` i `tex_sha256`. Identyfikator `sha256` takiego wydania jest skrótem SHA-256 ciągu UTF-8 `genesis.pdf-tex/v1\n<original_sha256>\n<tex_sha256>` zapisanego z dwoma znakami LF i małymi cyframi szesnastkowymi. Dowody używają tego wspólnego skrótu.

Przy `converter=genesis-tex` zakresy `fragments` odpowiadają bajtom w `content.md`. `section` opisuje wiersze pliku TeX numerowane od 1. Opcjonalne `PDF ≈ N` jest sugestią nawigacyjną. Dla pary plików `pdf_fragments` zachowuje osobną ekstrakcję tekstu stron PDF wraz z rzeczywistymi adresami `page`. Wskaźniki `page_count` i `pages_without_text` odnoszą się do PDF. Analiza tekstu przetwarza tylko `fragments`. Analiza kontekstu obrazów odwołuje się do `pdf_fragments`.
