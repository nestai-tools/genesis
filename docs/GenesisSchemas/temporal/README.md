# Temporal · genesis.temporal/v1

[Raport](schema.json) · [Zdarzenie](../event/README.md) · [Ekstrakcja](response.schema.json) · [Recenzja](../temporal-review/response.schema.json) · [Skill](../../../skills/genesis-temporal/SKILL.md)

Podczas odczytu zatwierdzonej wiedzy Genesis przypisuje artefakty do bloków źródłowych. Wykorzystuje wzmianki, twierdzenia i oba końce relacji. Pomija archiwalne wydania. Temporal otrzymuje te przypisania po rozstrzygnięciu tożsamości.

W trybie dostawcy Genesis korzysta też z dat zapisanych przy ekstrakcji wiedzy. Na przykład zatwierdzone pole `publication_year` podpowiada modelowi rok wydania. Model sprawdza jego znaczenie w tekście. Analiza obejmuje również bloki bez cyfr. Zdanie „Wypłata następuje po podpisaniu umowy” pozwala ustalić kolejność dwóch zdarzeń bez znajomości ich dat.

```bash
genesis knowledge temporal --workspace demo2 --workers 8
genesis timeline --workspace demo2 --from 1750 --to 1800
genesis timeline "$artifact_id" --chronological --workspace demo2 --json
genesis knowledge temporal --workspace demo2 --override "$event_id=ambiguous" --reason "Cytat dotyczy innego wydania."
```

## Przebieg

1. Po ekstrakcji i uzgodnieniu tożsamości Genesis zbiera bloki aktualnych źródeł z odniesieniami do zatwierdzonych artefaktów. Jeden fragment obejmuje do 24 bloków z jednego dokumentu i zwykle do 16 000 bajtów tekstu. Pojedynczy długi blok pozostaje w całości.
2. Model zwraca `events` i `links`. Używa lokalnych kluczy w obrębie partii. Każde zdarzenie wskazuje artefakt obecny we wskazanym bloku. Genesis sprawdza poprawność dat, kierunek przedziałów oraz unikalność dosłownego cytatu, wylicza adres dowodu i nadaje UUID.
3. Oddzielne wywołanie AI sprawdza każdą propozycję z tekstem źródłowym. Decyzje `accept`, `reject` i `ambiguous` wymagają uzasadnienia. Automatyczna akceptacja zdarzenia wymaga `confidence=high`. Każde zaakceptowane powiązanie wymaga dwóch zaakceptowanych zdarzeń.
4. Genesis sprawdza zgodność powiązań z datami i wykrywa cykle kolejności. Składa wspólną chronologię ze wszystkich dokumentów. Jawne powiązania łączą zdarzenia z tego samego fragmentu. Położenie na liście przy niepełnych datach służy wyświetlaniu danych. Wnioski między dokumentami obsługuje również [Relation Discovery](../discovery/README.md).

| Powiązanie | Interpretacja |
| --- | --- |
| `before` | `from` poprzedza `to` |
| `after` | `from` następuje po `to` |
| `during` | `from` mieści się w okresie `to` |
| `overlaps` | Okresy się pokrywają |

## Grupowanie i recenzja

Zarówno `process`, jak i `knowledge temporal` z dostawcą AI mogą automatycznie połączyć dwa fragmenty z tego samego wydania. Łączny rozmiar danych JSON nie może wtedy przekroczyć 40 000 bajtów. Przy ekstrakcji obowiązuje też limit 16 000 bajtów tekstu, a przy recenzji do 24 decyzji w połączonym zadaniu. Większy pojedynczy fragment zachowuje pełną treść. Każde powiązanie musi mieć oba zdarzenia i cytat we własnym fragmencie.

Model dostaje krótkie identyfikatory ważne w obrębie jednego zadania. Nazwa artefaktu pojawia się przy jego pierwszym wystąpieniu. Każdy blok nadal określa, które artefakty można w nim wskazać. Recenzent widzi tekst bloków, cytaty, sekcje źródłowe zdarzeń, ich daty, uzasadnienia i powiązania. Pełne UUID, sumy kontrolne i pozycje cytatów pozostają w raporcie. Tryb agentowy `--prepare` zachowuje dotychczasowe identyfikatory i podział.

Recenzje gotowych fragmentów mogą ruszyć podczas ekstrakcji pozostałych. Obie fazy mają wspólny limit `--workers`. Genesis składa wyniki w kolejności źródeł niezależnie od kolejności zakończenia zadań.

## Ponowne użycie wyników

Genesis zapisuje wyniki ekstrakcji osobno dla każdego fragmentu, także gdy model nie znalazł zdarzeń. W kolejnej wersji tego samego dokumentu porównuje numery i tekst bloków, sekcje, artefakty, podpowiedzi dat i indeksów, ustawienia modelu, instrukcje oraz format odpowiedzi. Przy zgodności ponownie sprawdza cytaty, oblicza ich pozycje w bieżącym wydaniu i nadaje aktualne UUID. Zmiana numeracji bloków może wymagać nowej ekstrakcji.

Oceny są zapamiętywane osobno dla niezależnych grup zdarzeń. Zdarzenie połączone z innymi należy do tej samej grupy co wszystkie zdarzenia w łańcuchu. Zmiana jednego z nich, jego powiązań lub cytowanych bloków wymaga ponownego sprawdzenia całej grupy. Genesis ponownie waliduje odtworzone oceny. Ręczne korekty i częściowe naprawy pozostają w historii danego przebiegu. Wiersz `LOCAL` w `status --watch` pokazuje liczbę odtworzonych fragmentów i decyzji.

## Automatyczna naprawa partii

