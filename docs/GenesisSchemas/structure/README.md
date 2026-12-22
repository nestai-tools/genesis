# Structure

[Format zapisu](schema.json) · [Odpowiedź modelu](response.schema.json) · [Przykład](../example/structure.json)

`genesis.structure/v1` powstaje po sprawdzeniu wszystkich partii etapu `structure`. `document_type` określa rodzaj dokumentu, a `run` opisuje przebieg. `blocks` mapuje każdy numer `id` na numer `fragment` oraz zakres `[start_byte, end_byte)` w jego tekście.

`sections` to uporządkowana lista jednostek znaczeniowych. Model określa tytuł, rodzaj, streszczenie, tematy oraz pierwszy i ostatni blok włącznie. Każdy blok należy do dokładnie jednej sekcji. Podział techniczny na partie ogranicza wejście modelu do 128 bloków i 16 000 bajtów tekstu źródłowego na partię. Dochodzą do tego instrukcje, nagłówki i kontekst.

Pierwsza sekcja kolejnej partii może mieć `continues=true`. Wtedy Genesis zachowuje początek poprzedniej sekcji i aktualizuje jej koniec oraz opis. Dzięki temu scena lub procedura może przekraczać granicę strony, rozdziału lub partii.

W tekście preformatowanym Genesis rozpoznaje też przerwy zapisane jako puste wiersze z czterema spacjami. Pozwala to odseparować piosenki i strofy bez usuwania bajtów. W zapisanych wcześniej rewizjach Genesis zachowuje poprzednią numerację, jeśli mapa bloków jest zgodna z wynikiem wcześniejszego algorytmu.

Ostatni kompletny wynik trafia do `projection-inputs/enhanced-document/<id>/r<N>/structure.json`. Warianty przechowuje Git. Zmiana rewizji wymaga własnej struktury.

## Wspólny odczyt struktury i schematu

W `process` odpowiedź może zawierać dodatkowe pole `schema_scan`. Obiekt zawiera `complete` oraz `candidates` o formacie `proposals` z [wykrywania schematu](../schema-discovery/response.schema.json). Pusta lista przy `complete=true` oznacza sprawdzenie partii bez propozycji. Genesis sam wyznacza zakres, sprawdza definicje i wymaga unikalnego, dosłownego cytatu z przydzielonego bloku. Zakresy w zapisanym `schema_scans` są rozłączne i uporządkowane. `run.domain_schema_sha256` wiąże je z wersją profilu. Szczegóły ponownego użycia opisuje [przebieg profilu](../../profiles.md#kiedy-powstaje-nowa-wersja).

Pole `schema_scan.occurrences` zawiera [mapę wystąpień typów](../../profiles.md#mapa-wystąpień-typów). Przy pustej liście `candidates` mapa nadal może wskazywać miejsca występowania znanych typów. Starsze odpowiedzi bez mapy pozostają poprawne.

## Oryginalne strony i układ

Sekcja może zawierać `layout`. Każdy element opisuje blok, rodzaj, dosłowną etykietę oraz głębokość od 0 do 8. Genesis sprawdza kolejność bloków, zakres sekcji, ciągłość poziomów i zgodność tekstu. Obsługiwane rodzaje to `heading`, `group`, `repeating_group`, `table`, `column`, `field`, `diagram`. Kolejne części jednej sekcji zachowują wcześniejsze wpisy. Starsze struktury bez `layout` pozostają ważne.

```json
{"layout":[{"block":12,"kind":"table","label":"Harmonogram","depth":0},{"block":13,"kind":"column","label":"Numer zadania","depth":1}]}
```

Wpisy trafiają do sekcji „Układ dokumentu” w Markdown, do ekstrakcji wiedzy i lokalnych partii Structural Discovery. Opisują miejsce w dokumencie. Przynależność obiektu wymaga potwierdzenia w źródle i przejścia reguł profilu.

Przy analizie PDF w etapach `structure`, `knowledge` i Structural Discovery Genesis udostępnia modelowi spis stron powiązanych z zadaniem. W przypadku niejasnego układu model może poprosić o 1–6 różnych pozycji z listy. Genesis sprawdza wydanie i sumę kontrolną oryginału, renderuje wybrane strony przez Poppler (PNG do 1800 px na dłuższym boku) i przesyła je wraz z zadaniem do skonfigurowanego dostawcy. Każda próba ma najwyżej jedno dodatkowe wywołanie z obrazami. Recenzent i ponowienia mają własny wybór stron. Strona może zawierać więcej danych niż przekazany fragment tekstu.

W trybie agentowym `available_pages` podaje dokument, rewizję i stronę. Agent może lokalnie wywołać [source page](../../cli.md#oryginalna-strona-pdf). Strony bez tekstu da się obejrzeć, ale sam obraz nie zastępuje wymaganego cytatu z bloku. Mechanizm nie wykonuje OCR i nie używa numeracji PDF do fragmentów zastąpionych przez TeX.

## Partie równoległe

Plan `--parallel --prepare` respektuje granice fragmentów ekstrakcji. Długi fragment może trafić do kilku części. Odpowiedź ma postać tablicy obiektów zgodnych z [kontraktem pojedynczej partii](response.schema.json). Liczba i kolejność obiektów muszą odpowiadać planowi, a `document_type` musi być wspólny dla wszystkich części.

Jeśli scena zaczyna się w blokach 38–41 i trwa w blokach 42–49 kolejnej części, druga odpowiedź zachowuje zakres 42–49 i ustawia `continues=true`. Jej tytuł, streszczenie i tematy opisują już bloki 38–49. Po scaleniu struktura zawiera jedną sekcję 38–49. Zasada działa również dla dłuższych ciągów kontynuacji.

## Walidacja

Genesis sprawdza zgodność ze schematem, rewizją, skrótami źródła i ekstrakcji oraz odtworzoną mapą bloków. Zakresy sekcji mają pokrywać kolejne bloki od pierwszego do ostatniego bez luk i powtórzeń. Kontrola odbywa się przed zapisem i przy ponownym odczycie, także przed analizą wiedzy.

Raport `validation` zawiera `structure_sha256`, liczbę fragmentów, bloków i sekcji oraz liczbę bajtów tekstu po ekstrakcji (`source_bytes`) i objętych sekcjami (`covered_bytes`). Rozmiar dotyczy tekstu fragmentów, bez narzutu formatu pliku. Indeks Markdown odsyła do `validation.json`. [Instrukcja dla agenta](../../agents.md#podział-pracy-i-kontrola-struktury) opisuje kontrolę szkicu i zapisanego wyniku.
