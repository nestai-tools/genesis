# Trzy książki o Alicji w Genesis

[Przetestuj interaktywną scenę z pierwszej książki](demo1-scene.md) w czacie. Przykład zawiera prompt, kartę sceny, trzy ścieżki dialogu i odnośniki do tekstu.

Test z 15 grudnia 2026 r. obejmuje dwie powieści i śpiewnik w lokalnym [katalogu demo1](../demo1/knowledge/index.md). Odnośniki do książek i kart działają w tym katalogu. Repozytorium kodu i repozytorium `demo1` mają osobne historie Git.

```bash
genesis ask "Które wiersze recytowane przez Alicję zostały wykorzystane w śpiewniku i czym różnią się ich teksty?" --workspace demo1
```

## Wynik porównania

W śpiewniku są **trzy recytacje z pierwszej powieści**. W drugiej Alicja recytuje Humpty’emu Dumpty’emu **pierwszą strofę „Jabberwocky”**. Dwa kolejne teksty powtarza sobie. Przy wierszu o braciach narrator pozostawia wątpliwość, czy wypowiada go na głos.

| Utwór | Co zmienia śpiewnik | Bloki powieści | Bloki śpiewnika |
| --- | --- | --- | --- |
| Wierszyk o krokodylu | „every” zmienia się w „ev'ry”, „spread” w „spreads”, a „welcome” w „welcomes”. | [52–53](../demo1/documents/alice-in-wonderland/sections/0007.md) | [28](../demo1/documents/songs-from-through-the-looking-glass/sections/0005.md) |
| Ojciec William | W ośmiu zwrotkach zostaje ten sam dialog. Przy balansowaniu węgorzem „balanced” zmienia się w „balance”. Po propozycji kupna maści kropka zastępuje pytajnik. | [185–187](../demo1/documents/alice-in-wonderland/sections/0020.md) | [31–38](../demo1/documents/songs-from-through-the-looking-glass/sections/0006.md) |
| Głos homara | W piosence są cztery pierwsze wersy. Alicja mówi dalej o sowie i panterze. Wydanie książkowe oznacza też dodatkowe wersy o rekinie jako późniejszy dodatek. | [637–648](../demo1/documents/alice-in-wonderland/sections/0045.md) | [51](../demo1/documents/songs-from-through-the-looking-glass/sections/0010.md) |
| Jabberwocky | W śpiewniku występuje siedem strof, tak jak w wierszu odczytanym w lustrze. Po „And burbled as it came” pojawia się kropka zamiast wykrzyknika. Humpty Dumpty przerywa Alicji po pierwszej strofie. | [64](../demo1/documents/through-the-looking-glass/sections/0009.md) i [511–515](../demo1/documents/through-the-looking-glass/sections/0040.md) | [69–75](../demo1/documents/songs-from-through-the-looking-glass/sections/0014.md) |
| Humpty Dumpty | Alicja cicho powtarza sobie cztery wersy. Ich słowa pozostają takie same. Różni się zapis cudzysłowów i apostrofów. | [441–443](../demo1/documents/through-the-looking-glass/sections/0036.md) | [100](../demo1/documents/songs-from-through-the-looking-glass/sections/0017.md) |
| Lew i Jednorożec | Podczas biegu Alicja powtarza sobie słowa piosenki. Śpiewnik zmienia „crown” na „Crown”, a „plum-cake and” na „plum cake, and”. | [598–599](../demo1/documents/through-the-looking-glass/sections/0045.md) | [124](../demo1/documents/songs-from-through-the-looking-glass/sections/0019.md) |
| Tweedledum i Tweedledee | Słowa dźwięczą Alicji w głowie. Tekst nie pozwala stwierdzić z pewnością, czy je wypowiedziała. W śpiewniku „tar-barrel” traci łącznik. | [240–242](../demo1/documents/through-the-looking-glass/sections/0023.md) | [77–78](../demo1/documents/songs-from-through-the-looking-glass/sections/0015.md) |

