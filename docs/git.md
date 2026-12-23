# Historia Git w Genesis

Jeden workspace ma jedno lokalne repozytorium. Przechowuj je w katalogu projektu. Kod silnika, inne workspace i prywatne [instancje projekcji](instances.md#osobne-repozytorium-instancji) mają osobne historie. Wszystkie opisane operacje działają lokalnie. Genesis nie tworzy zdalnego repozytorium i nie wykonuje `push`.

## Kiedy użyć bezpośrednio Gita

Historią workspace, tagami i gałęziami zarządza Git. Z innego katalogu użyj np. `git -C library log --oneline`. Genesis ułatwia wyszukiwanie wydań po ID dokumentu i numerze rewizji.

| Zadanie | Git | Co dodatkowo robi Genesis |
| --- | --- | --- |
| Historia projektu | `git log --oneline` | `genesis history book` zbiera zmiany i analizy wskazanego dokumentu. |
| Odczyt wydania | `git show <commit>:sources/book/content.md` | `genesis show book --revision 2` wyszukuje commit po numerze wydania. |
| Porównanie | `git diff <commit-a> <commit-b> -- sources/book/content.md` | `genesis diff book --from 1 --to 2` wybiera pliki i commity dla dwóch wydań. |

## Co trafia do commita

| Czynność | Zapis |
| --- | --- |
| `init` w nowym katalogu | Konfiguracja, domyślny `.gitignore`, katalog akcji oraz pliki agentów utworzone przez Genesis |
| [Profile dziedzinowe](profiles.md) | Definicje, wersje, cytaty i decyzje w `schemas/`. Uzupełnienia dawnych dokumentów trafiają do przeglądu wiedzy. |
| Odświeżenie skilli | Zmienione pliki zarządzane przez instalator |
| `add` z nową zawartością | Oryginał, ekstrakcja, Markdown i metadane aktualnego wydania oraz wycofanie widoku poprzedniej rewizji |
| `add` z nowymi tagami dla znanej treści | Zmieniony `metadata.json`, przy zachowaniu aktualnego wydania |
| Ukończone `analyze --stage structure` | Sprawdzona struktura w `projection-inputs/` oraz widok `documents/<id>/` w tym samym commicie |
| Ukończone `analyze --stage knowledge` | Propozycja w `knowledge/changes/`, jej podgląd w `knowledge/reviews/` i indeks wiedzy |
| `knowledge crosscheck --submit` | Sprawdzony raport i odnośnik w indeksie |
| `knowledge revise` | Kolejna propozycja, karty oraz zapis zastosowanych korekt |
| `knowledge accept` | Zatwierdzone artefakty, wzmianki, twierdzenia, relacje, dowody, karty i decyzje recenzenta |
| `knowledge review --auto` | Zatwierdzona propozycja wraz z rozstrzygnięciami, cytatami i uzasadnieniami AI |
| `knowledge review --override` | Korekta decyzji, jej uzasadnienie oraz wszystkie zmienione i wycofane rekordy i karty |
| `project markdown` | Zmiany w `documents/<id>/`, np. przy pierwszym odtworzeniu widoku w starszym projekcie. Identyczny wynik zachowuje bieżący commit |
| `project knowledge` | Zmienione strony i manifest w `projections/`. Zatwierdzanie, korekty tożsamości i zmiana wydania aktualizują zależne projekcje w tym samym commicie |
| Odpowiedź częściowa, identyczny import | Bez nowego commita |

Wersjonowany [widok Markdown](GenesisSchemas/projection/README.md) jest dostępny po sklonowaniu i przełączeniu gałęzi w `documents/<id>/index.md`. Pliki operacyjne i odpowiedzi z poszczególnych partii pozostają w `.genesis/`. Samo zapisanie propozycji w Git nie zatwierdza wiedzy. Historia nie zastępuje niezależnej kopii zapasowej.

## Rewizja dokumentu i stan workspace

Pod `sources/<id>/` znajduje się jedno wydanie. `revision.number` oznacza wydanie treści. Commit oznacza stan całego projektu. Wiele commitów może dotyczyć tego samego wydania. Tagi `--tag` służą do wyszukiwania dokumentów. `git tag` nadaje nazwę konkretnemu commitowi Git.

```bash
genesis init library
genesis add ./edition-1.epub --workspace library --id book --tag literature
git -C library tag before-update
genesis add ./edition-2.epub --workspace library --id book
git -C library log --oneline
genesis history book --workspace library --json
genesis diff book --from 1 --to 2 --workspace library --json
genesis show book --revision 1 --part extraction --workspace library
```

`history <id>` obejmuje zmiany metadanych i commity opisane przez Genesis dla tego dokumentu dostępne z bieżącej gałęzi. `diff` porównuje Markdown dwóch wydań, a przy braku Markdownu używa ekstrakcji. Wynik JSON zawiera oba identyfikatory commitów i tekst różnicy w `patch`.

`show` odczytuje historyczny plik bez zmiany katalogu roboczego. Domyślna część to `markdown`. Można wybrać `metadata`, `extraction` albo `original`. Dane binarne przekieruj do nowego pliku. Dla dowodu podaj również `--sha256` ze źródła, szczególnie gdy dwie gałęzie zawierają różne wydania o tym samym numerze.

```bash
genesis show book --revision 1 --part original --workspace library > ./copy-r1.epub
```

## Gałęzie, scalanie i przywracanie

Przed zmianą gałęzi sprawdź stan katalogu roboczego. Przykład zakłada, że wyjściowa gałąź to `main` i automatyczny zapis analiz jest włączony.

```bash
cd library
git status --short --branch
git switch -c analysis/experiment
genesis analyze book --stage structure --provider codex
git switch main
git merge analysis/experiment
```

W razie konfliktu stan scalania pozostaje w Git. Przed kolejnym importem zakończ albo anuluj scalanie. Po połączeniu trzeba jeszcze ocenić sens twierdzeń i tożsamości obiektów.

Do odczytu pojedynczego wydania bez zmiany plików użyj `genesis show book --revision 1`. Aby pracować na całym wcześniejszym stanie w osobnej gałęzi, użyj `git switch -c review/before-update before-update`. Polecenie `git restore` zmienia wybrane pliki w katalogu roboczym lub indeksie i samo nie tworzy commita. Po zmianie gałęzi możesz odtworzyć widok przez `genesis project markdown book`, jeśli w wybranym stanie istnieje struktura.

## Automatyczny zapis i migracja

Nowy katalog zakładany przez Genesis domyślnie korzysta z automatycznych commitów. Nowy workspace utworzony w już istniejącym repozytorium Git zaczyna w trybie ręcznym. Ustawienie znajduje się w `genesis.init.json`.

```json
{
  "git": {
    "auto_commit": false
  }
}
```

To fragment konfiguracji. Zachowaj pozostałe pola. W starszych workspace bez sekcji `git` domyślnie działa automatyczny zapis. W trybie ręcznym zatwierdź pliki pierwszego wydania przed zastąpieniem ich kolejnym. `history`, `show` i `diff` czytają zapisane commity.

Genesis używa osobnego indeksu do automatycznych commitów i aktualizuje tylko objęte nimi ścieżki w indeksie roboczym. Przy lokalnych zmianach pliku, który operacja miałaby zastąpić, zapis jest wstrzymywany. Git korzysta z ustawionej tożsamości użytkownika. Jeśli jej brakuje, polecenie używa lokalnej tożsamości `Genesis <genesis@localhost>` bez zmiany konfiguracji globalnej.

Przy dużej liczbie plików Genesis sprawdza zmiany w mniejszych grupach. Do zapisu przekazuje Gitowi dokładne nazwy plików przez standardowe wejście. Dzięki temu nawet dziesiątki tysięcy kart i rekordów mogą trafić do jednego commita bez przekroczenia systemowego limitu argumentów. Genesis sprawdza reguły ignorowania nowych plików przed zapisem.

Po aktualizacji wykonaj `genesis init <directory>`. Dla starego układu `sources/<id>/revisions/<sha256>/` migracja wymaga automatycznego zapisu. Sprawdza pliki oryginalne, odtwarza kolejne wydania w osobnych commitach i porównuje zapisane obiekty Git z plikami przed usunięciem starych kopii. Zachowuje numery wydań oraz aktualny zestaw tagów. Dawny format nie zawierał dat zmian tagów, więc commity migracji opisują stan w chwili przenoszenia. W razie przerwania ponów `init`.

[Kod zapisu Git](../internal/workspace/git.go) · [Migracja](../internal/workspace/migrate.go) · [Odczyt historii](../internal/workspace/history.go) · [Testy](../internal/workspace/git_test.go)
