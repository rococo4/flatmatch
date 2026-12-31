package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	pngs "image/png"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"flatmatch/api/internal/config"
	"flatmatch/api/internal/metrics"
	"flatmatch/api/internal/photostore"
	"flatmatch/api/internal/postgres/pgtest"
	"flatmatch/api/internal/repo/usersrepo"
	"flatmatch/api/internal/service/bot"
	"flatmatch/api/internal/tgbot"
	"flatmatch/api/internal/tgbot/tgfake"
	"flatmatch/api/internal/tma"
)

const (
	token     = "7000000000:test"
	moderator = int64(-500)
)

const canRepeat = "<показать ещё раз>"

var png = picture(2)

type app struct {
	t        *testing.T
	db       *pgxpool.Pool
	http     http.Handler
	bot      *bot.Service
	telegram *tgfake.Server
	photos   string
}

type obj = map[string]any

type person struct {
	*app
	tgID int64
	name string
	id   string
}

func TestStrangerHasToIntroduceThemselves(t *testing.T) {
	a := newApp(t)
	w := httptest.NewRecorder()
	a.http.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/me", nil))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("without Telegram = %d, want 401", w.Code)
	}

	p := a.stranger(1, "Илья")
	if me := p.ok("GET", "/me", nil); me["joined"] != false || me["photo"] != "" || me["name"] != "Илья" {
		t.Errorf("a new stranger = %v", me)
	}
	p.fails(http.StatusConflict, "GET", "/feed", nil)

	about := obj{"gender": "male", "age": 26, "mate": "any", "about": " Разработчик "}
	p.fails(http.StatusBadRequest, "PUT", "/me/about", about, "photo")
	p.fails(http.StatusUnsupportedMediaType, "PUT", "/me/photo", "<svg/>")
	p.fails(http.StatusRequestEntityTooLarge, "PUT", "/me/photo", png+strings.Repeat("0", 3<<20))
	p.ok("PUT", "/me/photo", png)
	p.fails(http.StatusBadRequest, "PUT", "/me/about",
		obj{"gender": "x", "age": 17, "mate": "", "about": "  "}, "about", "age", "gender", "mate")
	p.fails(http.StatusBadRequest, "PUT", "/me/about",
		obj{"gender": "male", "age": 100, "mate": "any", "about": strings.Repeat("я", 301)}, "about", "age")
	p.fails(http.StatusBadRequest, "PUT", "/me/about", "{")

	if me := p.ok("PUT", "/me/about", about); me["joined"] != true || me["about"] != "Разработчик" {
		t.Errorf("after the questionnaire = %v", me)
	}
	same(t, "the feed of the only person", p.feed(), []string{})

	var id string
	a.scan(&id, `SELECT id FROM users WHERE tg_id = 1`)
	if share := p.ok("GET", "/me", nil)["share"]; share != "https://t.me/test_bot?startapp=s_"+id {
		t.Errorf("share = %v", share)
	}
}

func TestPhotoComesFromTelegram(t *testing.T) {
	a := newApp(t)
	a.telegram.SetPhoto(1, []byte(png))
	p := a.stranger(1, "Аня")
	photo := p.ok("GET", "/me", nil)["photo"].(string)
	w := httptest.NewRecorder()
	a.http.ServeHTTP(w, httptest.NewRequest("GET", photo, nil))
	if w.Code != http.StatusOK || w.Body.String() != png {
		t.Errorf("GET %s = %d", photo, w.Code)
	}
	if again := p.ok("GET", "/me", nil)["photo"]; again != photo {
		t.Errorf("the photo changed by itself: %v", again)
	}
	p.ok("PUT", "/me/photo", png)
	w = httptest.NewRecorder()
	a.http.ServeHTTP(w, httptest.NewRequest("GET", photo, nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("the replaced photo is still served: %d", w.Code)
	}
}

func TestFeedShowsOnlyThoseWhoFitEachOther(t *testing.T) {
	a := newApp(t)
	ilya := a.joined(1, "Илья", obj{"gender": "male"})
	a.joined(2, "Аня", nil)
	a.joined(3, "Лера", obj{"mate": "female"})
	a.joined(4, "Марк", obj{"gender": "male"})
	a.stranger(5, "Черновик").ok("GET", "/me", nil)
	same(t, "all", ilya.feed(), []string{"Марк", "Аня"})

	ilya.ok("PUT", "/me/about", obj{"gender": "male", "age": 26, "mate": "female", "about": "x"})
	same(t, "only women", ilya.feed(), []string{"Аня"})
}

func TestHiddenBannedAndSilentLeaveTheFeed(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)

	anya.ok("PUT", "/me/shown", obj{"shown": false})
	same(t, "hidden", ilya.feed(), []string{})
	ilya.fails(http.StatusNotFound, "GET", "/people/"+anya.id, nil)
	ilya.fails(http.StatusNotFound, "POST", "/people/"+anya.id+"/response", obj{})
	same(t, "a hidden one still looks", anya.feed(), []string{"Илья"})

	anya.ok("PUT", "/me/shown", obj{"shown": true})
	anya.away(29)
	same(t, "quiet for 29 days", ilya.feed(), []string{"Аня"})
	anya.away(30)
	same(t, "quiet for 30 days", ilya.feed(), []string{})
	anya.ok("GET", "/me", nil)
	same(t, "back again", ilya.feed(), []string{"Аня"})
}

func TestPassHidesForAWeek(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)
	ilya.ok("POST", "/people/"+anya.id+"/pass", nil)
	same(t, "after the pass", ilya.feed(), []string{canRepeat})
	same(t, "the other side", anya.feed(), []string{"Илья"})
	a.exec(`UPDATE passes SET created_at = now() - interval '8 days'`)
	same(t, "a week later", ilya.feed(), []string{"Аня"})

	ilya.fails(http.StatusNotFound, "POST", "/people/"+ilya.id+"/pass", nil)
	ilya.fails(http.StatusNotFound, "POST", "/people/nobody/pass", nil)
}

