package analysis

import (
	"strings"
	"testing"
)

func TestAdaptiveEffortDifficulty(t *testing.T) {
	for _, tc := range []struct{ text, title, expected string }{
		{"Wniosek o dofinansowanie projektu", "Budżet i koszty", "easy"},
		{"Projekt opisuje działanie maszyny.", "Wniosek o dofinansowanie", "easy"},
		{"Adres siedziby", "Dane wnioskodawcy", "easy"},
		{"W polu należy podać nazwę podmiotu.", "Formularz", "easy"},
		{"Należy wybrać rodzaj dokumentu.", "1. Dane", "easy"},
		{"W polu należy podać koszt projektu.", "Formularz", "hard"},
		{"Jeżeli dane się zmieniły, należy podać nowy adres.", "", "hard"},
		{"Należy podać nazwę zgodnie z art. 3.", "Formularz", "hard"},
		{"Należy wskazać termin 7 dni.", "Formularz", "hard"},
		{"Wydatki niekwalifikowalne", "", "hard"},
		{"Koszty do 30 %", "", "hard"},
		{"Nazwa, jeśli dotyczy", "", "hard"},
		{"Nazwa", "Kryteria oceny", "hard"},
		{"Odpowiedź w ciągu 5 dni", "", "hard"},
		{"Data 2026-03-20", "", "normal"},
		{"Imię", "Wyjątek od zasady", "hard"},
		{"Costs must be reported", "", "hard"},
		{strings.Repeat("opis projektu ", 50), "", "normal"},
		{strings.Repeat("wydatki ", 100), "", "hard"},
	} {
		blocks := []InputBlock{{ID: 1, Text: tc.text}}
		got := knowledgeDifficulty(blocks, []section{{Title: tc.title}}, findLiterals(blocks), false)
		if got != tc.expected {
			t.Errorf("%q %q: %s want %s", tc.text, tc.title, got, tc.expected)
		}
	}
	blocks := []InputBlock{{ID: 3, Text: "Tekst"}}
	sec := []section{{Layout: []layoutItem{{Kind: "table", Block: 2}}}}
	if knowledgeDifficulty(blocks, sec, findLiterals(blocks), false) != "easy" {
		t.Fatal("unrelated layout should not force high")
	}
	sec[0].Layout[0].Block = 3
	if knowledgeDifficulty(blocks, sec, findLiterals(blocks), false) != "hard" || knowledgeDifficulty(blocks, nil, findLiterals(blocks), true) != "hard" {
		t.Fatal("table should force high")
	}
}
