package entity

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	AgeMin      = 18
	AgeMax      = 99
	AboutMaxLen = 300

	HideAfterDays = 30
)

const (
	Male   = "male"
	Female = "female"
	Any    = "any"
)

const (
	LookForAll    = "all"
	LookForHome   = "home"
	LookForPeople = "people"
)

type User struct {
	ID         uuid.UUID
	TelegramID int64
	Username   string
	Name       string
	PhotoKey   string

	About  About
	Life   Life
	Search Search
	Home   *Home

	Joined bool
	Shown  bool
	Banned bool
}

type About struct {
	Gender string `json:"gender"`
	Age    int    `json:"age"`
	Mate   string `json:"mate"`
	Text   string `json:"about"`
}

type Life struct {
	Smoking  string `json:"smoking"`
	Pets     string `json:"pets"`
	Cleaning string `json:"cleaning"`
	Guests   string `json:"guests"`
	Expenses string `json:"expenses"`
}

type Search struct {
	LookFor  string   `json:"look_for"`
	Okrugs   []string `json:"okrugs"`
	PriceMin *int     `json:"price_min"`
	PriceMax *int     `json:"price_max"`
}

type Home struct {
	Kind      string
	Station   string
	Residents string
	PhotoKeys []string
	Area      *int
	FreeFrom  *time.Time
	Rent      int
	Bills     *int
	Deposit   *int
}

type FeedQuery struct {
	Stations []string
	Okrugs   []string
	Skipped  bool
	Limit    int
}

var Okrugs = []string{"ЦАО", "САО", "СВАО", "ВАО", "ЮВАО", "ЮАО", "ЮЗАО", "ЗАО", "СЗАО", "ЗелАО", "НАО", "ТАО"}

func (a About) Validate() error {
	return invalid(map[string]bool{
		"gender": a.Gender != Male && a.Gender != Female,
		"age":    a.Age < AgeMin || a.Age > AgeMax,
		"mate":   a.Mate != Any && a.Mate != Male && a.Mate != Female,
		"about":  a.Text == "" || utf8.RuneCountInString(a.Text) > AboutMaxLen,
	})
}

func (l Life) Validate() error {
	return invalid(map[string]bool{
		"smoking":  !answer(l.Smoking, "no", "outside", "home"),
		"pets":     !answer(l.Pets, "have", "fine", "allergy"),
		"cleaning": !answer(l.Cleaning, "at_once", "schedule", "as_it_goes"),
		"guests":   !answer(l.Guests, "quiet", "sometimes", "often"),
		"expenses": !answer(l.Expenses, "equally", "receipts", "separate"),
	})
}

func (s Search) Validate() error {
	unknown := func(o string) bool { return !slices.Contains(Okrugs, o) }
	return invalid(map[string]bool{
		"look_for":  s.LookFor != LookForAll && s.LookFor != LookForHome && s.LookFor != LookForPeople,
		"okrugs":    slices.ContainsFunc(s.Okrugs, unknown),
		"price_min": s.PriceMin != nil && !price(*s.PriceMin, 0),
		"price_max": s.PriceMax != nil && (!price(*s.PriceMax, 1) || s.PriceMin != nil && *s.PriceMin > *s.PriceMax),
	})
}

func (h Home) Validate() error {
	return invalid(map[string]bool{
		"kind":      h.Kind != "room" && h.Kind != "flat",
		"residents": utf8.RuneCountInString(h.Residents) > 60,
		"photos":    len(h.PhotoKeys) > 10,
		"area":      h.Area != nil && (*h.Area < 1 || *h.Area > 1000),
		"rent":      !price(h.Rent, 1),
		"bills":     h.Bills != nil && !price(*h.Bills, 0),
		"deposit":   h.Deposit != nil && !price(*h.Deposit, 0),
	})
}

func (h Home) Cost() int {
	if h.Bills == nil {
		return h.Rent
	}
	return h.Rent + *h.Bills
}

func answer(v string, options ...string) bool { return v == "" || slices.Contains(options, v) }

func price(v, from int) bool { return v >= from && v <= 1_000_000 }
