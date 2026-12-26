package httpapi

import (
	"net/http"

	"flatmatch/api/internal/entity"
)

func (a API) me(w http.ResponseWriter, r *http.Request) {
	a.json(w, newMe(a.Profile.Me(r.Context(), me(r))))
}

func (a API) saveAbout(w http.ResponseWriter, r *http.Request) {
	body, err := decode[entity.About](w, r)
	a.saved(w, r, err, func() (entity.User, error) { return a.Profile.SaveAbout(r.Context(), me(r), body) })
}

func (a API) savePhoto(w http.ResponseWriter, r *http.Request) {
	body, err := image(w, r)
	a.saved(w, r, err, func() (entity.User, error) { return a.Profile.SavePhoto(r.Context(), me(r), body) })
}

func (a API) saveLife(w http.ResponseWriter, r *http.Request) {
	body, err := decode[entity.Life](w, r)
	a.saved(w, r, err, func() (entity.User, error) { return a.Profile.SaveLife(r.Context(), me(r), body) })
}

func (a API) saveSearch(w http.ResponseWriter, r *http.Request) {
	body, err := decode[entity.Search](w, r)
	a.saved(w, r, err, func() (entity.User, error) { return a.Profile.SaveSearch(r.Context(), me(r), body) })
}

func (a API) saveShown(w http.ResponseWriter, r *http.Request) {
	body, err := decode[struct {
		Shown bool `json:"shown"`
	}](w, r)
	a.saved(w, r, err, func() (entity.User, error) { return a.Profile.SaveShown(r.Context(), me(r), body.Shown) })
}

func (a API) saveHome(w http.ResponseWriter, r *http.Request) {
	body, err := decode[homeDTO](w, r)
	a.saved(w, r, err, func() (entity.User, error) {
		home, err := body.entity()
		if err != nil {
			return entity.User{}, err
		}
		return a.Profile.SaveHome(r.Context(), me(r), home)
	})
}

func (a API) deleteHome(w http.ResponseWriter, r *http.Request) {
	a.saved(w, r, nil, func() (entity.User, error) { return a.Profile.DeleteHome(r.Context(), me(r)) })
}

// saved выполняет правку и отдаёт анкету целиком, чтобы экран не собирал её сам.
func (a API) saved(w http.ResponseWriter, r *http.Request, err error, save func() (entity.User, error)) {
	var u entity.User
	if err == nil {
		u, err = save()
	}
	if err != nil {
		a.error(w, r, err)
		return
	}
	a.json(w, newMe(u))
}

func (a API) addHomePhoto(w http.ResponseWriter, r *http.Request) {
	body, err := image(w, r)
	if err != nil {
		a.error(w, r, err)
		return
	}
	key, err := a.Profile.AddHomePhoto(me(r), body)
	if err != nil {
		a.error(w, r, err)
		return
	}
	a.json(w, newPhoto(key))
}

func (a API) saveSource(w http.ResponseWriter, r *http.Request) {
	body, err := decode[struct {
		Source string `json:"source"`
	}](w, r)
	if err == nil {
		err = a.Profile.SaveSource(r.Context(), me(r), body.Source)
	}
	if err != nil {
		a.error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
