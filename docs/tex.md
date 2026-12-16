# Wzory w dokumentach TeX i PDF

[Wyniki testu demo2](demo2-tex.md) obejmują 1187 stron PDF, kontrolę zapisu wzoru i pytanie do dwóch fragmentów.

Jeśli wydawca udostępnia PDF i TeX tego samego wydania, dodaj je pod jednym identyfikatorem. Na przykład Project Gutenberg udostępnia oba formaty dla pracy Isaaca Todhuntera o przyciąganiu i kształcie Ziemi, [tom I](https://www.gutenberg.org/ebooks/69831) i [tom II](https://www.gutenberg.org/ebooks/69832).

```bash
genesis add 69832.pdf --tex 69832.tex --workspace demo2 --id todhunter-2 --tag astronomy,mathematics,tex
genesis status --workspace demo2
genesis plan --workspace demo2
```

W interfejsie Go akcja `add` przyjmuje dodatkową ścieżkę `tex`. Odpowiada jej `genesis.AddWithTeX(root, pdf, id, tags, tex)`. Jeśli masz tylko plik TeX, wystarczy `genesis add notes.tex --id notes --workspace demo2`.

## Jak odczytać wzór

W tomie II §837 znajduje się na stronie 61 pliku PDF. Pierwsze równanie ma w TeX-u postać `\frac{a^2}{r^2} = 1 + kx^2`. Ekstrakcja zwykłego tekstu z PDF rozdziela licznik i mianownik. W `sources/todhunter-2/content.md` można przejść do odpowiednich wierszy w `source.tex` i do strony w `original.pdf`.

- Wiersze TeX są dokładnym adresem źródła. Znak ≈ oznacza przypuszczalną stronę PDF. Genesis porównuje ciągi sześciu słów. Korzysta z ciągów charakterystycznych dla jednej strony i pomija wskazówkę, jeżeli trafienia prowadzą do różnych stron. Wstawki techniczne, same wzory i fragmenty wielostronicowe mogą pozostać bez wskazówki.
- Genesis zachowuje tekst w blokach kodu. Przetwarza pojedynczy plik UTF-8, rozpoznaje typowe znaczniki początku i końca dokumentu oraz akapity. Plik pozostaje danymi. Genesis nie uruchamia TeX-a, nie rozwija makr, nie pobiera plików ani nie śledzi `\input` i `\include`. Dla projektu wieloplikowego przygotuj scalony plik. Pełny oryginał wraz z preambułą pozostaje dostępny.
- Zapis matematyczny służy analizie i cytowaniu. Genesis nie rozwiązuje równań ani nie weryfikuje dowodów. Przy samym PDF obowiązuje dotychczasowa ekstrakcja tekstu.
- Obrazy w parze plików pochodzą z PDF. Tekst PDF pozostaje dostępny w `pdf_fragments`. Do analizy struktury i wiedzy trafiają akapity TeX. Akapit do 16 000 bajtów pozostaje jednym blokiem. Dłuższy może zostać podzielony.

## Rewizje

Dodanie źródła do zaimportowanego PDF tworzy kolejną rewizję tego samego dokumentu. Powtórzenie importu pary lub samego aktualnego PDF zachowuje aktywne źródło TeX. Przy imporcie nowego PDF przekaż również odpowiadający mu plik `--tex`, jeśli ma pozostać podstawą analizy. [Format zapisu](GenesisSchemas/source/README.md) opisuje sumy kontrolne.

```bash
genesis history todhunter-2 --workspace demo2
genesis show todhunter-2 --revision 2 --part tex --workspace demo2 > volume2.tex
genesis show todhunter-2 --revision 2 --part original --workspace demo2 > volume2.pdf
```
