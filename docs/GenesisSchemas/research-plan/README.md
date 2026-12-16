# Research plan

Etap `research-plan` [agenta badawczego](../../research.md) korzysta ze [schematu odpowiedzi](response.schema.json). W pierwszej rundzie model otrzymuje nazwy z katalogu i identyfikatory dokumentów, w kolejnych widzi poprzednie działania oraz wybrane bloki. Zwraca maksymalnie pięć operacji. Pusta lista kończy wyszukiwanie.

```json
{"actions":[{"tool":"search","query":"watch"},{"tool":"relations","query":"Zegarek Kapelusznika"}]}
```

| Operacja | Pole `query` |
| --- | --- |
| `search` | Krótki fragment nazwy, aliasu, faktu, tematu albo tekstu źródłowego |
| `retrieve` | Fraza do wyszukania przez lokalne projekcje z możliwością powrotu do plików |
| `artifact`, `relations` | UUID lub nazwa artefaktu do sprawdzenia cech lub połączeń |
| `timeline`, `compare` | UUID lub nazwa do odszukania zdarzeń bądź porównania świadectw w dokumentach |
| `expand` | Numer wcześniej otrzymanego źródła jako tekst. Genesis szuka dwóch bloków z każdej strony w tej samej sekcji |
| `read_section` | Numer źródła zapisany jako tekst lub ścieżka w zbiorze zatwierdzonych sekcji |

`query` ma od 1 do 256 znaków. Genesis pomija powtórzone działania. Numery bloków wybiera host. Polecenia systemowe i dowolne odczyty plików są poza schematem. W następnym kroku agent może szukać dalej lub przejść do odpowiedzi według formatu [Ask](../ask/README.md).
