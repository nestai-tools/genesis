# Review

Po przyjęciu [propozycji](../delta/README.md) Genesis zapisuje [rekord `genesis.review/v1`](schema.json) w `knowledge/accepted/<sha>.json`. Ten sam identyfikator prowadzi do czytelnego pliku `.md`. [Instrukcja przeglądu i korekty](../../knowledge.md#automatyczny-przegląd-i-publikacja) opisuje obsługę w CLI i przez agenta.

| Pole | Znaczenie |
| --- | --- |
| `change` | SHA-256 niezmiennej propozycji |
| `process` | Opcjonalne oznaczenie zatwierdzenia w automatycznym przebiegu |
| `sequence` | Kolejność przyjęcia propozycji w workspace, używana przy odtwarzaniu wiedzy |
| `matches` | Pary `incoming` i `candidate` z nazwą lub aliasem, które wywołały wątpliwość |
| `profiles` | Opisy obiektów i próbka ich dowodów z chwili przeglądu, dostępne także po scaleniu |
| `decisions` | Obowiązujące przypisanie przychodzącego UUID do wybranego UUID. Wskazanie siebie zachowuje odrębność |
| `history` | Pierwotne decyzje i kolejne ręczne korekty z czasem UTC. Każdy wpis obejmuje tylko wybory z danego kroku |

Pierwszy wpis ma `actor=ai` dla decyzji modelu, `manual` przy ręcznym zatwierdzeniu albo `automatic` w trybie automatycznym bez kolizji. Wpis AI zawiera również konfigurację modelu oraz identyfikator zadania `ticket`. Przy odczycie Genesis sprawdza zgodność bieżącej mapy decyzji z historią. Starsze wpisy z samymi polami `change` i `decisions` pozostają czytelne. Przy pierwszej korekcie otrzymują wpis `legacy` bez wymyślonej daty ani uzasadnienia.

## Odpowiedź modelu

[Schemat odpowiedzi](response.schema.json) wymaga tablicy `decisions`. Każdy przychodzący UUID z `matches` musi wystąpić dokładnie raz, nawet jeśli ma wielu kandydatów. W poniższym przykładzie recenzent pozostawia dwa obiekty oddzielnie.

```json
{
  "decisions": [
    {
      "incoming": "74660a6d-3490-5610-a3ce-603044fd72df",
      "target": "74660a6d-3490-5610-a3ce-603044fd72df",
      "confidence": "high",
      "reason": "Królik wyjmuje zegarek z kamizelki. Przy herbacie Kapelusznik wyjmuje własny zegarek wskazujący dzień miesiąca."
    }
  ]
}
```

`confidence` to deklarowana pewność decyzji (`low`, `medium`, `high`). Dotyczy również decyzji o rozdzieleniu. Tylko `high` pozwala AI wskazać inny UUID z listy kandydatów. Ręczna korekta wymaga uzasadnienia i zachowuje poprzednie oceny w historii. Obie drogi respektują zgodność typów, kierunek relacji i zakaz łańcuchowych scaleń.
