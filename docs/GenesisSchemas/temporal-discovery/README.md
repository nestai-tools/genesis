# Temporal Discovery · genesis.temporal-discovery/v1

[Raport](schema.json) · [Propozycje AI](response.schema.json) · [Recenzja](../temporal-review/response.schema.json) · [Skill](../../../skills/genesis-temporal-discovery/SKILL.md)

Temporal Discovery porównuje przyjęte [zdarzenia Temporal](../temporal/README.md) z różnych dokumentów i oddalonych fragmentów. To opcjonalne polecenie. Zwykły `genesis process` nie zleca tej analizy. Brak raportu nie blokuje gotowości workspace.

## Uruchomienie

```bash
genesis knowledge temporal-discovery --workspace library --plan
genesis knowledge temporal-discovery --workspace library --workers 8
genesis timeline --workspace library --chronological --json
```

Pierwsze polecenie liczy lokalnie zdarzenia, grupy i grupy z wieloma źródłami. Drugie przekazuje dostawcy AI wybrane cytaty, daty, identyfikatory, opisy zdarzeń, nazwy i typy artefaktów, nazwy profili oraz zależności. Recenzent otrzymuje też propozycje AI. Oba przebiegi korzystają z [ustawień modelu](../../models.md) dla `knowledge.temporal-discovery`. Opcja `--workers` ogranicza równoległość wywołań.

Akcja `knowledge.temporal-discovery` jest dostępna przez `genesis.Invoke`. Agent może pracować w kolejnych krokach `--prepare` i `--submit reply.json --ticket TOKEN` z zachowaniem parametrów. Odpowiedzi są walidowane i zapisywane lokalnie. Gdy raport jest już aktualny, polecenie zwraca go bez nowych wywołań AI. Brak par do porównania daje `no_candidates`.

## Ponowienie zablokowanych partii

Temporal Discovery jest opcjonalne. Możesz więc widzieć jednocześnie `BLOCKED` i `0 pending steps`. W `genesis status --watch` klawisz `b` pokazuje numery i przyczyny blokad. Naciśnij `r`, sprawdź nazwę modelu i potwierdź przez `Enter`. Samo `r` przy blokadzie jedynie wybiera etap. Gdy przebieg jest w stanie `PAUSED`, `r` od razu wznawia pracę.

`--plan` pozwala najpierw sprawdzić zakres lokalnie. Pomiń tę opcję, aby uruchomić naprawę przez poprzedniego dostawcę z zachowaniem modelu, poziomu rozumowania i języka.

```bash
genesis knowledge temporal-discovery --workspace library --retry-blocked --plan
genesis knowledge temporal-discovery --workspace library --retry-blocked --workers 8
```

Genesis odtwarza i waliduje zapisane odpowiedzi. Każdy brak musi odpowiadać blokadzie ostatniego przebiegu i wpisowi w dzienniku prób pod tym samym identyfikatorem zadania. Zmiana źródeł lub utrata innej odpowiedzi zatrzymuje naprawę przed wywołaniem AI. Po naprawie propozycji mogą powstać nowe zadania recenzji. Przy blokadzie samej recenzji Genesis ponawia tylko brakujące oceny. Po dwóch błędach dzieli listę wniosków na pół z zachowaniem zdarzeń i cytatów. Poprawne części zachowuje na następne wznowienie.

Jeśli pierwotna pewność wniosku wynosi `medium` lub `low`, recenzent musi wybrać `ambiguous` albo `reject`. Walidator odrzuca `accept` i wskazuje pozycję wniosku. Zapisany raport można później skorygować przez `--override` z uzasadnieniem.

## Dobór i recenzja

Genesis tworzy grupy do 18 zdarzeń. Zestawia wystąpienia tego samego artefaktu w różnych źródłach, dobiera zdarzenia z różnych dokumentów po rzadziej spotykanych słowach w etykietach i nazwach oraz ogląda sąsiednie fragmenty. Dłuższe ciągi dzieli z zakładką dwóch zdarzeń. Małe grupy mogą trafić do wspólnego zapytania. Położenie w źródle służy wyłącznie doborowi materiału.

