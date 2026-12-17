# Scena do interaktywnego audiobooka z demo1

## Test w czacie

Wklej ten prompt do agenta z dostępem do repozytorium Genesis i workspace `demo1`. Pozostaw mu wybór sceny.

```text
Użyj genesis-research w trybie agentowym w demo1. Pracuj tylko do odczytu.
Wybierz z rozdziałów VI–VIII alice-in-wonderland jeden krótki wątek,
który da się zrozumieć z samych głosów i dźwięków. Sprawdź go w chronologii
i w tekście pierwszej książki. Ustal, kto co mówi, co robi i co dzieje się
tuż po momencie, w którym słuchacz mógłby zareagować. Podaj blok i krótki
angielski cytat dla każdej ważnej wypowiedzi lub czynności.

Po weryfikacji przygotuj osobno polską kartę sceny na około 45 sekund.
Opisz role, głosy, dialog i efekty. Daj słuchaczowi dwie możliwe reakcje.
Cisza zachowuje bieg zdarzeń z książki. Każdy wybór ma być słyszalny
jeszcze raz przed wspólną puentą. Oznacz własne dopiski.

Najpierw odegraj tylko początek. Zatrzymaj się na decyzji i czekaj na
moją wiadomość. Słowo „cisza” oznacza brak reakcji. Po decyzji odegraj
wyłącznie wybraną ścieżkę, a na końcu pokaż kartę i dowody z książki.
```

Żeby sprawdzić dokładnie poniższy przykład bez powtarzania wyszukiwania, wklej krótsze polecenie.

```text
Odegraj w czacie docs/examples/demo1/tea-watch.json. Czytaj kwestie postaci,
a dźwięki opisuj w nawiasach. Po opening zatrzymaj się i poczekaj na mnie.
Zastosuj listen, odegraj reaction wybranej gałęzi, a potem closing.
W miejscu insert wstaw jej afterAlice. Nie zdradzaj innych wariantów.
```

## Karta sceny „Najlepsze masło”

