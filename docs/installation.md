# Instalacja i pierwszy start Genesis

Archiwa i sumy kontrolne znajdziesz po publikacji w [GitHub Releases](https://github.com/nestai-tools/genesis/releases). Po instalacji sprawdź wersję przez `genesis version`. [Instrukcja wydawnicza](https://github.com/nestai-tools/genesis/blob/main/docs/releases.md) opisuje pobranie konkretnej wersji do własnej aplikacji.

Genesis działa w terminalu na Linuxie, Windowsie i macOS. Wybierz archiwum odpowiednie dla systemu i procesora. Gotowy program możesz uruchomić z rozpakowanego katalogu. Git jest potrzebny do utworzenia workspace i zapisywania historii. Do pracy z plikami nie potrzebujesz Dockera ani konta AI.

## Windows

Pobierz `genesis-windows-amd64.zip` dla komputera z procesorem Intel lub AMD albo `genesis-windows-arm64.zip` dla Windows na ARM. Zainstaluj Git for Windows. Otwórz PowerShell w katalogu z pobranym archiwum.

```powershell
Get-FileHash .\genesis-windows-amd64.zip -Algorithm SHA256
Expand-Archive .\genesis-windows-amd64.zip -DestinationPath .\Genesis
cd .\Genesis
.\install.ps1
genesis doctor
genesis setup
```

Porównaj skrót archiwum z `SHA256SUMS` od zaufanego wydawcy przed rozpakowaniem. Instalator sprawdza jeszcze sumę samego EXE. Domyślna lokalizacja to `%LOCALAPPDATA%\Programs\Genesis`. Skrypt aktualizuje PATH użytkownika i bieżącej sesji. Aby wybrać katalog i pominąć PATH, użyj `.\install.ps1 -InstallDir "$HOME\Tools\Genesis" -NoPath`. Gdy zasady PowerShell blokują skrypty, uruchom sprawdzony plik bezpośrednio przez `.\genesis.exe doctor` i `.\genesis.exe setup`. Zamknij uruchomione okna `watch` przed zastąpieniem EXE.

Do obsługi baz uruchom Docker Desktop z kontenerami linuksowymi. WSL i natywny Windows mają osobne katalogi użytkownika, rejestry i konfiguracje. Wybierz jedno środowisko do zarządzania wspólnym silnikiem Docker. Jeśli przechodzisz z WSL na Windows, zachowaj dotychczasowe hasła i wskaż ich plik przez `$env:GENESIS_INDEX_ENV`. Nie uruchamiaj dwóch niezależnych instalacji na tych samych portach.

## macOS

Od wersji `v0.2.9` pobierz `genesis-darwin-arm64.tar.gz` dla Maca z Apple Silicon (seria M) lub `genesis-darwin-amd64.tar.gz` dla Maca z procesorem Intel. Pobierz też `SHA256SUMS` z tego samego wydania. W Terminalu przejdź do katalogu z plikami. Poniższe polecenia dotyczą Apple Silicon. Na Intelu zamień `arm64` na `amd64`.

```bash
shasum -a 256 genesis-darwin-arm64.tar.gz
```

Porównaj wynik z wpisem dla tego archiwum w `SHA256SUMS`. Jeśli sumy się zgadzają, rozpakuj paczkę i uruchom instalator.

```bash
mkdir -p genesis-release
tar -xzf genesis-darwin-arm64.tar.gz -C genesis-release
./genesis-release/install.sh
export PATH="$HOME/.local/bin:$PATH"
genesis version
genesis doctor
genesis setup
```

Instalator sprawdza sumę programu i zapisuje go w `~/.local/bin`. Dla powłoki zsh w razie potrzeby dodaje ten katalog do PATH w `~/.zprofile`. Aby zainstalować program w katalogu aplikacji bez zmiany PATH, użyj `./genesis-release/install.sh --bin-dir "$HOME/aplikacja/bin" --no-path`. Do uruchomienia gotowej binarki nie potrzebujesz Go.

Wydania nie mają podpisu Apple Developer ID ani poświadczenia Apple. Jeśli macOS zablokuje uruchomienie, sprawdź źródło pobrania i [zalecenia Apple](https://support.apple.com/pl-pl/102445).

## Linux

Dla ARM użyj nazwy z `arm64`. Sprawdź skrót pobranego archiwum względem sumy od zaufanego wydawcy. Rozpakuj je do osobnego katalogu.

```bash
sha256sum genesis-linux-amd64.tar.gz
mkdir -p genesis-release
tar -xzf genesis-linux-amd64.tar.gz -C genesis-release
cd genesis-release
./install.sh
export PATH="$HOME/.local/bin:$PATH"
genesis doctor
genesis setup
```

Instalator sprawdza sumę pliku wykonywalnego, umieszcza go w `~/.local/bin` i w razie potrzeby dodaje tę ścieżkę do profilu powłoki. Wariant `./install.sh --bin-dir "$HOME/tools" --no-path` pozostawia wybór PATH użytkownikowi. Na Debianie lub Ubuntu możesz doinstalować Git i konwertery dokumentów poleceniem `sudo apt install git poppler-utils wv`. Do obsługi baz potrzebny jest działający lokalny Docker z wtyczką Compose.

## Wybór trybu

`genesis setup` pokazuje lokalne możliwości i podpowiedzi dotyczące brakujących narzędzi. Wybierz tryb strzałkami lub klawiszami 1–3. Klawisz P zmienia dostawcę AI. W trybie Full klawisz S włącza uruchomienie usług po zapisaniu, A włącza automatyczny start na żądanie. Enter zapisuje, Esc anuluje. Instalację oprogramowania systemowego i logowanie wykonujesz samodzielnie.

| Tryb | Zastosowanie | Polecenie bez interakcji |
| --- | --- | --- |
| Core | Git, import, Markdown, wyszukiwanie i projekcje plikowe. Wywołanie AI wymaga jawnego `--provider` lub użycia zewnętrznego agenta. | `genesis setup --mode core` |
| AI | Analiza przez zalogowany Codex CLI lub Claude Code. Domyślny tryb zgodny z wcześniejszymi wersjami. | `genesis setup --mode ai --provider codex --language pl` |
| Full | AI i indeksowanie nowych workspace w obu bazach. | `genesis setup --mode full --provider claude --start --auto-start` |

`--start` uruchamia usługi raz. `--auto-start` pozwala uruchomić je przy operacji korzystającej z indeksów. Domyślnie obie opcje są wyłączone. Wyłącz zapisany autostart poleceniem `genesis setup --mode full --auto-start=false`. Zmiana trybu na AI lub Core też wyłącza autostart. `genesis setup --show --json` pokazuje bieżące ustawienia. W razie niepowodzenia `--start` wybór pozostaje zapisany.

## Pierwszy projekt

Utwórz plik `notatki.md`, otwórz terminal w jego katalogu i wykonaj poniższe polecenia.

```bash
genesis init biblioteka
genesis add notatki.md --workspace biblioteka --id notatki
genesis history notatki --workspace biblioteka
genesis plan --workspace biblioteka
genesis status --workspace biblioteka
```

Do PDF potrzebne są `pdftotext` i `pdfimages` z Popplera. Do starszego DOC potrzebny jest `wvWare`. W razie braku konwertera zapisz dokument jako DOCX. Pliki tekstowe, EPUB i DOCX nie wymagają tych narzędzi.

Aby włączyć analizę, zaloguj wybrany program poleceniem `codex login` lub `claude auth login` i sprawdź `genesis doctor`. `genesis process --workspace biblioteka` przekazuje materiał do wybranego dostawcy i może automatycznie zatwierdzać propozycje. Postęp zobaczysz w drugim terminalu przez `genesis status --workspace biblioteka --watch`. Diagnostyka sprawdza lokalny status logowania bez wysyłania treści projektu do modelu.

## Usługi i praca bez baz

```bash
genesis services start
genesis services status
genesis services logs embeddings --tail 40
genesis services sync
genesis services restart
genesis services stop
```

Jeden projekt Compose o nazwie `genesis-indexes` obsługuje wszystkie lokalne workspace. Składa się z trzech kontenerów. PostgreSQL z pgvector i [rozszerzeniem ParadeDB](indexes.md#aktualizacja-do-indeksu-v5) nasłuchuje na 15432, Neo4j na 17474 i 17687, a Qwen3 na 18091. Porty są przypięte do 127.0.0.1. Pierwsze uruchomienie wymaga pobrania obrazów, bibliotek i wag modelu. Pliki Compose i instrukcje budowy są częścią binarki. `stop` zachowuje dane. `restart` odtwarza kontenery z zachowaniem wolumenów. Genesis korzysta wyłącznie z lokalnego gniazda Docker lub potoku Windows.

Full zapisuje chęć indeksowania przy tworzeniu nowego workspace. Dotychczasowe projekty zachowują własne ustawienia. Dla istniejącego projektu po przygotowaniu struktury uruchom `genesis project indexes --workspace biblioteka --backend both`. Możesz wskazać wyłącznie `neo4j` lub `pgvector`. Wyłączenie przez `genesis project indexes --workspace biblioteka --disable` usuwa także lokalne zlecenie synchronizacji.

Gdy usługi są niedostępne, `status` i `watch` sygnalizują `offline` albo `deferred`. Import, standardowy proces i odczyt Markdown mogą być kontynuowane. Zakres wyszukiwania semantycznego jest wtedy ograniczony. Genesis zachowuje opublikowaną generację i zapisuje zlecenie w `.genesis/index-pending.json`. `services start` i `restart` po uruchomieniu usług ponawiają zaległości z dostępnych, zarejestrowanych workspace. `services sync` ponawia je bez uruchamiania kontenerów. Zajęte projekty i projekty oczekujące na strukturę mogą pozostać w kolejce. Po zakończeniu analizy ponów `sync`. Jawne żądania grafu, audytu adaptive, budowy indeksów lub publikacji z wybranym backendem wymagają wskazanych usług.

## Pliki użytkownika

| Zawartość | Linux | macOS | Windows |
| --- | --- | --- | --- |
| `config.json` i prywatny `indexes.env` | `$XDG_CONFIG_HOME/genesis` lub `~/.config/genesis` | `~/Library/Application Support/genesis` | `%APPDATA%\genesis` |
| Rejestr projektów i rozpakowane pliki usług | `$XDG_DATA_HOME/genesis` lub `~/.local/share/genesis` | `$XDG_DATA_HOME/genesis` lub `~/.local/share/genesis` | `%LOCALAPPDATA%\genesis` lub jawny `XDG_DATA_HOME` |

Dostawca i język z ustawień są kopiowane do `genesis.init.json` podczas tworzenia projektu. Zmiany ustawień nie przepisują istniejących projektów. `GENESIS_INDEX_ENV` wskazuje inny plik z trzema sekretami usług. Zachowaj jego kopię poza repozytorium i ogranicz dostęp do swojego konta. Jeśli wolumeny już istnieją, a tego pliku brakuje, przywróć go przed ponownym startem. Program nie zastępuje istniejących haseł. Odinstalowanie polega na usunięciu pliku wykonywalnego i ewentualnego wpisu PATH. Dane i ustawienia pozostają na dysku.

## Budowanie ze źródeł

Do zbudowania programu potrzebny jest Go 1.25. Na Linuxie i macOS `make build` instaluje go w `~/.local/bin`. W PowerShell użyj `go build -o .\genesis.exe .\cmd\genesis`. Na maszynie wydawniczej z Go, Make i Pythonem 3 uruchom `make release`. W `dist/` powstanie sześć archiwów, ich sumy SHA-256 i rozpakowane katalogi instalatorów. Instalatory w katalogu źródłowym mogą również korzystać z tych katalogów.
