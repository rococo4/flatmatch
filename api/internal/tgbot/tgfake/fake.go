// Package tgfake — Telegram для тестов и локального стенда: принимает те же
// запросы, ничего никуда не шлёт и помнит всё, что сказал бот.
package tgfake

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"flatmatch/api/internal/tgbot"
)

type Server struct {
	mu      sync.Mutex
	nextID  int
	sent    []Sent
	acks    []string
	photos  map[int64][]byte
	fail    map[int64]tgbot.APIError
	updates []tgbot.Update
}

// Sent — одно сообщение бота глазами получателя.
type Sent struct {
	ID       int            `json:"id"`
	ChatID   int64          `json:"chat_id"`
	Text     string         `json:"text"`
	HasPhoto bool           `json:"has_photo"`
	Buttons  []tgbot.Button `json:"buttons"`
}

func New() *Server { return &Server{photos: map[int64][]byte{}, fail: map[int64]tgbot.APIError{}} }

// SetPhoto задаёт фото профиля, без него бот решит, что фото скрыто.
func (f *Server) SetPhoto(userID int64, image []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.photos[userID] = image
}

// Refuse заставляет отправку в чат падать; нулевой код снимает отказ.
func (f *Server) Refuse(chatID int64, code int, description string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[chatID] = tgbot.APIError{Code: code, Description: description}
}

// Push кладёт обновление, которое бот заберёт следующим опросом.
func (f *Server) Push(u tgbot.Update) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	u.ID = int64(f.nextID)
	f.updates = append(f.updates, u)
}

// Chat возвращает сообщения чата по порядку.
func (f *Server) Chat(chatID int64) []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Sent
	for _, m := range f.sent {
		if m.ChatID == chatID {
			out = append(out, m)
		}
	}
	return out
}

// Chats — номера чатов, где бот что-то сказал.
func (f *Server) Chats() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []int64
	for _, m := range f.sent {
		if !slices.Contains(out, m.ChatID) {
			out = append(out, m.ChatID)
		}
	}
	slices.Sort(out)
	return out
}

// LastAck — всплывающий ответ на последнее нажатие кнопки.
func (f *Server) LastAck() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.acks) == 0 {
		return ""
	}
	return f.acks[len(f.acks)-1]
}

// idle — сколько пустой опрос висит в ответе, чтобы бот не крутился вхолостую.
const idle = 200 * time.Millisecond

func (f *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if path.Base(r.URL.Path) == "getUpdates" && !f.hasUpdates() {
		time.Sleep(idle)
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	if strings.HasPrefix(r.URL.Path, "/file/") {
		id, _ := strconv.ParseInt(path.Base(r.URL.Path), 10, 64)
		_, _ = w.Write(f.photos[id])
		return
	}
	result, err := f.reply(path.Base(r.URL.Path), r)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": err.Code, "description": err.Description})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func (f *Server) hasUpdates() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.updates) > 0
}

type fakeRequest struct {
	ChatID     int64          `json:"chat_id"`
	MessageID  int            `json:"message_id"`
	UserID     int64          `json:"user_id"`
	FileID     string         `json:"file_id"`
	Text       string         `json:"text"`
	CallbackID string         `json:"callback_query_id"`
	Markup     tgbot.Keyboard `json:"reply_markup"`
}

func (f *Server) reply(method string, r *http.Request) (any, *tgbot.APIError) {
	var req fakeRequest
	if method == "sendPhoto" {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			return nil, &tgbot.APIError{Code: http.StatusBadRequest, Description: err.Error()}
		}
		req.ChatID, _ = strconv.ParseInt(r.FormValue("chat_id"), 10, 64)
		req.Text = r.FormValue("caption")
		_ = json.Unmarshal([]byte(r.FormValue("reply_markup")), &req.Markup)
	} else if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		return nil, &tgbot.APIError{Code: http.StatusBadRequest, Description: err.Error()}
	}

	switch method {
	case "sendMessage", "sendPhoto":
		if refuse := f.fail[req.ChatID]; refuse.Code != 0 {
			return nil, &refuse
		}
		f.nextID++
		f.sent = append(f.sent, Sent{ID: f.nextID, ChatID: req.ChatID, Text: req.Text,
			HasPhoto: method == "sendPhoto", Buttons: firstRow(req.Markup)})
		return tgbot.Message{ID: f.nextID, Chat: tgbot.Chat{ID: req.ChatID}}, nil
	case "editMessageReplyMarkup":
		for i := range f.sent {
			if f.sent[i].ID == req.MessageID {
				f.sent[i].Buttons = firstRow(req.Markup)
			}
		}
	case "answerCallbackQuery":
		f.acks = append(f.acks, req.Text)
	case "getUserProfilePhotos":
		if f.photos[req.UserID] == nil {
			return map[string]any{"photos": [][]any{}}, nil
		}
		file := map[string]string{"file_id": fmt.Sprint(req.UserID)}
		return map[string]any{"photos": [][]any{{file}}}, nil
	case "getFile":
		return map[string]string{"file_path": req.FileID}, nil
	case "getUpdates":
		updates := f.updates
		f.updates = nil
		return append([]tgbot.Update{}, updates...), nil
	}
	return true, nil
}

func firstRow(k tgbot.Keyboard) []tgbot.Button {
	if len(k.Rows) == 0 {
		return nil
	}
	return k.Rows[0]
}
