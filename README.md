# Genesis

Lokalny silnik do wersjonowania dokumentów, budowania ich indeksu z pomocą AI i proponowania wiedzy powiązanej z cytatami.

```bash
make build
genesis init library
genesis add ./book.epub --workspace library --id book --tag literature,epub
genesis list --workspace library
genesis history book --workspace library
git -C library log --oneline
genesis skills
```

`make build` wymaga Go 1.25 i instaluje program w `~/.local/bin`. Genesis używa lokalnego Gita do wersjonowania workspace. Po aktualizacji starszego katalogu ponów `genesis init <directory>`, aby przenieść wydania do historii Git. Import PDF korzysta z `pdftotext` i `pdfimages` z pakietu Poppler, a DOC z `wvWare`. Dla analizy otwórz sesję agenta w katalogu `library` i poproś o użycie `genesis-structure` na dokumencie `book`. Możesz również wybrać dostawcę z CLI.

`add` zapisuje [osadzone obrazy](docs/media.md) w `library/documents/book/media/`. Dla książki dodanej wcześniej użyj `genesis project media book --workspace library`. Opcjonalny `genesis-media` dopasowuje obrazy do nagłówków i podpisów na podstawie samego tekstu.

Po analizie otwórz `library/documents/book/index.md`. Indeks prowadzi do sekcji, pełnego tekstu, struktury i raportu walidacji. Jeśli książka była analizowana starszą wersją Genesis, odtwórz ten katalog bez użycia AI poleceniem `genesis project markdown book --workspace library`.

Po zbudowaniu struktury poproś agenta o użycie `genesis-knowledge` dla książki. Otwórz `library/knowledge/index.md`, żeby przejrzeć artefakty i ich powiązania ze źródłami. Opcjonalny `genesis-crosscheck` sprawdza każdą grupę artefaktów w każdym opracowanym dokumencie workspace.

`genesis knowledge review <change-sha256> --auto --workspace library` zleca AI rozstrzygnięcie kolizji nazw i zatwierdza propozycję. [Historia decyzji i korekty](docs/knowledge.md#sprawdzenie-i-zmiana-decyzji) pozostają dostępne przez `review` i `review --override`.

Zatwierdzenie tworzy `library/projections/index.md`. W starszym workspace uruchom raz `genesis project knowledge --workspace library`. Polecenia `search` i `context` działają lokalnie. `ask` zleca dostawcy AI zaplanowanie wyszukiwania i odpowiedź z cytatami. W otwartej sesji agenta możesz skorzystać ze skilla `genesis-ask`.

```bash
genesis search "zegarek" --workspace library
genesis context "zegarek" --budget 1200 --workspace library
genesis ask "Kto nosi zegarek i co się z nim dzieje?" --workspace library
```

- [Pytania z cytatami](docs/ask.md) · [Porównanie trzech książek w demo1](docs/demo1-queries.md)
- [Nawigacja po wiedzy, budżet kontekstu i projekcje w Go](docs/navigation.md)
- [Analiza artefaktów, kontrola i zatwierdzanie](docs/knowledge.md)
- [Indeks implementacji i polecenia](docs/README.md)
- [Historia Git, migracja i przywracanie](docs/git.md)
- [Skille i integracja z przyciskami](docs/agents.md)
- [Genesis Knowledge Schema v1](docs/GenesisSchemas/README.md)
- [Historia zmian](CHANGELOG.md)
