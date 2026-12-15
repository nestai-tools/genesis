# Document, DocumentRevision i SourceFragment

`sources/<id>/metadata.json` zawiera `id`, wspólne dla dokumentu `tags` oraz obiekt bieżącego wydania `revision`. Dla tej samej książki kolejne wydania mogą zachować ID. Niezależne dokumenty powinny mieć różne ID. Ponowny import identycznego SHA-256 pod tym samym aktywnym ID zwraca numer znanego wydania i zachowuje aktualną rewizję.

Rewizja wskazuje `original.<format>`, `extraction.json` i, dla nowych importów, `content.md` w katalogu `sources/<id>/`. Pole `number` identyfikuje wydanie w obrębie ID. Format i wersję konwertera można odczytać z `extraction.json`. Wcześniejsze wersje przechowuje [lokalne repozytorium Git](../../git.md).

Element `fragments[i]` zawiera `text` i opcjonalnie numer strony `page`, nazwę sekcji `section` lub ścieżkę źródłową `source`, np. wpis pakietu EPUB. W danych importu PDF zakres dotyczy tekstu strony. Dla pozostałych formatów wskazuje `content.md`. [Bloki](../structure/README.md) i [dowody](../evidence/README.md) v1 zawsze adresują bajty pola `text` wybranego fragmentu.

`genesis init` przenosi starsze tablice `revisions` do historii Git. Aby sprawdzić cytat historyczny, odczytaj `genesis show <id> --revision <n> --sha256 <source_sha256> --part extraction` i użyj wskazanego numeru fragmentu oraz zakresu bajtów.
