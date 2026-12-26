package httpapi

import (
	"time"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/photostore"
	"flatmatch/api/internal/ru"
	"flatmatch/api/internal/service/people"
	"flatmatch/api/internal/stations"
)

type photoDTO struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// homeDTO ходит в обе стороны: приложение возвращает то же, что получило, с
// правками. Округ и адреса фото на входе не читаем.
type homeDTO struct {
	Kind      string     `json:"kind"`
	Station   string     `json:"station"`
	Okrug     string     `json:"okrug"`
	Residents string     `json:"residents"`
	Photos    []photoDTO `json:"photos"`
	Area      *int       `json:"area"`
	FreeFrom  string     `json:"free_from"`
	Rent      int        `json:"rent"`
	Bills     *int       `json:"bills"`
	Deposit   *int       `json:"deposit"`
}

type meDTO struct {
	entity.About
	Name   string        `json:"name"`
	Photo  string        `json:"photo"`
	Life   entity.Life   `json:"life"`
	Search entity.Search `json:"search"`
	Home   *homeDTO      `json:"home"`
	Joined bool          `json:"joined"`
	Shown  bool          `json:"shown"`
}

type personDTO struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	NameDat  string    `json:"name_dat"` // «написать Ане»
	Female   bool      `json:"female"`
	Age      int       `json:"age"`
	Photo    string    `json:"photo"`
	About    string    `json:"about"`
	Okrugs   []string  `json:"okrugs"`
	PriceMin *int      `json:"price_min"`
	PriceMax *int      `json:"price_max"`
	Home     *homeDTO  `json:"home"`
}

type cardDTO struct {
	Person  personDTO    `json:"person"`
	State   entity.State `json:"state"`
	Message string       `json:"message"`
	At      *time.Time   `json:"at"`
	// Только после мэтча
	Username string       `json:"username"`
	Life     *entity.Life `json:"life"`
}

func newMe(u entity.User) meDTO {
	return meDTO{
		About: u.About, Name: u.Name, Photo: photostore.URL(u.PhotoKey), Life: u.Life, Search: u.Search,
		Home: newHome(u.Home), Joined: u.Joined, Shown: u.Shown,
	}
}

func newPerson(u entity.User) personDTO {
	female := u.About.Gender == entity.Female
	return personDTO{
		ID: u.ID, Name: u.Name, NameDat: ru.Decline(u.Name, female).Dat, Female: female,
		Age: u.About.Age, Photo: photostore.URL(u.PhotoKey), About: u.About.Text,
		Okrugs: u.Search.Okrugs, PriceMin: u.Search.PriceMin, PriceMax: u.Search.PriceMax,
		Home: newHome(u.Home),
	}
}

func newCard(c people.Card) cardDTO {
	out := cardDTO{Person: newPerson(c.User), State: c.State, Message: c.Message}
	if c.State != entity.StateNone {
		out.At = &c.At
	}
	if c.State == entity.StateMatch {
		out.Username, out.Life = c.User.Username, &c.User.Life
	}
	return out
}

func newHome(h *entity.Home) *homeDTO {
	if h == nil {
		return nil
	}
	out := &homeDTO{
		Kind: h.Kind, Station: h.Station, Residents: h.Residents, Photos: make([]photoDTO, 0, len(h.PhotoKeys)),
		Area: h.Area, Rent: h.Rent, Bills: h.Bills, Deposit: h.Deposit,
	}
	if okrugs := stations.Okrugs(h.Station); len(okrugs) > 0 {
		out.Okrug = okrugs[0]
	}
	for _, key := range h.PhotoKeys {
		out.Photos = append(out.Photos, newPhoto(key))
	}
	if h.FreeFrom != nil {
		out.FreeFrom = h.FreeFrom.Format(time.DateOnly)
	}
	return out
}

func newPhoto(key string) photoDTO { return photoDTO{Key: key, URL: photostore.URL(key)} }

func (h homeDTO) entity() (entity.Home, error) {
	home := entity.Home{
		Kind: h.Kind, Station: h.Station, Residents: h.Residents, PhotoKeys: make([]string, 0, len(h.Photos)),
		Area: h.Area, Rent: h.Rent, Bills: h.Bills, Deposit: h.Deposit,
	}
	for _, photo := range h.Photos {
		home.PhotoKeys = append(home.PhotoKeys, photo.Key)
	}
	if h.FreeFrom != "" {
		date, err := time.Parse(time.DateOnly, h.FreeFrom)
		if err != nil {
			return entity.Home{}, &entity.InvalidError{Fields: []string{"free_from"}}
		}
		home.FreeFrom = &date
	}
	return home, nil
}
