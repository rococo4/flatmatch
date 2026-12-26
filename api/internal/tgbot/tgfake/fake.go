package tgfake

import (
	"bytes"
	"encoding/json"
	"errors"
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

const idle = 200 * time.Millisecond

type Server struct {
	mu      sync.Mutex
	nextID  int
	sent    []Sent
	acks    []string
	photos  map[int64][]byte
	broken  []byte
	during  func()
	fail    map[int64]tgbot.APIError
	updates []tgbot.Update
}

type Sent struct {
	ID      int            `json:"id"`
	ChatID  int64          `json:"chat_id"`
	Text    string         `json:"text"`
	Photos  int            `json:"photos"`
	Buttons []tgbot.Button `json:"buttons"`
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

func New() *Server { return &Server{photos: map[int64][]byte{}, fail: map[int64]tgbot.APIError{}} }

func (f *Server) SetPhoto(userID int64, image []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.photos[userID] = image
}

func (f *Server) Refuse(chatID int64, code int, description string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[chatID] = tgbot.APIError{Code: code, Description: description}
}

func (f *Server) DuringNextSend(do func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.during = do
}

func (f *Server) RefusePhoto(image []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.broken = image
}

func (f *Server) Push(u tgbot.Update) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	u.ID = int64(f.nextID)
	f.updates = append(f.updates, u)
}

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

func (f *Server) LastAck() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.acks) == 0 {
		return ""
	}
	return f.acks[len(f.acks)-1]
}

func (f *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if path.Base(r.URL.Path) == "getUpdates" && !f.hasUpdates() {
		time.Sleep(idle)
	}
	if strings.HasPrefix(path.Base(r.URL.Path), "send") {
		f.interrupt()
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

func (f *Server) interrupt() {
	f.mu.Lock()
	do := f.during
	f.during = nil
	f.mu.Unlock()
	if do != nil {
		do()
	}
}

func (f *Server) hasUpdates() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.updates) > 0
}

func (f *Server) reply(method string, r *http.Request) (any, *tgbot.APIError) {
	var (
		req    fakeRequest
		photos int
	)
	if method == "sendPhoto" || method == "sendMediaGroup" {
		var err error
		if photos, err = f.countPhotos(r); err != nil {
			return nil, &tgbot.APIError{Code: http.StatusBadRequest, Description: err.Error()}
		}
		req.ChatID, _ = strconv.ParseInt(r.FormValue("chat_id"), 10, 64)
		req.Text = r.FormValue("caption")
		_ = json.Unmarshal([]byte(r.FormValue("reply_markup")), &req.Markup)
	} else if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		return nil, &tgbot.APIError{Code: http.StatusBadRequest, Description: err.Error()}
	}

	switch method {
	case "sendMessage", "sendPhoto", "sendMediaGroup":
		if refuse := f.fail[req.ChatID]; refuse.Code != 0 {
			return nil, &refuse
		}
		f.nextID++
		f.sent = append(f.sent, Sent{ID: f.nextID, ChatID: req.ChatID, Text: req.Text,
			Photos: photos, Buttons: firstRow(req.Markup)})
		if method == "sendMediaGroup" {
			return []tgbot.Message{}, nil
		}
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

func (f *Server) countPhotos(r *http.Request) (int, error) {
	if err := r.ParseMultipartForm(100 << 20); err != nil {
		return 0, err
	}
	names := []string{"photo"}
	if raw := r.FormValue("media"); raw != "" {
		var media []struct{ Type, Media string }
		if err := json.Unmarshal([]byte(raw), &media); err != nil {
			return 0, err
		}
		if len(media) < 2 || len(media) > 10 {
			return 0, fmt.Errorf("an album of %d", len(media))
		}
		names = nil
		for _, m := range media {
			names = append(names, strings.TrimPrefix(m.Media, "attach://"))
		}
	}
	for _, name := range names {
		file, _, err := r.FormFile(name)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", name, err)
		}
		image, err := io.ReadAll(file)
		if err != nil {
			return 0, err
		}
		if f.broken != nil && bytes.Equal(image, f.broken) {
			return 0, errors.New("IMAGE_PROCESS_FAILED")
		}
	}
	return len(names), nil
}

func firstRow(k tgbot.Keyboard) []tgbot.Button {
	if len(k.Rows) == 0 {
		return nil
	}
	return k.Rows[0]
}
