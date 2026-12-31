package httpapi

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
)

func (a API) feed(w http.ResponseWriter, r *http.Request) {
	found, skipped, err := a.People.Feed(r.Context(), me(r))
	if err != nil {
		a.error(w, r, err)
		return
	}
	out := make([]personDTO, 0, len(found))
	for _, u := range found {
		out = append(out, newPerson(u))
	}
	a.json(w, map[string]any{"people": out, "skipped": skipped})
}

func (a API) showSkipped(w http.ResponseWriter, r *http.Request) {
	if err := a.People.ShowSkipped(r.Context(), me(r)); err != nil {
		a.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a API) responses(w http.ResponseWriter, r *http.Request) {
	cards, err := a.People.Responses(r.Context(), me(r))
	if err != nil {
		a.error(w, r, err)
		return
	}
	out := make([]cardDTO, 0, len(cards))
	for _, c := range cards {
		out = append(out, newCard(c))
	}
	a.json(w, out)
}

func (a API) person(w http.ResponseWriter, r *http.Request) {
	id, err := personID(r)
	if err != nil {
		a.error(w, r, err)
		return
	}
	card, err := a.People.Card(r.Context(), me(r), id)
	if err != nil {
		a.error(w, r, err)
		return
	}
	a.json(w, newCard(card))
}

func (a API) respond(w http.ResponseWriter, r *http.Request) {
	body, err := decode[struct {
		Message string `json:"message"`
	}](w, r)
	if err != nil {
		a.error(w, r, err)
		return
	}
	id, err := personID(r)
	if err != nil {
		a.error(w, r, err)
		return
	}
	state, err := a.People.Respond(r.Context(), me(r), id, body.Message)
	if err != nil {
		a.error(w, r, err)
		return
	}
	a.json(w, map[string]entity.State{"state": state})
}

func (a API) pass(w http.ResponseWriter, r *http.Request) { a.act(w, r, a.People.Pass) }

func (a API) like(w http.ResponseWriter, r *http.Request) { a.act(w, r, a.People.Like) }

func (a API) accept(w http.ResponseWriter, r *http.Request) { a.act(w, r, a.People.Accept) }

func (a API) remove(w http.ResponseWriter, r *http.Request) { a.act(w, r, a.People.Remove) }

func (a API) unmatch(w http.ResponseWriter, r *http.Request) { a.act(w, r, a.People.Unmatch) }

func (a API) act(w http.ResponseWriter, r *http.Request,
	do func(ctx context.Context, me entity.User, id uuid.UUID) error,
) {
	id, err := personID(r)
	if err == nil {
		err = do(r.Context(), me(r), id)
	}
	if err != nil {
		a.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
