# Event · genesis.event/v1

[Definicja JSON](schema.json) · [Raport Temporal](../temporal/README.md)

Zdarzenie łączy jeden zatwierdzony artefakt z datą lub okresem i cytatem. `id` identyfikuje zdarzenie, `artifact` wskazuje UUID artefaktu. Zmiana etykiety, osi, granic, przybliżenia, artefaktu lub dowodu może utworzyć inny identyfikator. Zmiana decyzji zachowuje identyfikator.

| Pole | Znaczenie |
| --- | --- |
| `label` | Krótki opis zdarzenia albo stanu |
| `axis=event` | Kiedy coś się wydarzyło |
| `axis=valid` | Kiedy obowiązywał opisany stan lub reguła |
| `axis=document` | Powstanie, wydanie lub modyfikacja dokumentu |
| `start`, `end` | Daty włącznie, z dokładnością źródła. Pusty ciąg oznacza nieznaną granicę |
| `approximate` | Źródło podaje datę przybliżoną |
| `confidence`, `reason` | Ocena interpretacji przez model (`high`, `medium`, `low`) i uzasadnienie |
| `source` | Dokument, rewizja, skrót źródła, sekcja, blok, fragment, zakres bajtów i dosłowny cytat |
| `history` | Decyzja recenzenta oraz późniejsze korekty z czasem i uzasadnieniem |

Wartości `YYYY`, `YYYY-MM` i `YYYY-MM-DD` opisują kalendarz gregoriański w latach 1–9999. Dla publikacji z 1785 r. obie granice mają wartość `"1785"`. Nieznany dzień pozostaje nieznany. Genesis rozwija częściowe daty wyłącznie do porównania zakresów. Dwie puste granice pozwalają wyrazić względną kolejność zdarzeń. Dokładność daty i pewność interpretacji są odrębne.

Czas rejestracji wyniku znajduje się w `recorded_at` raportu, czas decyzji w `history[].at`, a historia wersji w Git. Pozycję w tekście odczytuje się przez `genesis timeline UUID`. Te dane mają inne znaczenie niż data opisanego zdarzenia.
