# Definicja instancji · genesis.instance/v1

[JSON Schema](schema.json) · [Przykładowy formularz](../../examples/grants/instance.json) · [Polecenia i cykl życia](../../instances.md)

Definicja określa dozwolone pola i relacje. Publikacja może dostarczyć ją w `instance.json`. Aplikacja może też przekazać definicję podczas tworzenia lub migracji instancji, jeśli publikacja jej nie zawiera.

```json
{
  "schema": "genesis.instance/v1",
  "extraction": "on-demand",
  "fields": {
    "has_team": {"type": "boolean", "label": "Czy projekt ma zespół?"},
    "team": {"type": "string", "label": "Skład zespołu", "max_length": 1000}
  },
  "rules": [
    {"kind": "required_if", "target": "team", "inputs": ["has_team"], "equals": true}
  ]
}
```

## Graf bez formularza

Publikacja obiektów pozwala [utworzyć instancję grafu](../../instances.md#graf-rozszerzeń-instancji) bez pliku definicji. Jawny odpowiednik to `{"schema":"genesis.instance/v1","graph_only":true,"fields":{},"extraction":"off"}`. W tym trybie pola i reguły muszą być puste, a ekstrakcja wyłączona lub pominięta. Instancja z formularzem także może przechowywać rozszerzenia grafu.

## Pola

W formularzu `fields` jest mapą zawierającą od 1 do 4096 pól. Klucz oraz identyfikator wiersza lub grupy mają do 128 znaków. Zaczynają się od litery ASCII lub cyfry. Dalsze znaki mogą obejmować także `.`, `-` i `_`. Nazwa wyświetlana `label` może używać Unicode.

| Właściwość | Znaczenie |
| --- | --- |
| `type` | `string`, `integer`, `number`, `date` w formacie YYYY-MM-DD lub `boolean`. |
| `group` | Wspólna nazwa grupy powtarzalnej. Klucz odpowiedzi to `pole/wiersz`. Podanie dowolnej wartości tworzy wiersz, usunięcie ostatniej go usuwa. |
| `required` | Pole wymagane. W grupie wymaga też co najmniej jednego wiersza. |
| `min_length`, `max_length`, `enum` | Ograniczenia tekstu. Długość jest liczona w punktach kodowych Unicode. Zero oznacza brak limitu. |
| `min`, `max` | Włączne granice liczb. Używaj zapisu dziesiętnego do 96 znaków bez wykładnika. |
| `depends_on` | Lista ID pól wejściowych. Dla tej samej grupy obowiązuje ten sam wiersz. Poza grupą uwzględniane są wszystkie istniejące wiersze. |
| `sources` | Lista plików przypiętej publikacji lub wierszy tablic JSON. Przykładowo `fields.json#Q-010` wybiera wiersz z `id` równym `Q-010`. |
| `private` | Wyklucza pole z kontekstu i pracy modelu. Jawny odczyt stanu i historii nadal ujawnia wartość. |

## Reguły i ekstrakcja

Każda z maksymalnie 4096 reguł ma `kind`, `target` i `inputs`. `equal` porównuje wartości tego samego typu. `before` i `after` sprawdzają ścisłą kolejność dat. `required_if` wymaga celu po spełnieniu warunku `equals`. Te cztery reguły mają jedno wejście. `sum` porównuje cel z dokładną sumą jednego lub wielu wejść. Cel poza grupą sumuje wszystkie jej wiersze. Zależności są przechodnie, a cykle nie powodują ponownego odwiedzania pól. Limit po rozwinięciu wynosi 32 768 pól i 262 144 powiązania.

`extraction` przyjmuje `off`, `on-demand`, `on-complete` lub `background`. Domyślna jest ekstrakcja na żądanie. Odpowiedzi agenta mają osobne kontrakty dla [planowania zapytań](../instance-context/response.schema.json), [ekstrakcji](../instance-extract/response.schema.json) i [oceny spójności](../instance-validate/response.schema.json). Genesis dodatkowo sprawdza poprawność odwołań, zakres i zgodność cytatów z konkretnymi odpowiedziami.
