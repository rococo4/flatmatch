package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"flatmatch/api/internal/config"
	"flatmatch/api/internal/photostore"
	"flatmatch/api/internal/postgres/pgtest"
	"flatmatch/api/internal/service/bot"
	"flatmatch/api/internal/tgbot"
	"flatmatch/api/internal/tgbot/tgfake"
	"flatmatch/api/internal/tma"
)

const (
	token     = "7000000000:test"
	moderator = int64(-500)
	png       = "\x89PNG\r\n\x1a\n0000"
)

// app — весь сервис на пустой базе, вместо Telegram — заглушка.
type app struct {
	t        *testing.T
	db       *pgxpool.Pool
	http     http.Handler
	bot      *bot.Service
	telegram *tgfake.Server
}

func newApp(t *testing.T) *app {
	t.Helper()
	t.Parallel()
	db := pgtest.NewPool(t)
	telegram := tgfake.New()
	server := httptest.NewServer(telegram)
	t.Cleanup(server.Close)
	photos, err := photostore.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler, botSvc, _ := wire(config.Config{
		BotToken: token, AppURL: "https://app.test", TelegramAPI: server.URL,
		InitDataTTL: time.Hour, ModerationChatID: moderator,
	}, db, photos, slog.New(slog.DiscardHandler))
	return &app{t: t, db: db, http: handler, bot: botSvc, telegram: telegram}
}

type obj = map[string]any

// person — человек с телефоном: ходит в приложение и жмёт кнопки бота.
type person struct {
	*app
	tgID int64
	name string
	id   string
}

func (a *app) stranger(tgID int64, name string) *person {
	return &person{app: a, tgID: tgID, name: name}
}

// joined — человек, который уже заполнил «О тебе». Поля можно переопределить.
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

// fails проверяет код ответа и, если есть, список полей.
func (p *person) fails(want int, method, path string, body any, fields ...string) {
	p.t.Helper()
	code, raw := p.call(method, path, body)
	var got struct{ Fields []string }
	_ = json.Unmarshal(raw, &got)
	if code != want || !slices.Equal(got.Fields, fields) {
		p.t.Errorf("%s: %s %s %v = %d %s, want %d %v", p.name, method, path, body, code, raw, want, fields)
	}
}

// canRepeat стоит в ленте вместо людей, когда она кончилась, но есть кого
// показать ещё раз.
const canRepeat = "<показать ещё раз>"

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

// responses — «Аня:match» и так далее.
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

// inbox разносит очередь и возвращает тексты бота этому человеку.
func (p *person) inbox() []string {
	p.t.Helper()
	p.bot.Deliver(p.t.Context())
	out := []string{}
	for _, m := range p.telegram.Chat(p.tgID) {
		out = append(out, m.Text)
	}
	return out
}

// press жмёт кнопку с таким текстом под последним сообщением, где она есть.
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

// away отматывает последний заход человека назад.
func (p *person) away(days int) {
	p.exec(`UPDATE users SET seen_at = now() - make_interval(days => $2) WHERE tg_id = $1`, p.tgID, days)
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
	p.fails(http.StatusRequestEntityTooLarge, "PUT", "/me/photo", png+strings.Repeat("0", 10<<20))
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
	a.joined(3, "Лера", obj{"mate": "female"}) // Илью не увидит, и он её тоже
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
	anya.away(9)
	same(t, "quiet for 9 days", ilya.feed(), []string{"Аня"})
	anya.away(10)
	same(t, "quiet for 10 days", ilya.feed(), []string{})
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
	ilya.ok("PUT", "/me/search", obj{"look_for": "home"})
	same(t, "the skipped do not fit the filters", ilya.feed(), []string{})

	ilya.ok("PUT", "/me/search", obj{"look_for": "all"})
	mark.respond(ilya, "")
	ilya.ok("DELETE", "/people/"+mark.id+"/response", nil)
	ilya.ok("DELETE", "/feed/skipped", nil)
	same(t, "a refusal is not a skip", ilya.feed(), []string{"Аня"})
}

func TestFilters(t *testing.T) {
	a := newApp(t)
	ilya := a.joined(1, "Илья", nil)
	a.joined(2, "Аня", nil).ok("PUT", "/me/home", room(nil))                                                      // ЦАО, 35 000
	a.joined(3, "Олег", nil).ok("PUT", "/me/home", room(obj{"station": "Киевская", "rent": 50000, "bills": nil})) // ЗАО и ЦАО, 50 000
	a.joined(4, "Лера", nil).ok("PUT", "/me/search", obj{"look_for": "all", "okrugs": []string{"ВАО"}, "price_max": 30000})
	a.joined(5, "Дима", nil) // ничего не указал

	for name, c := range map[string]struct {
		search obj
		want   []string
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
		ilya.ok("PUT", "/me/search", c.search)
		same(t, name, ilya.feed(), c.want)
	}

	ilya.fails(http.StatusBadRequest, "PUT", "/me/search", obj{"look_for": "cats", "okrugs": []string{"Бронкс"}}, "look_for", "okrugs")
	ilya.fails(http.StatusBadRequest, "PUT", "/me/search", obj{"look_for": "all", "price_min": 5, "price_max": 4}, "price_max")
	ilya.fails(http.StatusBadRequest, "PUT", "/me/search", obj{"look_for": "all", "price_min": -1}, "price_min")
}