func TestShowSkippedAgain(t *testing.T) {
	a := newApp(t)
	ilya, anya, mark := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil), a.joined(3, "Марк", nil)
	anya.ok("POST", "/people/"+ilya.id+"/pass", nil)
	for _, p := range []*person{anya, mark} {
		ilya.ok("POST", "/people/"+p.id+"/pass", nil)
	}
	same(t, "everyone is skipped", ilya.feed(), []string{canRepeat})
	ilya.ok("DELETE", "/feed/skipped", nil)
	same(t, "once again", ilya.feed(), []string{"Марк", "Аня"})
	same(t, "the passes of others stay", anya.feed(), []string{"Марк"})

	ilya.ok("POST", "/people/"+anya.id+"/pass", nil)
	same(t, "somebody new is left", ilya.feed(), []string{"Марк"})
	ilya.ok("POST", "/people/"+mark.id+"/pass", nil)
	ilya.ok("PUT", "/me/filters", obj{"look_for": "home"})
	same(t, "the skipped do not fit the filters", ilya.feed(), []string{})

	ilya.ok("PUT", "/me/filters", obj{"look_for": "all"})
	mark.respond(ilya, "")
	ilya.ok("DELETE", "/people/"+mark.id+"/response", nil)
	ilya.ok("DELETE", "/feed/skipped", nil)
	same(t, "a refusal is not a skip", ilya.feed(), []string{"Аня"})
}

func TestFeedComesInParts(t *testing.T) {
	a := newApp(t)
	ilya := a.joined(1, "Илья", nil)
	ids := map[string]string{}
	for i := range 45 {
		name := "Человек " + strconv.Itoa(i)
		ids[name] = a.joined(int64(100+i), name, nil).id
	}
	seen := map[string]bool{}
	for _, want := range []int{20, 20, 5} {
		part := ilya.feed()
		if len(part) != want {
			t.Fatalf("a part of the feed = %d, want %d", len(part), want)
		}
		for _, name := range part {
			if seen[name] {
				t.Errorf("%s came twice", name)
			}
			seen[name] = true
			ilya.ok("POST", "/people/"+ids[name]+"/pass", nil)
		}
	}
	same(t, "everybody is seen", ilya.feed(), []string{canRepeat})
}

func TestFilters(t *testing.T) {
	a := newApp(t)
	ilya := a.joined(1, "Илья", nil)
	a.joined(2, "Аня", nil).ok("PUT", "/me/home", room(nil))
	a.joined(3, "Олег", nil).ok("PUT", "/me/home", room(obj{"station": "Киевская", "rent": 50000, "bills": nil}))
	a.joined(4, "Лера", nil).ok("PUT", "/me/wish", obj{"okrugs": []string{"ВАО"}, "price_max": 30000})
	a.joined(5, "Дима", nil)

	for name, c := range map[string]struct {
		filters obj
		want    []string
	}{
		"everyone":          {obj{"look_for": "all"}, []string{"Олег", "Аня", "Дима", "Лера"}},
		"homes":             {obj{"look_for": "home"}, []string{"Олег", "Аня"}},
		"people":            {obj{"look_for": "people"}, []string{"Дима", "Лера"}},
		"ЦАО":               {obj{"look_for": "all", "okrugs": []string{"ЦАО"}}, []string{"Олег", "Аня", "Дима"}},
		"ЗАО":               {obj{"look_for": "all", "okrugs": []string{"ЗАО"}}, []string{"Олег", "Дима"}},
		"ВАО и САО":         {obj{"look_for": "all", "okrugs": []string{"ВАО", "САО"}}, []string{"Дима", "Лера"}},
		"up to 35 000":      {obj{"look_for": "all", "price_max": 35000}, []string{"Аня", "Дима", "Лера"}},
		"up to 34 999":      {obj{"look_for": "all", "price_max": 34999}, []string{"Дима", "Лера"}},
		"from 40 000":       {obj{"look_for": "all", "price_min": 40000}, []string{"Олег", "Дима"}},
		"30 000 to 35 000":  {obj{"look_for": "home", "price_min": 30000, "price_max": 35000}, []string{"Аня"}},
		"nobody matches it": {obj{"look_for": "home", "okrugs": []string{"ТАО"}}, []string{}},
	} {
		ilya.ok("PUT", "/me/filters", c.filters)
		same(t, name, ilya.feed(), c.want)
	}

	ilya.fails(http.StatusBadRequest, "PUT", "/me/filters", obj{"look_for": "cats", "okrugs": []string{"Бронкс"}}, "look_for", "okrugs")
	ilya.fails(http.StatusBadRequest, "PUT", "/me/filters", obj{"look_for": "all", "price_min": 5, "price_max": 4}, "price_max")
	ilya.fails(http.StatusBadRequest, "PUT", "/me/filters", obj{"look_for": "all", "price_min": -1}, "price_min")
}

func TestFeedStartsWithThoseWhoNeedYou(t *testing.T) {
	a := newApp(t)
	anya := a.joined(1, "Аня", nil)
	anya.ok("PUT", "/me/home", room(nil))
	seeker := func(tgID int64, name string, okrug string, max int) {
		a.joined(tgID, name, nil).ok("PUT", "/me/wish", obj{"okrugs": []string{okrug}, "price_max": max})
	}
	seeker(2, "Подходит", "ЦАО", 40000)
	seeker(3, "Дорого", "ЦАО", 20000)
	seeker(4, "Далеко", "ТАО", 40000)
	a.joined(5, "Сосед с жильём", nil).ok("PUT", "/me/home", room(nil))
	same(t, "the feed of a host", anya.feed(), []string{"Подходит", "Далеко", "Дорого", "Сосед с жильём"})
}

