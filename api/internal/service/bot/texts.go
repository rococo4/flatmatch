package bot

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/ru"
)

const (
	greeting = "<b>Найдём, с кем жить в Москве</b>\n" +
		"Ищешь комнату или соседа в свою квартиру? Скажи пару слов о себе, и сразу покажу людей."
	stillSearching = "Ещё ищешь? Без ответа спрячу твою карточку."
)

func firstResponse(peer ru.Name) string {
	return fmt.Sprintf("Отклик у %s. Напишу, когда ответит.", html.EscapeString(peer.Gen))
}

// matched ссылается на человека по id: так написать можно и тому, у кого нет
// имени пользователя.
func matched(peer ru.Name, tgID int64) string {
	return fmt.Sprintf(`<b>У вас с <a href="tg://user?id=%d">%s</a> мэтч!</b> Можно писать друг другу.`,
		tgID, html.EscapeString(peer.Ins))
}

func homeAdded(h entity.Home) string {
	return homeTitle(h) + " в профиле. Отклики буду присылать сюда."
}

func response(peer entity.User, message string) string {
	text := fmt.Sprintf("<b>%s, %d, хочет познакомиться</b>\n%s",
		html.EscapeString(peer.Name), peer.About.Age, html.EscapeString(peer.About.Text))
	if message != "" {
		text += "\n\n«" + html.EscapeString(message) + "»"
	}
	return text
}

func newPerson(u entity.User) string {
	lines := []string{fmt.Sprintf("<b>%s, %d</b>", html.EscapeString(u.Name), u.About.Age)}
	if u.Home != nil {
		lines = append(lines, homeLines(*u.Home)...)
	} else {
		lines = append(lines, "Ищет жильё", html.EscapeString(u.About.Text))
	}
	return strings.Join(lines, "\n")
}

func reviewCard(u entity.User) string {
	lines := []string{
		fmt.Sprintf("<b>%s, %d</b>", html.EscapeString(u.Name), u.About.Age),
		html.EscapeString(u.About.Text),
	}
	if u.Home != nil {
		lines = append(append(lines, ""), homeLines(*u.Home)...)
	}
	return strings.Join(lines, "\n")
}

func homeTitle(h entity.Home) string {
	if h.Kind == "flat" {
		return "Квартира"
	}
	return "Комната"
}

func homeLines(h entity.Home) []string {
	cost := rubles(h.Cost()) + " со счетами"
	if h.Bills == nil {
		cost = rubles(h.Rent) + " без счетов"
	}
	return []string{homeTitle(h) + ", метро " + h.Station, cost}
}

// rubles пишет «35 000 ₽» с неразрывными пробелами.
func rubles(n int) string {
	digits := strconv.Itoa(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "\u00a0" + digits[i:]
	}
	return digits + "\u00a0₽"
}