Licznik `covered` mówi, ile zdarzeń znalazło się w co najmniej jednej grupie. Nawet przy pełnym pokryciu zdarzeń część par może pozostać bez porównania. Jedno wywołanie proponuje wnioski dla grupy. Po usunięciu powtórzeń tylko grupy z nowymi propozycjami trafiają do niezależnej recenzji. Przy planowaniu kosztu uwzględnij też możliwe ponowienia.

| Profil | Priorytety w instrukcji AI |
| --- | --- |
| `grants` | Terminy, etapy, warunki naboru i sprzeczne wymagania. Weryfikacja edycji, zakresu i wyjątków przed zgłoszeniem konfliktu. |
| `legal` | Wątki postępowania i uczestnicy. Rozróżnienie twierdzeń stron, rozstrzygnięć, dat publikacji i obowiązywania. |
| `literature` | Wątki, postaci, ponowne opisy zdarzeń i retrospekcje. Kolejność narracji może się różnić od kolejności zdarzeń. |
| `scientific` | Odkrycie, prezentacja, publikacja oraz wydania dzieła. |
| `auto` lub profile mieszane | Model dobiera priorytety do cytatów. |

## Zapis i walidacja

Każdy wniosek zawiera własny UUID, rodzaj, etykietę, uzasadnienie, ocenę pewności, listę identyfikatorów zdarzeń i historię decyzji. Genesis wyprowadza identyfikatory artefaktów i cytaty z tych zdarzeń. Rozpoznanie jednego zdarzenia w dwóch opisach zachowuje oba dowody i ich odrębne UUID.

| `kind` | Interpretacja |
| --- | --- |
| `before`, `after`, `during`, `overlaps` | Pierwsze zdarzenie poprzedza drugie, następuje po nim, mieści się w jego okresie lub pokrywa się z nim w czasie. |
| `same_event` | Dwa opisy tego samego zdarzenia na wspólnej osi czasu. |
| `narrower` | Pierwsze zdarzenie otrzymuje ściśle węższy zakres możliwych dat. Zmienione granice muszą pochodzić z pozostałych zdarzeń z zachowaniem ich dokładności. |
| `conflict` | Źródła podają niezgodne informacje o czasie w tym samym zakresie. Akceptacja dotyczy wykrycia rozbieżności. |
| `thread` | Wspólny wątek łączy co najmniej dwa zdarzenia z ich artefaktami. Członkostwo w wątku nie ustala kolejności. |

Automatyczna akceptacja wymaga `confidence=high` oraz pozytywnej recenzji. Genesis sprawdza cykle i zgodność zakresów łącznie z przyjętymi relacjami Temporal. Gdy kolejny wniosek narusza wcześniej przyjęte ograniczenia, walidator dopisuje `ambiguous` z powodem. Dotychczasowy werdykt zostaje w historii.

## Odczyt i korekty

- `knowledge/temporal-discovery/<snapshot_sha256>/index.md` i `report.json` przechowują decyzje, w tym odrzucenia i niejednoznaczności. W Markdownie dostępne są cytaty i odsyłacze do źródeł.
- `projections/chronology/discovery.md` oraz chronologie artefaktów pokazują przyjęte wnioski. `timeline --chronological --json` dołącza je w `temporal_findings` przy uczestniczących zdarzeniach. Filtry lat nadal dotyczą dat źródłowych.
- `status --json` podaje ścieżkę `temporal_discovery` i liczniki `temporal_findings`. `ask` i `research` mogą korzystać z wniosków z dowodami. Przy odświeżaniu indeksów graf łączy wnioski ze zdarzeniami i artefaktami. Podstawowe zdarzenia i daty pozostają bez zmian.

```bash
genesis knowledge temporal-discovery --workspace library \
  --override "$finding_id=ambiguous" --reason "Potrzebne potwierdzenie edycji konkursu."
```

Dostępne decyzje to `accept`, `reject` i `ambiguous`. Jedna komenda może zmienić kilka decyzji. Niespójna korekta nie zostaje opublikowana. Zmiana podstawy wiedzy, zestawu przyjętych zdarzeń lub powiązań Temporal albo nazw aktywnych profili zmienia klucz raportu. Stare wyniki pozostają w historii. Ponowną analizę uruchamia się jawnie.
