# Temporal · genesis.temporal/v1

[Raport](schema.json) · [Zdarzenie](../event/README.md) · [Ekstrakcja](response.schema.json) · [Recenzja](../temporal-review/response.schema.json) · [Skill](../../../skills/genesis-temporal/SKILL.md)

Podczas odczytu zatwierdzonej wiedzy Genesis przypisuje artefakty do bloków źródłowych. Wykorzystuje wzmianki, twierdzenia i oba końce relacji. Pomija archiwalne wydania. Temporal otrzymuje te przypisania po rozstrzygnięciu tożsamości.

W trybie dostawcy Genesis zapisuje oddzielnie wyniki ekstrakcji i recenzji dla danego zakresu wydania. Dodanie innego dokumentu pozwala zachować wyniki, jeśli adresy źródłowe, tekst, powiązane artefakty, podpowiedzi indeksu, model, instrukcje i format odpowiedzi są identyczne. Odczytane wyniki przechodzą ponowną walidację. Raport nadal obejmuje całą bieżącą migawkę.

```bash
genesis knowledge temporal --workspace demo2 --workers 8
genesis timeline --workspace demo2 --from 1750 --to 1800
genesis timeline "$artifact_id" --chronological --workspace demo2 --json
genesis knowledge temporal --workspace demo2 --override "$event_id=ambiguous" --reason "Cytat dotyczy innego wydania."
```

## Przebieg

1. Po ekstrakcji i uzgodnieniu tożsamości Genesis zbiera bloki aktualnych źródeł z odniesieniami do zatwierdzonych artefaktów. Jedna partia obejmuje jeden dokument, maksymalnie 24 bloki i zwykle do 16 000 bajtów tekstu. Pojedynczy długi blok pozostaje w całości.
2. Model zwraca `events` i `links`. Używa lokalnych kluczy w obrębie partii. Każde zdarzenie wskazuje artefakt obecny we wskazanym bloku. Genesis sprawdza poprawność dat, kierunek przedziałów oraz unikalność dosłownego cytatu, wylicza adres dowodu i nadaje UUID.
3. Oddzielne wywołanie AI sprawdza każdą propozycję z tekstem źródłowym. Decyzje `accept`, `reject` i `ambiguous` wymagają uzasadnienia. Automatyczna akceptacja zdarzenia wymaga `confidence=high`. Każde zaakceptowane powiązanie wymaga dwóch zaakceptowanych zdarzeń.
4. Genesis sprawdza zgodność powiązań z datami i wykrywa cykle kolejności. Składa wspólną chronologię ze wszystkich dokumentów. Jawne powiązania łączą zdarzenia z tej samej partii. Położenie na liście przy niepełnych datach służy wyświetlaniu danych. Wnioski między dokumentami obsługuje również [Relation Discovery](../discovery/README.md).

| Powiązanie | Interpretacja |
| --- | --- |
| `before` | `from` poprzedza `to` |
| `after` | `from` następuje po `to` |
| `during` | `from` mieści się w okresie `to` |
| `overlaps` | Okresy się pokrywają |

## Automatyczna naprawa partii

W trybie z dostawcą AI zarówno `process`, jak i `knowledge temporal` ponawiają żądanie po błędzie walidacji lub przekroczeniu czasu dostawcy. Przy błędzie walidacji model otrzymuje opis problemu. Druga porażka uruchamia podział, o ile istnieje bezpieczna granica.

- **Ekstrakcja** dzieli listę bloków na połowy, najdalej do pojedynczego bloku. Każda część zachowuje oryginalną numerację bloków i własne klucze zdarzeń. Model może proponować powiązania tylko wewnątrz tej części. Po scaleniu w kolejności tekstu cała pierwotna grupa trafia do recenzji, o ile zawiera zdarzenia.
- **Recenzja** rozdziela wyłącznie niezależne grupy zdarzeń. Każde powiązanie pozostaje z oboma końcami, całym łańcuchem zależności i cytowanymi blokami. Genesis przypisuje decyzje według UUID i waliduje chronologię przed publikacją.

Każda część ma dwie próby. Genesis zapisuje podział w `.genesis/analysis/<ticket>.split`, a poprawne odpowiedzi w osobnych plikach `.json`. Kafelek partii oznacza całą grupę. Po powodzeniu wszystkich części Genesis sam przechodzi do następnej fazy. Jeśli zawiedzie pojedynczy blok lub nierozdzielny zestaw zdarzeń, kończy pozostałe niezależne zadania i zgłasza `blocked`. Raport czeka na komplet poprawnych wyników.

W `.genesis/analysis/<ticket>.failures` znajdziesz numer partii, etap, gałąź podziału, model, numer próby i powód błędu. Przykładowy wpis `events[2] quote is not verbatim in block 42` dotyczy trzeciego zdarzenia w odpowiedzi. Numeracja elementów odpowiedzi zaczyna się od zera. Log pomija cytaty i odrzuconą odpowiedź. [Wznowienie w CLI](../../process.md#wznowienie-temporal) korzysta z tych samych ustawień i zapisanych wyników.

## Odczyt i korekty

Po zatwierdzeniu chronologii można dodatkowo uruchomić [Temporal Discovery](../temporal-discovery/README.md). Zestawia zdarzenia z różnych dokumentów i grup, zachowuje alternatywne opisy, wskazuje sprzeczności oraz wyznacza wątki powiązane z artefaktami.

`knowledge/temporal/<snapshot_sha256>/report.json` i `index.md` zachowują wszystkie propozycje, cytaty i decyzje. `projections/chronology/index.md` oraz `projections/chronology/<uuid>.md` pokazują przyjęte zdarzenia. [Filtry i stronicowanie](../../navigation.md#chronologia) działają lokalnie.

`--override` przyjmuje UUID zdarzenia lub powiązania i jedną z trzech decyzji. Można podać kilka korekt z jednym `--reason`. Wycofanie zdarzenia ukrywa zależne powiązania. Przywrócenie wymaga spójnej chronologii. Zmiana zestawu zaakceptowanych zdarzeń dezaktualizuje raport [Reconcile](../reconcile/README.md). Kolejne porównanie wymaga jawnego zlecenia. Poprzedni raport pozostaje dostępny do audytu.

Komenda uruchomiona ponownie na tym samym stanie zwraca zapisany raport. W trybie agenta użyj `--prepare`, a następnie `--submit odpowiedz.json --ticket TOKEN` z zachowaniem parametrów. Przy braku bloków wynik ma status `no_candidates`.
