# Badanie źródeł z Genesis

Opcjonalne `--refine` dodaje do [kolejki etapu H](refinement.md) adresy bloków z potwierdzonych cytatów. Pytanie i odpowiedź pozostają poza kolejką.

[Flagi i limity CLI](cli.md#pytania-do-ai) · [Praca z agentem](#obsługa-bez-osobnego-dostawcy)

`research` służy do porównań, sprawdzania hipotez oraz pytań, w których kolejny krok zależy od przeczytanych fragmentów. Dla prostego pytania z cytatami wystarczy [ask](ask.md). Do samego odszukania źródła służą [retrieve i context](indexes.md).

## Uruchomienie

```bash
genesis research "Czy instrukcja i karta serwisowa przewidują ten sam termin przeglądu?" --trace
genesis research "Porównaj wyjątki od obowiązku przeglądu w obu dokumentach." --rounds 3 --budget 4200 --json
```

Genesis wysyła pytanie, wybrane nazwy z katalogu, dane o znalezionych obiektach, fragmenty i robocze twierdzenia do skonfigurowanego dostawcy. Domyślne ustawienia workspace można zmienić dla pojedynczej komendy przez `--provider codex|claude`, `--model`, `--effort` oraz `--language`. Do obsługi przez bieżącego agenta użyj [genesis-research](../skills/genesis-research/SKILL.md) i protokołu poniżej.

Badanie korzysta tylko z zatwierdzonych danych i bieżących wydań. Nie uruchamia `process`, nie akceptuje propozycji i nie zapisuje raportu w workspace. Brak zatwierdzonych źródeł powoduje `insufficient` z powodem `no_current_knowledge` bez wywołania modelu. Pliki Markdown pozostają źródłem cytatów. Indeksy są opcjonalne.

## Decyzje agenta

1. Agent otrzymuje pytanie, nazwy dokumentów i ograniczony katalog pojęć. Zwraca [plan kolejnej rundy](GenesisSchemas/research-plan/README.md) do pięciu działań. Genesis sam wykonuje dozwolone odczyty. Model nie otrzymuje dostępu do powłoki.
2. Genesis przeplata wyniki, usuwa powtórzenia i odczytuje całe bloki Markdown. Weryfikuje je względem bieżącego wydania. Agent może przejść do innych obiektów, sprawdzić alternatywne wyjaśnienie, otworzyć sąsiednie fragmenty albo zakończyć wyszukiwanie.
3. Model przygotowuje twierdzenia z dokładnymi cytatami. Genesis sprawdza numery źródeł, jednoznaczność cytatów i identyfikatory zatwierdzonych wniosków. W trybie dostawcy wadliwa propozycja ma jedną próbę poprawy. Przy powtarzającym się wersie agent może dostać dłuższe fragmenty z otoczeniem. Kolejny błąd przerywa badanie.
4. W [osobnym wywołaniu](GenesisSchemas/research-verify/README.md) model sprawdza sens każdego twierdzenia na podstawie cytatów i ich kontekstu. Genesis odrzuca twierdzenia niepoparte lub niejednoznaczne, sprawdza ponownie wersję danych i numeruje końcowe odnośniki. Weryfikacja semantyczna przez ten sam model nadal może się mylić.

## Limity i odczyt wyniku

- `--rounds` ustawia od 1 do 6 rund wyszukiwania, domyślnie 3. Powtórzenie wyłącznie wykonanych działań kończy pętlę. Osobno liczą się przygotowanie odpowiedzi, ewentualna poprawka i recenzja. Przy domyślnym limicie daje to maksymalnie sześć wywołań modelu.
- `--budget` ogranicza sumę szacowanych tokenów wybranych bloków z metadanymi i dołączonych wniosków. Domyślnie to 12 000. Dla kilku rund pierwsza korzysta z około połowy budżetu, a następne dostają coraz więcej miejsca. Pojedynczy większy blok może wykorzystać całość. Zwykła operacja dobiera do pięciu nowych bloków, odczyt sekcji może wykorzystać pozostałe miejsce. Budżet nie obejmuje instrukcji, katalogu, śladu działań ani ponownego wysłania źródeł w kolejnych krokach.
- `--timeout 5m` określa domyślny limit czasu pojedynczego uruchomienia CLI. `--trace` pokazuje na stderr kolejne kroki, hasła, użyty sposób odczytu i liczbę bloków. W JSON sprawdź `trace`, `rounds`, `stop`, `estimated_tokens`, `omitted_blocks` i `rejected_claims`. Ograniczony wybór nie dowodzi braku innych wystąpień.
- `answered` oznacza odpowiedź ocenioną jako pełna, `partial` oznacza częściowy wynik, a `insufficient` brak potwierdzonych twierdzeń. `verified` informuje o wykonaniu recenzji. `claims[].sources` wskazuje pozycje w końcowym `sources`. Numery w `trace` dotyczą roboczego zbioru bloków. Każdy końcowy cytat ma ścieżkę, wydanie, blok, fragment i półotwarty zakres bajtów UTF-8 we fragmencie ekstrakcji. Pole `quote` w JSON zachowuje oryginalną pisownię i odstępy.

## Obsługa bez osobnego dostawcy

```bash
umask 077
work=$(mktemp -d)
question="Które części trzeba wymieniać podczas przeglądu?"
genesis research "$question" --prepare > "$work/step1.json"
# Host przygotowuje reply1.json według task.prompt i task.schema.
genesis research "$question" --state "$work/step1.json" --submit "$work/reply1.json" > "$work/step2.json"
```

Dopóki wynik ma `status=pending`, podawaj ostatni pełny wynik jako `--state` i nową odpowiedź jako `--submit`. Opcjonalnie można przypiąć `--ticket` z pola `task.ticket`. Zachowaj parametry badania. Genesis ponownie wykonuje odczyty i kontroluje zgodność kolejnych zadań. Jeżeli zmieniły się dane, zakres lub wyniki indeksu, przygotuj badanie ponownie. Chroń pliki tymczasowe, bo zawierają fragmenty źródeł i robocze propozycje.

W Go wywołaj `genesis.Invoke(ctx, "research", in, nil)` z `Root` i `Query`. W następnym wywołaniu dodaj `History` z wyniku, `Ticket` z zadania i `Answer` z modelu. Można też przekazać funkcję `analysis.Generate` do pełnego przebiegu. Limit czasu ustala kontekst hosta.

## Jak ocenić wynik porównania

Jeśli w jednym dokumencie znalazł się termin przeglądu, a w drugim termin wymiany konkretnej części, różne daty mogą być zgodne. Otwórz cytowane fragmenty i sprawdź podmiot, czynność, warunki oraz okres obowiązywania. W `--trace` możesz zobaczyć, czy agent szukał w obu źródłach. Jeśli jednego brakuje, zadaj węższe pytanie, używając jego terminologii. Brak cytatu w odpowiedzi nie przesądza o braku informacji w dokumencie.
