# Od dokumentu do własnej instancji

Wyobraź sobie, że kilka osób przygotowuje wnioski według jednego regulaminu. Każda potrzebuje tego samego opisu kosztów kwalifikowanych, ale wpisuje własne kwoty i uzasadnienie. Po zmianie regulaminu zespół chce wiedzieć, które wnioski trzeba poprawić. W Genesis te trzy rodzaje informacji mają osobne miejsca.

| Gdzie | Co tam zapisujesz | Co to oznacza dla zespołu |
|---|---|---|
| **Workspace** | Dokumenty, ich wydania, zatwierdzone fakty i odsyłacze do źródeł | Zespół może sprawdzić, z którego fragmentu regulaminu wynika wymaganie. |
| **Projekcja** | Definicję wyboru i układu wiedzy oraz kolejne publikacje wyniku | Jedna projekcja może udostępniać zestawienie wymagań, druga formularz. Każda korzysta z wiedzy tego samego workspace. |
| **Instancja** | Własne odpowiedzi, dodatkowe obiekty, relacje, notatki i historię zmian | Każdy autor może osobno rozwijać swój wniosek i zdecydować o przejściu na nowe wydanie formularza. |

**Jeśli chcesz tylko sprawdzić treść dokumentów, wystarczy workspace.** Utwórz projekcję, gdy chcesz powtarzalnie uzyskiwać określony widok danych. Instancja przydaje się w chwili, gdy ktoś ma dopisać do tego widoku własne informacje i wrócić do nich później.

## Skąd bierze się wersja, na której pracuję

Po [dodaniu dokumentów i zatwierdzeniu wiedzy](features.md) wybierz informacje, które mają trafić do projekcji. Na przykład w katalogu wymagań wystarczą identyfikator, opis i źródło. Dla formularza określ dodatkowo typy odpowiedzi, pola obowiązkowe i reguły obliczeń. Samo rozpoznanie w dokumencie słowa „kwota” nie określa jeszcze, które pozycje należy sumować.

**Definicja** opisuje sposób przygotowania danych. **Publikacja** to gotowy wynik obliczony dla określonych danych wejściowych. Jedna wersja definicji może dać kilka różnych publikacji, gdy zmieniają się źródła. Każda taka generacja ma własny identyfikator.

Przy tworzeniu instancji Genesis zapamiętuje wybraną publikację. Dzięki temu autor może dokończyć wniosek według warunków, które widział na początku. Każda zapisana zmiana w instancji zwiększa jej własny numer rewizji. Rewizja informuje, czy ktoś w międzyczasie zmienił wniosek. Numer generacji mówi, na jakich danych wspólnych ten wniosek się opiera.

