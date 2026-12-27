# Grantoza i Genesis · od naboru do formularza

Integracja naborów korzysta z [binarnego protokołu Genesis](flatbuffers.md) i [lokalnej projekcji Markdown](markdown.md). Po publikacji struktury Grantoza sprawdza skład paczki, sekcje oraz pokrycie źródeł. Pytanie do dokumentów uruchamia `ask --markdown --expect-sources <sha256> --flatbuffers`. Ekstrakcja wiedzy i chronologia pracują na zweryfikowanych blokach.

[Praca z instancją](korzystanie-z-wiedzy.md) wyjaśnia, jak ocenić skutki zmiany limitu i jak udostępnić wspólne źródło przepisów kilku naborom.

[Instancje projekcji](instances.md) obsługują już osobne wnioski, powtarzalne zadania, analizę wpływu zmiany pola i ocenę spójności. [Przykład lokalny](examples/grants/instance.json) pokazuje mechanizm na uproszczonym formularzu.

W Grantozie 2 można uruchomić [lokalny serwer](serve.md) przez `genesis serve --root ./calls --write --allow-ai` i dołączyć [przypięte wydanie binarki](releases.md#jak-pobierać-z-grantozy-2). Backend może tworzyć osobne workspace naborów, przesyłać dokumenty, obserwować postęp przez SSE i pobierać opublikowane wyniki.

## Co zapewnia Genesis

Każdy nabór może prowadzić własny workspace i wybierać wersję definicji ze [wspólnej biblioteki projekcji](projection-designer.md). [Definicja indeksu kandydatów](GenesisSchemas/projection-definition/projection.json) zbiera zatwierdzone karty `ApplicationField` z odsyłaczami do źródeł. Taki indeks przydaje się do sprawdzenia, czy w zbiorze są wszystkie pytania z dokumentacji naboru.

Gotowy formularz wymaga dodatkowych decyzji. Jedna karta może opisywać pole w powtarzalnej grupie. Kilka kart może odwoływać się do jednej odpowiedzi z różnych dokumentów. Dlatego liczba rozpoznanych kart nie określa liczby miejsc na odpowiedzi. Pełny eksport dla Grantozy pozostaje [zadaniem integracyjnym](TODO.md).

## Kontrakt aplikacji

Poniższe pliki należą do projektu integrującego Genesis. Ścieżki pokazują, jak Grantoza rozdziela analizę naboru, wzór i dane użytkownika.

| Plik lub katalog aplikacji | Przeznaczenie |
|---|---|
| `02-analysis/requirements.json` | Wymagania, wyjątki i dowody powiązane z pytaniami. |
| `02-analysis/criteria.json` | Kryteria konkursowe, minima i zasady punktacji. |
| `02-analysis/source-form.json` | Wzór formularza z rozdziałami, blokami, polami i tabelami. |
| `02-analysis/assessment-criteria.json` | Powiązania kryteriów oceny ze źródłami, polami i rozdziałami. |
| `02-analysis/assessment-profile.json` | Kontekst i instrukcje oceny. |
| `03-application/fields.json` | Mapa miejsc na odpowiedzi ze stabilnymi identyfikatorami. |
| `applications/<id>/` | Dane konkretnego wniosku, odpowiedzi i raporty w aplikacji. |

Aplikacja może przypiąć każdemu rozpoczętemu wnioskowi wersję wzoru, pozostawiając wspólny formularz pusty. Przy zmianach wzoru najpierw sprawdź [wpływ nowej publikacji](instances.md#wpływ-nowej-publikacji). Dla danych obsługiwanych przez własny magazyn aplikacji zaplanuj również aktualizację tego magazynu.

## Kontrola przynależności pól

Pole „Tytuł projektu” może występować zarówno w głównym formularzu, jak i w oświadczeniu. Porównaj dokument, sekcję, grupę i cytat. Nawet przy identycznej etykiecie w obu miejscach mogą obowiązywać inne limity. Osobno zapisz wymaganie dołączenia oświadczenia i pytania, na które trzeba odpowiedzieć wewnątrz tego dokumentu.

[Structural Discovery](GenesisSchemas/structural-discovery/README.md) pomaga przypisać pola do grup. [Recenzja globalna](GenesisSchemas/structural-global-review/README.md) pozwala skorygować przypisania obejmujące kilka pól jednocześnie. W projekcji sprawdź również przypadki niejednoznaczne, odwołania do rodzica i zachowanie ID między wydaniami.

## Projekt pakietu domenowego

Poniższe nazwy opisują planowany podział pracy po stronie integracji. Każda z tych projekcji wymaga własnej definicji w projekcie aplikacji.

1. `grants.requirements` konsoliduje wymagania, wyjątki i dowody. `grants.criteria` zbiera kryteria, progi i skale.
2. `grants.form` ma odtworzyć układ ze wzoru i instrukcji. `grants.dependencies` ma opisywać warunki, obliczenia oraz zakres instancji.
3. `grants.assessment-criteria` wiąże aspekty z Q i REQ. `grants.assessment-profile` określa zakres kontekstu i sposób interpretacji ocen.
4. `grantoza.export` zapisuje zgodne pliki analizy i przekazuje wzór do istniejącego generatora. Planowany `provenance.json` łączy Q, REQ i kryteria z UUID, wydaniem, SHA-256, cytatami i decyzjami recenzenta. Zachowuj ID między wydaniami. Zmiana źródła powinna wskazać dotknięte pola i kryteria.

Przy interpretacji dokumentów AI proponuje definicję. Kod sprawdza schemat, źródła, referencje, limity, zakres grup i obliczenia. Niezależny przegląd sprawdza pokrycie. Utrwalaj zaakceptowany wynik AI i wersję instrukcji, aby ponowna publikacja mogła odbyć się lokalnie. Błędy i niejednoznaczności wymagają raportu. Przy braku informacji zachowuj jawny brak.

## Granica odpowiedzialności i test docelowy

Grantoza odpowiada za panel, profil firmy, edycję odpowiedzi i raporty oceny. Genesis może dostarczyć aplikacji zatwierdzone źródła, definicję oraz dane instancji. Przy przekazywaniu treści do oceny aplikacja powinna kontrolować zakres danych i aktualność raportów.

Test docelowy powinien zbudować formularz bez podglądania wzoru referencyjnego, a następnie porównać obie definicje. Zmierz pominięcia, dodatkowe pola, zgodność limitów, warunków, grup, formuł, kryteriów i cytatów. Rozbieżności oceniaj względem oryginałów. Sprawdź również ponowienie bez zmian, zmianę jednego dokumentu i ochronę istniejących odpowiedzi.
