# Lokalne API Genesis

[API binarne `/v2`](flatbuffers.md#api-http) obsługuje te same akcje, role i ograniczenia dostępu. Poniższe przykłady tekstowe dotyczą `/v1`.

[Dokumentacja CLI](cli.md) · [Integracja Grantozy](grantoza.md) · [Projekcje dla wielu naborów](projection-designer.md) · [Kod serwera](../internal/adapters/api/server.go) · [Test od początku do końca](../deploy/test_serve.py)

`genesis serve` obsługuje lokalny backend aplikacji. Jeden proces może równocześnie prowadzić kilka projektów. Udostępnia HTTP z JSON, zadania w tle i zdarzenia Server-Sent Events (SSE). Wywołania trafiają do tych samych metod Go co polecenia terminalowe.

## Uruchomienie

[Etap H i akcje refine](refinement.md#pliki-i-integracja) obsługują kolejkę cytowanych fragmentów oraz niezależną recenzję. Token serwera nie pozwala zastąpić lokalnej decyzji człowieka o publikacji ani konfigurować ocen modeli.

```bash
genesis serve --port 7890
genesis serve --workspace PROJEKT_A --workspace PROJEKT_B
genesis serve --root ./calls --write
genesis serve --root ./calls --write --allow-ai
```

Każdy wiersz to osobny wariant. Wybrany wariant uruchom w pierwszym terminalu. `--root` wskazuje **istniejący katalog nadrzędny**, np. `grantoza2/calls`. Nie wywołuj `init` na samym katalogu nadrzędnym.

| Opcja | Działanie |
| --- | --- |
| `--port` | Domyślnie 7890. Wartość 0 pozwala systemowi wybrać wolny port. Serwer wypisuje adres po otwarciu gniazda. |
| `--workspace nazwa` | Ogranicza dostęp do podanych aliasów w rejestrze użytkownika. Można powtarzać. |
| `--root DIR` | Ogranicza widoczność do zarejestrowanych projektów bezpośrednio pod tym katalogiem. Wyklucza `--workspace`. W połączeniu z `--write` pozwala tworzyć nowe projekty. |
| `--write` | Włącza zapis, import, przetwarzanie i budowę projekcji. Bez tej opcji API służy do odczytu i nie uruchamia automatycznie Dockera. |
| `--allow-ai` | Wymaga `--write`. Umożliwia wywołanie skonfigurowanego Codexa lub Claude'a na jawne żądanie z `"ai":true`. Dane mogą trafić do dostawcy i zużyć limit konta. |

Bez `--root` i `--workspace` widoczne są wszystkie dostępne projekty w rejestrze. W Grantozie zalecamy zawężenie dostępu przez `--root`. Serwer nasłuchuje tylko na `127.0.0.1`. Ctrl+C kończy działanie i anuluje aktywne zadania.

## Połączenie z aplikacji

Każde żądanie wymaga nagłówka `Authorization: Bearer <token>`. Serwer domyślnie tworzy losowy token i wypisuje ścieżkę do tymczasowego pliku w katalogu konfiguracji użytkownika. Usuwa go przy zwykłym zamknięciu. Po awaryjnym zakończeniu osierocony plik można usunąć. Nowy proces generuje nowy token.

Jeśli Grantoza sama uruchamia proces, może przekazać mu losowy `GENESIS_SERVE_TOKEN` w środowisku potomnym. Wybierz 32–512 drukowalnych znaków ASCII bez spacji, np. 32 losowe bajty zapisane szesnastkowo. Nie umieszczaj tokenu w adresach, historii poleceń, repozytorium lub kodzie przeglądarki. Aplikacja powinna przechowywać go po stronie backendu i udostępniać frontendowi wyłącznie potrzebne operacje. API odrzuca nagłówek `Origin` i obce wartości `Host`. Jeden token oznacza jeden poziom uprawnień do wszystkich wybranych projektów. Używaj zaufanych workspace i osobnego procesu dla każdej granicy dostępu.

W drugim terminalu Bash ustaw adres i wskaż plik wyświetlony przy starcie.

```bash
API=http://127.0.0.1:7890/v1
TOKEN_FILE=/sciezka/z/terminala/serve-123.token
auth="Authorization: Bearer $(cat "$TOKEN_FILE")"
curl -fsS -H "$auth" "$API/health"
curl -fsS -H "$auth" "$API/workspaces"
```

W PowerShell użyj odpowiedniej ścieżki Windows.

```powershell
$api = 'http://127.0.0.1:7890/v1'
$token = (Get-Content -Raw -LiteralPath 'C:\sciezka\serve-123.token').Trim()
$headers = @{ Authorization = "Bearer $token" }
Invoke-RestMethod "$api/health" -Headers $headers
Invoke-RestMethod "$api/workspaces" -Headers $headers
```

## Przykład naboru

Poniższy przykład zakłada serwer z `--root ./calls --write`, wolny alias `nabor-x` i dostępny lokalnie plik `regulamin.pdf`.

```bash
curl -fsS -H "$auth" --json '{"name":"nabor-x","profiles":["grants"]}' "$API/workspaces"
ws="$API/workspaces/nabor-x"
curl -fsS -H "$auth" -H 'Content-Type: application/octet-stream' \
  --data-binary @regulamin.pdf "$ws/documents?id=regulamin&filename=regulamin.pdf&tag=nabor&tag=regulamin"
curl -fsS -H "$auth" "$ws/plan"
curl -fsS -H "$auth" --json '{"action":"project.list"}' "$ws/actions"
```

Import przez `POST /workspaces/{ws}/documents` zapisuje oryginał i tekst w `sources/regulamin/content.md`. Zarówno import, jak i odczyt planu działają bez AI.

Profil `grants` korzysta z istniejących definicji, np. z `grantoza2/.genesis/projections/`. Samo utworzenie naboru nie projektuje formularza. Zobacz [stan wdrożenia Grantozy](grantoza.md).

### Analiza w tle

Do poniższej operacji potrzebny jest również `--allow-ai`. Ustawienie `"until":"structure"` zleca podział na sekcje, publikację Markdown i aktualizację SQLite. Użyj `"until":"knowledge"`, żeby przygotować również propozycje do przeglądu. Po usunięciu pola `until` pełny przebieg [obejmie zaległą pracę w całym projekcie](process.md#dodawanie-dokumentów) i automatycznie zatwierdzi bieżące propozycje.

```bash
curl -fsS -H "$auth" --json \
  '{"action":"process","ai":true,"input":{"until":"structure","workers":4}}' \
  "$ws/runs"
```

W odpowiedzi `202 Accepted` odczytaj `id` lub nagłówek `Location`. Identyfikator HTTP jest odrębny od wewnętrznego `progress.run_id`. Użyj identyfikatora HTTP w poniższych adresach.

```bash
id=IDENTYFIKATOR_Z_ODPOWIEDZI
curl -N -H "$auth" "$API/runs/$id/events"
curl -fsS -H "$auth" "$API/runs/$id"
```

Strumień wysyła `event: progress` z bieżącym stanem, a na końcu `event: finished` i zamyka połączenie. Szczegóły etapu są w `progress`, o ile dana akcja raportuje postęp. Wynik pobierz z pola `result` w odpowiedzi `GET /runs/{id}`. Szybka operacja może zakończyć się przed pierwszym połączeniem. Ponowne połączenie zwraca najnowszy stan. Zdarzenia pośrednie mogą zostać połączone. Rozłączenie klienta nie przerywa zadania.

Na działającym etapie, który obsługuje sterowanie, możesz zmienić limit workerów albo zgłosić pauzę i wznowienie. Zmiany wchodzą w życie w punktach kontrolnych. Ostatnie polecenie w przykładzie anuluje zadanie.

```bash
curl -fsS -H "$auth" --json '{"workers":8}' "$API/runs/$id/control"
curl -fsS -H "$auth" --json '{"paused":true}' "$API/runs/$id/control"
curl -fsS -H "$auth" --json '{"paused":false}' "$API/runs/$id/control"
curl -fsS -H "$auth" -X DELETE "$API/runs/$id"
```

### Projekcja bez wywoływania AI

```bash
curl -fsS -H "$auth" --json '{"action":"project.build","input":{"name":"knowledge"}}' "$ws/actions"
curl -fsS -H "$auth" --json '{"action":"project.read","input":{"name":"knowledge","path":"index.md"}}' "$ws/actions"
```

W `project.read` pole `path` identyfikuje wynik opublikowanej projekcji. Dla zapytań wybierz np. `{"action":"retrieve","input":{"query":"koszty kwalifikowane","limit":8}}`. Przy wywołaniu bez `ai` akcje wspierające wymianę z agentem mogą zwrócić `task` i `ticket`. Po wykonaniu pracy przez zewnętrznego agenta odeślij `input.ticket` i `input.answer` zgodnie z [trybem agentowym](cli.md#tryb-agentowy). Zakończenie żądania HTTP może oznaczać oczekiwanie na kolejny krok agenta. Sprawdź również `result.status`.

## Odczyt w trakcie analizy

Dla [lokalnego wyszukiwania Markdown](markdown.md) ustaw `markdown` w akcji `retrieve`, `context` lub `ask`. Do odczytu fragmentów, nagłówków (`outline`) i wierszy (`rg`) wystarczy serwer w trybie odczytu. Akcje `ask` i `project.sqlite` wymagają `--write`. Odpowiedź generowana przez dostawcę wymaga dodatkowo `--allow-ai` i `"ai":true`. Bez tego ostatniego pola `ask` przygotowuje zadanie dla agenta. W `ask` pole `expected_sources` wiąże pytanie z [konkretnymi wydaniami](markdown.md#kontrola-wydania).

```bash
curl -fsS -H "$auth" --json '{"action":"retrieve","input":{"query":"koszty dojazdu","markdown":true}}' "$ws/actions"
curl -fsS -H "$auth" --json '{"action":"ask","input":{"query":"Kiedy złożyć raport?","markdown":true}}' "$ws/actions"
```

## Adresy API v1

Wszystkie poniższe adresy mają prefiks `/v1`. `{ws}` jest zakodowanym w URL aliasem projektu.

| Metoda i ścieżka | Zawartość |
| --- | --- |
| `GET /health` | Wersja i uprawnienia bieżącego procesu. |
| `GET /actions` | Katalog dostępnych akcji z wymaganymi i opcjonalnymi polami `input`. |
| `GET /workspaces` | Dostępne workspace, po uwzględnieniu filtrów serwera. |
| `POST /workspaces` | Nowy katalog i alias `name`, opcjonalna lista `profiles`. Nazwa zaczyna się literą ASCII lub cyfrą, dalej dopuszcza też `-` i `_`, maksymalnie 96 znaków. Istniejącego katalogu nie zastępuje. |
| `GET /workspaces/{ws}/documents` | Lista dokumentów. |
| `POST /workspaces/{ws}/documents` | Treść jednego pliku jako bajty. Parametry URL `id` i `filename` są wymagane. `tag` można powtarzać. Limit 128 MiB. |
| `GET /workspaces/{ws}/status` oraz `GET /workspaces/{ws}/plan` | Stan i kolejka kroków. |
| `GET /workspaces/{ws}/events` | Ciągły SSE `status` według tych samych zasad co `status --watch`. Obejmuje również procesy uruchomione z CLI. |
| `POST /workspaces/{ws}/actions` | Synchroniczna operacja `{"action":"…","input":{…},"ai":false}`. |
| `POST /workspaces/{ws}/runs` | Ten sam format, operacja w tle. Długie przebiegi warto uruchamiać tędy. |
| `GET /runs` oraz `GET /runs/{id}` | Lista i szczegółowy wynik zadań tego procesu HTTP. |
| `GET /runs/{id}/events` | SSE do końca danego zadania. |
| `POST /runs/{id}/control` | Pojedyncza zmiana `paused` lub `workers` od 1 do 32. |
| `DELETE /runs/{id}` | Żądanie anulowania. Nie cofa opublikowanych zmian. |

Żądania JSON przyjmują `Content-Type: application/json` i maksymalnie 8 MiB. Akcje są jawnie dopuszczane przez serwer. Pola `root` i `directory`, dowolne polecenia powłoki, administracja Dockerem i rejestrowanie ścieżek zdalnie są niedostępne. Limit wynosi 8 równoległych zadań w tle i 12 strumieni SSE. Po 10 sekundach ciszy połączenie podtrzymuje komentarz SSE.

Serwer dopuszcza jeden zapis wiedzy na projekt. [Instancje projekcji](instances.md#aplikacja-i-prywatność) mają osobną kontrolę rewizji, więc długotrwała ocena jednego wniosku nie blokuje edycji pozostałych. HTTP udostępnia instancje z `.genesis/instances/`, w tym ich historię i pola prywatne. Lokalne repozytoria `instances/<id>/` są wyłączone z API. Ogranicz dostęp do tokenu i zakres serwera.

Serwer przechowuje w pamięci maksymalnie 32 zadania, do 16 MiB wyniku na każde. Po restarcie sprawdź stan workspace i w razie potrzeby ponów `process`. Zapisane na dysku dokumenty, postęp i zatwierdzone wyniki zachowują reguły CLI. Stany zadania obejmują `running`, `complete`, `failed`, `blocked` oraz `cancelled`. API sygnalizuje błędy m.in. kodami `400` dla parametrów, `401` dla tokenu, `403` dla zakresu uprawnień, `404` dla niedostępnego projektu lub zadania, `409` dla konfliktu, `413` dla rozmiaru, `422` dla błędu wykonania i `429` lub `503` dla przeciążenia.