**Miejsce** — przy stole na herbatce, rozdział VII, [sekcja 29 z 62, bloki 332–339](../demo1/documents/alice-in-wonderland/sections/0029.md), wydanie r1. [Wątek w chronologii](../demo1/projections/chronology/discovery.md#thread--zegarek-kapelusznika-masło-i-herbata) nosi tytuł „Zegarek Kapelusznika, masło i herbata”.

**Rola słuchacza** — siedzisz obok Alicji. Marcowy Zając trzyma [zegarek Kapelusznika](../demo1/knowledge/artifacts/74660a6d-3490-5610-a3ce-603044fd72df.md) nad filiżanką. Masz chwilę, żeby go powstrzymać. Zmiana położenia łańcuszka pozwala śledzić ruch zegarka z zamkniętymi oczami.

| Postać | Jak ją rozpoznać | Co chce osiągnąć w tej interpretacji |
| --- | --- | --- |
| [Kapelusznik](../demo1/knowledge/artifacts/1f878467-e672-512d-baf9-4f5405755cc4.md) | Z lewej, mówi urywanie, wzdycha. | Znaleźć winnego pomyłki zegarka. |
| [Marcowy Zając](../demo1/knowledge/artifacts/947f652f-8114-53e1-bf0e-853a87bebf27.md) | Z prawej, miękko, z naciskiem na „najlepsze”. | Obronić dobre imię masła. |
| [Alicja](../demo1/knowledge/artifacts/dd635f47-e6d3-59de-875d-dd18a9a9de58.md) | Blisko, na środku. Tylko ona szepcze do słuchacza. | Zrozumieć, co właściwie mierzy zegarek. |

### Początek

Polskie kwestie z numerem bloku są swobodnym przekładem. Reżyseria dźwięku, zaproszenie do rozmowy i obie interwencje słuchacza są autorskie.

*Szelest kieszeni. Dwa krótkie potrząśnięcia łańcuszkiem. Cisza.*

**Kapelusznik** · 332 — Który dziś dzień miesiąca?

**Alicja** · 333 · po namyśle — Czwarty.

**Kapelusznik** · 334 · z westchnieniem — O dwa dni! Mówiłem ci, że masło nie nadaje się do zegarka!

**Marcowy Zając** · 335 — To było najlepsze masło.

**Kapelusznik** · 336 — Pewnie i okruszki wpadły. Kto to widział, nakładać masło nożem do chleba!

*Łańcuszek przesuwa się w prawo. Brzęk o brzeg filiżanki.*

**Alicja** · dopisek, szeptem — On zaraz zanurzy zegarek w herbacie! Powiedz mu „stój” albo „do ucha”. Może ciebie posłucha.

### Decyzja słuchacza

| Odpowiedź | Reakcja od razu | Co słychać jeszcze po kolejnej kwestii Alicji |
| --- | --- | --- |
| **Stój!** | Spodek zgrzyta po stole. **Zając** — Ja czy zegarek? **Alicja** — Ty. Zegarek niech sobie chodzi. | **Zając** przez zaciśnięte zęby — A ja jeszcze długo mam tak stać? |
| **Do ucha!** | Dwa stuknięcia. **Zając** półgłosem — Raz… dwa… O, znalazłem te dwa dni! | Te same dwa stuknięcia z drugiej strony. |
| **Cisza** · 337 | Zając zanurza zegarek w herbacie. *Plum.* Po chwili **Zając** — Wiesz, to było najlepsze masło. | Z łańcuszka spada do filiżanki jedna kropla. |

### Wspólna puenta

**Alicja** · 338 — Co za dziwny zegarek! Pokazuje dzień miesiąca, a nie pokazuje godziny!

*Tu wstaw dźwięk lub kwestię z ostatniej kolumny wybranej ścieżki.*

**Kapelusznik** · 339 · zupełnie serio — A po co miałby? Czy twój zegarek pokazuje, który mamy rok?

### Jak sprawdzić reakcje

[Karta JSON](examples/demo1/tea-watch.json) to przykład danych dla odtwarzacza. W czacie wpisz `cisza`. W wersji audio po szeptanej wskazówce przewidziano 5 sekund na odpowiedź. Po niezrozumiałej wypowiedzi Alicja dopytuje tylko raz. Kolejna nierozpoznana odpowiedź lub upływ czasu prowadzi do wariantu z herbatą. Przy obu interwencjach pomiń plusk i kroplę.

W polu `block` zapisano podstawę kwestii lub czynności. Blok 337 potwierdza zanurzenie zegarka. Brzmienie plusku, długość pauz i efekty stereo są decyzjami realizatora. Książka w tym miejscu nie rozstrzyga, czy kąpiel pomogła.

## Sprawdzenie źródeł

W teście z 17 grudnia 2026 r. [genesis-research](research.md) wykonał dwie rundy wyszukiwania w trybie agentowym. Wyszukiwanie wykorzystało Neo4j i pgvector. Weryfikacja objęła 7 stwierdzeń i 15 cytatów z jednej książki. Poniżej wybrane fragmenty angielskiego oryginału.

| Blok | Fragment |
| --- | --- |
| 332–333 | “What day of the month is it?” / “The fourth.” |
| 334–335 | “Two days wrong!” / “It was the best butter,” |
| 336 | “you shouldn’t have put it in with the bread-knife.” |
| 337 | “then he dipped it into his cup of tea” / “It was the best butter, you know.” |
| 338 | “It tells the day of the month, and doesn’t tell what o’clock it is!” |
| 339 | “Does your watch tell you what year it is?” |

Możesz również uruchomić samo badanie przez CLI. Ten wariant wysyła pytanie i wybrane dane do skonfigurowanego dostawcy AI. Wybór sceny może się zmienić. Kartę i warianty reakcji przygotowuje później agent, poza bazą wiedzy.

```bash
genesis research "Wybierz jeden wątek ze środka książki Alice’s Adventures in Wonderland (alice-in-wonderland, rozdziały VI–VIII), który da się rozpoznać po samych głosach i dźwiękach. Które postacie biorą w nim udział, co dokładnie mówią i jak reagują? Wskaż zwrot rozmowy, po którym słuchacz mógłby podjąć decyzję, oraz to, co rzeczywiście następuje w tekście. Użyj wyłącznie tej książki. Podaj krótkie angielskie cytaty i numery bloków." \
  --workspace demo1 --language pl --rounds 3 --budget 12000 --trace
```