func TestFeedStartsWithHomesYouWant(t *testing.T) {
	a := newApp(t)
	ilya := a.joined(1, "Илья", nil)
	host := func(tgID int64, name, station string, rent int) {
		a.joined(tgID, name, nil).ok("PUT", "/me/home", room(obj{"station": station, "rent": rent, "bills": nil}))
	}
	host(2, "Подходит", "Бауманская", 30000)
	host(3, "Дорого", "Бауманская", 90000)
	host(4, "Далеко", "Сокол", 30000)
	host(5, "Дёшево", "Бауманская", 10000)
	a.joined(6, "Ищет", nil)
	same(t, "no wish", ilya.feed(), []string{"Дёшево", "Далеко", "Дорого", "Подходит", "Ищет"})

	ilya.ok("PUT", "/me/wish", obj{"okrugs": []string{"ЦАО"}, "price_min": 20000, "price_max": 40000})
	same(t, "a wish moves people but hides nobody", ilya.feed(), []string{"Подходит", "Ищет", "Дёшево", "Далеко", "Дорого"})
}

func TestWishAndFiltersAreApart(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)
	type search struct {
		LookFor  string   `json:"look_for"`
		Okrugs   []string `json:"okrugs"`
		PriceMin int      `json:"price_min"`
		PriceMax int      `json:"price_max"`
	}
	check := func(wish, filters search) {
		t.Helper()
		var me struct{ Wish, Filters search }
		var card struct{ Person search }
		_, mine := ilya.call("GET", "/me", nil)
		_, seen := anya.call("GET", "/people/"+ilya.id, nil)
		if err := errors.Join(json.Unmarshal(mine, &me), json.Unmarshal(seen, &card)); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(me.Wish, wish) || !reflect.DeepEqual(me.Filters, filters) {
			t.Errorf("wish = %+v, filters = %+v", me.Wish, me.Filters)
		}
		if !reflect.DeepEqual(card.Person, wish) {
			t.Errorf("the card shows %+v, want %+v", card.Person, wish)
		}
	}

	wish := search{Okrugs: []string{"ВАО"}, PriceMin: 20000, PriceMax: 30000}
	ilya.ok("PUT", "/me/wish", obj{"okrugs": wish.Okrugs, "price_min": wish.PriceMin, "price_max": wish.PriceMax})
	check(wish, search{LookFor: "all", Okrugs: []string{}})
	filters := search{LookFor: "home", Okrugs: []string{"ЦАО"}, PriceMin: 40000, PriceMax: 50000}
	ilya.ok("PUT", "/me/filters", obj{"look_for": filters.LookFor, "okrugs": filters.Okrugs, "price_min": filters.PriceMin, "price_max": filters.PriceMax})
	check(wish, filters)

	ilya.fails(http.StatusBadRequest, "PUT", "/me/wish", obj{"okrugs": []string{"Бронкс"}, "price_min": 5, "price_max": 4}, "okrugs", "price_max")
}

func TestResponseBecomesAMatch(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", obj{"gender": "male"}), a.joined(2, "Аня", obj{"about": "Кот <b>& я</b>"})
	ilya.ok("PUT", "/me/life", obj{"smoking": "no", "guests": "none"})
	ilya.fails(http.StatusBadRequest, "PUT", "/me/life", obj{"smoking": "sometimes"}, "smoking")

	ilya.fails(http.StatusBadRequest, "PUT", "/me/life", obj{"pets": "allergy"}, "pets")
	ilya.fails(http.StatusBadRequest, "POST", "/people/"+anya.id+"/response", obj{"message": "a\x00b"}, "message")
	ilya.fails(http.StatusBadRequest, "POST", "/people/"+anya.id+"/response",
		obj{"message": strings.Repeat("я", 501)}, "message")
	if got := ilya.respond(anya, " Могу <сегодня> "); got != "waiting" {
		t.Errorf("state = %s", got)
	}
	ilya.respond(anya, "ещё раз")

	same(t, "Ilya's feed", ilya.feed(), []string{})
	same(t, "Anya's feed", anya.feed(), []string{})
	same(t, "Ilya's list", ilya.responses(), []string{"Аня:waiting"})
	same(t, "Anya's list", anya.responses(), []string{"Илья:incoming"})
	same(t, "Ilya's chat", ilya.inbox(), []string{})
	same(t, "Anya's chat", anya.inbox(), []string{
		"<b>Илья, 26, хочет познакомиться</b>\nЛюблю порядок\n\n«Могу &lt;сегодня&gt;»"})

	card := anya.ok("GET", "/people/"+ilya.id, nil)
	if card["message"] != "Могу <сегодня>" || card["life"] != nil || card["username"] != "" {
		t.Errorf("before the match = %v", card)
	}

	anya.ok("POST", "/people/"+ilya.id+"/accept", nil)
	anya.ok("POST", "/people/"+ilya.id+"/accept", nil)
	same(t, "Ilya's list", ilya.responses(), []string{"Аня:match"})
	card = anya.ok("GET", "/people/"+ilya.id, nil)
	if life := card["life"].(obj); life["smoking"] != "no" || life["pets"] != "" || card["username"] != "user1" {
		t.Errorf("after the match = %v", card)
	}
	if got := ilya.inbox(); len(got) != 1 ||
		got[0] != `<b>У вас с <a href="tg://user?id=2">Аней</a> мэтч!</b> Можно писать друг другу.` {
		t.Errorf("Ilya's chat = %q", got)
	}
	if got := anya.inbox(); len(got) != 2 || !strings.Contains(got[1], "Ильёй") {
		t.Errorf("Anya's chat = %q", got)
	}
	open := a.telegram.Chat(1)[0].Buttons[0]
	if want := "https://app.test?startapp=p_" + anya.id; open.Text != "Открыть" || open.Web.URL != want {
		t.Errorf("button = %+v, want %s", open, want)
	}
}

