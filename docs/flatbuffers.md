# FlatBuffers w Genesis

Polecenia `--flatbuffers`, strumień postępu, API HTTP `/v2` i nowe rekordy `.gfb` używają formatu GNS1. Aplikacja nie musi najpierw tworzyć tekstowego dokumentu JSON. W [SQLite](markdown.md) adres pojedynczego bloku ma osobny, stały układ GMB1.

## Format GNS1

[Definicja tabeli](../internal/wire/message.fbs) opisuje rekurencyjną wartość typu `Value`. Nazwy pól odpowiadają nazwom używanym przez akcje Genesis. Pozwala to odczytać z jednej ramki kopertę akcji i następnie rozkodować jej wejście zgodnie z kontraktem wybranej operacji.

| Położenie | Znaczenie |
| --- | --- |
| Bajty 0–3 | Liczba pozostałych bajtów ramki jako `uint32` w porządku little-endian. |
| Bajty 4–7 | Przesunięcie tabeli głównej liczone od bajtu 4. |
| Bajty 8–11 | ASCII `GNS1`. |
| Tabela | `kind` wybiera null, wartość logiczną, liczbę całkowitą ze znakiem lub bez znaku, liczbę zmiennoprzecinkową, tekst, bajty, listę, obiekt lub liczbę dziesiętną z zachowaniem zapisu. |

`Object` zawiera dzieci o unikalnych nazwach, `Array` zachowuje kolejność i nie nadaje elementom nazw. Puste listy i `null` są rozróżniane. Format jest ogólny, więc przenosi również nazwy pól i znaczniki typów. Rozmiar i czas kodowania zależą od danych. Weryfikacja ramki i materializacja typów Go mają mierzalny koszt. [Pomiary](../benchmarks/markdown/README.md) obejmują osobno zapytanie CLI, odczyt przez Grantozę oraz kodowanie i dekodowanie w Go.

`GMB1` w [block.fbs](../internal/wire/block.fbs) przechowuje dokument, wydanie, sekcję, blok, fragment, początek i koniec zakresu, stronę i skrót tekstu. To pojedynczy obiekt w kolumnie BLOB, bez prefiksu długości GNS1. Kod odczytu sprawdza jego dane przed zwróceniem cytatu.

## CLI i aplikacja

```bash
genesis project sqlite --status --flatbuffers > stan.gfb
genesis retrieve --markdown --limit 5 --flatbuffers -- "koszty dojazdu" > trafienia.gfb
genesis status --watch --flatbuffers
```

Strumień `status --watch` składa się z kolejnych kompletnych ramek. Nie dziel go na wiersze ani na pojedyncze odczyty z potoku. Trzeba pobrać cztery bajty prefiksu, sprawdzić rozmiar i pobrać dokładnie tyle bajtów, ile wskazuje prefiks. Diagnostyka trafia na standardowe wyjście błędów.

Klient Grantozy znajduje się w `skills/grants/scripts/genesis_wire.py` w jej repozytorium. Po udostępnieniu tego katalogu przez `PYTHONPATH` można odczytać wynik i przygotować zapytanie.

```python
from pathlib import Path
import subprocess
from genesis_wire import decode, read_frame

state = read_frame(Path("stan.gfb"))
if state["total"] == state["documents"] and state["documents"]:
    packet = subprocess.check_output([
        "genesis", "ask", "--prepare", "--markdown", "--flatbuffers",
        "--expect-sources", state["source_set_sha256"], "--",
        "Kiedy upływa termin składania wniosków?",
    ])
    answer = decode(packet)
    print(answer.get("included_blocks", 0), answer.get("reason", ""))
```

`--prepare` nie wywołuje modelu. Po otrzymaniu zadania agent może zwrócić samą odpowiedź zapisaną jako GNS1 przez `--submit odpowiedz.gfb --ticket <ticket>` z tymi samymi ustawieniami. `genesis show --part ...` zawsze zwraca oryginalne bajty historycznego pliku.

## Klient Go

Zaimportuj `github.com/nestai-tools/genesis/protocol`. Publiczne funkcje `Marshal` i `Unmarshal` obsługują pojedynczy komunikat. `UnmarshalStrict` dodatkowo odrzuca obce pola. `Write` i `Read` służą do pracy z potokiem. Poniższy przykład odbiera kolejne stany z `io.Reader` w zmiennej `stream`. Limit w przykładzie dotyczy jednej ramki wraz z prefiksem.

```go
for {
    var state analysis.WorkspaceStatus
    err := protocol.Read(stream, 64 << 20, &state)
    if err == io.EOF { break }
    if err != nil { return err }
    fmt.Println(state.WorkspaceID, state.PlanAt)
}
```

