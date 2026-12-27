# GRIEG · wyniki dla poszczególnych pytań

W tabelach podano mediany czasu od uruchomienia Genesis do odczytu odpowiedzi w Pythonie, w milisekundach. Każda komórka dotyczy jednego pytania. Żadna próba nie uruchamia modelu.

## Wyszukiwarka i kompletność źródeł

Kolumny „5” dotyczą pięciu trafień, a „64” materiału do odpowiedzi z maksymalnie 64 bloków. W nawiasie podano liczbę udanych prób i liczbę powtórzeń. Sukces wymaga co najmniej jednego bloku z każdej grupy dowodów. Pytania kontrolne 19 i 20 wymagają pustego wyniku.

| Nr | Pytanie | FastRAG 5 | SQLite 5 | FastRAG 64 | SQLite 64 |
|---:|---|---:|---:|---:|---:|
| 1 | Kiedy upływa termin składania wniosków GRIEG BIS i o której godzinie? | 492,24 (5/5) | 38,68 (5/5) | 551,36 (5/5) | 79,07 (5/5) |
| 2 | Całkowita dostępna kwota konkursu GRIEG BIS w EUR | 458,91 (5/5) | 33,33 (5/5) | 541,55 (5/5) | 76,22 (5/5) |
| 3 | Czas trwania projektów GRIEG BIS w miesiącach | 473,10 (0/5) | 42,38 (5/5) | 543,57 (5/5) | 80,80 (5/5) |
| 4 | What is the maximum grant amount in EUR for GRIEG BIS? | 454,07 (5/5) | 39,75 (5/5) | 570,28 (5/5) | 79,41 (5/5) |
| 5 | Jak oblicza się koszty pośrednie i co wyłącza się z podstawy ryczałtu? | 452,74 (5/5) | 35,86 (5/5) | 542,41 (5/5) | 62,35 (5/5) |
| 6 | Jakim podpisem trzeba podpisać dokumenty dotyczące wniosków o pomoc publiczną? | 489,57 (5/5) | 38,78 (5/5) | 580,24 (5/5) | 67,20 (5/5) |
| 7 | Czy projekty muszą obejmować co najmniej jednego partnera z Norwegii, Islandii lub Liechtensteinu? | 466,42 (5/5) | 53,19 (5/5) | 540,47 (5/5) | 74,75 (5/5) |
| 8 | Która wersja językowa jest rozstrzygająca w przypadku rozbieżności tłumaczenia ogłoszenia? | 455,71 (5/5) | 38,83 (5/5) | 531,11 (5/5) | 60,59 (5/5) |
| 9 | Jaka jest końcowa data kwalifikowalności wydatków w ramach Mechanizmu Finansowego EOG? | 456,60 (5/5) | 40,36 (5/5) | 581,55 (5/5) | 81,42 (5/5) |
| 10 | Ile dni roboczych przed terminem składania wniosków można kierować pytania dotyczące konkursu? | 483,24 (5/5) | 44,33 (5/5) | 550,20 (5/5) | 72,56 (5/5) |
| 11 | How can foreign users log in to the OSF submission system? | 451,10 (5/5) | 34,59 (5/5) | 519,85 (5/5) | 62,12 (5/5) |
| 12 | What do the FAIR Data Principles mean? | 477,10 (0/5) | 35,93 (5/5) | 525,36 (5/5) | 69,83 (5/5) |
| 13 | Which laws govern the Partnership Agreement? | 484,88 (5/5) | 45,74 (5/5) | 563,23 (5/5) | 66,95 (5/5) |
| 14 | What midterm and final reports shall Project Promoters submit? | 487,20 (0/5) | 49,39 (5/5) | 532,35 (5/5) | 77,50 (5/5) |
| 15 | Co oznacza prawna możliwość odzyskania podatku VAT? | 446,08 (5/5) | 32,72 (5/5) | 526,17 (5/5) | 61,83 (5/5) |
| 16 | Jakie koszty amortyzacji aparatury są kwalifikowalne, jeśli sprzęt nie będzie używany przez cały okres użytkowania? | 484,85 (5/5) | 44,05 (5/5) | 523,97 (5/5) | 67,43 (5/5) |
| 17 | Zaliczka w warunkach umowy programowej – czy dotyczy? | 465,55 (0/5) | 37,79 (5/5) | 507,37 (0/5) | 64,53 (5/5) |
| 18 | Who submits the proposal via OSF and how can foreign users log in? | 450,01 (0/5) | 38,39 (5/5) | 588,77 (5/5) | 70,50 (5/5) |
| 19 | zzgriegnieistniejacytekstzz | 192,34 (5/5) | 22,20 (5/5) | 198,05 (5/5) | 22,91 (5/5) |
| 20 | Czy konkurs GRIEG BIS finansuje zakup łodzi podwodnej ZEFIR-99887? | 449,32 (0/5) | 24,62 (5/5) | 513,24 (0/5) | 24,63 (5/5) |