func TestTwoResponsesMakeAMatch(t *testing.T) {
	a := newApp(t)
	for i := range int64(10) {
		x, y := a.joined(100+i, "Икс", nil), a.joined(200+i, "Игрек", nil)
		var wg sync.WaitGroup
		for _, pair := range [][2]*person{{x, y}, {y, x}, {x, y}} {
			wg.Go(func() { pair[0].call("POST", "/people/"+pair[1].id+"/response", obj{}) })
		}
		wg.Wait()
		same(t, "x", x.responses(), []string{"Игрек:match"})
		same(t, "y", y.responses(), []string{"Икс:match"})
		if got := strings.Count(strings.Join(x.inbox(), "\n"), "мэтч"); got != 1 {
			t.Errorf("x was told about the match %d times", got)
		}
	}
}

func TestAnswerRightInTheChat(t *testing.T) {
	a := newApp(t)
	anya := a.joined(1, "Аня", nil)
	ilya, mark := a.joined(2, "Илья", nil), a.joined(3, "Марк", nil)

	ilya.respond(anya, "")
	anya.press("Познакомиться")
	same(t, "accepted", anya.responses(), []string{"Илья:match"})
	if msg := a.telegram.Chat(1)[0]; len(msg.Buttons) != 0 || msg.Photos != 1 {
		t.Errorf("the answered message = %+v", msg)
	}

	mark.respond(anya, "")
	if got := anya.press("Не подходит"); got != "Скрыл на неделю" {
		t.Errorf("ack = %q", got)
	}
	same(t, "declined", anya.responses(), []string{"Илья:match"})
	same(t, "Mark's list", mark.responses(), []string{})
	same(t, "they do not meet right away", append(mark.feed(), anya.feed()...), []string{"Илья"})
	mark.fails(http.StatusNotFound, "POST", "/people/"+anya.id+"/response", obj{})
	if got := anya.tap(1, 1, "yes:"+mark.id); got != "Отклика уже нет" {
		t.Errorf("a stale button = %q", got)
	}

	mark.ok("DELETE", "/feed/skipped", nil)
	same(t, "the button does not cancel a refusal", mark.feed(), []string{"Илья"})
	a.exec(`UPDATE responses SET closed_at = now() - interval '6 days' WHERE closed_at IS NOT NULL`)
	mark.fails(http.StatusNotFound, "GET", "/people/"+anya.id, nil)
	a.exec(`UPDATE responses SET closed_at = now() - interval '8 days' WHERE closed_at IS NOT NULL`)
	same(t, "a week later Mark sees her", mark.feed(), []string{"Илья", "Аня"})
	same(t, "and she sees him", anya.feed(), []string{"Марк"})
	if got := anya.respond(mark, "Передумала"); got != "waiting" {
		t.Errorf("a new response after the refusal = %q", got)
	}
	same(t, "Mark's list", mark.responses(), []string{"Аня:incoming"})
	mark.ok("POST", "/people/"+anya.id+"/accept", nil)

	if got := a.stranger(99, "Чужой").tap(99, 1, "yes:"+mark.id); got != "Не вышло, попробуй ещё раз" {
		t.Errorf("a stranger's button = %q", got)
	}
}

func TestWithdrawAResponse(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)
	ilya.respond(anya, "")
	anya.inbox()
	ilya.ok("DELETE", "/people/"+anya.id+"/response", nil)
	same(t, "Anya's list", anya.responses(), []string{})
	same(t, "Ilya's feed", ilya.feed(), []string{canRepeat})
	if got := anya.press("Познакомиться"); got != "Отклика уже нет" {
		t.Errorf("accepting a withdrawn response = %q", got)
	}
	ilya.fails(http.StatusNotFound, "DELETE", "/people/"+anya.id+"/response", nil)
	ilya.fails(http.StatusNotFound, "DELETE", "/people/"+anya.id+"/match", nil)

	a.exec(`UPDATE passes SET created_at = now() - interval '8 days'`)
	same(t, "a week later", ilya.feed(), []string{"Аня"})
	ilya.respond(anya, "Передумал")
	ilya.ok("DELETE", "/people/"+anya.id+"/response", nil)
	if got := anya.inbox(); len(got) != 1 {
		t.Errorf("the withdrawn response still reached the chat: %q", got)
	}
}

func TestOneMessageForRepeatedResponses(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)
	again := func() {
		t.Helper()
		if got := ilya.respond(anya, ""); got != "waiting" {
			t.Fatalf("state = %s", got)
		}
	}
	withdraw := func() { ilya.ok("DELETE", "/people/"+anya.id+"/response", nil) }

	again()
	withdraw()
	same(t, "withdrawn before it was sent", anya.inbox(), []string{})
	for range 3 {
		again()
		a.telegram.DuringNextSend(withdraw)
		anya.inbox()
	}
	again()
	a.telegram.DuringNextSend(withdraw)
	anya.inbox()
	again()
	same(t, "she sees it in the app", anya.responses(), []string{"Илья:incoming"})
	if got := anya.inbox(); len(got) != 1 {
		t.Errorf("messages about one person = %q", got)
	}
}

func TestStaleButtonsInTheChat(t *testing.T) {
	a := newApp(t)
	anya, ilya := a.joined(1, "Аня", nil), a.joined(2, "Илья", nil)
	ilya.respond(anya, "")
	anya.inbox()
	message := a.telegram.Chat(1)[0].ID
	anya.ok("POST", "/people/"+ilya.id+"/accept", nil)
	if got := anya.tap(1, message, "no:"+ilya.id); got != "У вас уже мэтч" {
		t.Errorf("ack = %q", got)
	}
	same(t, "the match is intact", anya.responses(), []string{"Илья:match"})

	mark := a.joined(3, "Марк", nil)
	mark.respond(anya, "")
	a.exec(`UPDATE users SET banned = true WHERE tg_id = 1`)
	anya.tap(1, message, "yes:"+mark.id)
	a.exec(`UPDATE users SET banned = false WHERE tg_id = 1`)
	same(t, "a banned person's buttons are dead", mark.responses(), []string{"Аня:waiting"})
}

