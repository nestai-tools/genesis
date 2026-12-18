# Profil dziedzinowy v1

[Opis i przykłady CLI](../../profiles.md) · [JSON Schema](schema.json) · [Odpowiedź odkrywania](../schema-discovery/response.schema.json) · [Odpowiedź recenzji](../schema-review/response.schema.json) · [Odpowiedź uzupełnienia](../delta/response.schema.json)

`genesis.profile/v1` ma cztery wymagane właściwości. `schema` określa format. `profiles` przypisuje nazwom instrukcje. `types` wiąże nazwy typów z ich definicjami. `aliases` mapuje synonimy na typy kanoniczne. Opcjonalne `predicate_aliases` mapuje `Typ.stara_nazwa` na nazwę kanonicznego pola lub relacji. Odwołania działają również dla podtypów. Profil jest lokalny dla workspace. Numer kolejnej wersji w projekcie jest niezależny od wersji formatu.

Przykład definicji wewnątrz `types`, przy aktywnym profilu `grants` i istniejącym typie `Requirement`.

```json
{
  "name": "SpecialistRequirement",
  "extends": "Requirement",
  "profile": "grants.personnel",
  "description": "Wymagania wobec specjalisty",
  "fields": [
    {"name": "minimum_experience", "kind": "duration", "description": "Minimalny staż", "values": []},
    {"name": "minimum_similar_projects", "kind": "count", "description": "Liczba podobnych projektów", "values": []}
  ],
  "relations": ["requires_qualification"],
  "terms": ["specjalist", "doświadczenia"]
}
```

## Hierarchia

Opcjonalna mapa `hierarchy` w profilu określa relację dziecka z bezpośrednim rodzicem. Przykładowy fragment profilu technicznego zakłada, że `Step` ma relację `part_of`, a `Procedure` jest osobnym typem.

```json
{
  "hierarchy": {
    "Step": {"predicate": "part_of", "parents": ["Procedure"]}
  }
}
```

Wymień typy w `types` i zadeklaruj predykat w `relations` dziecka lub jego nadklasy. Każdy typ dziecka ma jedną regułę, a lista rodziców zawiera od 1 do 32 różnych nazw kanonicznych. Dziecko dziedziczy regułę po `extends`. Lista rodziców wymienia dokładne dozwolone typy. Genesis sprawdza ich istnienie i zgodność reguł przy imporcie. Własne reguły są częścią eksportu profilu.

W profilu `grants` Genesis domyślnie szuka relacji `part_of_form` od `ApplicationField` do grupy, sekcji, formularza lub dokumentu. `FieldGroup` i `RepeatingGroup` mogą wskazać sekcję, formularz lub dokument, a `FormSection` formularz lub dokument. Reguła z profilu ma pierwszeństwo przed domyślną dla tego typu. Wbudowane ustawienia działają również w starszych projektach bez zmiany zapisanych wersji.

