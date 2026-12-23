# Wzory w dokumentach TeX i PDF

Jeśli wydawca udostępnia PDF i TeX tego samego wydania, dodaj je pod jednym identyfikatorem. Dzięki temu możesz wyszukać wzór w kodzie źródłowym i otworzyć odpowiednią stronę PDF, aby zobaczyć jego skład. W przykładzie podstaw ścieżki do obu swoich plików. Polecenia wykonaj w katalogu workspace.

```bash
genesis add publikacja.pdf --tex publikacja.tex --id publikacja --tag tex
genesis status
genesis plan
```

W interfejsie Go akcja `add` przyjmuje dodatkową ścieżkę `tex`. Odpowiada jej `genesis.AddWithTeX(root, pdf, id, tags, tex)`. Jeśli masz tylko plik TeX, wystarczy `genesis add notes.tex --id notes`.

## Jak odczytać wzór

Na przykład ekstrakcja zwykłego tekstu z PDF może rozdzielić licznik i mianownik. W TeX-u zapis `\frac{a^2}{r^2}` zachowuje ich kolejność. W `sources/publikacja/content.md` można przejść do odpowiednich wierszy w `source.tex` i odszukać wskazaną stronę w `original.pdf`.

- Wiersze TeX są dokładnym adresem źródła. Znak ≈ oznacza przypuszczalną stronę PDF. Genesis porównuje ciągi sześciu słów. Korzysta z ciągów charakterystycznych dla jednej strony i pomija wskazówkę, jeżeli trafienia prowadzą do różnych stron. Wstawki techniczne, same wzory i fragmenty wielostronicowe mogą pozostać bez wskazówki.
- Genesis zachowuje tekst w blokach kodu. Przetwarza pojedynczy plik UTF-8, rozpoznaje typowe znaczniki początku i końca dokumentu oraz akapity. Plik pozostaje danymi. Genesis nie uruchamia TeX-a, nie rozwija makr, nie pobiera plików ani nie śledzi `\input` i `\include`. Dla projektu wieloplikowego przygotuj scalony plik. Pełny oryginał wraz z preambułą pozostaje dostępny.
- Zapis matematyczny służy analizie i cytowaniu. Genesis nie rozwiązuje równań ani nie weryfikuje dowodów. Przy samym PDF obowiązuje dotychczasowa ekstrakcja tekstu.
- Obrazy w parze plików pochodzą z PDF. Tekst PDF pozostaje dostępny w `pdf_fragments`. Do analizy struktury i wiedzy trafiają akapity TeX. Akapit do 16 000 bajtów pozostaje jednym blokiem. Dłuższy może zostać podzielony.

## Rewizje

Dodanie źródła do zaimportowanego PDF tworzy kolejną rewizję tego samego dokumentu. Powtórzenie importu pary lub samego aktualnego PDF zachowuje aktywne źródło TeX. Przy imporcie nowego PDF przekaż również odpowiadający mu plik `--tex`, jeśli ma pozostać podstawą analizy. [Format zapisu](GenesisSchemas/source/README.md) opisuje sumy kontrolne.

```bash
genesis history publikacja
genesis show publikacja --revision NUMER --part tex > kopia.tex
genesis show publikacja --revision NUMER --part original > kopia.pdf
```
