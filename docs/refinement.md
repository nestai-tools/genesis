# Etap H · doskonalenie wiedzy podczas pracy

[CLI](cli.md#doskonalenie-wiedzy) · [Skill](../skills/genesis-refine/SKILL.md) · [Decision Model SDK](../evolution/guard.go) · [Testy procesu](../analysis/refine_test.go) · [RFC 14.4](GENESIS-architecture-v0.3.md#144-continuous-knowledge-refinement)

Genesis potrafi wrócić do fragmentu, który okazał się przydatny podczas odpowiedzi, i zaproponować poprawkę dla następnych czytelników. Pierwszy krok zapisuje adres fragmentu. Kolejne kroki sprawdzają, czy można dodać lepszy odsyłacz lub uzupełnić wiedzę. Pytanie użytkownika nie czeka na recenzję.

## Pierwsza próba

Polecenia poniżej zakładają workspace z zatwierdzoną wiedzą. `ask` domyślnie używa dostawcy. `--refine` dodaje do lokalnej kolejki adresy z odpowiedzi. Samo `list` działa offline. Kolejne wywołanie `run` przeprowadza ograniczoną liczbę analiz z użyciem dostawcy.

```sh
genesis ask "Co mówi Królowa o bieganiu?" --workspace demo1 --refine
genesis refine list --workspace demo1
genesis refine run --workspace demo1 --mode auto-review --limit 4 --budget 8000 --ai
genesis refine list --workspace demo1
```

Wynik `reviewed` oznacza pozytywną recenzję. W tym trybie dopiero jawne `accept` publikuje zmianę. `genesis process` nie uruchamia doskonalenia. Własny backend może wywoływać `refine.run` po zakończeniu obsługi pytań. Genesis nie uruchamia pełnego Cross-check ani Reconcile.

## Przykład bez dostawcy

[Gotowa propozycja](examples/demo1/refine.json) dotyczy konkretnego UUID ze zbioru `demo1`. W innym workspace wybierz właściwą kartę przez `genesis search` i sprawdź numer bloku w rozdziale Markdown. Komendy odwołujące się do pliku zakładają uruchomienie z katalogu repozytorium.

```sh
genesis search "keep in the same place" --workspace demo1
genesis refine propose --workspace demo1 --file docs/examples/demo1/refine.json
genesis refine list --workspace demo1
genesis refine review ID --workspace demo1 --prepare
```

Podstaw pełny identyfikator `proposals[].id`. Zadanie dla zewnętrznego agenta zawiera `task.prompt`, `task.schema` i `task.ticket`. Po sprawdzeniu źródła odpowiedź agenta można dostarczyć przez `refine review ID --ticket TOKEN --submit reply.json` z tymi samymi opcjami. Ręczna decyzja jest dostępna także po samodzielnym sprawdzeniu źródeł. Każde z poniższych poleceń zmienia stan.

```sh
genesis refine accept ID --workspace demo1 --reason "Potwierdzone w rozdziale II, blok 138."
genesis refine withdraw ID --workspace demo1 --reason "Wycofanie odsyłacza po próbie."
```

### Wynik próby na kopii demo1

Test lokalny z 18 grudnia 2026 r. użył kopii repozytorium, wymiany z agentem i ręcznej decyzji. Frazę wyszukano w tytule, opisie i treści powiązanych dowodów przez `search`. Test nie wymagał baz zewnętrznych.

| Stan | Wynik wyszukiwania `keep in the same place` |
| --- | --- |
| Przed zmianą | Czerwona Królowa |
| Po publikacji | Bieg Alicji z Czerwoną Królową, Czerwona Królowa |
| Po wycofaniu | Czerwona Królowa |

W `through-the-looking-glass`, sekcji 0015, blok 138 był już dowodem na karcie Królowej. Genesis odrzucił duplikat. Przyjął osobną propozycję połączenia wypowiedzi z wydarzeniem. Commit publikacji zmienił 10 plików, w tym rejestr, kontekst wydarzenia, indeksy i oś wystąpień. Oryginalny dokument i pierwotna ekstrakcja pozostały bez zmian. Próba weryfikuje zachowanie mechanizmu na jednym przykładzie.

## Tryby i limity

| Tryb `refine run --mode` | Działanie |
| --- | --- |
| `off` | Kończy bez wywołania modelu. |
| `propose-only` | Domyślny. Przegląda wskazane podczas pracy bloki i zapisuje propozycje. |
| `auto-review` | Recenzuje oczekujące propozycje, pobiera następne bloki i kontynuuje do wyczerpania limitu. Publikacja wymaga osobnej decyzji. |
| `auto-apply` | Przeprowadza bieżącą recenzję, także wcześniej pozytywnie ocenionych pozycji. Do automatycznej publikacji kwalifikują się wyłącznie dosłowne odsyłacze `navigation` po przejściu wszystkich kontroli. |
| `autonomous` | Po obsłużeniu kolejki szuka dalszych odkryć w jeszcze niesprawdzonych blokach bieżących wydań. Obowiązuje ta sama kontrola publikacji co w `auto-apply`. |

`--limit` obejmuje łącznie wykrywanie i recenzje. Domyślnie 4 wywołania, maksymalnie 64. `--budget` obejmuje szacowaną liczbę tokenów wejścia wraz z instrukcjami i schematem. Domyślnie 8000, maksymalnie 1 000 000. To limit wejścia według estymatora Genesis. Rzeczywiste rozliczenia i koszt odpowiedzi zależą od dostawcy.

`stop` informuje o braku pracy, wyczerpaniu limitu wywołań lub budżetu, nieaktualnej propozycji albo dwóch kolejnych pustych próbach. Każdy krok utrwala wynik. Ponowne wywołanie może dokończyć kolejkę. `refine discover --document DOC --block N` pozwala wrócić do konkretnego bloku, np. po zmianie modelu. Przerwanie w trakcie pracy dostawcy może oznaczać powtórzenie tego wywołania. Genesis wykorzystuje historię i identyfikatory propozycji, aby nie publikować ponownie tej samej zmiany.

## Co trafia do kolejki

- `ask --refine` i `research --refine` po sprawdzeniu cytatów zapisują identyfikator dokumentu, wydanie, SHA-256 i numer bloku. Domyślnie takie zapisy są wyłączone. Błąd zapisu zwraca `refinement_warning` przy zachowanej odpowiedzi.
- `refine discover --instance grant --path summary --prepare` korzysta z publicznego wiersza `catalog.json#UUID` lub `fields.json#UUID` przypiętej publikacji. Potrzebny jest jeden jednoznaczny UUID zgodny z aktualną wiedzą. Pole prywatne lub stara publikacja przerywa operację. Przekazywane są fragmenty dokumentu i dane kart. Odpowiedzi, notatki oraz identyfikator instancji pozostają poza zadaniem.
- `refine propose` przyjmuje ręczny opis odkrycia. Opis, uzasadnienia i cytaty mogą wejść do historii Git. Nie umieszczaj w nich danych z prywatnego wniosku.
- `refine discover` oraz `refine review` działają w trybie agenta lub, po `--ai`, przez lokalnie skonfigurowane CLI. Fragmenty źródeł i dane kart mogą trafić do dostawcy. Propozycje i recenzje mają [oddzielne modele](models.md) i schematy odpowiedzi dla [wykrywania](GenesisSchemas/refine-discover/response.schema.json) oraz [oceny](GenesisSchemas/refine-review/response.schema.json).

## Rodzaje zmian

`subject` jest UUID istniejącej karty. `sources` wskazuje bieżący dokument, numer bloku i unikalny dosłowny cytat. Genesis wylicza adres bajtowy i sprawdza widoczny Markdown z treścią tego wydania. Każda propozycja ma `reason` i `value`.

| `kind` | Zastosowanie i warunek |
| --- | --- |
| `navigation` | Krótka fraza z cytatu, do 160 bajtów. Wspomaga wyszukiwanie i wiąże blok z kartą. Jeden aktywny wpis na kartę i blok wydania. |
| `summary` | Uzupełnienie opisu karty na podstawie cytatu. Wymaga ręcznej akceptacji. |
| `assertion` | Dodatkowe twierdzenie z `predicate` i `value`. Wymaga ręcznej akceptacji. |
| `relation` | Kierunkowe powiązanie z `target`, `predicate` oraz opisem w `value`. Wymaga ręcznej akceptacji. |
| `contradiction` | Sygnał do analizy z dwoma różnymi cytatami. Recenzent sprawdza zakres, czas, autora wypowiedzi i znaczenie. |
| `identity`, `temporal`, `artifact`, `schema`, `projection`, `validation` | Sugestie dla właściwego procesu dziedzinowego. Można je ocenić i zachować w historii. Bezpośrednia publikacja jest wyłączona, podobnie jak dla `contradiction`. |

`refine discover` przetwarza jeden blok i zwraca do trzech propozycji. Do porównania dwóch cytatów użyj `refine propose` z `kind: "contradiction"`. Zmiany definicji projekcji nadal przechodzą przez [project review i project enhance](projection-designer.md#review-i-enhance).

## Kontrola publikacji

1. Genesis sprawdza tożsamość obiektów, dosłowność cytatu, pokrycie wcześniejszymi dowodami i historię danego wpisu. Odrzucone propozycje zachowują powód. `reopen` wymaga uzasadnienia i ponownej walidacji.
2. Recenzja odbywa się poza blokadą workspace. [Decision Model SDK](../evolution/guard.go) sprawdza identyfikator zadania, werdykt, powód i komplet odsyłaczy przy akceptacji. `ambiguous` i `deferred` wymagają dalszej decyzji. Błędna odpowiedź przerywa operację.
3. Przed zapisem Genesis sprawdza aktualny stan, wersję propozycji i rejestr modeli. Wykrywa powrót do wcześniejszej znormalizowanej wartości, także w cyklu A → B → C → A. Semantyczną równoważność parafraz ocenia recenzent.
4. Automatyczna publikacja wymaga pozytywnej recenzji, osobnego modelu dla odkrycia i recenzji AI oraz lokalnie zatwierdzonego wyniku jakości dla `navigation`. Automatyczna decyzja nie zastąpi ręcznej. Ręczne `accept` wymaga powodu i nadal podlega kontroli źródeł, historii i wersji.
5. [Publikacja](../analysis/refine_view.go) zapisuje decyzję i przyrostowe widoki Markdown w jednej transakcji Git. Wymaga włączonego `git.auto_commit` oraz czystych wejść. Zmiana wydania ukrywa nieaktualne adnotacje. Wycofanie ostatniej publikacji usuwa aktywną adnotację i pozostawia jej historię.
6. `genesis.Invoke` po zapisie odświeża włączone indeksy oraz automatyczne projekcje deterministyczne. Niedostępne usługi mają własną [kolejkę synchronizacji](installation.md). Projekcje wymagające modelu zachowują osobne uprawnienia. Istniejące instancje pozostają na przypiętej generacji do jawnej migracji.

## Rejestr jakości modeli

`genesis refine registry` pokazuje lokalizację pliku `evolution.json` w katalogu konfiguracji użytkownika Genesis. Brak rejestru daje `unconfigured`. Można wtedy zbierać propozycje, oceniać je i ręcznie zatwierdzać. Próba automatycznej publikacji zostaje odroczona.

Poniższy szablon używa fikcyjnych danych. Administrator wybiera porównywalny benchmark, zatwierdza wynik i przypisuje nazwę wywoływaną przez dostawcę do konkretnego wydania. Zmienne aliasy wymagają ponownego potwierdzenia po zmianie wersji. Genesis nie potwierdza zdalnie wersji uruchomionej przez usługę.

```json
{
  "schema": "genesis.evolution/v1",
  "revision": "policy-test-1",
  "minimum": 90,
  "margin": 2,
  "models": [{
    "provider": "codex",
    "model": "MODEL_ID",
    "revision": "MODEL_REVISION",
    "profile": "navigation",
    "benchmark": "BENCHMARK_ID",
    "version": "PROTOCOL_VERSION",
    "source": "BENCHMARK_SOURCE",
    "retrieved_at": "2026-12-18T12:00:00Z",
    "snapshot_sha256": "REPLACE_WITH_64_LOWERCASE_HEX_DIGITS",
    "score": 95,
    "uncertainty": 1,
    "approved_by": "ADMINISTRATOR"
  }]
}
```

Umieść oryginalny plik wyników w `benchmarks/<sha256>` obok `evolution.json`, bez rozszerzenia. Genesis sprawdza sumę pliku oraz poprawność deklaracji. Za zgodność wpisanego wyniku z materiałem odpowiada administrator. Skala wynosi 0–100, wyższy wynik jest lepszy. Dolna granica oceny musi osiągać minimum, a przy aktualizacji przekroczyć poprzedni wynik powiększony o niepewność i margines. Porównanie wymaga zgodności nazwy i wersji benchmarku. Rejestr nie jest pobierany z projektu ani z odpowiedzi AI.

## Pliki i integracja

- `.genesis/refinements.json` przechowuje lokalną kolejkę, historię propozycji, odrzuceń i pokrycie bloków. Warto ją objąć prywatną kopią zapasową. Plik zawiera cytaty po utworzeniu propozycji.
- `knowledge/refinements/ledger.json` i `knowledge/refinements/index.md` zawierają opublikowane decyzje. Po awarii między commitem a lokalnym zapisem Genesis odczyta potwierdzenie z rejestru. Wpisy są widoczne w widokach `projections/` i odczycie wiedzy. Tekst oryginalnych dokumentów i kart ekstrakcji pozostaje zachowany.
- Aplikacje Go mogą używać `genesis.Invoke` lub [analysis.Refine](../analysis/refine.go). Bezpośredni użytkownik `analysis.Refine` odpowiada za odświeżenie zewnętrznych indeksów po publikacji.
- [Serwer](serve.md) obsługuje `refine.list`, a z `--write` również `refine.propose`, `refine.discover`, `refine.review`, `refine.run`, `refine.reject` i `refine.reopen`. Dostawca wymaga `--allow-ai` i `"ai": true`. Ręczne zatwierdzenie, wycofanie oraz inspekcja rejestru są zastrzeżone dla lokalnego CLI i zaufanego hosta Go. W `ask` i `research` ustaw `input.refine` na `true`, aby zachować adresy przywołanych źródeł.
