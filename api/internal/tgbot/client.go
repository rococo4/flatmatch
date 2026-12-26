package tgbot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	pollTimeout  = 30 * time.Second
	retryDelay   = 5 * time.Second
	maxPhotoSize = 10 << 20
)

type Client struct {
	base  string
	token string
	http  *http.Client
}

type Update struct {
	ID       int64     `json:"update_id"`
	Message  *Message  `json:"message"`
	Callback *Callback `json:"callback_query"`
}

type Message struct {
	ID   int  `json:"message_id"`
	Chat Chat `json:"chat"`
}

type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type Callback struct {
	ID   string `json:"id"`
	Data string `json:"data"`
	From struct {
		ID int64 `json:"id"`
	} `json:"from"`
	Message *Message `json:"message"`
}

type Button struct {
	Text string  `json:"text"`
	Data string  `json:"callback_data,omitempty"`
	Web  *WebApp `json:"web_app,omitempty"`
}

type WebApp struct {
	URL string `json:"url"`
}

type Keyboard struct {
	Rows [][]Button `json:"inline_keyboard"`
}

type Outgoing struct {
	ChatID  int64
	HTML    string
	Photo   []byte
	Buttons []Button
}

type APIError struct {
	Method      string
	Code        int
	Description string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("telegram %s: %d %s", e.Method, e.Code, e.Description)
}

func Unreachable(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && (apiErr.Code == http.StatusForbidden ||
		strings.Contains(apiErr.Description, "chat not found"))
}

func Hopeless(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code >= 400 && apiErr.Code < 500 &&
		apiErr.Code != http.StatusTooManyRequests
}

func NewClient(base, token string) *Client {
	return &Client{base: base, token: token, http: &http.Client{Timeout: pollTimeout + 30*time.Second}}
}

func (c *Client) Send(ctx context.Context, m Outgoing) error {
	fields := map[string]any{"chat_id": m.ChatID, "parse_mode": "HTML"}
	if len(m.Buttons) > 0 {
		fields["reply_markup"] = Keyboard{Rows: [][]Button{m.Buttons}}
	}
	if m.Photo == nil {
		fields["text"] = m.HTML
		return c.call(ctx, "sendMessage", fields, nil)
	}
	fields["caption"] = m.HTML
	return c.upload(ctx, "sendPhoto", fields, map[string][]byte{"photo": m.Photo})
}

func (c *Client) SendAlbum(ctx context.Context, chatID int64, photos [][]byte) error {
	fields := map[string]any{"chat_id": chatID}
	if len(photos) == 1 {
		return c.upload(ctx, "sendPhoto", fields, map[string][]byte{"photo": photos[0]})
	}
	media := make([]map[string]string, 0, len(photos))
	files := make(map[string][]byte, len(photos))
	for i, photo := range photos {
		name := "photo" + strconv.Itoa(i)
		media = append(media, map[string]string{"type": "photo", "media": "attach://" + name})
		files[name] = photo
	}
	fields["media"] = media
	return c.upload(ctx, "sendMediaGroup", fields, files)
}

func (c *Client) SetButtons(ctx context.Context, m Message, buttons []Button) error {
	rows := [][]Button{}
	if len(buttons) > 0 {
		rows = append(rows, buttons)
	}
	return c.call(ctx, "editMessageReplyMarkup", map[string]any{
		"chat_id": m.Chat.ID, "message_id": m.ID, "reply_markup": Keyboard{Rows: rows},
	}, nil)
}

func (c *Client) AnswerCallback(ctx context.Context, id, text string) error {
	return c.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": text}, nil)
}

func (c *Client) ProfilePhoto(ctx context.Context, userID int64) ([]byte, error) {
	var photos struct {
		Photos [][]struct {
			FileID string `json:"file_id"`
		} `json:"photos"`
	}
	err := c.call(ctx, "getUserProfilePhotos", map[string]any{"user_id": userID, "limit": 1}, &photos)
	if err != nil || len(photos.Photos) == 0 || len(photos.Photos[0]) == 0 {
		return nil, err
	}
	sizes := photos.Photos[0]

	var file struct {
		Path string `json:"file_path"`
	}
	if err := c.call(ctx, "getFile", map[string]any{"file_id": sizes[len(sizes)-1].FileID}, &file); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/file/bot%s/%s", c.base, c.token, file.Path), nil)
	if err != nil {
		return nil, fmt.Errorf("build the photo request: %w", c.redact(err))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download the photo: %w", c.redact(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download the photo: http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxPhotoSize))
}

func (c *Client) Poll(ctx context.Context, log *slog.Logger, handle func(context.Context, Update)) error {
	var offset int64
	for ctx.Err() == nil {
		var updates []Update
		err := c.call(ctx, "getUpdates", map[string]any{
			"offset": offset, "timeout": int(pollTimeout / time.Second),
			"allowed_updates": []string{"message", "callback_query"},
		}, &updates)
		if ctx.Err() != nil {
			return nil
		}
		if Hopeless(err) {
			return err
		}
		if err != nil {
			log.Error("poll for updates failed, retrying", "error", err, "retry_in", retryDelay)
			select {
			case <-ctx.Done():
			case <-time.After(retryDelay):
			}
			continue
		}
		for _, u := range updates {
			handle(ctx, u)
			offset = u.ID + 1
		}
	}
	return nil
}

func (c *Client) upload(ctx context.Context, method string, fields map[string]any, files map[string][]byte) error {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, value := range fields {
		text, ok := value.(string)
		if !ok {
			encoded, err := json.Marshal(value)
			if err != nil {
				return fmt.Errorf("encode %s: %w", name, err)
			}
			text = string(encoded)
		}
		_ = form.WriteField(name, text)
	}
	for name, file := range files {
		part, _ := form.CreateFormFile(name, name)
		_, _ = part.Write(file)
	}
	_ = form.Close()
	return c.do(ctx, method, form.FormDataContentType(), &body, nil)
}

func (c *Client) call(ctx context.Context, method string, params, out any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("encode %s: %w", method, err)
	}
	return c.do(ctx, method, "application/json", bytes.NewReader(body), out)
}

func (c *Client) do(ctx context.Context, method, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/bot%s/%s", c.base, c.token, method), body)
	if err != nil {
		return fmt.Errorf("build %s: %w", method, c.redact(err))
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call %s: %w", method, c.redact(err))
	}
	defer resp.Body.Close()

	var reply struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Code        int             `json:"error_code"`
		Description string          `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return fmt.Errorf("decode %s (http %d): %w", method, resp.StatusCode, err)
	}
	if !reply.OK {
		return &APIError{Method: method, Code: reply.Code, Description: reply.Description}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(reply.Result, out); err != nil {
		return fmt.Errorf("decode %s result: %w", method, err)
	}
	return nil
}

func (c *Client) redact(err error) error {
	return errors.New(strings.ReplaceAll(err.Error(), c.token, "<token>"))
}
