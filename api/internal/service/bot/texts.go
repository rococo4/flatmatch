package bot

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"flatmatch/api/internal/entity"
)

const (
	greeting = "<b>Найдём, с кем жить в Москве</b>\n" +
		"Ищешь комнату или соседа в свою квартиру? Скажи пару слов о себе, и сразу покажу людей."
	albumLost = "Фото жилья прислать не вышло"
)

var genders = map[string]string{entity.Male: "парень", entity.Female: "девушка"}

func matched(name string, tgID int64) string {
	return fmt.Sprintf(`<b>У вас с <a href="tg://user?id=%d">%s</a> мэтч!</b> Можно писать друг другу.`,
		tgID, html.EscapeString(name))
}

func response(peer entity.User, message string) string {
	text := fmt.Sprintf("<b>%s, %d, хочет познакомиться</b>\n%s",
		html.EscapeString(peer.Name), peer.About.Age, html.EscapeString(peer.About.Text))
	if message != "" {
		text += "\n\n«" + html.EscapeString(message) + "»"
	}
	return text
}

func reviewCard(u entity.User) string {
	lines := []string{
		fmt.Sprintf("<b>%s, %d</b>, %s", html.EscapeString(u.Name), u.About.Age, genders[u.About.Gender]),
		html.EscapeString(u.About.Text),
	}
	if u.Home != nil {
		lines = append(append(lines, ""), homeLines(*u.Home)...)
	}
	if u.About.Mate != entity.Any {
		lines[0] += ", сосед только " + genders[u.About.Mate]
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
	lines := []string{homeTitle(h) + ", метро " + h.Station, cost}
	if h.Residents != "" {
		lines = append(lines, "Живут: "+html.EscapeString(h.Residents))
	}
	return lines
}

func rubles(n int) string {
	digits := strconv.Itoa(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "\u00a0" + digits[i:]
	}
	return digits + "\u00a0₽"
}
