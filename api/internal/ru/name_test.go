package ru

import "testing"

func TestDecline(t *testing.T) {
	cases := []struct {
		female   bool
		nom      string
		dat, ins string
	}{
		{true, "Аня", "Ане", "Аней"},
		{true, "Ольга", "Ольге", "Ольгой"},
		{true, "Лена", "Лене", "Леной"},
		{true, "Мария", "Марии", "Марией"},
		{true, "Любовь", "Любови", "Любовью"},
		{true, "Николь", "Николь", "Николь"},
		{false, "Саша", "Саше", "Сашей"},
		{false, "Марк", "Марку", "Марком"},
		{false, "Игорь", "Игорю", "Игорем"},
		{false, "Андрей", "Андрею", "Андреем"},
		{false, "Илья", "Илье", "Ильёй"},
		{false, "Лев", "Льву", "Львом"},
		{false, "Али", "Али", "Али"},
		{false, "Bob", "Bob", "Bob"},
		{true, "Аня Петрова", "Аня Петрова", "Аня Петрова"},
		{true, "🦊", "🦊", "🦊"},
		{false, "Я", "Я", "Я"},
	}
	for _, c := range cases {
		if got, want := Decline(c.nom, c.female), (Name{c.dat, c.ins}); got != want {
			t.Errorf("Decline(%q) = %v, want %v", c.nom, got, want)
		}
	}
}