func TestFeedStartsWithThoseWhoNeedYou(t *testing.T) {
	a := newApp(t)
	anya := a.joined(1, "Аня", nil)
	anya.ok("PUT", "/me/home", room(nil)) // ЦАО, 35 000
	search := func(tgID int64, name string, okrug string, max int) {
		a.joined(tgID, name, nil).ok("PUT", "/me/search", obj{"look_for": "all", "okrugs": []string{okrug}, "price_max": max})
	}
	search(2, "Подходит", "ЦАО", 40000)
	search(3, "Дорого", "ЦАО", 20000)
	search(4, "Далеко", "ТАО", 40000)
	a.joined(5, "Сосед с жильём", nil).ok("PUT", "/me/home", room(nil))
	same(t, "the feed of a host", anya.feed(), []string{"Подходит", "Далеко", "Дорого", "Сосед с жильём"})
}

func TestResponseBecomesAMatch(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", obj{"gender": "male"}), a.joined(2, "Аня", obj{"about": "Кот <b>& я</b>"})
	ilya.ok("PUT", "/me/life", obj{"smoking": "no", "guests": "quiet"})
	ilya.fails(http.StatusBadRequest, "PUT", "/me/life", obj{"smoking": "sometimes"}, "smoking")

	ilya.fails(http.StatusBadRequest, "POST", "/people/"+anya.id+"/response",
		obj{"message": strings.Repeat("я", 501)}, "message")
	if got := ilya.respond(anya, " Могу <сегодня> "); got != "waiting" {
		t.Errorf("state = %s", got)
	}
	ilya.respond(anya, "ещё раз") // второе нажатие ничего не меняет

	same(t, "Ilya's feed", ilya.feed(), []string{})
	same(t, "Anya's feed", anya.feed(), []string{})
	same(t, "Ilya's list", ilya.responses(), []string{"Аня:waiting"})
	same(t, "Anya's list", anya.responses(), []string{"Илья:incoming"})
	same(t, "Ilya's chat", ilya.inbox(), []string{"Отклик у Ани. Напишу, когда ответит."})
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
	if got := ilya.inbox(); len(got) != 2 ||
		got[1] != `<b>У вас с <a href="tg://user?id=2">Аней</a> мэтч!</b> Можно писать друг другу.` {
		t.Errorf("Ilya's chat = %q", got)
	}
	if got := anya.inbox(); len(got) != 2 || !strings.Contains(got[1], "Ильёй") {
		t.Errorf("Anya's chat = %q", got)
	}
	open := a.telegram.Chat(1)[1].Buttons[0]
	if want := "https://app.test?startapp=p_" + anya.id; open.Text != "Открыть" || open.Web.URL != want {
		t.Errorf("button = %+v, want %s", open, want)
	}
}