func TestDeleteAMatch(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)
	ilya.respond(anya, "")
	anya.respond(ilya, "")
	ilya.fails(http.StatusNotFound, "DELETE", "/people/"+anya.id+"/response", nil)
	same(t, "deleting a response leaves the match", ilya.responses(), []string{"Аня:match"})
	ilya.ok("DELETE", "/people/"+anya.id+"/match", nil)
	ilya.fails(http.StatusNotFound, "DELETE", "/people/"+anya.id+"/match", nil)
	for _, p := range []*person{ilya, anya} {
		same(t, p.name+"'s list", p.responses(), []string{})
		same(t, p.name+"'s feed", p.feed(), []string{})
	}
	a.exec(`UPDATE responses SET closed_at = now() - interval '100 days'`)
	same(t, "a deleted match never comes back", append(ilya.feed(), anya.feed()...), []string{})
	anya.fails(http.StatusNotFound, "GET", "/people/"+ilya.id, nil)
	anya.fails(http.StatusNotFound, "POST", "/people/"+ilya.id+"/response", obj{})
	anya.fails(http.StatusNotFound, "POST", "/people/"+ilya.id+"/accept", nil)
}

func TestHome(t *testing.T) {
	a := newApp(t)
	anya, ilya := a.joined(1, "Аня", nil), a.joined(2, "Илья", nil)
	photo := anya.ok("POST", "/me/home/photos", png)
	theirs := ilya.ok("POST", "/me/home/photos", png)

	anya.fails(http.StatusBadRequest, "PUT", "/me/home", obj{"kind": "house", "rent": 0, "area": 0}, "area", "kind", "rent")
	anya.fails(http.StatusBadRequest, "PUT", "/me/home", room(obj{"station": "Хогвартс"}), "station")
	anya.fails(http.StatusBadRequest, "PUT", "/me/home", room(obj{"free_from": "завтра"}), "free_from")
	anya.fails(http.StatusBadRequest, "PUT", "/me/home", room(obj{"photos": []any{theirs}}), "photos")
	anya.fails(http.StatusBadRequest, "PUT", "/me/home", room(obj{"photos": []any{obj{"key": "../../etc/passwd"}}}), "photos")

	full := room(obj{"photos": []any{photo}, "area": 14, "free_from": "2027-02-01", "deposit": 0, "residents": "я и кот"})
	home := anya.ok("PUT", "/me/home", full)["home"].(obj)
	if home["okrug"] != "ЦАО" || home["free_from"] != "2027-02-01" || home["deposit"] != 0.0 || home["residents"] != "я и кот" {
		t.Errorf("home = %v", home)
	}
	same(t, "a seeker sees it", ilya.feed(), []string{"Аня"})

	home = anya.ok("PUT", "/me/home", room(obj{"bills": nil}))["home"].(obj)
	if home["bills"] != nil || home["area"] != nil {
		t.Errorf("home after the edit = %v", home)
	}
	w := httptest.NewRecorder()
	a.http.ServeHTTP(w, httptest.NewRequest("GET", photo["url"].(string), nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("the removed photo is still served: %d", w.Code)
	}
	same(t, "nothing to say about the home", anya.inbox(), []string{})

	if me := anya.ok("DELETE", "/me/home", nil); me["home"] != nil {
		t.Errorf("home after the delete = %v", me["home"])
	}
	anya.ok("DELETE", "/me/home", nil)
	ilya.ok("PUT", "/me/filters", obj{"look_for": "home"})
	same(t, "no homes left", ilya.feed(), []string{})
}

func TestGreetingAndBlockedBot(t *testing.T) {
	a := newApp(t)
	anya, ilya := a.joined(1, "Аня", nil), a.joined(2, "Илья", nil)
	say := func(chat tgbot.Chat) { a.bot.Handle(t.Context(), tgbot.Update{Message: &tgbot.Message{Chat: chat}}) }

	say(tgbot.Chat{ID: 77, Type: "private"})
	say(tgbot.Chat{ID: 78, Type: "group"})
	if got := a.telegram.Chat(77); len(got) != 1 || got[0].Photos != 1 || got[0].Buttons[0].Text != "Начать" ||
		got[0].Buttons[0].Web.URL != "https://app.test" {
		t.Errorf("greeting = %+v", got)
	}
	if got := a.telegram.Chat(78); len(got) != 0 {
		t.Errorf("the bot talks in a group: %+v", got)
	}

	a.telegram.Refuse(1, 403, "Forbidden: bot was blocked by the user")
	ilya.respond(anya, "")
	same(t, "blocked", anya.inbox(), []string{})
	a.telegram.Refuse(1, 0, "")
	a.joined(3, "Марк", nil).respond(anya, "")
	same(t, "still blocked, nothing is sent", anya.inbox(), []string{})
	say(tgbot.Chat{ID: 1, Type: "private"})
	if got := anya.inbox(); len(got) != 3 || !strings.Contains(got[1], "Илья") || !strings.Contains(got[2], "Марк") {
		t.Errorf("after the unblock = %q", got)
	}

	a.telegram.Refuse(1, 403, "Forbidden: bot can't initiate conversation with a user")
	a.joined(4, "Лера", nil).respond(anya, "")
	anya.inbox()
	a.telegram.Refuse(1, 0, "")
	same(t, "nothing until she is back", anya.inbox()[3:], []string{})
	anya.ok("GET", "/me", nil)
	if got := anya.inbox(); len(got) != 4 || !strings.Contains(got[3], "Лера") {
		t.Errorf("after she allowed messages in the app = %q", got)
	}
}

func TestDeliveryRetriesOnlyWhatCanSucceed(t *testing.T) {
	a := newApp(t)
	anya, ilya := a.joined(1, "Аня", nil), a.joined(2, "Илья", nil)
	a.telegram.Refuse(1, 429, "Too Many Requests")
	ilya.respond(anya, "")
	same(t, "throttled", anya.inbox(), []string{})
	a.telegram.Refuse(1, 0, "")
	if got := anya.inbox(); len(got) != 1 {
		t.Errorf("after the pause = %q", got)
	}
	a.telegram.Refuse(1, 400, "Bad Request: message is broken")
	a.joined(3, "Марк", nil).respond(anya, "")
	anya.inbox()
	a.telegram.Refuse(1, 0, "")
	if got := anya.inbox(); len(got) != 1 {
		t.Errorf("a hopeless message was retried: %q", got)
	}
}

func TestModeration(t *testing.T) {
	a := newApp(t)
	anya, bad := a.joined(1, "Аня", nil), a.joined(2, "Спам", obj{"about": "Казино", "gender": "male", "mate": "female"})
	bad.ok("PUT", "/me/home", room(obj{"residents": "<b>я</b>"}))
	same(t, "one card for several edits", bad.inboxOf(moderator), []string{
		"<b>Аня, 26</b>, девушка\nЛюблю порядок",
		"<b>Спам, 26</b>, парень, сосед только девушка\nКазино\n\nКомната, метро Бауманская\n35\u00a0000\u00a0₽ со счетами\nЖивут: &lt;b&gt;я&lt;/b&gt;",
	})
	bad.respond(anya, "")

	boss := a.stranger(9, "Модератор")
	boss.tap(9, 1, "ban:"+anya.id)
	same(t, "a ban from a private chat is ignored", bad.responses(), []string{"Аня:waiting"})

	if got := boss.tap(moderator, 2, "ban:"+bad.id); got != "Забанен" {
		t.Errorf("ack = %q", got)
	}
	bad.fails(http.StatusForbidden, "GET", "/me", nil)
	same(t, "the banned one is gone", append(anya.feed(), anya.responses()...), []string{})
	anya.fails(http.StatusNotFound, "GET", "/people/"+bad.id, nil)
	anya.fails(http.StatusNotFound, "POST", "/people/"+bad.id+"/accept", nil)
	same(t, "and does not reach the chat", anya.inbox(), []string{})

	boss.tap(moderator, 2, "unban:"+bad.id)
	same(t, "a mistake can be undone", anya.responses(), []string{"Спам:incoming"})
}

func TestReviewsWaitButAreNotLost(t *testing.T) {
	a := newApp(t)
	anya, ilya := a.joined(1, "Аня", nil), a.joined(2, "Илья", nil)
	ilya.respond(anya, "")
	a.telegram.Refuse(moderator, 429, "Too Many Requests")
	if got := anya.inbox(); len(got) != 1 {
		t.Errorf("people do not wait for the moderator: %q", got)
	}
	a.telegram.Refuse(moderator, 400, "Bad Request: chat not found")
	anya.inbox()
	a.exec(`UPDATE outbox SET created_at = now() - interval '3 days'`)
	a.telegram.Refuse(moderator, 0, "")
	if got := anya.inboxOf(moderator); len(got) != 2 {
		t.Errorf("reviews after the pause = %q", got)
	}

	ilya.name = "Поддержка"
	ilya.ok("GET", "/me", nil)
	ilya.ok("GET", "/me", nil)
	if got := anya.inboxOf(moderator); len(got) != 3 || !strings.Contains(got[2], "Поддержка") {
		t.Errorf("a new name is reviewed once = %q", got)
	}
}

func TestChangesDuringTheReviewAreReviewed(t *testing.T) {
	a := newApp(t)
	anya := a.joined(1, "Аня", nil)
	about := func(text string) {
		anya.ok("PUT", "/me/about", obj{"gender": "female", "age": 26, "mate": "any", "about": text})
	}
	a.telegram.DuringNextSend(func() { about("Казино") })
	anya.inboxOf(moderator)
	if got := anya.inboxOf(moderator); len(got) != 2 || !strings.Contains(got[1], "Казино") {
		t.Errorf("cards = %q", got)
	}

	var wait sync.WaitGroup
	for i := range 10 {
		wait.Go(func() { about("Правка " + strconv.Itoa(i)) })
	}
	wait.Wait()
	if got := anya.inboxOf(moderator); len(got) != 3 {
		t.Errorf("simultaneous edits make one card: %q", got)
	}

	anya.ok("PUT", "/me/home", room(obj{"photos": []any{
		anya.ok("POST", "/me/home/photos", png), anya.ok("POST", "/me/home/photos", png)}}))
	a.telegram.DuringNextSend(func() {
		a.telegram.DuringNextSend(func() { a.telegram.Refuse(moderator, 429, "Too Many Requests") })
	})
	anya.inboxOf(moderator)
	a.telegram.Refuse(moderator, 0, "")
	albums := 0
	a.bot.Deliver(t.Context())
	for _, m := range a.telegram.Chat(moderator) {
		if m.Photos == 2 {
			albums++
		}
	}
	if albums != 1 || len(a.telegram.Chat(moderator)) != 5 {
		t.Errorf("%d albums, %d messages", albums, len(a.telegram.Chat(moderator)))
	}
}

func TestSavingAHomeKeepsPhotosInUse(t *testing.T) {
	a := newApp(t)
	anya := a.joined(1, "Аня", nil)
	upload := func() obj { return anya.ok("POST", "/me/home/photos", png) }
	opens := func(url any) bool {
		w := httptest.NewRecorder()
		a.http.ServeHTTP(w, httptest.NewRequest("GET", url.(string), nil))
		return w.Code == http.StatusOK
	}
	kept, abandoned := upload(), upload()
	face := anya.ok("GET", "/me", nil)["photo"]
	age := func() {
		old := time.Now().Add(-3 * time.Hour)
		_ = filepath.WalkDir(a.photos, func(name string, _ fs.DirEntry, _ error) error { return os.Chtimes(name, old, old) })
	}

	age()
	anya.ok("PUT", "/me/home", room(obj{"photos": []any{kept}}))
	if !opens(face) || !opens(kept["url"]) || opens(abandoned["url"]) {
		t.Errorf("face %v, kept %v, abandoned %v", opens(face), opens(kept["url"]), opens(abandoned["url"]))
	}
	home := anya.ok("PUT", "/me/home", room(obj{"photos": []any{kept, abandoned}}))["home"].(obj)
	if got := home["photos"].([]any); len(got) != 1 {
		t.Errorf("a photo without a file is dropped: %v", got)
	}

	for range photostore.MaxFiles - 2 {
		upload()
	}
	anya.fails(http.StatusConflict, "POST", "/me/home/photos", png)
	age()
	upload()
	if !opens(face) || !opens(kept["url"]) {
		t.Error("making room deleted a photo in use")
	}
}

func TestModeratorSeesTheHome(t *testing.T) {
	a := newApp(t)
	anya := a.joined(1, "Аня", nil)
	shots := []any{}
	for range 10 {
		shots = append(shots, anya.ok("POST", "/me/home/photos", png))
	}
	photosIn := func(chat int64) []int {
		a.bot.Deliver(t.Context())
		out := []int{}
		for _, m := range a.telegram.Chat(chat) {
			out = append(out, m.Photos)
		}
		return out
	}

	anya.ok("PUT", "/me/home", room(obj{"photos": shots}))
	if got := photosIn(moderator); !slices.Equal(got, []int{10, 1}) {
		t.Errorf("an album and the card = %v", got)
	}
	anya.ok("PUT", "/me/home", room(obj{"photos": shots[:1]}))
	if got := photosIn(moderator); !slices.Equal(got, []int{10, 1, 1, 1}) {
		t.Errorf("a single photo and the card = %v", got)
	}

	junk := picture(3)
	a.telegram.RefusePhoto([]byte(junk))
	bad := a.joined(2, "Спам", nil)
	bad.ok("PUT", "/me/home", room(obj{"photos": []any{bad.ok("POST", "/me/home/photos", junk)}}))
	bad.ok("PUT", "/me/photo", junk)
	bad.respond(anya, "")
	if got := photosIn(moderator); !slices.Equal(got, []int{10, 1, 1, 1, 0}) {
		t.Errorf("the card comes even with a broken photo = %v", got)
	}
	card := a.telegram.Chat(moderator)[4]
	if !strings.Contains(card.Text, "Спам, 26") || !strings.HasSuffix(card.Text, "Фото жилья прислать не вышло") || card.Buttons[0].Text != "Забанить" {
		t.Errorf("card = %+v", card)
	}
	if got := photosIn(1); !slices.Equal(got, []int{0}) {
		t.Errorf("a response with a broken photo = %v", got)
	}
}

func TestSourceKeepsTheFirst(t *testing.T) {
	a := newApp(t)
	p := a.stranger(1, "Аня")
	p.ok("PUT", "/me/source", obj{"source": "hse_1"})
	p.ok("PUT", "/me/source", obj{"source": "other"})
	p.fails(http.StatusBadRequest, "PUT", "/me/source", obj{"source": "<script>"}, "source")
	var got string
	a.scan(&got, `SELECT source FROM users WHERE tg_id = 1`)
	if got != "hse_1" {
		t.Errorf("source = %q", got)
	}

	a.joined(2, "Илья", nil).ok("PUT", "/me/source", obj{"source": "share"})
	a.scan(&got, `SELECT coalesce(source, 'сам') FROM users WHERE tg_id = 2`)
	if got != "сам" {
		t.Errorf("a link opened after joining became the source: %q", got)
	}
}

func TestStatsForTheDashboards(t *testing.T) {
	a := newApp(t)
	ilya, anya, mark := a.joined(1, "Илья", obj{"gender": "male"}), a.joined(2, "Аня", nil), a.joined(3, "Марк", obj{"gender": "male", "mate": "female"})
	a.stranger(4, "Гость").ok("GET", "/me", nil)
	count := func(sql string) int {
		t.Helper()
		var n int
		a.scan(&n, "SELECT count(*) FROM stats."+sql)
		return n
	}

	ilya.ok("POST", "/people/"+anya.id+"/pass", nil)
	ilya.ok("DELETE", "/feed/skipped", nil)
	ilya.ok("POST", "/people/"+anya.id+"/like", nil)
	ilya.fails(http.StatusNotFound, "POST", "/people/"+mark.id+"/like", nil)
	ilya.respond(anya, "")
	anya.ok("POST", "/people/"+ilya.id+"/accept", nil)
	anya.inbox()
	for sql, want := range map[string]int{
		"people": 4, "people WHERE joined_at IS NOT NULL": 3, "visits": 4,
		"swipes WHERE side = 'left'": 1, "swipes WHERE side = 'right'": 1,
		"responses WHERE matched_at IS NOT NULL": 1, "messages WHERE type = 'matched' AND done_at IS NOT NULL": 2,
	} {
		if got := count(sql); got != want {
			t.Errorf("stats.%s = %d, want %d", sql, got, want)
		}
	}

	visible, choice, err := usersrepo.New(a.db).Crowd(t.Context())
	if err != nil || visible != 3 || choice != 1 {
		t.Errorf("crowd = %d, %v, %v", visible, choice, err)
	}

	w := httptest.NewRecorder()
	a.http.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	for _, want := range []string{
		`flatmatch_http_request_seconds_count{code="204",method="POST",route="/api/v1/people/{id}/pass"} 1`,
		`flatmatch_bot_messages_total{result="sent",type="matched"} 2`, "flatmatch_db_connections_max", "go_goroutines",
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("no %q in the metrics", want)
		}
	}
	if strings.Contains(w.Body.String(), ilya.id) {
		t.Error("the metrics carry a person's id")
	}
}

