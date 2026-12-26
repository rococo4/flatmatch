// devseed наполняет локальную базу выдуманными людьми. Повторный запуск
// обновляет тех же самых.
//
//	go run ./cmd/devseed                 люди и жильё
//	go run ./cmd/devseed -to 777000001   ещё и отклики этому человеку
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"flatmatch/api/internal/config"
	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/photostore"
	"flatmatch/api/internal/postgres"
	"flatmatch/api/internal/repo/outboxrepo"
	"flatmatch/api/internal/repo/pairsrepo"
	"flatmatch/api/internal/repo/usersrepo"
	"flatmatch/api/internal/service/people"
	"flatmatch/api/migrations"
)

const firstTelegramID = 900000001

//go:embed photos
var photos embed.FS

type mock struct {
	name, photo string
	about       entity.About
	life        entity.Life
	search      entity.Search
	home        *entity.Home
	homePhotos  []string
	message     string // чем откликается на -to; пусто — не откликается
}

func mocks() []mock {
	n := func(v int) *int { return &v }
	february := time.Date(time.Now().Year()+1, time.February, 1, 0, 0, 0, 0, time.UTC)
	about := func(gender string, age int, mate, text string) entity.About {
		return entity.About{Gender: gender, Age: age, Mate: mate, Text: text}
	}
	all := entity.Search{LookFor: entity.LookForAll}
	return []mock{
		{
			name: "Аня", photo: "anya", search: all,
			about: about(entity.Female, 26, entity.Any, "Дизайнер, живу с котом. Люблю порядок на кухне, по выходным зову друзей."),
			life:  entity.Life{Smoking: "no", Pets: "have", Cleaning: "schedule", Guests: "often", Expenses: "equally"},
			home: &entity.Home{Kind: "room", Station: "Бауманская", Residents: "Аня и кот", Area: n(14),
				FreeFrom: &february, Rent: 32000, Bills: n(3000), Deposit: n(32000)},
			homePhotos: []string{"room1", "kitchen"},
		},
		{
			name: "Лера", photo: "lera", message: "Привет! Давай искать вместе? Могу созвониться вечером.",
			about:  about(entity.Female, 25, entity.Any, "Иллюстратор, работаю из дома. Люблю чистую кухню и тихие вечера."),
			search: entity.Search{LookFor: entity.LookForAll, Okrugs: []string{"ЦАО", "ВАО"}, PriceMax: n(38000)},
			life:   entity.Life{Smoking: "outside", Cleaning: "at_once"},
		},
		{
			name: "Марк", photo: "mark", search: all,
			about:      about(entity.Male, 28, entity.Any, "Инженер, встаю рано. Дома тихо, готовлю на двоих."),
			home:       &entity.Home{Kind: "room", Station: "Курская", Rent: 30000, Bills: n(2000), Deposit: n(0)},
			homePhotos: []string{"room2"},
		},
		{
			name: "Дима", photo: "dima", search: all,
			about: about(entity.Male, 24, entity.Any, "Повар, работаю вечерами, дома бываю мало. Спокойный, без шумных компаний."),
		},
		{
			name: "Катя", photo: "kate", search: all,
			about: about(entity.Female, 23, entity.Female, "Учусь в магистратуре, ищу спокойную соседку. Мужчины меня не увидят."),
			home:  &entity.Home{Kind: "flat", Station: "Сокол", Rent: 45000},
		},
		{
			name: "Олег", photo: "oleg", message: "Привет! Ищу соседа, чтобы снять двушку вместе.",
			about:  about(entity.Male, 31, entity.Any, "Музыкант, играю в наушниках. Не курю."),
			search: entity.Search{LookFor: entity.LookForAll, Okrugs: []string{"ЮАО"}, PriceMin: n(25000), PriceMax: n(45000)},
		},
	}
}

func main() {
	to := flag.Int64("to", 0, "Telegram id человека, которому придут отклики")
	flag.Parse()
	if err := run(context.Background(), *to); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, to int64) error {
	if err := config.LoadDotEnv(); err != nil {
		return err
	}
	dsn, photoDir := os.Getenv("DATABASE_URL"), os.Getenv("PHOTO_DIR")
	if photoDir == "" {
		photoDir = "./.data/photos"
	}
	if err := postgres.Migrate(ctx, dsn, migrations.FS, slog.Default()); err != nil {
		return err
	}
	db, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	store, err := photostore.NewDir(photoDir)
	if err != nil {
		return err
	}

	users := usersrepo.New(db)
	pairs := people.New(users, pairsrepo.New(db), outboxrepo.New(db), slog.Default())
	for i, m := range mocks() {
		from, err := seed(ctx, users, store, firstTelegramID+int64(i), m)
		if err != nil {
			return fmt.Errorf("%s: %w", m.name, err)
		}
		if to == 0 || m.message == "" {
			continue
		}
		target, err := users.ByTelegramID(ctx, to)
		if err != nil {
			return fmt.Errorf("-to %d: %w (сначала открой приложение этим человеком)", to, err)
		}
		if _, err := pairs.Respond(ctx, from, target.ID, m.message); err != nil {
			fmt.Printf("%s: отклик не прошёл: он уже есть или ты скрыт от этого человека\n", m.name)
		}
	}
	fmt.Printf("готово: %d человек\n", len(mocks()))
	return nil
}

func seed(ctx context.Context, users *usersrepo.Repo, store *photostore.Dir, tgID int64, m mock) (entity.User, error) {
	u, err := users.Seen(ctx, tgID, m.name, fmt.Sprintf("mock_%d", tgID))
	if err != nil {
		return u, err
	}
	save := func(name string) (string, error) {
		image, err := photos.ReadFile("photos/" + name + ".jpg")
		if err != nil {
			return "", err
		}
		return store.Save(u.ID, image)
	}

	key, err := save(m.photo)
	if err != nil {
		return u, err
	}
	steps := []error{
		users.SavePhoto(ctx, u.ID, key),
		users.SaveAbout(ctx, u.ID, m.about),
		users.SaveLife(ctx, u.ID, m.life),
		users.SaveSearch(ctx, u.ID, m.search),
	}
	for _, err := range steps {
		if err != nil {
			return u, err
		}
	}
	if m.home == nil {
		return users.ByID(ctx, u.ID)
	}
	for _, name := range m.homePhotos {
		if key, err = save(name); err != nil {
			return u, err
		}
		m.home.PhotoKeys = append(m.home.PhotoKeys, key)
	}
	if _, err = users.SaveHome(ctx, u.ID, *m.home); err != nil {
		return u, err
	}
	return users.ByID(ctx, u.ID)
}
