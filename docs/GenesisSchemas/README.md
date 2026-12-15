# Genesis Knowledge Schema v1

Standard opisuje, jak Genesis zapisuje wynik analizy i jak wrócić z pojedynczego twierdzenia do właściwego fragmentu źródła. Wersja v1 obejmuje strukturę dokumentu i propozycję wiedzy. Każdy zapisany obiekt ma pole `schema` o wartości `genesis.<typ>/v1`.

## Od pliku do twierdzenia

1. [Źródło](source/README.md) ma logiczne ID, numer rewizji, skrót oryginału i uporządkowane fragmenty.
2. [Structure](structure/README.md) wiąże semantyczne sekcje z adresami tekstu. Z tej reprezentacji Genesis odtwarza [widok Markdown](projection/README.md).
3. [Delta](delta/README.md) grupuje propozycje pochodzące z jednej analizy wiedzy. [Run](run/README.md) opisuje pochodzenie wyniku obu etapów.

| Element | Odpowiada na pytanie | Przykład |
| --- | --- | --- |
| [Media](media/README.md) | Gdzie w źródle występuje obraz? | JPEG na stronie 12 |
| [Media context](media-context/README.md) | Który podpis lub nagłówek pasuje do tego wystąpienia? | Tytuł piosenki za ilustracją |
| [Artifact](artifact/README.md) | Kogo lub co opisuje dokument? | Kot |
| [Mention](mention/README.md) | Jak nazwano ten obiekt w tekście? | „Kota” |
| [Evidence](evidence/README.md) | Gdzie można to sprawdzić? | Cytat i zakres bajtów w pierwszym fragmencie |
| [Assertion](assertion/README.md) | Jaką wartość przypisano obiektowi? | Alicja → spotkała → „Kota” |
| [Relation](relation/README.md) | Jak połączono dwa obiekty? | UUID Alicji → spotkała → UUID Kota |
| [Review](review/README.md) | Kto rozstrzygnął niejednoznaczność i dlaczego? | Dwa zegarki o wspólnej nazwie należą do różnych właścicieli |
| [Ask](ask/README.md) | Jak agent wskazuje źródło odpowiedzi? | Numer bloku w zadaniu i dosłowny cytat |

[Kompletny przykład](example/README.md) zawiera źródło, strukturę i deltę zapisaną przez Genesis. [Indeks implementacji](../README.md) wskazuje kod, polecenia i testy.

## Reguły zgodności

- Pliki są zapisane w UTF-8. Pola i ich typy określają pliki `schema.json` w formacie JSON Schema Draft 7. Odwołania `urn:genesis:v1:<typ>` rozwiązujemy lokalnie z osadzonych definicji. Schematy odpowiedzi agenta są oddzielne od formatów trwałych.
- Pola wymagane i zakaz dodatkowych właściwości dotyczą każdego wskazanego schematu. Nieznaną wersję trzeba obsłużyć jawnie. Zmiana łamiąca zgodność wymaga nowego identyfikatora wersji.
- Numery rewizji, fragmentów i bloków liczymy od 1. Zakres bajtów ma początek włącznie i koniec wyłącznie. Pierwszy bajt ma pozycję 0.
- Genesis nadaje proponowanym encjom UUID. Referencje muszą prowadzić do obiektów w tej propozycji lub do udostępnionych obiektów istniejących. Nazwa, alias i tag dokumentu nie identyfikują encji.
- Walidacja kształtu JSON działa przez `schemas.Validate("delta", data)`. Silnik dodatkowo sprawdza pokrycie bloków, referencje oraz zgodność cytatów ze źródłem. Ocena sensu twierdzeń należy do recenzenta.
- Propozycja otrzymuje `status=proposed` i jest zapisywana razem z podglądem Markdown. W trybie automatycznym Git tworzy commit. [Zatwierdzanie i kontrola całego workspace](../knowledge.md) są osobnymi operacjami.
