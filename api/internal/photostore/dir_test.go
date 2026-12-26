package photostore

import (
	"bytes"
	"errors"
	"image"
	pngs "image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
)

var png = picture(2, 2)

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

func TestSaveRefusesWhatCannotBeShown(t *testing.T) {
	d, _ := NewDir(t.TempDir())
	for name, content := range map[string][]byte{
		"empty": nil, "text": []byte("hello"), "a header only": []byte("\x89PNG\r\n\x1a\n0000"),
		"a strip": picture(1, 11), "a giant": picture(4097, 4000),
	} {
		if _, err := d.Save(uuid.New(), content); !errors.Is(err, entity.ErrBadImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSaveStopsAndSweepFreesTheRoom(t *testing.T) {
	d, _ := NewDir(t.TempDir())
	owner := uuid.New()
	var keys []string
	for range MaxFiles {
		key, err := d.Save(owner, png)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key)
	}
	if _, err := d.Save(owner, png); !errors.Is(err, entity.ErrTooManyPhotos) {
		t.Errorf("one more = %v", err)
	}

	old := time.Now().Add(-2 * draftAge)
	for _, key := range keys[:10] {
		if err := os.Chtimes(d.path(key), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Sweep(owner, keys[:1]); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(d.path(owner.String()))
	if len(left) != MaxFiles-9 {
		t.Errorf("%d files are left, want %d: only old and unused ones go", len(left), MaxFiles-9)
	}
	if err := d.Sweep(uuid.New(), nil); err != nil {
		t.Errorf("nothing to sweep: %v", err)
	}
}

func picture(width, height int) []byte {
	var out bytes.Buffer
	_ = pngs.Encode(&out, image.NewGray(image.Rect(0, 0, width, height)))
	return out.Bytes()
}