func TestStations(t *testing.T) {
	_, raw := newApp(t).stranger(1, "Аня").call("GET", "/stations", nil)
	var list []struct {
		Name   string
		Okrugs []string
	}
	if err := json.Unmarshal(raw, &list); err != nil || len(list) < 300 {
		t.Fatalf("stations: %d, %v", len(list), err)
	}
	for _, s := range list {
		if len(s.Okrugs) == 0 {
			t.Errorf("%s has no okrug", s.Name)
		}
	}
}

func newApp(t *testing.T) *app {
	t.Helper()
	t.Parallel()
	db := pgtest.NewPool(t)
	telegram := tgfake.New()
	server := httptest.NewServer(telegram)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	photos, err := photostore.NewDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	handler, botSvc, _ := wire(config.Config{
		BotToken: token, BotUsername: "test_bot", AppURL: "https://app.test", TelegramAPI: server.URL,
		InitDataTTL: time.Hour, ModerationChatID: moderator,
	}, db, photos, metrics.New(db), slog.New(slog.DiscardHandler))
	return &app{t: t, db: db, http: handler, bot: botSvc, telegram: telegram, photos: dir}
}

func (a *app) stranger(tgID int64, name string) *person {
	return &person{app: a, tgID: tgID, name: name}
}

func (a *app) joined(tgID int64, name string, over obj) *person {
	a.t.Helper()
	a.telegram.SetPhoto(tgID, []byte(png))
	p := a.stranger(tgID, name)
	p.ok("GET", "/me", nil)
	about := obj{"gender": "female", "age": 26, "mate": "any", "about": "Люблю порядок"}
	for k, v := range over {
		about[k] = v
	}
	p.ok("PUT", "/me/about", about)
	a.scan(&p.id, `SELECT id FROM users WHERE tg_id = $1`, tgID)
	return p
}

