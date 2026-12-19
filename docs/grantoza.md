# Grantoza i Genesis · od naboru do formularza

[Instancje projekcji](instances.md) obsługują już osobne wnioski, powtarzalne zadania, analizę wpływu zmiany pola i ocenę spójności. [Przykład lokalny](examples/grants/instance.json) pokazuje mechanizm na uproszczonym formularzu.

W Grantozie 2 można uruchomić [lokalny serwer](serve.md) przez `genesis serve --root ./calls --write --allow-ai` i dołączyć [przypięte wydanie binarki](releases.md#jak-pobierać-z-grantozy-2). Backend może tworzyć osobne workspace naborów, przesyłać dokumenty, obserwować postęp przez SSE i pobierać opublikowane wyniki.

Działa już [wspólna biblioteka projekcji dla naborów](projection-designer.md). [Przykładowy indeks kandydatów](GenesisSchemas/projection-definition/projection.json) wybrał 227 kart. Test obejmował instalację w kolejnym naborze, osiem partii recenzji, rozszerzenie o opisy i migrację tylko pierwszego naboru. Zaprojektowane poniżej docelowe pliki formularza nadal wymagają osobnej projekcji domenowej.

[Indeks projektu](README.md) · [Profile dziedzinowe](profiles.md) · [Plan prac](TODO.md)

**Stan na 18 grudnia 2026 r.** Analiza integracji i lokalna próba zgodności na INNOSTART. Eksport Grantozy jest planowanym odbiorcą SDK. Poniższe nazwy projekcji domenowych opisują projekt rozwiązania.

## Jak odtworzyć kontekst

W repozytorium Grantozy otwórz `calls/2026-ncbr-innostart-2/`, zwłaszcza `README.md`, `00-overview.md`, `02-analysis/` i `03-application/`. Kontrakt opisują `skills/grants-analysis/SKILL.md` oraz `skills/grants/references/{form-generator,grouped-forms,assessment-criteria,assessment-profile}.md`. Kod generatora jest w `skills/grants/scripts/generate_forms.py`, a logika ocen w `panel/quality.py`, `panel/external_verification.py` i `panel/deep_quality.py`.

Odpowiednikiem w Genesis jest workspace `innostart-2`. Wszystkie 19 oryginałów miało identyczne SHA-256 w obu projektach. Do porównań używaj skrótu pliku, wydania i adresu dowodu. Nazwy plików i identyfikatory źródeł są lokalne dla każdego systemu.

## Co dzisiaj czyta Grantoza

| Plik w naborze | Rola w INNOSTART |
| --- | --- |
| `02-analysis/requirements.json` | 35 wymagań REQ powiązanych z dowodami i polami Q. |
| `02-analysis/criteria.json` | 16 kryteriów konkursowych, minima i zasady punktacji. |
| `02-analysis/source-form.json` v1 | Definicja generatora. 17 rozdziałów z blokami, polami, tabelami i kartami. Ten konkretny wzór pochodzi z migracji przejrzanej mapy v2. |
| `02-analysis/assessment-criteria.json` | 20 kryteriów do weryfikacji, aspekty, źródła, przypisania do pól i rozdziałów. |
| `02-analysis/assessment-profile.json` | Kontekst i instrukcje oceny. 12 kryteriów w trybie modelu, 6 sprawdzanych w formularzu i 2 zewnętrzne. |
| `03-application/fields.json` v2 | 200 pól ze stałymi ID, każde wskazuje jedno miejsce odpowiedzi. 131 tabelarycznych, 24 bloki, 28 wyliczanych, 13 systemowych OSF i 4 stałe. |

Definicja zachowuje kolejność, warunki, opcje, reguły i sposób liczenia znaków. Sześć grup powtarzalnych to KIS, reprezentanci, zadania, osoby, wydatki i dostępy. Cztery kontrole sprawdzają relacje między kwotami, zgodność wkładu oraz kolejność dat zadania. Zachowuj rozróżnienie między regułą źródłową, rekomendacją redakcyjną i brakującą informacją.

Grantoza już kompiluje `source-form.json` do mapy v2, formularzy Markdown, szablonów kart i specyfikacji `Q-*.md`. Generator sprawdza również utworzenie instancji grup w kopii tymczasowej. Uruchamiaj go wyłącznie w nowym katalogu z pasującym `call.json`. Wspólny wzór pozostaje pusty. `applications/<id>/` ma przypiętą wersję wzoru, własne dane, odpowiedzi, Git i raporty. Zmiany wzoru wymagają jawnej migracji rozpoczętych wniosków.

## Próba zgodności

W katalogu tymczasowym skompilowano wzór referencyjny. Następnie dla czterech pól podstawiono z Genesis nazwy, limity i potwierdzone odsyłacze. Pozostałe definicje, identyfikatory i układ pochodziły z Grantozy.

| Pole | UUID w Genesis | Wynik |
| --- | --- | --- |
| Q-010 · Tytuł projektu | `fced9a35-711f-52d8-b4ca-f5346339548d` | 250 znaków |
| Q-033 · Adres skrzynki e-Doręczeń | `39b19a03-428c-5f18-afe9-ccb14bdee97f` | 100 znaków i wzorzec adresu |
| Q-096 · Streszczenie projektu | `cf820811-a7b6-5779-b5b7-f864ae3932f9` | 500–1000 znaków, język polski, ograniczenia dotyczące treści poufnych |
| Q-102 · Opis zadania | `b96d37da-f67e-54af-b0d0-306bac4185e1` | 6000 znaków w każdej karcie zadania |

Obie próby dały 17 rozdziałów, 200 specyfikacji, 6 grup i 4 kontrole. Wszystkie 200 adresów odpowiedzi pozostało takie samo. Zmieniło się jedno źródło. Dla Q-096 definicja wskazywała stronę 30 instrukcji `SRC-8100831efb32`. Tekst limitu znajduje się na stronie PDF 34, w Genesis `instrukcja-wniosku` r1, sekcja 0020, blok 334. Drugie potwierdzenie to `wzor-wniosku` r1, strona 11, blok 171. Korektę sprawdzono w kopii. Oryginał Grantozy pozostał bez zmian.

Q-096 ma klucz `summary`, typ `opis`, powiązanie z Q-090 i wymagania 3, 9, 12, 15. Wchodzi w zakres K-P01 „Istota projektu”. Takie powiązania wymagają osobnego sprawdzenia przy niezależnym generowaniu. Próba potwierdza zgodność generatora dla podstawionych danych. Pełne wygenerowanie 200 pól z samej wiedzy Genesis pozostaje do przetestowania.

## Porównanie planów po połączeniu etapów

19 grudnia 2026 odtworzono plan dla tej samej zatwierdzonej wiedzy `innostart-2` z 19 dokumentów. W pamięci pominięto wynik starej dodatkowej analizy rodziców, aby sprawdzić, ile zadań powstałoby przy pierwszym uruchomieniu. Istniejące raporty pozostały bez zmian.

| Pierwsza analiza grup | Poprzedni plan | Nowy plan |
| --- | ---: | ---: |
| Zadania Relation Discovery dla 1160 porównań | 1160 | 908 |
| Dodatkowe grupy hierarchii w Relation Discovery | 18 | 0 |
| Structural Discovery | 37 | 37 |
| Łącznie | 1215 | 945 |

Nowy plan ma o 270 zadań mniej (22,2%). Zachował wszystkie 1160 porównań i przesłanki potrzebne do odtworzenia 792 wcześniejszych propozycji relacji między dokumentami. Wszystkie 114 kart bez bezpośredniego rodzica trafia do Structural Discovery. W starym przebiegu jedna otrzymała przypisanie wcześniej, więc do tego etapu trafiało 113.

To pomiar planowania lokalnego. Pomija recenzje AI, ponowienia i podziały. Liczba bajtów JSON wejścia dla samych porównań między dokumentami spadła z 4 197 152 do 3 966 894. Zmiana liczby zadań nie określa oszczędności czasu ani tokenów. Trafność nowych decyzji wymaga osobnego przebiegu AI.

## Kontrola przynależności pól

Lokalny podgląd `genesis knowledge discover --workspace innostart-2 --plan --json` sprawdza [reguły hierarchii](GenesisSchemas/profile/README.md#hierarchia). W przebiegu kontrolnym z 18 grudnia spośród 227 kart `ApplicationField` bezpośredni rodzic był zapisany dla 113 kart. 64 wskazywały wniosek, 49 oświadczenia lub ich części. Pozostałe 114 kart utworzyło 18 grup. W badanej migawce 1160 wcześniej przetworzonych grup międzydokumentowych nie wymagało ponowienia.

Test publikacji na osobnej kopii wykorzystał odpowiedzi testowe dla trzech kart z oświadczenia MŚP. Bloki 80, 89 i 116 wskazano jako dzieci załącznika 2 z nagłówkiem w bloku 61. Liczba przyjętych wniosków wzrosła z 668 do 671, liczba zdarzeń pozostała równa 1105. Kolejny plan pokazał 111 braków i zero oczekujących grup. Próba potwierdza działanie zapisu i ponowienia. Trafność propozycji rzeczywistego modelu wymaga oddzielnej oceny.

Po właściwym przebiegu Relation Discovery 113 kart miało rodzica bezpośredniego, jedna otrzymała powiązanie wnioskowane, a 113 pozostało bez rodzica. Plan [Structural Discovery](GenesisSchemas/structural-discovery/README.md) objął 37 partii z 7 dokumentów. We wzorze wniosku znalazły się 72 takie karty, w instrukcji 27.

Osobna próba na kopii z kontrolowanymi odpowiedziami sprawdziła dwa pola „Tytuł zadania”. Pole w bloku 175 trafiło do sekcji 4 z nagłówkiem w bloku 173. Pole w bloku 289 trafiło do sekcji 10 dotyczącej harmonogramu. Obie sekcje prowadziły do tego samego wzoru wniosku. Test utworzył dwie karty sekcji i cztery powiązania, pozostawił 111 spraw nierozstrzygniętych i zachował 1105 zdarzeń. Wynik pokazuje działanie mechanizmu publikacji. Trafność przypisania wszystkich pól wymaga właściwego przebiegu AI.

Właściwe Structural Discovery przyjęło 107 przypisań i pozostawiło 6 niejednoznacznych. [Recenzja globalna](GenesisSchemas/structural-global-review/README.md) porównała 273 elementy bez ponawiania 37 lokalnych partii. Model `gpt-6.2-sol` z ustawieniem `medium` zaproponował cztery korekty. Recenzent zaakceptował wszystkie cztery.

- We wzorze i instrukcji zniknęły dwa duplikaty sekcji 2.1. Zachowano nadrzędną sekcję 2 i podgrupy.
- Na stronie 19 wzoru „Numer zadania” i „Kategoria badań” są nagłówkami kolumn w dolnej tabeli. Oba przypisano do sekcji 10. Ich obecność w tabeli nie przesądza o tym, czy użytkownik wpisuje je ręcznie.
- Relacja `corresponds_to` powiązała dwa opisy tego samego formularza we wzorze i instrukcji.

Wynik obejmuje 109 przyjętych lokalnych przypisań po korekcie, 31 kontenerów i 141 powiązań w warstwie Structural Discovery. Spośród 227 kart `ApplicationField` rodzica ma 223. Pozostałe cztery dotyczą odwołań z instrukcji i warsztatów oraz zakładki do obsługi korekt w regulaminie. Po doliczeniu kontenerów audyt hierarchii pokazuje 254 z 258. Liczba kart z rodzicem nie określa liczby edytowalnych pól formularza.

```sh
genesis source page wzor-wniosku --workspace innostart-2 --page 19
genesis graph 5799ca65-4036-525f-b979-deaef2f28476 --workspace innostart-2 --direction out --relation part_of_form --depth 2
genesis graph d65ac873-c8df-54b9-b2c6-fc1a03663b7f --workspace innostart-2 --relation corresponds_to
```

Przy tworzeniu projekcji rozróżniaj miejsce na dokument od pól wewnątrz tego dokumentu. 10 pozycji Q-176–185 w sekcji 11 wzoru odpowiada 8 kartom `RequiredDocument` i 2 kartom `PublicAidDeclaration`. Osobne 52 karty `ApplicationField` opisują wnętrze oświadczeń. Zawsze sprawdzaj UUID, sekcję i źródło, zwłaszcza gdy pole ma tę samą nazwę w kilku grupach.

## Projekt pakietu domenowego

1. `grants.requirements` konsoliduje wymagania, wyjątki i dowody. `grants.criteria` zbiera kryteria, progi i skale.
2. `grants.form` odtwarza układ z wzoru i instrukcji. `grants.dependencies` odwzorowuje warunki, obliczenia i zakres instancji. W Genesis było 227 kart `ApplicationField`. Dla 46 z nich wzmianki i twierdzenia dotyczyły wyłącznie oświadczenia MŚP. „Tytuł projektu” w oświadczeniu o wkładzie własnym i we wniosku ma odrębne UUID. Sprawdzaj kontekst dokumentu, rozdziału i powtarzalnej grupy.
3. `grants.assessment-criteria` wiąże aspekty z Q i REQ. `grants.assessment-profile` określa zakres kontekstu i sposób interpretacji ocen.
4. `grantoza.export` zapisuje zgodne pliki analizy i przekazuje wzór do istniejącego generatora. Planowany `provenance.json` łączy Q, REQ i kryteria z UUID, wydaniem, SHA-256, cytatami i decyzjami recenzenta. Zachowuj ID między wydaniami. Zmiana źródła powinna wskazać dotknięte pola i kryteria.

Przy interpretacji dokumentów AI proponuje definicję. Kod sprawdza schemat, źródła, referencje, limity, zakres grup i obliczenia. Niezależny przegląd sprawdza pokrycie. Utrwalaj zaakceptowany wynik AI i wersję instrukcji, aby ponowna publikacja mogła odbyć się lokalnie. Błędy i niejednoznaczności wymagają raportu. Przy braku informacji zachowuj jawny brak.

## Granica odpowiedzialności i test docelowy

Grantoza obsługuje panel, profil firmy i edycję odpowiedzi. Szybka analiza korzysta z JEV, zapisanych odpowiedzi, wymagań, kryteriów, reguł i powiązanego kontekstu. Dogłębna analiza korzysta z Codex lub Claude, aktualnego wniosku, komentarzy, danych weryfikacji i ostatniego raportu z informacją o jego aktualności. Nie wymusza ponownego JEV. Obie analizy i raport końcowy pozostają po stronie aplikacji.

Test docelowy powinien zbudować formularz bez podglądania wzoru referencyjnego, a następnie porównać obie definicje. Zmierz pominięcia, dodatkowe pola, zgodność limitów, warunków, grup, formuł, kryteriów i cytatów. Rozbieżności oceniaj względem oryginałów. Sprawdź również ponowienie bez zmian, zmianę jednego dokumentu i ochronę istniejących odpowiedzi.
