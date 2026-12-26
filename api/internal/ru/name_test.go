package ru

import "testing"

func TestDecline(t *testing.T) {
	cases := []struct {
		female        bool
		nom           string
		gen, dat, ins string
	}{
		{true, "Аня", "Ани", "Ане", "Аней"},
		{true, "Ольга", "Ольги", "Ольге", "Ольгой"},
		{true, "Лена", "Лены", "Лене", "Леной"},
		{true, "Мария", "Марии", "Марии", "Марией"},
		{true, "Любовь", "Любови", "Любови", "Любовью"},
		{true, "Николь", "Николь", "Николь", "Николь"},
		{false, "Саша", "Саши", "Саше", "Сашей"},
		{false, "Марк", "Марка", "Марку", "Марком"},
		{false, "Игорь", "Игоря", "Игорю", "Игорем"},
		{false, "Андрей", "Андрея", "Андрею", "Андреем"},
		{false, "Илья", "Ильи", "Илье", "Ильёй"},
		{false, "Лев", "Льва", "Льву", "Львом"},
		{false, "Али", "Али", "Али", "Али"},
		{false, "Bob", "Bob", "Bob", "Bob"},
		{true, "Аня Петрова", "Аня Петрова", "Аня Петрова", "Аня Петрова"},
		{true, "🦊", "🦊", "🦊", "🦊"},
		{false, "Я", "Я", "Я", "Я"},
	}
	for _, c := range cases {
		if got, want := Decline(c.nom, c.female), (Name{c.nom, c.gen, c.dat, c.ins}); got != want {
			t.Errorf("Decline(%q) = %v, want %v", c.nom, got, want)
		}
	}
}
