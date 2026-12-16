# Genesis

Lokalny silnik do wersjonowania dokumentów, budowania ich indeksu z pomocą AI i proponowania wiedzy powiązanej z cytatami.

[Dokumentacja](docs/README.md) · [Spis funkcji i pierwsze kroki](docs/features.md) · [Stan realizacji planu](docs/roadmap.md) · [Otwarte zadania](docs/TODO.md)

```bash
make build
genesis init library
genesis add ./book.epub --workspace library --id book --tag literature,epub
genesis list --workspace library
genesis status --workspace library
genesis ai models --workspace library
genesis plan --workspace library
genesis history book --workspace library
git -C library log --oneline
genesis skills
```

Po przeniesieniu lub skopiowaniu folderu uruchom w nim `genesis init`. Projekt zachowa swój UUID. Identyczne kopie mogą korzystać z tej samej wersji indeksów. Polecenie `genesis list --workspaces --all` pokaże ich stan, a `genesis gc` wyświetli raport o nieużywanych projekcjach. [Przenoszenie, kopie i sprzątanie](docs/workspaces.md).

Do analizy naboru użyj `genesis init nabor --profile grants`. [Profile dziedzinowe](docs/profiles.md) pozwalają odkrywać typy wymagań i pola z cytatami, przeglądać decyzje oraz przenosić definicje między projektami.

Modele Codex i Claude można dobrać dla każdego etapu w [ustawieniach AI](docs/models.md).

Jeśli książka zawiera wzory i masz źródło TeX tego samego wydania, dodaj oba pliki razem przez `genesis add book.pdf --tex book.tex --id book --workspace library`. Genesis zachowa PDF i obrazy, a do analizy użyje tekstu ze wzorami w TeX-u. [Przykład importu i weryfikacji](docs/tex.md).

`make build` wymaga Go 1.25 i instaluje program w `~/.local/bin`. Genesis używa lokalnego Gita do wersjonowania workspace. Po aktualizacji starszego katalogu ponów `genesis init <directory>`, aby przenieść wydania do historii Git. Import PDF korzysta z `pdftotext` i `pdfimages` z pakietu Poppler, a DOC z `wvWare`. Dla analizy otwórz sesję agenta w katalogu `library` i poproś o użycie `genesis-structure` na dokumencie `book`. Możesz również wybrać dostawcę z CLI.

[Automatyczny przebieg](docs/process.md) uruchomisz przez `genesis process --workspace library`. Genesis wyśle dane do skonfigurowanego dostawcy AI, sprawdzi dokumenty, automatycznie zatwierdzi propozycje, porówna wydania i odświeży widoki. Po przerwaniu powtórz komendę. `status` i `plan` działają lokalnie. `genesis knowledge delta book --workspace library` pokazuje zmiany zatwierdzonej wiedzy. Cross-check jest domyślnie wyłączony. Aby dodać audyt do przebiegu, użyj `--crosscheck strict` lub `--crosscheck adaptive`. Możesz też uruchomić [osobny audyt](docs/knowledge.md) bez zatwierdzania zmian.