Polecenia poniżej wykonuj we własnym workspace. Nazwy zapisane wielkimi literami zastąp identyfikatorami ze swoich wyników. `PROJEKCJA` pochodzi z `project list`, `ID` z `instance list`, a `OBIEKT` z `graph.nodes[].id` w widoku `base`. Do utworzenia instancji wybierz nowe ID. Jeśli nie masz jeszcze własnej publikacji, [instrukcja budowy katalogu](projection-sdk.md#projekcje-w-repozytorium-workspace) zawiera kompletną definicję dla workspace z zatwierdzonymi obiektami.

```sh
genesis project list
genesis project status PROJEKCJA
genesis instance list
genesis instance create ID --projection PROJEKCJA
genesis instance graph read ID --view base
```

Instancję tworzysz tylko raz. Do kolejnych odczytów i zapisów używaj tego samego ID. Poniższe operacje na obiektach wymagają publikacji z grafem. Jeżeli projekcja udostępnia wyłącznie formularz, pracuj na ścieżkach pól opisanych w [definicji instancji](instances.md#definicja-i-wersje).

## Jak dodać własną treść

Wspólne wymaganie mówi, że wydatek trzeba uzasadnić. Autor wniosku chce dołączyć uwagę „Sprawdzić datę oferty”. Jeśli zna treść uwagi, wystarczy zwykły zapis. Do `N` wstaw wartość `revision` z odczytu. Zapisanie adnotacji nie wymaga AI.

```sh
genesis instance read ID
genesis instance graph annotate ID --target OBIEKT --key uwaga --value "Sprawdzić datę oferty" --revision N
genesis instance graph read ID --view extension
```

Adnotacja pozostaje związana z konkretnym wymaganiem. Drugi autor korzystający z tej samej publikacji jej nie zobaczy w swojej instancji. Jeśli obie osoby mają widzieć zmianę w treści wymagania, trzeba ją wprowadzić we wspólnych źródłach lub definicji i opublikować nową wersję.

Gdy potrzebujesz pomocy w napisaniu uzasadnienia, najpierw sprawdź, jaki materiał otrzyma model. `--prepare` przygotowuje zadanie lokalnie. Jako cel możesz wybrać obiekt grafu albo pojedyncze pole formularza. Poniższe polecenia pokazują oba warianty.

```sh
genesis instance generate ID --target OBIEKT --intent "Wypisz w adnotacji brakujące dowody do sprawdzenia" --prepare
genesis instance generate ID --path POLE --intent "Uzasadnij koszt na podstawie wpisanych zadań" --prepare
```

Po uruchomieniu z `--ai` dostawca przygotowuje szkic, a następnie ocenia jego zgodność z udostępnionymi danymi. Genesis sprawdza też strukturę wyniku. Na przykład relacja musi prowadzić do istniejącego lub proponowanego obiektu. Wynik `issues` wymaga wyjaśnienia. Przy `planned` przeczytaj szkic i ocenę. Jeśli zgadzasz się na zapis, [zastosuj cały plan](instances.md#generowanie-dodatków-i-odpowiedzi). Dopiero wtedy powstanie jedna nowa rewizja. Po zmianie danych przygotuj nowy plan.

## Skąd pochodzi odpowiedź

Pytanie „Czy muszę dostarczyć ofertę?” dotyczy regulaminu. Pytanie „Co mam jeszcze sprawdzić?” może dotyczyć własnych notatek. Wybór źródła decyduje zarówno o odpowiedzi, jak i o tym, które dane trafią do modelu.

| Potrzebujesz | Zakres pytania | Co potwierdza cytat |
|---|---|---|
| Dosłownego brzmienia przepisu | `genesis ask "…"` | Fragment dokumentu we wskazanym wydaniu i bloku. |
| Treści wspólnego katalogu z chwili rozpoczęcia pracy | `--instance ID --view base` | Treść elementu przypiętej publikacji. Może być skrótem źródła. |
| Własnych dodatków | `--instance ID --view extension` | Treść zapisaną w grafie instancji. |
| Wymagania razem z uwagami autora | `--instance ID --view merged` | Każdy cytat osobno wskazuje warstwę, z której pochodzi. |

```sh
genesis instance graph-context ID --target OBIEKT --view merged
genesis ask "Co zostało do sprawdzenia i kto to dopisał?" --instance ID --target OBIEKT --view merged --prepare
```

Pierwsze polecenie wybiera obiekt i jego bezpośrednie otoczenie. Sprawdź `omitted`, jeśli w podglądzie brakuje ważnych danych. Drugie przygotowuje pytanie. Po usunięciu `--prepare` polecenie `ask` wysyła wybrany kontekst do dostawcy. Domyślny widok instancji to `merged`, który może zawierać prywatne dodatki.

W gotowej odpowiedzi sprawdź `claims[].citations[]`. Przy wymaganiu znajdziesz `origin=base`, przy własnej uwadze `origin=instance`. Pole `created_by` wskazuje zapisanego autora dodatku. Genesis potwierdza obecność cytatu w elemencie. Ocena, czy cytat rzeczywiście uzasadnia wniosek, należy do czytelnika. Do sprawdzenia konkretnej wartości formularza użyj `genesis instance read ID --path POLE`.

## Co się stanie po zmianie

**Zmiana odpowiedzi w formularzu.** Jeśli poprawisz opis jednego zadania, może być konieczna zmiana jego rezultatu i streszczenia całego wniosku. `genesis instance impact ID --path POLE` pokazuje zależności zapisane w definicji i rozpoznane w odpowiedziach. Możesz je sprawdzić jeszcze przed edycją. Sam raport nie przepisuje pól.

**Zmiana wspólnego wzoru.** Załóżmy, że obniżono maksymalną kwotę z 2000 do 1200, a we wniosku zapisano 1500. Najpierw sprawdź, czy nowy limit znalazł się w opublikowanej definicji jako reguła pola. Sam import poprawionego regulaminu nie wystarcza do porównania limitów.

```sh
genesis project status PROJEKCJA
genesis instance impact --projection PROJEKCJA
genesis instance impact ID
```

Raport zbiorczy pozwala wybrać wnioski do sprawdzenia. Raport pojedynczej instancji pokazuje szczegóły. Porównanie dotyczy przypiętej generacji i najnowszej publikacji. Gdy `publication_status` ma wartość `stale`, odśwież projekcję i powtórz ocenę. Przy definicji dostarczanej osobno podaj jej nowy plik przez `--schema`.

Przy kwocie 1500 i limicie 1200 raport wskaże pole blokujące migrację (`blocked`). Kwota pozostanie w dotychczasowym wniosku. Jeśli zmienił się jedynie opis uzasadnienia, raport może wskazać potrzebę ponownej lektury (`review`). Po wyjaśnieniu zmian pobierz plan przez `genesis instance migrate ID`. [Zatwierdzenie migracji](instances.md#definicja-i-wersje) jest osobną decyzją dla każdej instancji.

## Kiedy połączyć dwa workspace

Kilka zespołów może utrzymywać osobne nabory i korzystać z jednego zbioru przepisów. Zarejestruj oba workspace lokalnie. Jako `PROJEKT` wybierz alias naboru, a jako `ZRODLO` alias zbioru przepisów.

```sh
genesis list --workspaces
genesis workspace link ZRODLO --workspace PROJEKT
genesis search "koszty kwalifikowane" --workspace PROJEKT --with-links
genesis ask "Które koszty wymagają uzasadnienia?" --workspace PROJEKT --with-links --prepare
```

Połączenie działa w jednym kierunku i tylko na żądanie. Bez `--with-links` pytanie zachowuje lokalny zakres. Wynik podaje projekt, identyfikator dokumentu i rewizję. Dzięki temu nawet dwa dokumenty o tej samej nazwie można rozróżnić po `workspace_id`. Połączenie obejmuje zatwierdzoną wiedzę bezpośrednich źródeł. Prywatne wnioski pozostają w swoich instancjach.

Jeżeli przepis ma na stałe wpływać na walidację, uwzględnij go w definicji formularza. Samo połączenie służy do wyszukiwania i pytań. Nie zmienia publikacji ani reguł. Opcji `--with-links` i `--instance` nie można łączyć. [Zarządzanie połączeniami](workspaces.md#połączenia-workspace) opisuje również ich usuwanie.

## Co zachować i komu udostępnić

Repozytorium workspace obejmuje dokumenty, wiedzę oraz lokalne definicje i publikacje projekcji. Zachowaj generacje, z których korzystają czynne instancje. CLI domyślnie tworzy dla każdej instancji osobne repozytorium w `instances/<id>/`. Zaplanuj dla niego niezależną kopię zapasową.

Osobne repozytorium ogranicza przypadkowe dołączenie odpowiedzi do wspólnego commita. Dostęp do plików nadal zależy od uprawnień systemowych. Zadbaj też o pliki planów i eksporty HTML, które mogą zawierać treści prywatne. Jeśli korzystasz z [serwera HTTP](serve.md), sprawdź zakres jego tokenu i osobny magazyn `.genesis/instances/`.