Ekstrakcja sprawdza kierunek deklaracji dziecka, typ rodzica i cykle w partii. Brak cytatu pozostawia lukę do sprawdzenia podczas [Relation Discovery](../discovery/README.md#hierarchia-obiektów). Relacje między kartami, np. krokiem i procedurą, są niezależne od dziedziczenia typów w schemacie.

## Dane i walidacja

- Typ ma nazwę PascalCase i najwyżej jednego rodzica. Puste `extends` oznacza brak rodzica. Podprofil może mieć nazwę z kropką. Pola i relacje stosują snake_case. Cykl, ukrycie odziedziczonego pola, przejęcie identyfikatora systemowego lub zmiana rodzaju pola blokują akceptację.
- Pola są opcjonalne. W [twierdzeniu](../assertion/README.md) `predicate` odpowiada nazwie pola, a `value` jest napisem. Walidatory obsługują `text`, `integer`, nieujemny `count`, skończony `number`, `boolean` (`true` lub `false`), `date` w formacie `YYYY-MM-DD`, `duration` (np. `5 years`) i `enum`. Okresy używają liczby i jednostki `hours`, `days`, `weeks`, `months` albo `years`. Wyłącznie `enum` wymaga niepustej listy `values`.
- [Relacja](../relation/README.md) odwołuje się do artefaktu. Zdefiniowanego pola nie wolno użyć jako relacji ani odwrotnie. Dodatkowe fakty spoza słownika mogą zostać zapisane i wskazać brakujące definicje.
- [Walidacja w Go](../../../analysis/schema_types.go) ogranicza aktywny profil do 256 typów i 96 000 bajtów zwartego JSON. Definicja może mieć do 64 pól, 64 relacji i 48 fraz. Import czyta do 1 MiB. Profil nie wykonuje skryptów.

## Operacje globalne

[Odpowiedź modelu](../schema-global-review/response.schema.json) zawiera `reviewed_types`, `summary` i uporządkowane `operations`. Model podaje nazwy oraz uzasadnienia. Genesis wykonuje dozwolone operacje na zarejestrowanych definicjach. Zmiany niezgodne z walidacją otrzymują `ambiguous` oraz pole `issue`.

| Operacja | Znaczenie |
| --- | --- |
| `merge_type` | Łączy dwa niezależne typy, zachowuje pola, relacje, frazy i aliasy oraz przepina podtypy. Dawna nazwa staje się aliasem. |
| `set_parent` | Wskazuje istniejącego rodzica. Zachowuje dotychczasowe dziedziczenie i wyklucza cykle. |
| `merge_field`, `merge_relation` | Łączą zgodne elementy typu, np. `Item.cost` i `Item.amount`. Wymagają zgodności rodzaju i słownika. |
| `include` | Odzyskuje pojedynczy element z technicznie zablokowanego scalenia. `P11.due_time` odnosi się do pola jedenastej propozycji w `state.json`. Typ źródłowy i cel muszą wskazywać tę samą klasę po uwzględnieniu aliasów. |
| `keep_separate`, `ambiguous` | Rejestrują rozróżnienie lub niepewność bez zmiany definicji. |

Genesis chroni podstawowe definicje oraz typy używane przez istniejące artefakty i decyzje ręczne. Wczytując historię, odtwarza każdą rundę w miejscu wskazanym przez `through_proposal`. Dzięki temu późniejsze rozszerzenia widzą ustalone wcześniej nazwy. Zatwierdzone fakty zachowują odniesienia do poprzednich wersji.

## Pochodzenie i historia

| Ścieżka w projekcie | Zawartość |
| --- | --- |
| `schemas/index.md` | Typy, pola, odsyłacze, cytaty i decyzje. |
| `schemas/profiles/base.json` | Połączone definicje wybranych i importowanych profili. |
| `schemas/extensions/<type>.json` | Aktualne typy nowe lub rozszerzone względem bazy. |
| `schemas/versions/<sha256>.json` | Niezmienna definicja wersji. Identyfikator to SHA-256 zwartego JSON generowanego przez Genesis. |
| `schemas/proposals/<id>.json` | Definicja, uzasadnienie, model oraz dowody z dokumentem, rewizją, skrótami źródła i struktury, blokiem oraz cytatem. |
| `schemas/decisions/<id>.json` | Kolejne oceny `ai`, `genesis` i `manual`, wraz z przyczyną. |
| `schemas/global-reviews/<numer>.json` | Ocena całego katalogu, model, skróty wejścia i wyniku, operacje i przyczyny odmowy. |
| `schemas/state.json` | Wersja, profil bazowy i aktywny, historia propozycji, sprawdzone struktury i szkice, kolejka uzupełnień. |

Identyfikator propozycji zależy od skrótu bazowej wersji i definicji. Każda ocena wskazuje `accept`, `merge`, `reject` albo `ambiguous`. Tylko `merge` wskazuje `target`. Zmiany addytywne można przyjąć automatycznie. Przy odczycie Genesis sprawdza skrót bieżącej wersji i odtwarza zaakceptowane definicje z decyzji. Przy publikacji porównuje stan projektu ze stanem sprzed wywołań modelu. Pliki zapisuje transakcja workspace. Starsze wyniki zachowują odniesienie do wersji przez [Run](../run/README.md).