Odczyt do `protocol.Element` daje widok na zweryfikowany bufor. Zachowaj jego bajty bez zmian, dopóki korzystasz z widoku. `Element.Decode` odczytuje wybrany typ. `Element.Frame` tworzy niezależny rekord. `protocol.Record` osadza rekord jako zagnieżdżoną wartość. `protocol.Payload` przechowuje odrębny plik jako bajty.

W [interfejsie instancji](instances.md) zmieniły się typy wartości formularzy. Do obiektu `instance.Scalar` trafiają tekst, `bool`, `json.Number` lub `nil`. W Go pole liczbowe o ustalonej precyzji odczytuj jako `json.Number`, w kliencie Grantozy jako `decimal.Decimal`. Kodowanie liczby zmiennoprzecinkowej typu `float64` używa osobnego typu `Real`.

## API HTTP

[Serwer Genesis](serve.md) obsługuje pod `/v2` te same zasoby i role co pod `/v1`. Przy wejściu strukturalnym ustaw `Content-Type: application/vnd.genesis.flatbuffers` i prześlij jedną ramkę obiektu. Limit takiego wejścia wynosi 8 MiB. Oryginał dokumentu w `POST .../documents` jest nadal przesyłany jako surowe bajty. Odpowiedzi akcji i ich błędy są ramkami GNS1. Strumień zdarzeń `/v2` zwraca kolejne ramki z polem `event` i opcjonalnym `data`. Sygnał utrzymania połączenia ma nazwę `heartbeat`.

Przykład używa serwera uruchomionego dla aliasu `library`, adresu bazowego `GENESIS_URL` bez końcowego ukośnika i tokenu serwera ze zmiennej środowiskowej.

```python
import os
from urllib.request import Request, urlopen
from genesis_wire import encode, decode

call = {"action": "retrieve", "input": {
    "query": "koszty dojazdu", "markdown": True, "limit": 5,
}}
request = Request(
    os.environ["GENESIS_URL"] + "/v2/workspaces/library/actions",
    data=encode(call),
    headers={
        "Authorization": "Bearer " + os.environ["GENESIS_SERVE_TOKEN"],
        "Content-Type": "application/vnd.genesis.flatbuffers",
    },
)
with urlopen(request, timeout=30) as response:
    result = decode(response.read())
print(len(result["hits"]))
```

## Istniejące projekty

- Nowe metadane źródeł, ekstrakcje, struktury, manifesty, propozycje, rekordy wiedzy, raporty i punkty wznowienia używają `.gfb`. Lokalny postęp znajduje się w `.genesis/progress.gfb`, a [plan podglądu](process.md) w `.genesis/watch-plan.gfb`. Wbudowane projekcje publikują `catalog.gfb` i `relations.gfb`.
- Genesis czyta dawny plik `.json`, jeżeli brak odpowiadającego mu rekordu `.gfb`. Uszkodzenie istniejącej ramki jest błędem. Oryginalne skróty odnoszą się do dokładnych bajtów historycznego rekordu.
- W starszym projekcie użyj `genesis project sqlite` do budowy indeksu bez edytowania źródeł. `genesis project knowledge --plan` pokazuje potrzebne zmiany w widokach. `genesis project knowledge` publikuje nowy manifest i aktualizuje odsyłacze. `genesis project validate --commit HEAD` porównuje odbudowy w tymczasowych katalogach, także dla starych wydań.
- W `doctor` wskaźniki `capabilities.sqlite` oraz `capabilities.ripgrep` dotyczą lokalnego wyszukiwania. Dostępność Neo4j sprawdzisz przez `capabilities.graph`. W `list.workspaces` pole `sqlite` oznacza obecność bazy, a `nodes` liczbę węzłów przypisanej generacji grafu.
- Wcześniejszy program może nie odczytać nowo zapisanych wydań. Przed zmianą programu zachowaj kopię projektu, w tym prywatnych danych instancji poza Git. Po zmianie wersji przygotuj ponownie niezłożone zadania agentów. Część kluczy pamięci podręcznej zależy od reprezentacji danych.
- JSON pozostaje na granicach z dostawcami modeli, w schematach odpowiedzi, edytowalnej konfiguracji i jawnych eksportach tekstowych (`--json`, `/v1`, projekcje z rozszerzeniem `.json`). Genesis zachowuje też historyczne reguły wyznaczania identyfikatorów i sum tam, gdzie zmiana unieważniłaby zapisane dane.

## Regenerowanie kodu

Repozytorium zawiera wygenerowane [akcesory Go](../internal/wire/fb). Do zwykłej kompilacji wystarczają zależności Go. Po zmianie schematów uruchom `go generate ./internal/wire` z dostępnym `flatc`, następnie `go test ./internal/wire ./internal/adapters/...`. [Dokumentacja FlatBuffers dla Go](https://flatbuffers.dev/languages/go/) opisuje pracę z tabelami.
