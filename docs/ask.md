# Pytania z cytatami

[Wybór źródła odpowiedzi](korzystanie-z-wiedzy.md#skąd-pochodzi-odpowiedź) ma znaczenie, gdy opis obiektu w projekcji jest skrótem albo zawiera prywatne notatki. Pytanie do dokumentów pozwala sprawdzić dosłowne brzmienie tekstu.

Domyślnie pytanie dotyczy wiedzy jednego workspace. Opcja [`--with-links`](workspaces.md#połączenia-workspace) rozszerza zakres o bezpośrednio podłączone projekty. Oddzielny wariant [`--instance ID`](instances.md#pytania-do-grafu-instancji) korzysta z grafu przypiętej publikacji i wybranych dodatków. W obu wariantach można przygotować zadanie lokalnie przez `--prepare`.

Aby pytać już po publikacji struktury, użyj [`genesis ask "Kiedy złożyć raport?" --markdown`](markdown.md). Genesis wybiera bloki lokalnie. Jawne wywołanie dostawcy zleca mu jedno zadanie odpowiedzi. `--prepare` zwraca zadanie bez wysłania go do dostawcy.

Wyniki mogą zawierać materiał przed zatwierdzeniem. Sprawdź `draft`, `sources[].document_id`, `revision`, `block` i numer strony `page` dla PDF. [`--expect-sources`](markdown.md#kontrola-wydania) wiąże pytanie z wybraną paczką dokumentów.

## Pytanie z planem i grafem

W Grantozie przycisk **Zapytaj o dokumenty** korzysta z `--hybrid`. Tryb działa od chwili przygotowania struktury, również podczas dalszej analizy.

```bash
genesis ask --hybrid --language pl -- "Kto składa wniosek w OSF i jak logują się cudzoziemcy?"
```

1. W pierwszym zadaniu AI dostaje całe pytanie, rozpoznane kody języków, liczbę dokumentów i budżet. Rozdziela warunki i wyjątki na zapytania w językach dokumentów. Treść dokumentów trafia dopiero do zadania odpowiedzi.
2. Genesis sprawdza [plan](GenesisSchemas/ask-hybrid-plan/response.schema.json). Wyszukuje w SQLite FTS5 do ośmiu zapytań i do sześciu dosłownych fraz. Do sześciu nazw i aliasów oraz adresy trafień prowadzą do kart w aktualnym, zatwierdzonym grafie. Przejście obejmuje jeden lub dwa kroki po bezpośrednich relacjach. Model przekazuje dane. Zapytania SQL i Cypher są zdefiniowane w programie.
3. Genesis wraca do dokumentów po identyfikatorze, rewizji i numerze bloku. Uwzględnia sąsiednie fragmenty tej samej sekcji oraz wartości z tabel. Sprawdza źródła i układa fragmenty w granicach budżetu. Graf dostarcza odsyłacze. Tekst do cytowania pochodzi z dokumentów.
4. Model ocenia zebrane fragmenty i odpowiada z cytatami. Genesis sprawdza zgodność wydania, tekstu i pozycji cytatu. Brak trafień kończy zadanie bez drugiego wywołania. Poprawny adres cytatu nadal wymaga oceny, czy uzasadnia wniosek.

`retrieval=hybrid` i `graph_status=used` oznaczają, że co najmniej jeden wskazany przez graf blok trafił do zadania odpowiedzi. `graph_blocks` uwzględnia także trafienia wspólne z SQLite. Przy braku grafu, starszej generacji lub przerwie w działaniu Neo4j Genesis używa lokalnego indeksu i Markdown. Planowanie i odpowiedź nadal wymagają modelu. Samo pytanie nie uruchamia Dockera ani przebudowy grafu.

W pracy z agentem użyj `--hybrid` na każdym z [trzech wywołań](#praca-w-bieżącej-sesji). W ostatnim prześlij przez `--queries` cały niezmieniony plan, łącznie z `graph_terms`, `depth`, `markdown_terms` i `neighbors`. W interfejsie akcji ustaw `hybrid=true` i przy ostatniej odpowiedzi dodaj obiekt `hybrid_plan`. Dołączenie `--expect-sources` wymaga pełnej paczki. Ten tryb obejmuje jeden workspace. `--with-links`, `--instance`, `--refine` oraz `--markdown` są odrębnymi wariantami.

[Pomiar na 39 dokumentach](../benchmarks/hybrid/README.md) rozdziela planowanie, lokalne wyszukiwanie i odpowiedź.

## Pytania do zatwierdzonej wiedzy

Opcjonalne `--refine` dodaje do [kolejki etapu H](refinement.md) adresy bloków z potwierdzonych cytatów. Pytanie i odpowiedź pozostają poza kolejką.

Po analizie i [zatwierdzeniu wiedzy](knowledge.md) uruchom polecenia w katalogu workspace lub podaj jego alias przez `--workspace NAZWA`. Dobierz pytanie do własnych dokumentów.

```bash
genesis ask "Kiedy należy złożyć raport?"
genesis ask "Jakie załączniki są wymagane do raportu?" --json
```

Przy aktualnych [lokalnych projekcjach](indexes.md) `ask` szuka nazw i aliasów w grafie. Przy pytaniu opisowym uwzględnia słowa, nazwy i powiązania kart, sekcji, twierdzeń i bloków. Dla `--with-links` każdy workspace wyszukuje oddzielnie. Genesis przeplata wyniki we wspólnym budżecie i zachowuje oznaczenie źródła. Przed przekazaniem fragmentów modelowi weryfikuje dokument, wydanie, blok, ścieżkę oraz treść Markdown względem zapisanej ekstrakcji. Pole `retrieval` w JSON wskazuje użyty adapter lub powód użycia wyszukiwania plikowego (`offline`, `stale`). Do podglądu bez generowania odpowiedzi służy `genesis retrieve "raport"`.

Domyślnie Genesis używa ustawień `ai` z `genesis.init.json` i lokalnego logowania do CLI dostawcy. Na czas jednego pytania można wybrać `--provider codex` lub `--provider claude`, `--model`, `--effort` i `--language`. Do dostawcy trafiają pytanie, część katalogu, a następnie wybrane oryginalne fragmenty i powiązane wpisy wiedzy. Te wywołania mogą zużywać limit konta. Genesis nie zapisuje pytań ani odpowiedzi w repozytorium.

## Jak powstaje odpowiedź

1. Genesis sprawdza aktualne źródła i ładuje zatwierdzoną wiedzę. Model widzi pytanie, rozpoznane języki dokumentów i listę typów oraz nazw artefaktów do 32 000 bajtów etykiet. Zwraca plan zawierający od 1 do 16 krótkich haseł.
2. Silnik wyszukuje nazwy, aliasy, tematy, twierdzenia, relacje i cytaty. Do dopasowań dobiera całe bloki z tych samych sekcji, m.in. wypowiedź poprzedzającą cytat. Pobiera bloki na przemian z poszczególnych dokumentów i haseł. Powtórzenia tego samego bloku usuwa.
3. Model odpowiada na podstawie tekstu, wskazując cytaty. Genesis sprawdza, czy każdy cytat występuje dokładnie raz we wskazanym bloku, i oblicza zakres bajtów w oryginalnym fragmencie ekstrakcji. Przy zmianie stanu wiedzy odrzuca stary wynik. Trafność interpretacji można ocenić w podlinkowanej sekcji.

4. Jeżeli wszystkie przesłanki [zatwierdzonego wniosku](GenesisSchemas/discovery/README.md) mieszczą się w kontekście, model może wybrać go przez UUID. Genesis wstawia oznaczenie `[inferred]`, uzasadnienie i cytaty z każdego dokumentu. Odrzucone i niejednoznaczne propozycje relacji pozostają w raporcie.
5. Analogicznie model może wskazać datę lub kolejność z [Temporal](GenesisSchemas/temporal/README.md) oraz werdykt [Reconcile](GenesisSchemas/reconcile/README.md). Genesis oznacza daty przez `[temporal]`, a porównania zgodnie z decyzją, np. `[conflict]`, `[ambiguous]` albo `[changed]`. Dla porównania dołącza cytaty z obu dokumentów. Jeśli budżet nie mieści wszystkich przesłanek, wpis nie trafia do wyboru. Pełny rejestr porównań jest w `projections/reconcile/index.md`.

## Pytanie po polsku, dokument po angielsku

Możesz zapytać „Kiedy sprawdzić zawór po odłączeniu zasilania?” nawet wtedy, gdy instrukcję napisano po angielsku, a w katalogu urządzenie nazywa się „Zawór”. Genesis rozpoznaje język lokalnie na próbkach oryginalnego tekstu. Do planisty trafiają tylko kody rozpoznanych języków. Przy zbyt krótkim lub niejednoznacznym tekście kod może zostać pominięty. Opcja `--language` nadal określa język odpowiedzi.

W tym samym wywołaniu `ask-plan` model może zaproponować na przykład `["Zawór", "after disconnecting power"]`. Dzięki temu wyszukiwarka szuka również w treści bloków, które nie mają własnego opisu w katalogu.

Po otrzymaniu planu Genesis sprawdza też, co da się dopisać lokalnie. Jeśli zatwierdzony alias „pressure valve” występuje w aktualnym cytacie dotyczącym zaworu, może go wykorzystać do wyszukiwania. Gdy w planie brakuje zwrotu „after disconnecting power”, Genesis może go odnaleźć w cytacie do relacji „po odłączeniu zasilania”. Wymaga wtedy, aby ten sam zwrot wystąpił w innym bloku razem z hasłem planu lub potwierdzonym aliasem. Gdy pasuje kilka różnych fragmentów tego cytatu, Genesis pomija tę podpowiedź.

W wyniku `--json` pole `queries` zachowuje plan modelu. Opcjonalne `source_terms` pokazuje hasła dodane lokalnie. Do `--queries` przekaż pierwotny plik planu bez zmian. Rozszerzenie działa automatycznie, również bez indeksu, bez dodatkowego wywołania modelu i bez zwiększania obliczonego limitu bloków. Przy `--with-links` każdy workspace dobiera dodatkowe hasła ze swojej wiedzy. Orientacyjne dopasowanie ułatwia znalezienie tekstu. Odpowiedź wciąż wymaga dokładnego cytatu z oryginału.

## Ile tekstu trafia do odpowiedzi

Po otrzymaniu planu Genesis przesuwa wyżej bloki zawierające kilka różnych haseł. Następnie dobiera materiał na przemian z wyników indeksu i z list dla poszczególnych dokumentów i haseł. Ten sam blok trafia do odpowiedzi tylko raz.

Domyślny budżet `ask` dla dokumentów zaczyna się od 2400 szacowanych tokenów. Każde kolejne hasło planu dodaje 600 tokenów, a każdy dodatkowy dokument na początku list wyników dodaje 1200. Dla dwóch haseł i dwóch dokumentów daje to 4200. Genesis może zwiększyć tę wartość, aby zmieścić pierwsze pełne bloki z metadanymi. Górna granica automatycznego doboru to 12 000. Zadanie `ask-plan` podaje tę granicę, a zadanie `ask` podaje wyliczony budżet. Przy `--submit` powtórz opcje pierwotnego wywołania.

Użyj np. `genesis ask "Kiedy należy złożyć raport?" --budget 6000 --json`, aby ustawić stały limit. Obejmuje on bloki przekazane do syntezy i podpowiedzi o wnioskach. Genesis pomija zbyt duże bloki w całości. W JSON porównaj `budget` z `estimated_tokens`. Plan, pytanie, instrukcje i odpowiedź liczą się osobno. `included_blocks` i `omitted_blocks` dotyczą bloków wybranych przez plan. Nawet przy zerowej liczbie pominięć wyszukiwanie może nie objąć wszystkich istotnych miejsc. W przypadku wątpliwości sprawdź też [nawigację](navigation.md) i pełne sekcje. Polecenie korzysta z tekstu bieżących rewizji. Nie interpretuje obrazów ani nut.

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
