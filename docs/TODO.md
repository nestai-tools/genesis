# Genesis · TODO

[Dokumentacja](README.md) · [Stan wszystkich kryteriów](roadmap.md) · [Dostępne funkcje](features.md) · [Historia zmian](../CHANGELOG.md)

## Najbliższe próby odbiorowe

Proponowana kolejność na podstawie [planu etapu 1](roadmap.md#odbiór-etapu-1) i [MVP z RFC](roadmap.md#realizacja-mvp). Wynik każdej próby powinien zawierać wersję Genesis, użyte dane, oczekiwany rezultat i link do raportu.

- [ ] **Etap 1, pkt 2** — dodać dwa rzeczywiście różne wydania dużej instrukcji. Sprawdzić oryginały, idempotencję i historyczny cytat prowadzący do strony pierwszego wydania.
- [ ] **Etap 1, pkt 3 i 6** — porównać analizę identycznego PDF-u przez Codex CLI i Claude Code w osobnych projektach. Powtórzyć na PDF-ie z drugiej domeny i zweryfikować drogę od indeksu do cytatu. Porównywać pokrycie i poprawność adresów, dopuszczając różne opisy.
- [x] **MVP-10** — [walidacja projekcji](validation.md) z historii Git, porównanie plików, manifestów, indeksów i wyszukiwania na `demo1`.
- [x] **MVP-10** — [wektory Qwen3 niezależne od partii](validation.md#wynik-po-zmianie-kodera), nowa wersja klucza pamięci i pomiar kosztu. Na `demo1` potwierdzono zgodność 529 par wektorów i 18 wyników wyszukiwania.
- [ ] **MVP-10** — uzupełnić [próbę przyrostową](roadmap.md#próba-przyrostowa) o pomiar od importu przez ekstrakcję i akceptację. Historia Git pozwala już sprawdzić, jak zmieniała się wspólna karta Alicji.
- [ ] **Profile dziedzinowe** — porównać wyniki [fikcyjnego regulaminu](profiles.md) z większym zbiorem po uzyskaniu zgody na analizę. Sprawdzić wyjątki od reguł, liczbę podobnych definicji, zgodność cytatów i koszt uzupełniania wcześniejszych dokumentów.
- [ ] **Temporal** — rozszerzyć [próbę na pełnych tomach](demo2-tex.md#pełne-tomy-i-test-odpowiedzi) o przypadki oznaczone jako niejednoznaczne. Sprawdzono adresy cytatów i rozróżnienie roku wydania od oznaczenia dwóch roczników. Pozostaje weryfikacja dat samych badań.

## Rozwój odłożony na kolejne etapy

- [x] [Definicje projekcji i biblioteki](projection-designer.md) obejmują projektowanie z AI, dziedziczenie, przypinanie, przenoszenie, odświeżanie, recenzję i propozycje kolejnych wersji.

- [x] **MVP-06, MVP-07 i MVP-09** — [Projection SDK, Runtime i publikacja generacji](projection-sdk.md). Sprawdzono kompozycję, przerwanie procesu, wznowienie, spójność plików i indeksów oraz ochronę aktywnych generacji w GC.
- [ ] **Grantoza** — przygotować niezależną [projekcję formularza INNOSTART](grantoza.md), mapę kryteriów i profil ocen. Porównać 200 pól, warunki, adresy i źródła z przejrzanym wzorem.
- [ ] **MVP-11** — wdrożyć liczniki zależne od tokenizera. [Warunki odbioru](roadmap.md#częściowe).
- [x] **MVP-12–14** — [rejestr jakości, kontrola zapisu i Decision Model SDK](refinement.md#kontrola-publikacji).
- [x] **MVP-15** — [wykrywanie, recenzja i przyrostowa publikacja odsyłaczy](refinement.md).
- [ ] Zmierzyć precyzję i koszt automatycznych decyzji na dwóch domenach przed rozszerzeniem zakresu automatycznej publikacji.
- [ ] **MVP-16** — wykonać [oba scenariusze domenowe](GENESIS-architecture-v0.3.md#163-rozszerzenie-obu-scenariuszy-nawigacja-i-ewolucja), wraz z pomiarem skuteczności nawigacji, kosztów i błędów decyzji.

## Wyszukiwanie w wielu projektach

- [ ] Zaprojektować jawne zależności między projektami przez [trwałe UUID](workspaces.md). Wyszukiwanie ma wskazywać projekt, wydanie i źródło każdego wyniku oraz respektować zakres odczytu. Do tego czasu zapytanie wybiera jedną lokalną instancję projektu.

---

Poniżej zachowano szczegółowe kryteria ukończonych prac i [scenariusz `refine`](#sprzężenie-zwrotne-podczas-pracy-z-dokumentami). Pełny wykaz działających funkcji znajduje się w [katalogu akcji](features.md#katalog-akcji).

## IMPORTANT · Relation Discovery

- [x] Dodać etap AI, który odkrywa i proponuje nowe relacje między artefaktami na podstawie przesłanek z różnych dokumentów.

**Status** · Wdrożono 16 grudnia 2026 r. · [Schemat, CLI i korekty](GenesisSchemas/discovery/README.md)

[Przebieg](process.md#d--automatyczny-przebieg) ustala wspólne UUID podczas przeglądu tożsamości. Do odkrywania relacji wystarczają zatwierdzone relacje i cytaty z różnych dokumentów. Można wykorzystać wcześniej zapisany raport [opcjonalnego audytu](process.md#opcjonalny-cross-check).

Ekstrakcja → uzgodnienie tożsamości → **Relation Discovery** → Auto Review relacji → publikacja wniosków

### Kryteria akceptacji

- [x] AI analizuje relacje wokół wspólnych artefaktów oraz dostępne uwagi z kontroli krzyżowej. Rozróżnia pominięte relacje wyrażone wprost i wnioski z wielu źródeł. Wspólny sąsiad wyznacza kandydatów. Recenzent sprawdza uzasadnienie.
- [x] Każda propozycja `inferred` zawiera oba UUID, kierunek, predykat, uzasadnienie, poziom pewności i dowody z co najmniej dwóch dokumentów. [Relacja v1](GenesisSchemas/relation/README.md) zachowuje pojedynczy dowód.
- [x] Osobny przebieg AI sprawdza przesłanki, sprzeczności i duplikaty. Raport zachowuje uzasadnienia, niejednoznaczności i historię korekt.
- [x] Karty, `relations` i `ask` zachowują oznaczenie `inferred` oraz cytaty z każdego źródła.
- [x] [Test na fragmentach dwóch tomów z demo2](demo2-tex.md#relation-discovery) obejmuje uzasadniony wniosek, odrzucenie pozornego związku i ponowne uruchomienie bez powielania relacji.

[Raport z prób na dwóch tomach](demo2-tex.md) i [pomiary indeksów](indexes.md) opisują konkretne przebiegi. Aktualny etap można sprawdzić przez `genesis status --workspace demo2 --watch`, a pozostałe kroki przez `genesis plan --workspace demo2`.

## Temporal i Reconcile · 17 grudnia 2026 r.

- [x] [Temporal Discovery](GenesisSchemas/temporal-discovery/README.md) działa jako osobny skill z planem lokalnym, recenzją AI, kontrolą spójności i korektami. Wiąże wątki ze zdarzeniami i artefaktami.

- [x] [Temporal](GenesisSchemas/temporal/README.md) rozdziela osie czasu, zachowuje niepełne daty, publikuje chronologię i weryfikuje powiązania w osobnym przebiegu.
- [x] [Reconcile](GenesisSchemas/reconcile/README.md) odróżnia konflikty, zmiany w czasie, zgodność i przypadki niejednoznaczne. Zachowuje oba dowody oraz ręczne korekty.
- [x] Temporal działa w zwykłym `process`. [Pełny Reconcile](process.md#opcjonalny-reconcile) wymaga `--reconcile` lub osobnej komendy `knowledge reconcile`. Oba etapy mają skille, podgląd w TUI i obsługę wyników w `ask`. [Test na dwóch fragmentach](demo2-tex.md#temporal-i-reconcile) oraz [test sprzecznych dat](../analysis/synthesis_test.go) obejmują wznowienie i kontrolę cytatów.

## Wdrożone projekcje i audyt

- [x] [Instancje projekcji A–G](instances.md) z historią, kontekstem, zależnościami, walidacją lokalną, przyrostową ekstrakcją deklaracji i oceną semantyczną.

- [x] [Lekkie projekcje Markdown](indexes.md) z automatycznym odświeżaniem po imporcie, odczytem cytatów z plików i selekcją sekcji w Cross-check. Porównano lokalnie E5 i BGE-M3.
- [x] [Pierwsza wersja runtime projekcji](indexes.md) z adapterami pgvector i Neo4j, lokalnym modelem, walidacją i selektywnym Cross-check.
- [x] Pozostawić [Cross-check jako opcjonalny audyt](crosscheck-cost.md) i sprawdzić, czy Discovery działa niezależnie od niego.

## Sprzężenie zwrotne podczas pracy z dokumentami

Działa [etap H](refinement.md) z kolejką bloków, osobnym wykrywaniem i weryfikacją. Domyślne pytania pozostają operacjami odczytu. Po dodaniu `--refine` do `ask` lub `research` trafiają do kolejki tylko adresy cytowanych bloków. [Próba na kopii demo1](refinement.md#wynik-próby-na-kopii-demo1) potwierdziła odrzucenie duplikatu, publikację i wycofanie nowego powiązania zdarzenia z blokiem 138.

Dalszy rozwój obejmuje wykrywanie semantycznych parafraz, ponowną selekcję po zmianie modelu i osobne operacje dziedzinowe dla sugestii o tożsamości, chronologii lub schemacie.

### Porównanie pojedynczych twierdzeń

Od 16 grudnia 2026 r. [Delta](process.md#c--zmiana-wiedzy) obejmuje wyłącznie rewizje jednego dokumentu. Pełne porównanie dokumentów obsługuje opcjonalny Reconcile. Dziś `refine propose` przyjmuje ręcznie wskazaną parę cytatów jako `contradiction`. Pozostaje automatyczny dobór par i testy jakości interpretacji.

- [ ] Gdy agent w trybie `on-discovery` zauważy możliwą sprzeczność lub użytkownik wskaże konkretną parę, odczytać z Markdown oba cytaty i ich bezpośredni kontekst. Wspólny UUID sam w sobie nie uruchamia analizy.
- [ ] Ustalić, czy oba źródła przypisują temu samemu obiektowi wzajemnie wykluczające się wartości tej samej cechy w tym samym czasie i znaczeniu. Zachować informację, kto wypowiada każdą opinię. Rozróżnić zmianę w czasie, odmienną ocenę i niepewność.
- [ ] Zgłaszać `ContradictionDetected` z obiema przesłankami i uzasadnieniem wykluczenia tylko wtedy, gdy rzeczywiście nie mogą być jednocześnie prawdziwe. Przypadek nierozstrzygnięty trafia do przeglądu jako `ambiguous`. Wynik jednostkowy nie stanowi raportu z całego workspace.
- [ ] Test z grzechotką w `demo1` powinien zachować wypowiedzi obu postaci. Zakup wczoraj i stary przedmiot mogą współistnieć. Słowa „nowa” i „stara” mogą wyrażać różne oceny. Poprawne przytoczenie tych ocen przez dwa źródła jest zgodne. Pozytywnym testem konfliktu są dwie wykluczające się dokładne daty tej samej, jednoznacznie zidentyfikowanej publikacji.

**Pomiar w `demo1` z 16 grudnia 2026 r.** Dla 47 wspólnych podmiotów pełny plan obejmował 243 653 pary i 1 836 partii. Aż 1 762 partie dotyczyły Alicji. Szacunek wejścia wyniósł 3 662 224 tokeny. W 572 zgodnych z poprzednimi ustawieniami partiach z pamięci podręcznej było 319 ocen `compatible`, 74 `equivalent`, jedna `ambiguous` i jedna `conflict`. To częściowy wynik sprzed zmiany instrukcji. Jedyny wskazany konflikt zestawiał słowa Tweedleduma ze śpiewnika (`songs-from-through-the-looking-glass`, sekcja 0015) z opinią Alicji (`through-the-looking-glass`, sekcja 0027). Dane nie potwierdzają błędu źródła.