func TestFirstResponseIsConfirmedOnlyOnce(t *testing.T) {
	a := newApp(t)
	ilya := a.joined(1, "Илья", nil)
	for i := range int64(3) {
		ilya.respond(a.joined(10+i, "Аня", nil), "")
	}
	same(t, "Ilya's chat", ilya.inbox(), []string{"Отклик у Ани. Напишу, когда ответит."})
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
	if msg := a.telegram.Chat(1)[0]; len(msg.Buttons) != 0 || !msg.HasPhoto {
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

	a.exec(`UPDATE passes SET created_at = now() - interval '8 days'`)
	same(t, "a week later", ilya.feed(), []string{"Аня"})
	ilya.respond(anya, "Передумал")
	ilya.ok("DELETE", "/people/"+anya.id+"/response", nil) // раньше, чем бот успел написать
	if got := anya.inbox(); len(got) != 1 {
		t.Errorf("the withdrawn response still reached the chat: %q", got)
	}
}

func TestDeleteAMatch(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)
	ilya.respond(anya, "")
	anya.respond(ilya, "")
	ilya.ok("DELETE", "/people/"+anya.id+"/response", nil)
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

	home = anya.ok("PUT", "/me/home", room(obj{"bills": nil}))["home"].(obj) // фото убрали, счета не знаем
	if home["bills"] != nil || home["area"] != nil {
		t.Errorf("home after the edit = %v", home)
	}
	w := httptest.NewRecorder()
	a.http.ServeHTTP(w, httptest.NewRequest("GET", photo["url"].(string), nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("the removed photo is still served: %d", w.Code)
	}
	same(t, "only the first save is announced", anya.inbox(), []string{"Комната в профиле. Отклики буду присылать сюда."})

	if me := anya.ok("DELETE", "/me/home", nil); me["home"] != nil {
		t.Errorf("home after the delete = %v", me["home"])
	}
	anya.ok("DELETE", "/me/home", nil)
	ilya.ok("PUT", "/me/search", obj{"look_for": "home"})
	same(t, "no homes left", ilya.feed(), []string{})
}

func TestStillSearching(t *testing.T) {
	a := newApp(t)
	ilya, anya := a.joined(1, "Илья", nil), a.joined(2, "Аня", nil)
	const question = "Ещё ищешь? Без ответа спрячу твою карточку."

	a.exec(`UPDATE users SET joined_at = now() - interval '30 days'`) // чтобы не предлагать новых
	ilya.away(6)
	a.bot.Scan(t.Context())
	same(t, "too early", ilya.inbox(), []string{})
	ilya.away(8)
	a.bot.Scan(t.Context())
	a.bot.Scan(t.Context())
	same(t, "asked once", ilya.inbox(), []string{question})

	ilya.away(11)
	same(t, "hidden after silence", anya.feed(), []string{})
	if got := ilya.press("Да, ищу"); got != "Ищем дальше" {
		t.Errorf("ack = %q", got)
	}
	same(t, "the answer brings the card back", anya.feed(), []string{"Илья"})

	a.exec(`UPDATE outbox SET created_at = now() - interval '20 days'`)
	ilya.away(8)
	a.bot.Scan(t.Context())
	same(t, "asked again next time", ilya.inbox(), []string{question, question})
	ilya.press("Нашёл")
	same(t, "found", anya.feed(), []string{})
	if ilya.ok("GET", "/me", nil)["shown"] != false {
		t.Error("the switch in the profile must be off")
	}
	ilya.away(8)
	a.exec(`UPDATE outbox SET created_at = now() - interval '20 days'`)
	a.bot.Scan(t.Context())
	if got := len(ilya.inbox()); got != 2 {
		t.Errorf("a hidden one was asked again: %d", got)
	}
}

func TestOfferANewPersonOnceADay(t *testing.T) {
	a := newApp(t)
	ilya := a.joined(1, "Илья", nil)
	ilya.ok("PUT", "/me/search", obj{"look_for": "home"})
	a.joined(2, "Старожил", nil).ok("PUT", "/me/home", room(nil))
	a.exec(`UPDATE users SET joined_at = now() - interval '5 days'`)
	a.exec(`UPDATE homes SET created_at = now() - interval '5 days'`)

	a.joined(3, "Марк", nil).ok("PUT", "/me/home", room(obj{"station": "Курская", "rent": 1200000 / 40}))
	a.bot.Scan(t.Context())
	same(t, "here today, sees everything anyway", ilya.inbox(), []string{})

	ilya.away(2)
	a.joined(4, "Лера", nil) // без жилья — под фильтр не подходит
	a.bot.Scan(t.Context())
	a.bot.Scan(t.Context())
	want := "<b>Марк, 26</b>\nКомната, метро Курская\n33\u00a0000\u00a0₽ со счетами"
	same(t, "one newcomer", ilya.inbox(), []string{want})

	a.exec(`UPDATE outbox SET created_at = now() - interval '2 days'`)
	a.joined(5, "Олег", nil).ok("PUT", "/me/home", room(obj{"bills": nil}))
	a.bot.Scan(t.Context())
	if got := ilya.inbox(); len(got) != 2 || !strings.Contains(got[1], "Олег") || !strings.Contains(got[1], "без счетов") {
		t.Errorf("the next day = %q", got)
	}
}

func TestGreetingAndBlockedBot(t *testing.T) {
	a := newApp(t)
	anya, ilya := a.joined(1, "Аня", nil), a.joined(2, "Илья", nil)
	say := func(chat tgbot.Chat) { a.bot.Handle(t.Context(), tgbot.Update{Message: &tgbot.Message{Chat: chat}}) }

	say(tgbot.Chat{ID: 77, Type: "private"})
	say(tgbot.Chat{ID: 78, Type: "group"})
	if got := a.telegram.Chat(77); len(got) != 1 || !got[0].HasPhoto || got[0].Buttons[0].Text != "Начать" ||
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
	if got := anya.inbox(); len(got) != 2 || !strings.Contains(got[1], "Марк") {
		t.Errorf("after the unblock = %q", got)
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
	anya, bad := a.joined(1, "Аня", nil), a.joined(2, "Спам", obj{"about": "Казино"})
	bad.ok("PUT", "/me/home", room(nil))
	same(t, "one card for several edits", bad.inboxOf(moderator), []string{
		"<b>Аня, 26</b>\nЛюблю порядок",
		"<b>Спам, 26</b>\nКазино\n\nКомната, метро Бауманская\n35\u00a0000\u00a0₽ со счетами",
	})
	bad.respond(anya, "")

	boss := a.stranger(9, "Модератор")
	boss.tap(9, 1, "ban:"+anya.id) // не в том чате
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

func (p *person) inboxOf(chatID int64) []string {
	return (&person{app: p.app, tgID: chatID}).inbox()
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