[Tryb agentowy](ask.md) wykorzystał 11 haseł. Przy domyślnym budżecie 12 000 tokenów zadanie zawierało 112 bloków, a 37 pominięto. Genesis zweryfikował 30 cytatów dla siedmiu stwierdzeń. Powyższa tabela uwzględnia dodatkowe porównanie odpowiednich wersów w obu wydaniach. Test dotyczy tekstu z EPUB. Nie obejmuje odczytu nut.

## Tożsamość w różnych źródłach

- [Alicja](../demo1/knowledge/artifacts/dd635f47-e6d3-59de-875d-dd18a9a9de58.md) ma jeden UUID. Jej karta zawiera 52 wzmianki z pierwszej książki, 72 z drugiej i 4 ze śpiewnika.
- [Dinah](../demo1/knowledge/artifacts/c3904d4f-0efb-5636-adfa-ce5885f69e2e.md) występuje w obu powieściach. Zobacz [mycie kociąt](../demo1/documents/through-the-looking-glass/sections/0005.md) i [domysł Alicji](../demo1/documents/through-the-looking-glass/sections/0064.md). Kitty, Snowdrop i Humpty Dumpty zachowują własne karty.
- [Piosenka „Krokodyl”](../demo1/knowledge/artifacts/1793abf8-65b7-569c-b38e-9ef374fe7511.md) ma własny UUID i przez relację „wykorzystuje wariant tekstu” prowadzi do [wierszyka](../demo1/knowledge/artifacts/b1eabd2f-a000-5a5d-b88d-b2e0f5f82565.md). Wszystkie 19 piosenek ma takie powiązanie ze źródłem słów, w tym jedna z wariantem wiersza z kartki.

```bash
genesis search "Alicja" --workspace demo1
genesis timeline c3904d4f-0efb-5636-adfa-ce5885f69e2e --workspace demo1 --limit 50
genesis relations b1eabd2f-a000-5a5d-b88d-b2e0f5f82565 --workspace demo1
```

## Zakres analizy i audyt

| Dokument | Sekcje | Bloki | Pokrycie tekstu w bajtach |
| --- | ---: | ---: | ---: |
| [Alicja w Krainie Czarów](../demo1/documents/alice-in-wonderland/index.md) | 62 | 849 | 171 684 / 171 684 |
| [Po drugiej stronie lustra](../demo1/documents/through-the-looking-glass/index.md) | 72 | 970 | 192 141 / 192 141 |
| [Śpiewnik](../demo1/documents/songs-from-through-the-looking-glass/index.md) | 30 | 207 | 43 027 / 43 027 |

[Kontrola wsteczna](../demo1/knowledge/crosschecks/d67e973f836ca3162f8ed34169723851222aa6520d79867896b97acda36a00f0/index.md) objęła 387 artefaktów przed scaleniem, w 9 grupach sprawdzonych w 3 książkach. Zapisano 117 uwag. Do powieści dodano 43 ustalenia, a do śpiewnika 41. Skorygowano opis relacji Alicji z Czerwoną Królową i cztery opisy dotyczące wypędzenia Lwa i Jednorożca. W raporcie pozostają m.in. 11 niejednoznaczności i propozycje uzupełnień dla zatwierdzonej wcześniej pierwszej książki.

[Przegląd powieści](../demo1/knowledge/accepted/ac28123d5d5e514b1fc38d4333c4a6c47cfe89679bf58550a64af3d9afc5a122.md) rozstrzygnął 19 tożsamości. [Przegląd śpiewnika](../demo1/knowledge/accepted/8feb4bf2d3319668c142867a1874bc8473202d28156b808e43885976c7baf509.md) rozstrzygnął 30, w tym 22 scalenia. Wspólne UUID Alicji, Dinah i wiersza o krokodylu były już użyte w propozycjach. Po zatwierdzeniu [indeks](../demo1/projections/index.md) obejmuje 365 artefaktów, 1134 wzmianki, 817 twierdzeń, 908 relacji i 1345 dowodów. [Instrukcja przeglądu](knowledge.md) opisuje wgląd w decyzje i ich zmianę.