## Dosłowna fraza w Markdown

Czas dotyczy całego projektu v2 z limitem 50 trafień i odpowiedzią GNS1. Trzy ostatnie kolumny pochodzą z oddzielnego porównania samych 39 plików źródłowych w obu wydaniach, bez obcinania wyników.

| Nr | Fraza | ripgrep | FTS5 | Pliki v1 | Pliki v2 | Ten sam zestaw plików |
|---:|---|---:|---:|---:|---:|---|
| 1 | termin składania wniosków | 42,20 | 65,04 | 4 | 4 | Tak |
| 2 | całkowita dostępna kwota | 748,71 | 41,24 | 0 | 0 | Tak |
| 3 | czas trwania projektów | 418,29 | 104,95 | 2 | 2 | Tak |
| 4 | maximum grant amount | 160,19 | 53,38 | 3 | 3 | Tak |
| 5 | koszty pośrednie | 36,96 | 55,28 | 5 | 5 | Tak |
| 6 | pomoc publiczną | 38,27 | 54,03 | 9 | 9 | Tak |
| 7 | co najmniej jednego partnera | 50,82 | 61,97 | 2 | 2 | Tak |
| 8 | rozstrzygająca | 712,16 | 45,97 | 2 | 2 | Tak |
| 9 | kwalifikowalności wydatków | 41,43 | 63,07 | 4 | 4 | Tak |
| 10 | dni roboczych | 109,93 | 49,13 | 2 | 2 | Tak |
| 11 | foreign users | 768,60 | 38,69 | 1 | 1 | Tak |
| 12 | FAIR Data Principles | 480,46 | 54,92 | 4 | 4 | Tak |
| 13 | Partnership Agreement | 30,93 | 60,26 | 10 | 11 | Nie |
| 14 | midterm scientific | 42,00 | 45,03 | 0 | 0 | Tak |
| 15 | możliwość odzyskania podatku VAT | 731,85 | 52,14 | 1 | 1 | Tak |
| 16 | koszty amortyzacji | 108,29 | 48,52 | 5 | 5 | Tak |
| 17 | zaliczka | 387,00 | 53,35 | 1 | 1 | Tak |
| 18 | OSF | 29,18 | 32,03 | 14 | 14 | Tak |
| 19 | zzgriegnieistniejacytekstzz | 738,38 | 17,47 | 0 | 0 | Tak |
| 20 | ZEFIR-99887 | 758,93 | 17,67 | 0 | 0 | Tak |

## Format przesyłanej odpowiedzi i format rekordów na dysku

Obie pary dotyczą pięciu trafień z SQLite. Pierwsza zmienia wyłącznie format odpowiedzi w pełnym projekcie. Druga zmienia wyłącznie format rekordów w dwóch kopiach źródeł, zawsze przesyłając wynik w GNS1. Czasy porównujemy w obrębie jednej pary.

| Nr | Odpowiedź JSON | Odpowiedź GNS1 | Rekordy JSON | Rekordy GNS1 |
|---:|---:|---:|---:|---:|
| 1 | 36,24 | 36,91 | 36,49 | 35,15 |
| 2 | 33,57 | 36,04 | 35,34 | 33,03 |
| 3 | 39,58 | 43,73 | 39,48 | 39,55 |
| 4 | 38,34 | 39,06 | 38,70 | 36,76 |
| 5 | 36,71 | 37,18 | 35,91 | 33,84 |
| 6 | 37,23 | 38,33 | 36,92 | 38,05 |
| 7 | 50,92 | 48,90 | 47,69 | 48,33 |
| 8 | 38,40 | 38,62 | 33,33 | 34,06 |
| 9 | 38,40 | 39,97 | 39,24 | 37,41 |
| 10 | 42,90 | 43,11 | 46,18 | 41,51 |
| 11 | 35,69 | 33,59 | 35,09 | 31,35 |
| 12 | 35,11 | 33,02 | 33,45 | 32,18 |
| 13 | 43,28 | 43,02 | 39,75 | 35,75 |
| 14 | 46,83 | 47,00 | 43,70 | 44,91 |
| 15 | 32,08 | 32,52 | 30,84 | 31,21 |
| 16 | 44,06 | 45,23 | 46,92 | 41,10 |
| 17 | 37,37 | 38,52 | 39,34 | 36,77 |
| 18 | 36,31 | 35,55 | 34,84 | 34,81 |
| 19 | 21,37 | 21,79 | 21,36 | 20,75 |
| 20 | 25,15 | 28,02 | 24,20 | 23,99 |