[Lokalne indeksy pgvector i Neo4j](docs/indexes.md) uruchomisz przez `./deploy/start.sh`. Włącz je przez `genesis project indexes --workspace library`. Przebieg `process` odświeża je niezależnie od ustawień audytu. Po włączeniu projekcji `add` automatycznie odświeża graf. Neo4j odwzorowuje strukturę plików i relacje. pgvector indeksuje tylko krótkie opisy kart i sekcji. Domyślny [Qwen3-Embedding-0.6B](docs/indexes.md#zmiana-modelu-na-qwen3) pracuje lokalnie. Po aktualizacji z E5 ponów `./deploy/start.sh` i `genesis project indexes` dla każdego aktywnego workspace. `genesis retrieve "szukane zagadnienie" --workspace library` prowadzi do Markdown. `genesis context "szukane zagadnienie" --workspace library --budget 1200` dobiera fragmenty ze źródeł. Oba polecenia można też uruchomić bez baz.

Po zatwierdzeniu tożsamości `process` uruchamia [Relation Discovery](docs/GenesisSchemas/discovery/README.md), gdy różne dokumenty mają relacje ze wspólnym artefaktem i różnymi sąsiadami. Sam ten etap uruchomisz przez `genesis knowledge discover --workspace library --workers 4`. Zatwierdzone wnioski są oznaczone jako `inferred` w kartach, `relations` i `ask`.

Następnie [Temporal](docs/GenesisSchemas/temporal/README.md) buduje chronologię z cytatami i zleca AI sprawdzenie dat. [Reconcile](docs/process.md#opcjonalny-reconcile) porównuje informacje o tym samym artefakcie w różnych dokumentach tylko na żądanie. Koszt sprawdzisz przez `genesis plan --workspace library --reconcile`. Pełne porównanie możesz dodać do `process` opcją `--reconcile` lub zlecić osobno. Otwórz `projections/chronology/index.md` lub `projections/reconcile/index.md` w katalogu workspace, aby sprawdzić wynik.

```bash
genesis knowledge temporal --workspace library --workers 4
genesis timeline --workspace library --from 1750 --to 1800
genesis knowledge reconcile --workspace library --workers 4
```

W dużych dokumentach `genesis process --workspace library --provider codex --workers 8 --adaptive-batching` uruchamia [równoległą ekstrakcję](docs/process.md#równoległe-partie-jednego-dokumentu) z podziałem trudnych partii i wznowieniem z lokalnej pamięci.

Uruchom `genesis status --workspace library --watch` w drugim terminalu. Klawisz `b` otwiera [mapę pojedynczych partii](docs/process.md#mapa-partii) i listę aktywnych wywołań. Strzałkami wybierasz dokument, a `Enter` rozwija szczegóły. Klawisz `a` prosi AI o ułożenie paneli, `l` przywraca lokalny układ, a `q` zamyka podgląd. [Instrukcja TUI i A2UI](docs/process.md#podgląd-w-terminalu) opisuje też strumienie `--json` i `--a2ui`.

`add` zapisuje [osadzone obrazy](docs/media.md) w `library/documents/book/media/`. Dla książki dodanej wcześniej użyj `genesis project media book --workspace library`. Opcjonalny `genesis-media` dopasowuje obrazy do nagłówków i podpisów na podstawie samego tekstu.

Po analizie otwórz `library/documents/book/index.md`. Indeks prowadzi do sekcji, pełnego tekstu, struktury i raportu walidacji. Jeśli książka była analizowana starszą wersją Genesis, odtwórz ten katalog bez użycia AI poleceniem `genesis project markdown book --workspace library`.

Po zbudowaniu struktury poproś agenta o użycie `genesis-knowledge` dla książki. Otwórz `library/knowledge/index.md`, żeby przejrzeć artefakty i ich powiązania ze źródłami. Opcjonalny `genesis-crosscheck` oferuje kontrolę pełną (`strict`) lub selektywną (`adaptive`).

`genesis knowledge review <change-sha256> --auto --workspace library` zleca AI rozstrzygnięcie kolizji nazw i zatwierdza propozycję. [Historia decyzji i korekty](docs/knowledge.md#sprawdzenie-i-zmiana-decyzji) pozostają dostępne przez `review` i `review --override`.

Zatwierdzenie tworzy `library/projections/index.md`. W starszym workspace uruchom raz `genesis project knowledge --workspace library`. Polecenia `search` i `context` działają lokalnie. `ask` zleca dostawcy AI zaplanowanie wyszukiwania i odpowiedź z cytatami. W otwartej sesji agenta możesz skorzystać ze skilla `genesis-ask`. Do porównań z kolejnymi rundami poszukiwań i osobną recenzją twierdzeń służą [`research`](docs/research.md) oraz skill `genesis-research`.

```bash
genesis search "zegarek" --workspace library
genesis context "zegarek" --budget 1200 --workspace library
genesis ask "Kto nosi zegarek i co się z nim dzieje?" --workspace library
genesis research "Porównaj oba zegarki i sprawdź, do kogo należą." --workspace library --trace
```

- [Pytania z cytatami](docs/ask.md) · [Porównanie trzech książek w demo1](docs/demo1-queries.md)
- [Nawigacja po wiedzy, budżet kontekstu i projekcje w Go](docs/navigation.md)
- [Analiza artefaktów, kontrola i zatwierdzanie](docs/knowledge.md)
- [Indeks implementacji i polecenia](docs/README.md)
- [Historia Git, migracja i przywracanie](docs/git.md)
- [Skille i integracja z przyciskami](docs/agents.md)
- [Genesis Knowledge Schema v1](docs/GenesisSchemas/README.md)
- [Historia zmian](CHANGELOG.md)
