# Kiedy warto uruchomić Cross-check

Genesis domyślnie pomija Cross-check i weryfikację jego uwag. [Audyt można zlecić osobno lub dodać do procesu](process.md#opcjonalny-cross-check). Warto go rozważyć, jeśli podejrzewasz, że w innych dokumentach znajdują się pominięte wzmianki o rozpoznanym obiekcie. Na przykład instrukcja może opisywać wymianę części pod nazwą handlową, a karta serwisowa używać tylko numeru katalogowego.

[Relation Discovery](GenesisSchemas/discovery/README.md) łączy przesłanki z różnych dokumentów. Gdy wątpliwość dotyczy tylko fragmentów wskazanych przez odpowiedź, możesz skierować ich adresy do [kolejki odkryć](refinement.md) przez `--refine`.

## Co robi opcjonalny audyt

1. [Plan](../analysis/plan.go) rozpoznaje raporty, które już wystarczają do kontynuacji `process`.
2. [Selekcja](../analysis/selection.go) sprawdza tekst, graf i podobieństwo kart do opisów sekcji. W trybie `adaptive` okno obejmuje wybrane karty i kolejne bloki tekstu. W `strict` wszystkie karty przechodzą przez wszystkie bloki.
3. [Przebieg AI](../analysis/workflow_tasks.go) przekazuje modelowi oryginalne bloki i zestaw opisów kart. Model zgłasza wzmianki, twierdzenia, relacje, konflikty i niejednoznaczności. Pojedynczy błędny wpis może wymusić ponowienie partii albo jej podział.
4. [Walidacja](../analysis/crosscheck.go) sprawdza identyfikatory, zakres i dosłowne cytaty. Poprawność tych pól nie gwarantuje prawdziwości wniosku. Raport samodzielny nie zmienia zatwierdzonej wiedzy. W `process` z audytem i aktywnymi indeksami dla otwartych propozycji działa osobna [weryfikacja uzupełnień](../analysis/check_review.go).

## Jak oszacować koszt dla własnych dokumentów

Porównaj plany dla tych samych wydań, parametrów grupowania i stanu indeksów. Polecenia z `--plan` pozwalają ocenić rozmiar pracy przed zleceniem audytu modelowi.

```sh
genesis knowledge crosscheck --mode strict --group-size 80 --plan
genesis knowledge crosscheck --mode adaptive --group-size 80 --plan
```

Pierwszy plan działa na plikach. Drugi wymaga [lokalnych indeksów](indexes.md). Sprawdź ich stan przez `genesis project indexes --status`. Bez indeksów możesz nadal zaplanować pełny audyt.

W trybie `strict` każda karta jest sprawdzana w każdym oknie tekstu. Gdy podwoisz zarówno liczbę kart, jak i długość analizowanych dokumentów, liczba par karta–blok może wzrosnąć około czterokrotnie. Koszt wywołań zależy również od grupowania kart. Zmniejszenie liczby par w jednym oknie nie zawsze zmniejszy liczbę partii.

Tryb `adaptive` dobiera fragmenty na podstawie [nazw, grafu i podobieństwa treści](indexes.md#koszt-i-pokrycie-cross-check). Może pominąć wzmiankę pośrednią. Jeśli celem jest pełny przegląd, wybierz `strict`. Po wykonaniu sprawdź uwagi i ich cytaty. Do porównania rzeczywistego kosztu uwzględnij też ponowienia, podziały partii oraz recenzję poprawek.
