# Test demo2 · dwa tomy matematyczne

15 grudnia 2026 r. przetestowano import dwutomowej monografii Isaaca Todhuntera o przyciąganiu i kształcie Ziemi. Oba tomy udostępnia Project Gutenberg. Liczby stron odnoszą się do plików PDF wraz z okładkami.

| Dokument | Strony PDF | Strony z tekstem | Obrazy | Akapity TeX | Akapity ze wskazówką strony |
| --- | ---: | ---: | ---: | ---: | ---: |
| [todhunter-1](https://www.gutenberg.org/ebooks/69831) | 591 | 590 | 12 | 3002 | 2485 |
| [todhunter-2](https://www.gutenberg.org/ebooks/69832) | 596 | 595 | 6 | 3081 | 2480 |
| Razem | 1187 | 1185 | 18 | 6083 | 4965 |

## Co sprawdzono

1. W `demo2` obydwa PDF-y zaimportowano jako r1. Powtórzenie importu zachowało numery rewizji. W osobnym katalogu scalono PDF-y przy użyciu `pdfunite`. Import jednego pliku o 1187 stronach trwał 5,18 s. Tekst stron oraz ich kolejność po uwzględnieniu przesunięcia drugiego tomu były takie same jak w oddzielnych importach.
2. [Import PDF i TeX](tex.md) utworzył r2 w każdym dokumencie. Obie operacje trwały po 2,43 s w tym środowisku. Odczyt historycznych oryginałów przez `show` dał identyczne bajty jak pobrane pliki. Dane o stronach w `pdf_fragments` zgadzały się z ekstrakcją r1. Sprawdzono skróty wszystkich 18 obrazów.
3. Dla obu wydań r2 przygotowano zadania `analyze --stage structure --parallel --prepare`. Po złożeniu bloków według numeru fragmentu wszystkie 6083 akapity odpowiadały tekstowi w źródłach i zakresom bajtów w `content.md`. Jeden długi indeks nazwisk w tomie II wymagał podziału na kilka części.
4. W tomie II w artykule 837, strona 61 PDF, ekstrakcja tekstowa r1 rozdzielała licznik i mianownik. W zadaniu r2 blok 298 zawierał zapis `\frac{a^2}{r^2} = 1 + kx^2` i dalsze rozwinięcie z indeksami dolnymi. Wskazówka strony prowadziła do strony 61, a dokładny odsyłacz do wierszy 2343–2351 pliku `source.tex`. Pozostałe wskazówki stron są automatyczne i nie były ręcznie potwierdzane.
5. `plan --json` i `process --dry-run --json` zwróciły zgodne wyniki. Dla samych PDF-ów plan wskazywał 1 401 642 tokeny wejścia, dla PDF-ów z TeX-em 1 570 236. To szacunki przy jednej grupie kontroli. Każda kolejna grupa wymaga ponownego odczytu dokumentów.

## Pytanie do dwóch źródeł

W izolowanym workspace przetworzono próbkę z PDF-ów, stronę 13 tomu I i stronę 7 tomu II. Agent przygotował odpowiedzi na zadania `process` oraz `ask` w trybie `--prepare` i `--submit`. Po automatycznym przeglądzie pozostało pięć artefaktów, w tym trzy wspólne dla obu źródeł.

Pytanie dotyczyło celu pierwszych trzech rozpraw Laplace’a oraz metod, z których nie korzystał. Według przedmowy w tomie I chodziło o wykazanie jedyności spłaszczonej formy równowagi przy pewnych założeniach. Początek rozdziału XIX w tomie II wskazuje, że rozprawy powstały bez zastosowania funkcji potencjału i funkcji Laplace’a. Genesis zweryfikował po jednym cytacie z każdego fragmentu i zwrócił `answered`.

Wynik próbki dotyczy wyłącznie tych dwóch stron.

## Pełny przebieg obu tomów

Analiza struktury r2 zakończyła się po 134 partiach. Tom I zawiera 541 sekcji, a tom II 525. Na etapie ekstrakcji wiedzy po 58 zwalidowanych partiach sekwencyjnych włączono [grupowanie sekcji](process.md#równoległe-partie-jednego-dokumentu) z ośmioma równoległymi wywołaniami, limitem czterech sekcji i 16 000 bajtów tekstu. Proces odtworzył 23 odpowiedzi z tomu I oraz 35 z tomu II.

[Mapa partii](images/demo2-batch-map.png) pokazuje 314 partii zamiast pierwotnych 1067. Na początku obejmowały one 58 poprzednich odpowiedzi i 256 nowych zadań. Po wznowieniu procesu licznik `reused` uwzględnia również zadania zakończone od tamtej chwili. Trudne partie mogą wymagać dodatkowych wywołań. ETA dotyczy ekstrakcji i nie obejmuje późniejszej kontroli krzyżowej ani zatwierdzenia wiedzy.

### Próba wznowienia po przekroczeniu czasu

Partia 24 tomu I obejmuje bloki 113–114. Po pierwszym podziale sam blok 113 nadal przekraczał dziesięciominutowy limit. Zawiera chronologiczny indeks autorów zapisany jako `longtable`. Na kopii obu tomów z symulowanymi odpowiedziami sprawdzono 15 części zawierających łącznie 338 wpisów. Połączenie tekstów w kolejności źródłowej dało dokładnie 13 202 bajty oryginału. W rzeczywistym przebiegu po aktualizacji Genesis odtworzył 164 zweryfikowane partie ekstrakcji. Opis [obsługi blokad i wznowień](process.md#podział-tabel-i-obsługa-błędów) wyjaśnia, jak odczytać bieżący zakres wierszy.

## Relation Discovery

16 grudnia 2026 r. w oddzielnym workspace sprawdzono [odkrywanie relacji](GenesisSchemas/discovery/README.md) na dwóch pełnych fragmentach TeX z `demo2`. Odpowiedzi na zadania `--prepare` i `--submit` przygotował agent. [Test regresji](../analysis/discovery_test.go) używa krótszych cytatów i kontrolowanych odpowiedzi modelu.

| Tom | Fragment | Przesłanka |
| --- | --- | --- |
| I | Art. 685, TeX 20385–20390, PDF ok. 540 | Pierwsze trzy rozprawy Laplace’a ukazały się w latach 1761–1780. |
| II | Art. 848, TeX 2593–2597, PDF ok. 68 | Czwartą opublikowano w 1785 r. Rocznik nosi datę 1782. |

Obie relacje autorstwa wskazywały na ten sam artefakt po uzgodnieniu tożsamości. W przeglądzie zaakceptowano kolejność publikacji i odrzucono celowo dodaną hipotezę o wpływie wcześniejszych prac na czwartą. `ask` zwrócił `[inferred]` i dwa cytaty. Ponowne wywołanie `knowledge discover` zwróciło ten sam raport. Po wykonaniu porównań wydań `process --dry-run` wskazał zero kroków. Test dotyczy próbki, pełna analiza obu książek jest osobnym przebiegiem.

## Temporal i Reconcile

Na kopii powyższej próbki przetestowano `process --prepare` i `--submit` z kontrolowanymi odpowiedziami agenta. Dwie partie ekstrakcji i dwie osobne recenzje dały trzy wpisy dla Laplace’a. Filtr `timeline --from 1761 --to 1782` zwrócił przedział publikacji pierwszych trzech rozpraw i datę rocznika czwartej. `timeline UUID --chronological` pokazał również publikację tomu w 1785 r. Reconcile zapisał porównanie publikacji odrębnych rozpraw jako `compatible`. Ponowny `process --dry-run` wskazał zero kroków.

Test weryfikuje integrację CLI, walidację, powiązania z tekstem i odczyt raportów. Ocena skuteczności samodzielnej ekstrakcji przez dostawcę AI na całym korpusie pozostaje osobnym zadaniem.

## Pełne tomy i test odpowiedzi

16 grudnia 2026 r. oba tomy miały zatwierdzoną wiedzę z r2. W projekcie było 7 576 artefaktów. Temporal przyjął 4 061 zdarzeń i 1 685 powiązań, oznaczył 414 propozycji jako niejednoznaczne i odrzucił 37. Identyfikator stanu wiedzy zaczynał się od `508b38c8a3f3`.

### Kontrola zakresu Delty

W obu tomach r2 było pierwszym zatwierdzeniem. W poprzedniej wersji plan przewidywał po 1 038 partii `current_sources` na tom. Porównanie identyfikatorów wykazało, że drugi zestaw zawierał te same 41 532 pary w odwrotnej kolejności. Przebieg zatrzymano po 118 zatwierdzonych partiach pierwszego tomu. Wcześniejszy szacunek 4 237 558 tokenów dotyczył całego planu.

Po ograniczeniu [Delty](process.md#c--zmiana-wiedzy) do zatwierdzonych wydań jednego dokumentu `genesis process --workspace demo2 --dry-run` zwrócił `ready`, zero kroków i zero szacowanych tokenów wejścia. Oba indeksy pozostały aktualne. Pole `progress` może nadal pokazywać ostatnie zatrzymane zadanie. O bieżącej kolejce informują `pending_steps` i `next`.

### Pytanie badawcze

> Jak rozwijała się teoria figury Ziemi od Newtona do Laplace’a? Przedstaw chronologię odkryć, wskaż spory naukowe oraz przytocz źródła z obu tomów.

W [trybie agenta](research.md#obsługa-bez-osobnego-dostawcy) użyto `research --prepare` i `--state ... --submit ...` z ustawieniami `--rounds 4 --budget 18000`. Agent prowadzący test wybrał działania, napisał odpowiedź i ocenił jej twierdzenia. Genesis wyszukał 75 bloków i zweryfikował adresy cytatów. Wynik to `answered`, dziewięć twierdzeń i 21 cytatów, w tym 14 z tomu I i siedem z tomu II. Dodatkowo każdy cytat sprawdzono w pliku sekcji i pod wskazanym zakresem bajtów UTF-8 we fragmencie ekstrakcji. Próba bada pracę agenta z Genesis. Samodzielna odpowiedź osobnego modelu przez Codex CLI oraz niezależna ocena merytoryczna pozostają do sprawdzenia.

### Odpowiedź i źródła

Każdy adres poniżej podaje numer sekcji i bloku. Przykładowo `I · 0027/117` oznacza `documents/todhunter-1/sections/0027.md`, blok 117 w r2.

| Etap | Ustalenie na podstawie tekstu Todhuntera | Tom · sekcja/blok |
| --- | --- | --- |
| Newton | W 1687 r. ukazały się *Principia*. Newton potraktował Ziemię jako jednorodną ciecz obracającą się ze stałą prędkością kątową. Przyjął możliwość równowagi w kształcie spłaszczonej elipsoidy obrotowej. | I · 0027/117, 0005/11 |
| Huygens | Wypadkowa siła powinna być prostopadła do swobodnej powierzchni. Huygens odrzucał wzajemne przyciąganie cząstek i badał model z siłą skierowaną do stałego punktu. | I · 0005/12 |
| Spór o kształt | Z pomiarów we Francji Cassini wywodzili wydłużenie Ziemi. Maupertuis bronił wniosku Newtona. Todhunter uznał pomiary w Laponii i Peru za rozstrzygające na rzecz spłaszczenia. | I · 0005/13–14, 0006/17 |
| Dowód postulatu Newtona | Stirling i Clairaut uzyskali uzasadnienia przybliżone. Maclaurin przeprowadził ścisły dowód. | I · 0005/15–16, 0007/19 |
| Clairaut | Twierdzenie Clairauta wiąże spłaszczenie ze zmianą ciężkości od równika do bieguna. W traktacie wydanym w 1743 r. Clairaut powiązał spłaszczenie warstw niejednorodnej Ziemi z ich gęstością. | I · 0005/16, 0230/1216–1217, 0007/21 |
| Wczesne prace Laplace’a | Tom zawierający *Sur la figure de la Terre* nosił datę 1773, a druga część paryskich *Mémoires* z kolejną pracą nosiła datę 1772. Oba wydano w 1776 r. | II · 0004/10, 0005/23 |
| Granice wyniku | W drugiej rozprawie Laplace nie wyznaczył koniecznego kształtu równowagi. Wykazał, że dla rozważanych figur zmienność ciężkości podlega temu samemu prawu co dla spłaszczonej elipsoidy. | II · 0005/25 |
| Rozwój metod | Po pierwszych trzech rozprawach Laplace wprowadził potencjał. W kolejnych pracach połączył go z funkcjami Laplace’a, których wcześniej używał Legendre. | II · 0003/8, 0030/185 |
| Synteza | W pierwszych dwóch tomach *Mécanique Céleste* Laplace zebrał i udoskonalił badania z ostatniej ćwierci XVIII wieku, korzystając także z wyników poprzedników i Legendre’a. | II · 0235/1302 |