W trybie z dostawcą AI zarówno `process`, jak i `knowledge temporal` ponawiają żądanie po błędzie walidacji lub przekroczeniu czasu dostawcy. Przy błędzie walidacji model otrzymuje opis problemu. Druga porażka uruchamia podział, o ile istnieje bezpieczna granica. Genesis najpierw rozdziela połączone fragmenty.

- **Ekstrakcja** dzieli listę bloków na połowy, najdalej do pojedynczego bloku. Każda część zachowuje oryginalną numerację bloków i własne klucze zdarzeń. Model może proponować powiązania tylko wewnątrz tej części. Po scaleniu w kolejności tekstu cała pierwotna grupa trafia do recenzji, o ile zawiera zdarzenia.
- **Recenzja** rozdziela wyłącznie niezależne grupy zdarzeń. Każde powiązanie pozostaje z oboma końcami, całym łańcuchem zależności i cytowanymi blokami. Genesis przypisuje decyzje według UUID i waliduje chronologię przed publikacją.

Każda część ma dwie próby. Genesis zapisuje podział w `.genesis/analysis/<ticket>.split`, a poprawne odpowiedzi w osobnych plikach `.json`. Kafelek partii oznacza całą grupę. Po powodzeniu wszystkich części Genesis sam przechodzi do następnej fazy.

### Kiedy niejednoznaczność pozwala kontynuować

Recenzent otrzymuje reguły akceptacji i listę identyfikatorów, dla których dopuszczalne są tylko `ambiguous` i `reject`. Jeśli ograniczenie dotyczy całej grupy, Genesis usuwa `accept` także ze schematu odpowiedzi. Zasady dotyczą modelu i agenta korzystającego z `--prepare`. Poprzednie poprawne wyniki pozostają dostępne przy wznowieniu.

| Sytuacja | Decyzja Genesis |
| --- | --- |
| AI akceptuje relację, choć jedno ze zdarzeń ma decyzję `reject` albo `ambiguous` | Walidator zachowuje decyzję AI w historii i dopisuje `ambiguous` z uzasadnieniem. Pozostałe poprawne decyzje zostają zachowane. |
| Po dwóch błędach walidacji w nierozdzielnej grupie recenzent nadal pomija zdarzenie o pewności `low` lub `medium` albo próbuje je zaakceptować | W trybie dostawcy walidator oznacza takie zdarzenie jako `ambiguous`. Może też uzupełnić brakującą decyzję o relacji, której przynajmniej jeden koniec nie został zaakceptowany. |
| Brakuje decyzji o zdarzeniu `high` albo relacji między dwoma zaakceptowanymi zdarzeniami | Genesis wymaga odpowiedzi recenzenta. Gdy ponowienia i bezpieczne podziały nie wystarczą, partia pozostaje `blocked`. |

Przykładowo pytanie formularza o możliwość wdrożenia po zakończeniu prac wskazuje względną kolejność, ale nie potwierdza realizacji żadnego z tych zdarzeń. Obie propozycje oraz ich powiązanie mogą pozostać w raporcie jako niejednoznaczne. Do aktywnej chronologii trafią dopiero po akceptacji.

Historia oznacza automatyczną decyzję jako `actor: validator`. Gdy brakuje decyzji AI, historia zaczyna się od wpisu walidatora. Zachowany wynik ostatniej częściowej odpowiedzi trafia do `.genesis/analysis/<ticket>.partial` i przechodzi ponowną kontrolę przy odczycie. W `status --watch` licznik `ambiguous` obejmuje zdarzenia i relacje. Decyzje można później skorygować przez `--override`.

Nieznane lub powtórzone identyfikatory, niespójne daty, cykle, błędy cytatów, błędny format odpowiedzi i przekroczenia czasu nadal wymagają poprawnego wyniku. Po wyczerpaniu bezpiecznych prób Genesis kończy pozostałe niezależne zadania i zgłasza `blocked`.

W `.genesis/analysis/<ticket>.failures` znajdziesz numer partii, etap, gałąź podziału, model, numer próby i powód błędu. Przykładowy wpis `events[2] quote is not verbatim in block 42` dotyczy trzeciego zdarzenia w odpowiedzi. Numeracja elementów odpowiedzi zaczyna się od zera. Log pomija cytaty i odrzuconą odpowiedź. [Wznowienie w CLI](../../process.md#wznowienie-temporal) korzysta z tych samych ustawień i zapisanych wyników.

## Odczyt i korekty

Po zatwierdzeniu chronologii można dodatkowo uruchomić [Temporal Discovery](../temporal-discovery/README.md). Zestawia zdarzenia z różnych dokumentów i grup, zachowuje alternatywne opisy, wskazuje sprzeczności oraz wyznacza wątki powiązane z artefaktami.

`knowledge/temporal/<snapshot_sha256>/report.json` i `index.md` zachowują wszystkie propozycje, cytaty i decyzje. `projections/chronology/index.md` oraz `projections/chronology/<uuid>.md` pokazują przyjęte zdarzenia. [Filtry i stronicowanie](../../navigation.md#chronologia) działają lokalnie.

`--override` przyjmuje UUID zdarzenia lub powiązania i jedną z trzech decyzji. Można podać kilka korekt z jednym `--reason`. Wycofanie zdarzenia ukrywa zależne powiązania. Przywrócenie wymaga spójnej chronologii. Zmiana zestawu zaakceptowanych zdarzeń dezaktualizuje raport [Reconcile](../reconcile/README.md). Kolejne porównanie wymaga jawnego zlecenia. Poprzedni raport pozostaje dostępny do audytu.

Komenda uruchomiona ponownie na tym samym stanie zwraca zapisany raport. W trybie agenta użyj `--prepare`, a następnie `--submit odpowiedz.json --ticket TOKEN` z zachowaniem parametrów. Przy braku bloków wynik ma status `no_candidates`.
