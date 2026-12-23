# Przykład dwóch etapów

[report.txt](report.txt) zawiera krótki, syntetyczny tekst po polsku. Genesis zaimportował go jako `opis` w rewizji 1. [structure.json](structure.json) i [delta.json](delta.json) powstały z przykładowych odpowiedzi agenta przekazanych przez `--submit`.

W `delta.json` można przejść od `relations[0]` do dwóch obiektów `artifacts`, następnie po UUID z pola `evidence` do cytatu. Aby odtworzyć cytat w tym przykładzie, odczytaj bajty pliku `report.txt` od `start_byte` do `end_byte` wyłącznie. Tekst pliku odpowiada tutaj jedynemu fragmentowi ekstrakcji.

[Test przebiegu](../../../analysis/analyze_test.go) pokazuje ten sam mechanizm na osobnych danych i sprawdza także błędne wskazania.
