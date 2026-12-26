package photostore

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
)

var png = []byte("\x89PNG\r\n\x1a\n0000")

func TestSaveReadDelete(t *testing.T) {
	d, err := NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	owner := uuid.New()
	key, err := d.Save(owner, png)
	if err != nil {
		t.Fatal(err)
	}
	if !Owns(owner, key) || Owns(uuid.New(), key) {
		t.Errorf("ownership of %q is wrong", key)
	}
	if got, err := d.Read(key); err != nil || string(got) != string(png) {
		t.Errorf("Read = %q, %v", got, err)
	}
	if err := d.Delete(key); err != nil {
		t.Fatal(err)
	}
	if err := d.Delete(key); err != nil {
		t.Errorf("second delete: %v", err)
	}
}

func TestSaveRejectsWhatIsNotAnImage(t *testing.T) {
	d, _ := NewDir(t.TempDir())
	for _, body := range []string{"", "<svg xmlns='http://www.w3.org/2000/svg'/>", "%PDF-1.7"} {
		if _, err := d.Save(uuid.New(), []byte(body)); !errors.Is(err, entity.ErrBadImage) {
			t.Errorf("Save(%q) = %v, want ErrBadImage", body, err)
		}
	}
}

func TestOwnsRejectsEscapes(t *testing.T) {
	me := uuid.New()
	for _, key := range []string{"", me.String(), me.String() + "/", me.String() + "/../x.jpg", me.String() + "/a/b.jpg"} {
		if Owns(me, key) {
			t.Errorf("Owns(%q) must be false", key)
		}
	}
}

func TestHandlerHidesDirectoriesAndNeighbours(t *testing.T) {
	root := t.TempDir()
	d, _ := NewDir(filepath.Join(root, "photos"))
	if err := os.WriteFile(filepath.Join(root, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	owner := uuid.New()
	key, _ := d.Save(owner, png)

	for path, want := range map[string]int{
		URL(key):                              http.StatusOK,
		URLPrefix:                             http.StatusNotFound,
		URLPrefix + owner.String() + "/":      http.StatusNotFound,
		URLPrefix + "../secret":               http.StatusNotFound,
		URLPrefix + owner.String() + "/x.jpg": http.StatusNotFound,
	} {
		w := httptest.NewRecorder()
		d.Handler().ServeHTTP(w, &http.Request{Method: http.MethodGet, URL: &url.URL{Path: path}, Header: http.Header{}})
		if w.Code != want {
			t.Errorf("GET %s = %d, want %d", path, w.Code, want)
		}
	}
}
