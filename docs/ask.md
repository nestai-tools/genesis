# Pytania z cytatami

[Wybór źródła odpowiedzi](korzystanie-z-wiedzy.md#skąd-pochodzi-odpowiedź) ma znaczenie, gdy opis obiektu w projekcji jest skrótem albo zawiera prywatne notatki. Pytanie do dokumentów pozwala sprawdzić dosłowne brzmienie tekstu.

Domyślnie pytanie dotyczy wiedzy jednego workspace. Opcja [`--with-links`](workspaces.md#połączenia-workspace) rozszerza zakres o bezpośrednio podłączone projekty. Oddzielny wariant [`--instance ID`](instances.md#pytania-do-grafu-instancji) korzysta z grafu przypiętej publikacji i wybranych dodatków. W obu wariantach można przygotować zadanie lokalnie przez `--prepare`.

Opcjonalne `--refine` dodaje do [kolejki etapu H](refinement.md) adresy bloków z potwierdzonych cytatów. Pytanie i odpowiedź pozostają poza kolejką.

Po analizie i [zatwierdzeniu wiedzy](knowledge.md) uruchom polecenia w katalogu workspace lub podaj jego alias przez `--workspace NAZWA`. Dobierz pytanie do własnych dokumentów.

```bash
genesis ask "Kiedy należy złożyć raport?"
genesis ask "Jakie załączniki są wymagane do raportu?" --json
```

Przy aktualnych [lokalnych projekcjach](indexes.md) `ask` szuka nazw i aliasów w grafie. Przy luźnym pytaniu korzysta też z wektorów opisów kart i sekcji. Łączy te wskazówki z wyszukiwaniem dosłownym. Przed przekazaniem fragmentów modelowi weryfikuje dokument, wydanie, blok, ścieżkę oraz treść Markdown względem zapisanej ekstrakcji. Pole `retrieval` w JSON wskazuje użyty adapter lub powód użycia wyszukiwania plikowego (`offline`, `stale`). Do podglądu bez generowania odpowiedzi służy `genesis retrieve "raport"`.

Domyślnie Genesis używa ustawień `ai` z `genesis.init.json` i lokalnego logowania do CLI dostawcy. Na czas jednego pytania można wybrać `--provider codex` lub `--provider claude`, `--model`, `--effort` i `--language`. Do dostawcy trafiają pytanie, część katalogu, a następnie wybrane oryginalne fragmenty i powiązane wpisy wiedzy. Te wywołania mogą zużywać limit konta. Genesis nie zapisuje pytań ani odpowiedzi w repozytorium.

## Jak powstaje odpowiedź

1. Genesis sprawdza aktualne źródła i ładuje zatwierdzoną wiedzę. Model widzi pytanie i listę typów oraz nazw artefaktów do 32 000 bajtów etykiet. Zwraca plan zawierający od 1 do 16 krótkich haseł.
2. Silnik wyszukuje nazwy, aliasy, tematy, twierdzenia, relacje i cytaty. Do dopasowań dobiera całe bloki z tych samych sekcji, m.in. wypowiedź poprzedzającą cytat. Pobiera bloki na przemian z poszczególnych dokumentów i haseł. Powtórzenia tego samego bloku usuwa.
3. Model odpowiada na podstawie tekstu, wskazując cytaty. Genesis sprawdza, czy każdy cytat występuje dokładnie raz we wskazanym bloku, i oblicza zakres bajtów w oryginalnym fragmencie ekstrakcji. Przy zmianie stanu wiedzy odrzuca stary wynik. Trafność interpretacji można ocenić w podlinkowanej sekcji.

4. Jeżeli wszystkie przesłanki [zatwierdzonego wniosku](GenesisSchemas/discovery/README.md) mieszczą się w kontekście, model może wybrać go przez UUID. Genesis wstawia oznaczenie `[inferred]`, uzasadnienie i cytaty z każdego dokumentu. Odrzucone i niejednoznaczne propozycje relacji pozostają w raporcie.
5. Analogicznie model może wskazać datę lub kolejność z [Temporal](GenesisSchemas/temporal/README.md) oraz werdykt [Reconcile](GenesisSchemas/reconcile/README.md). Genesis oznacza daty przez `[temporal]`, a porównania zgodnie z decyzją, np. `[conflict]`, `[ambiguous]` albo `[changed]`. Dla porównania dołącza cytaty z obu dokumentów. Jeśli budżet nie mieści wszystkich przesłanek, wpis nie trafia do wyboru. Pełny rejestr porównań jest w `projections/reconcile/index.md`.

`--budget` domyślnie wynosi 12 000 szacowanych tokenów. Obejmuje bloki przekazane do syntezy i podpowiedzi o wnioskach. Plan, pytanie, instrukcje i odpowiedź liczą się osobno. `included_blocks` i `omitted_blocks` dotyczą bloków wybranych przez plan. Nawet przy zerowej liczbie pominięć wyszukiwanie może nie objąć wszystkich istotnych miejsc. W przypadku wątpliwości sprawdź też [nawigację](navigation.md) i pełne sekcje. Polecenie korzysta z tekstu bieżących rewizji. Nie interpretuje obrazów ani nut.

## Praca w bieżącej sesji

Poproś agenta o użycie [genesis-ask](../skills/genesis-ask/SKILL.md). Host może również wywoływać [akcję Go](agents.md) albo obsłużyć zadania w terminalu. Uruchom następujące etapy w prywatnym katalogu tymczasowym, zapisując odpowiedź na każde zadanie w osobnym pliku. Zastąp znaczniki odpowiednimi wartościami `task.ticket`.

```bash
q='Jakie załączniki są wymagane do raportu?'
genesis ask "$q" --prepare
genesis ask "$q" --submit plan.json --ticket "<ticket-1>"
genesis ask "$q" --queries plan.json --submit answer.json --ticket "<ticket-2>"
```

Opcje agentowe zwracają JSON i nie uruchamiają dodatkowego dostawcy. Zachowaj identyczne pytanie, budżet, język i model. [Schematy](GenesisSchemas/ask/README.md) opisują oba pliki i wynik. `status=pending` oznacza kolejne zadanie. Pozostałe wartości kończą przebieg.

| Status | Znaczenie |
| --- | --- |
| `answered` | Model odpowiedział i wskazał zweryfikowane cytaty. |
| `partial` | Model znalazł podstawę do odpowiedzi na część pytania. |
| `insufficient` | Pole `reason` wskazuje brak aktualnej wiedzy, brak dopasowań, zbyt mały budżet lub niewystarczające dowody. |
