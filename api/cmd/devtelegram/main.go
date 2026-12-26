// devtelegram притворяется Telegram на своей машине: бот пишет сюда, а не
// людям. На странице видны все чаты, кнопки под сообщениями работают.
//
//	go run ./cmd/devtelegram
//	TELEGRAM_API_URL=http://localhost:8099 go run ./cmd/api
package main

import (
	"flag"
	"html/template"
	"log"
	"net/http"
	"strconv"

	"flatmatch/api/internal/tgbot"
	"flatmatch/api/internal/tgbot/tgfake"
)

var page = template.Must(template.New("page").Funcs(template.FuncMap{
	"html": func(s string) template.HTML { return template.HTML(s) }, //nolint:gosec // разметку собрал наш же бот
}).Parse(`<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="3"><title>Чаты бота</title>
<style>body{font:15px/1.4 system-ui;margin:24px;background:#eee;display:flex;gap:16px;flex-wrap:wrap;align-items:flex-start}
section{width:320px}.m{background:#fff;border-radius:12px;padding:8px 12px;margin:8px 0}.m p{margin:0;white-space:pre-line}
form{display:inline}button{margin:6px 6px 0 0}</style>
<section><form method="post" action="/start"><input name="chat" placeholder="id в Telegram" required><button>/start</button></form></section>
{{range .}}<section><b>Чат {{.ID}}</b>{{range .Messages}}<div class="m"><p>{{if .HasPhoto}}🖼 {{end}}{{html .Text}}</p>{{$m := .}}{{range .Buttons}}{{if .Web}}<a href="{{.Web.URL}}">{{.Text}}</a> {{else}}<form method="post" action="/press">
<input type="hidden" name="chat" value="{{$m.ChatID}}"><input type="hidden" name="message" value="{{$m.ID}}">
<input type="hidden" name="data" value="{{.Data}}"><button>{{.Text}}</button></form>{{end}}{{end}}</div>{{end}}</section>{{end}}`))

type chat struct {
	ID       int64
	Messages []tgfake.Sent
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8099", "where to listen")
	flag.Parse()

	telegram := tgfake.New()
	mux := http.NewServeMux()
	mux.Handle("/", telegram)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		var chats []chat
		for _, id := range telegram.Chats() {
			chats = append(chats, chat{ID: id, Messages: telegram.Chat(id)})
		}
		if err := page.Execute(w, chats); err != nil {
			log.Print(err)
		}
	})
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, r *http.Request) {
		id := number(r, "chat")
		telegram.Push(tgbot.Update{Message: &tgbot.Message{Chat: tgbot.Chat{ID: id, Type: "private"}}})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /press", func(w http.ResponseWriter, r *http.Request) {
		id := number(r, "chat")
		c := tgbot.Callback{ID: "1", Data: r.FormValue("data"),
			Message: &tgbot.Message{ID: int(number(r, "message")), Chat: tgbot.Chat{ID: id}}}
		c.From.ID = id
		telegram.Push(tgbot.Update{Callback: &c})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	log.Printf("fake Telegram: http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux)) //nolint:gosec // только для своей машины
}

func number(r *http.Request, field string) int64 {
	n, _ := strconv.ParseInt(r.FormValue(field), 10, 64)
	return n
}