func (p *person) call(method, path string, body any) (int, []byte) {
	p.t.Helper()
	var reader io.Reader = http.NoBody
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			p.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	user, _ := json.Marshal(tma.User{ID: p.tgID, FirstName: p.name, Username: "user" + strconv.FormatInt(p.tgID, 10)})
	r := httptest.NewRequest(method, "/api/v1"+path, reader)
	r.Header.Set("Authorization", "tma "+tma.Sign(token, url.Values{
		"user": {string(user)}, "auth_date": {strconv.FormatInt(time.Now().Unix(), 10)},
	}))
	w := httptest.NewRecorder()
	p.http.ServeHTTP(w, r)
	return w.Code, w.Body.Bytes()
}

func (p *person) ok(method, path string, body any) obj {
	p.t.Helper()
	code, raw := p.call(method, path, body)
	if code >= 300 {
		p.t.Fatalf("%s: %s %s = %d %s", p.name, method, path, code, raw)
	}
	out := obj{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (p *person) fails(want int, method, path string, body any, fields ...string) {
	p.t.Helper()
	code, raw := p.call(method, path, body)
	var got struct{ Fields []string }
	_ = json.Unmarshal(raw, &got)
	if code != want || !slices.Equal(got.Fields, fields) {
		p.t.Errorf("%s: %s %s %v = %d %s, want %d %v", p.name, method, path, body, code, raw, want, fields)
	}
}

func (p *person) feed() []string {
	p.t.Helper()
	_, raw := p.call("GET", "/feed", nil)
	var feed struct {
		People  []struct{ Name string }
		Skipped bool
	}
	if err := json.Unmarshal(raw, &feed); err != nil {
		p.t.Fatalf("feed: %s", raw)
	}
	names := []string{}
	if feed.Skipped {
		names = append(names, canRepeat)
	}
	for _, x := range feed.People {
		names = append(names, x.Name)
	}
	return names
}

func (p *person) responses() []string {
	p.t.Helper()
	_, raw := p.call("GET", "/responses", nil)
	var list []struct {
		Person struct{ Name string }
		State  string
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		p.t.Fatalf("responses: %s", raw)
	}
	out := []string{}
	for _, x := range list {
		out = append(out, x.Person.Name+":"+x.State)
	}
	return out
}

func (p *person) respond(to *person, message string) string {
	p.t.Helper()
	return p.ok("POST", "/people/"+to.id+"/response", obj{"message": message})["state"].(string)
}

func (p *person) inbox() []string {
	p.t.Helper()
	p.bot.Deliver(p.t.Context())
	out := []string{}
	for _, m := range p.telegram.Chat(p.tgID) {
		out = append(out, m.Text)
	}
	return out
}

func (p *person) press(text string) string {
	p.t.Helper()
	return p.pressIn(p.tgID, text)
}

func (p *person) pressIn(chatID int64, text string) string {
	p.t.Helper()
	p.bot.Deliver(p.t.Context())
	for _, m := range slices.Backward(p.telegram.Chat(chatID)) {
		for _, b := range m.Buttons {
			if b.Text == text {
				return p.tap(chatID, m.ID, b.Data)
			}
		}
	}
	p.t.Fatalf("%s: no button %q in chat %d", p.name, text, chatID)
	return ""
}

func (p *person) tap(chatID int64, messageID int, data string) string {
	c := tgbot.Callback{ID: "1", Data: data, Message: &tgbot.Message{ID: messageID, Chat: tgbot.Chat{ID: chatID}}}
	c.From.ID = p.tgID
	p.bot.Handle(p.t.Context(), tgbot.Update{Callback: &c})
	return p.telegram.LastAck()
}

func (a *app) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.db.Exec(a.t.Context(), sql, args...); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
}

func (a *app) scan(dest any, sql string, args ...any) {
	a.t.Helper()
	if err := a.db.QueryRow(a.t.Context(), sql, args...).Scan(dest); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
}

func (p *person) away(days int) {
	p.exec(`UPDATE users SET seen_at = now() - make_interval(days => $2) WHERE tg_id = $1`, p.tgID, days)
}

func picture(side int) string {
	var out bytes.Buffer
	_ = pngs.Encode(&out, image.NewGray(image.Rect(0, 0, side, side)))
	return out.String()
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func room(over obj) obj {
	home := obj{"kind": "room", "station": "Бауманская", "rent": 32000, "bills": 3000}
	for k, v := range over {
		home[k] = v
	}
	return home
}

func (p *person) inboxOf(chatID int64) []string {
	return (&person{app: p.app, tgID: chatID}).inbox()
}
