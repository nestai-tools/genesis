# Wydawanie Genesis na GitHubie

[Instalacja](installation.md) · [API dla aplikacji](serve.md) · [Workflow](../.github/workflows/release.yml) · [Skrypt pakowania](../deploy/package.py)

W repozytorium `nestai-tools/genesis` przechowujemy kod, instalatory i konfigurację procesu wydawniczego. Gotowe archiwa użytkownik pobiera z [GitHub Releases](https://github.com/nestai-tools/genesis/releases). Każde wydanie jest powiązane z tagiem Git. [Dokumentacja wydań GitHuba](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases) opisuje dostęp do plików i powiązanie z historią kodu.

## Pierwsze wydanie

1. Wypchnij sprawdzone zmiany na `main`. Sprawdź, czy commit obejmuje `.github/workflows/release.yml`, `deploy/package.py`, `deploy/test_serve.py`, `install.sh`, `install.ps1`, dokumentację i nowe pliki Go. `dist/` i lokalne binarki są ignorowane przez Git. Hasła, pliki tokenów oraz katalogi z dokumentami powinny pozostać lokalne.
2. W GitHubie otwórz **Actions → Genesis release → Run workflow** i wybierz `main`. Ta próba wykonuje testy i buduje paczki. Po udanym przebiegu pobierz artefakt `genesis-packages` z podsumowania. Przy ręcznym uruchomieniu zadanie `publish` jest zawsze pomijane. Do wyświetlenia przycisku potrzebny jest [workflow na domyślnej gałęzi](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow).
3. Sprawdź, czy lokalny HEAD wskazuje przetestowany commit. Poniższe polecenia pokazują stan drzewa, identyfikator lokalny i aktualny identyfikator zdalnej gałęzi.

```bash
git status --short
git fetch origin --tags
git rev-parse HEAD
git rev-parse origin/main
```

4. Dla pierwszego stabilnego wydania w tym przykładzie wybieramy `v0.1.0`. Jeśli ta wersja już istnieje, wybierz nową. Po sprawdzeniu commita wykonaj dwa polecenia.

```bash
git tag -a v0.1.0 -m "Genesis v0.1.0"
git push origin v0.1.0
```

5. Poczekaj na powodzenie zadań `build`, `windows`, obu wariantów `macos` i `publish` w Actions. Otwórz [listę wydań](https://github.com/nestai-tools/genesis/releases). Sprawdź siedem załączników wymienionych poniżej. GitHub może dodatkowo pokazać automatyczne archiwa kodu źródłowego.

## Pliki i wersje

| Załącznik | Zastosowanie |
| --- | --- |
| `genesis-windows-amd64.zip` | Windows Intel i AMD, `genesis.exe` i `install.ps1` |
| `genesis-windows-arm64.zip` | Windows ARM64 |
| `genesis-linux-amd64.tar.gz` | Linux Intel i AMD oraz WSL x64, `genesis` i `install.sh` |
| `genesis-linux-arm64.tar.gz` | Linux ARM64 |
| `genesis-darwin-amd64.tar.gz` | macOS Intel, `genesis` i `install.sh` |
| `genesis-darwin-arm64.tar.gz` | macOS Apple Silicon, `genesis` i `install.sh` |
| `SHA256SUMS` | Sumy SHA-256 sześciu archiwów |

Każde archiwum zawiera też instrukcję `INSTALL.md`, plik [`LICENSE`](../LICENSE) z tekstem licencji Apache 2.0 oraz sumy kontrolne rozpakowanych plików w `SHA256SUMS`. Polecenie `genesis version` wyświetla tag wydania. Lokalne kompilacje mają wersję `dev`. Ręczne próby w Actions używają `dev-<commit>`.

- Zwykłe wydanie ma tag `vX.Y.Z`. Przykładowo poprawka po `v0.1.0` może nosić numer `v0.1.1`.
- Tagi `v0.2.0-alpha.1`, `v0.2.0-beta.1` i `v0.2.0-rc.1` publikują wersje testowe z flagami `--prerelease --latest=false`. Pozostawiają bieżący odnośnik do stabilnego wydania.
- Wypchnięcie gałęzi z kodem nie publikuje plików. Wypchnięcie tagu `v*` uruchamia weryfikację jego nazwy. Nieprawidłowa nazwa zatrzymuje przebieg.
- Jeśli wydanie już istnieje, użyj nowego numeru. Automat nie podmienia plików istniejącego wydania.

## Jak pobierać z Grantozy 2

Dla aplikacji przypnij sprawdzoną wersję i skrót archiwum w konfiguracji wydawniczej Grantozy. Dzięki temu wszyscy użytkownicy danej wersji aplikacji dostaną ten sam silnik. Aplikacja może uruchomić dołączoną binarkę przez [`genesis serve`](serve.md) i sprawdzić `version` w `GET /v1/health`.

Przykład dla Linuxa x64 po opublikowaniu `v0.1.0`. GitHub CLI obsługuje też prywatne repozytorium, gdy użytkownik ma dostęp i jest zalogowany.

```bash
gh release download v0.1.0 --repo nestai-tools/genesis \
  --pattern genesis-linux-amd64.tar.gz --pattern SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
mkdir -p engine
tar -xzf genesis-linux-amd64.tar.gz -C engine
./engine/genesis version
```

Przykład dla Windows x64 w PowerShell.

```powershell
gh release download v0.1.0 --repo nestai-tools/genesis --pattern genesis-windows-amd64.zip --pattern SHA256SUMS
if ($LASTEXITCODE) { throw 'Download failed' }
$archive = 'genesis-windows-amd64.zip'
$hash = (Get-FileHash $archive -Algorithm SHA256).Hash
if ((Get-Content SHA256SUMS) -notcontains "$hash  $archive") { throw 'Checksum mismatch' }
Expand-Archive $archive -DestinationPath engine
.\engine\genesis.exe version
```

Dla strony pobierania przeznaczonej dla ludzi można podać [najnowsze stabilne wydanie](https://github.com/nestai-tools/genesis/releases/latest) lub [bezpośredni adres ZIP dla Windows x64](https://github.com/nestai-tools/genesis/releases/latest/download/genesis-windows-amd64.zip). Te odnośniki wymagają opublikowania odpowiedniego wydania. GitHub opisuje [adresy konkretnych plików](https://docs.github.com/en/repositories/releasing-projects-on-github/linking-to-releases).

## Co robi automat

1. Ubuntu sprawdza tag oraz zależności Go, wykonuje `go vet ./...`, `go test -race ./...` i `make release`. Sprawdza sumy archiwów, numer wersji oraz [test HTTP i SSE](../deploy/test_serve.py) na Linuxie x64.
2. Runner Windows pobiera te same paczki i sprawdza instalator, wersję, import, status oraz lokalne API na Windows x64.
3. Na [runnerach macOS](https://docs.github.com/en/actions/reference/runners/github-hosted-runners) z Apple Silicon i Intelem workflow sprawdza sumy archiwów i rozpakowanych plików, instalację, architekturę, wersję, konfigurację Core oraz lokalne API. Na Apple Silicon sprawdza też podpis ad hoc utworzony przez linker Go. Paczki macOS powstają na Ubuntu bez podpisu Developer ID i poświadczenia Apple.
4. Po udanych testach zadanie publikacji otrzymuje `contents: write`. Pobiera te same pliki, weryfikuje sumy i porównuje commit bieżącego tagu ze źródłem kompilacji. [`gh release create`](https://cli.github.com/manual/gh_release_create) korzysta z `--verify-tag` oraz `--generate-notes`. Do publikacji w tym repozytorium workflow używa wbudowanego tokenu GitHuba.

W ustawieniach repozytorium ogranicz tworzenie i zmianę tagów `v*` do uprawnionych osób. Jeżeli organizacja ogranicza dozwolone akcje lub zapis tokenem workflow, sprawdź jej zasady przed wydaniem. Akcje są przypięte do pełnych identyfikatorów commitów zgodnie z [zaleceniami GitHub Actions](https://docs.github.com/en/actions/security-for-github-actions/security-guides/security-hardening-for-github-actions).

Sumy kontrolne pozwalają wykryć zmianę pliku względem manifestu. Wydania nie zawierają podpisu Authenticode. Przy automatycznej dystrybucji sprawdzaj oczekiwany skrót również względem wartości zapisanej po stronie aplikacji.
