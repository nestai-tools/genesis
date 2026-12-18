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

## Projekt pakietu domenowego

1. `grants.requirements` konsoliduje wymagania, wyjątki i dowody. `grants.criteria` zbiera kryteria, progi i skale.
2. `grants.form` odtwarza układ z wzoru i instrukcji. `grants.dependencies` odwzorowuje warunki, obliczenia i zakres instancji. W Genesis było 227 kart `ApplicationField`. Dla 46 z nich wzmianki i twierdzenia dotyczyły wyłącznie oświadczenia MŚP. „Tytuł projektu” w oświadczeniu o wkładzie własnym i we wniosku ma odrębne UUID. Sprawdzaj kontekst dokumentu, rozdziału i powtarzalnej grupy.
3. `grants.assessment-criteria` wiąże aspekty z Q i REQ. `grants.assessment-profile` określa zakres kontekstu i sposób interpretacji ocen.
4. `grantoza.export` zapisuje zgodne pliki analizy i przekazuje wzór do istniejącego generatora. Planowany `provenance.json` łączy Q, REQ i kryteria z UUID, wydaniem, SHA-256, cytatami i decyzjami recenzenta. Zachowuj ID między wydaniami. Zmiana źródła powinna wskazać dotknięte pola i kryteria.

Przy interpretacji dokumentów AI proponuje definicję. Kod sprawdza schemat, źródła, referencje, limity, zakres grup i obliczenia. Niezależny przegląd sprawdza pokrycie. Utrwalaj zaakceptowany wynik AI i wersję instrukcji, aby ponowna publikacja mogła odbyć się lokalnie. Błędy i niejednoznaczności wymagają raportu. Przy braku informacji zachowuj jawny brak.

## Granica odpowiedzialności i test docelowy

Grantoza obsługuje panel, profil firmy i edycję odpowiedzi. Szybka analiza korzysta z JEV, zapisanych odpowiedzi, wymagań, kryteriów, reguł i powiązanego kontekstu. Dogłębna analiza korzysta z Codex lub Claude, aktualnego wniosku, komentarzy, danych weryfikacji i ostatniego raportu z informacją o jego aktualności. Nie wymusza ponownego JEV. Obie analizy i raport końcowy pozostają po stronie aplikacji.

Test docelowy powinien zbudować formularz bez podglądania wzoru referencyjnego, a następnie porównać obie definicje. Zmierz pominięcia, dodatkowe pola, zgodność limitów, warunków, grup, formuł, kryteriów i cytatów. Rozbieżności oceniaj względem oryginałów. Sprawdź również ponowienie bez zmian, zmianę jednego dokumentu i ochronę istniejących odpowiedzi.
