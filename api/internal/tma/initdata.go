package tma

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const clockSkew = 5 * time.Minute

// User — кто открыл приложение.
type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Username  string `json:"username,omitempty"`
}

type Validator struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

var (
	ErrMalformed = errors.New("initData is malformed")

	ErrMissingHash = errors.New("initData has no hash")

	ErrBadHash = errors.New("initData signature does not match")

	ErrExpired = errors.New("initData auth_date is outside the accepted window")

	ErrMissingUser = errors.New("initData has no user")
)

func NewValidator(botToken string, ttl time.Duration) *Validator {
	mac := hmac.New(sha256.New, []byte("WebAppData"))
	mac.Write([]byte(botToken))

	return &Validator{
		secret: mac.Sum(nil),
		ttl:    ttl,
		now:    time.Now,
	}
}

func (v *Validator) Validate(raw string) (User, error) {
	if raw == "" {
		return User{}, fmt.Errorf("%w: empty", ErrMalformed)
	}

	values, err := url.ParseQuery(raw)
	if err != nil {
		return User{}, fmt.Errorf("%w: not a query string", ErrMalformed)
	}

	for key, vals := range values {
		if len(vals) > 1 {
			return User{}, fmt.Errorf("%w: field %q appears %d times", ErrMalformed, key, len(vals))
		}
	}

	wantHash := values.Get("hash")
	if wantHash == "" {
		return User{}, ErrMissingHash
	}
	wantMAC, err := hex.DecodeString(wantHash)
	if err != nil {
		return User{}, fmt.Errorf("%w: hash is not hex", ErrMalformed)
	}

	if !hmac.Equal(wantMAC, v.sign(values)) {
		return User{}, ErrBadHash
	}

	authDate, err := parseAuthDate(values.Get("auth_date"))
	if err != nil {
		return User{}, err
	}
	if err := v.checkFreshness(authDate); err != nil {
		return User{}, err
	}

	rawUser := values.Get("user")
	if rawUser == "" {
		return User{}, ErrMissingUser
	}
	var user User
	if err := json.Unmarshal([]byte(rawUser), &user); err != nil {
		return User{}, fmt.Errorf("%w: user is not valid JSON", ErrMalformed)
	}
	if user.ID == 0 {
		return User{}, fmt.Errorf("%w: user has no id", ErrMissingUser)
	}

	return user, nil
}

func (v *Validator) sign(values url.Values) []byte {
	mac := hmac.New(sha256.New, v.secret)
	mac.Write([]byte(dataCheckString(values)))
	return mac.Sum(nil)
}

func (v *Validator) checkFreshness(authDate time.Time) error {
	now := v.now()
	if age := now.Sub(authDate); age > v.ttl {
		return fmt.Errorf("%w: issued %s ago, limit is %s", ErrExpired, age.Round(time.Second), v.ttl)
	}
	if authDate.After(now.Add(clockSkew)) {
		return fmt.Errorf("%w: issued in the future (%s ahead)", ErrExpired, authDate.Sub(now).Round(time.Second))
	}
	return nil
}

func parseAuthDate(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, fmt.Errorf("%w: no auth_date", ErrMalformed)
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: auth_date is not a unix timestamp", ErrMalformed)
	}
	return time.Unix(seconds, 0).UTC(), nil
}

func dataCheckString(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key != "hash" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)

	var b strings.Builder
	for i, key := range keys {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(values.Get(key))
	}
	return b.String()
}

// Sign подписывает данные запуска, как это делает Telegram. Нужна тестам и
// входу из обычного браузера.
func Sign(botToken string, params url.Values) string {
	params.Set("hash", hex.EncodeToString(NewValidator(botToken, 0).sign(params)))
	return params.Encode()
}
