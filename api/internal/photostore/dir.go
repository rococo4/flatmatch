// Package photostore хранит фотографии на диске. В базе лежат ключи вида
// «<id владельца>/<случайное имя>.jpg», адрес собирается при выдаче.
package photostore

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
)

const URLPrefix = "/media/"

var extensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

type Dir struct{ root string }

func NewDir(root string) (*Dir, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("create photo directory %s: %w", root, err)
	}
	return &Dir{root: root}, nil
}

// Save кладёт картинку владельца и возвращает её ключ. Тип берётся из самого
// файла, а не из того, что сказал клиент.
func (d *Dir) Save(owner uuid.UUID, image []byte) (string, error) {
	ext, ok := extensions[http.DetectContentType(image)]
	if !ok {
		return "", entity.ErrBadImage
	}
	key := owner.String() + "/" + uuid.NewString() + ext
	name := d.path(key)
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		return "", fmt.Errorf("create directory for %s: %w", key, err)
	}
	if err := os.WriteFile(name, image, 0o640); err != nil {
		return "", fmt.Errorf("write %s: %w", key, err)
	}
	return key, nil
}

func (d *Dir) Read(key string) ([]byte, error) { return os.ReadFile(d.path(key)) }

func (d *Dir) Delete(key string) error {
	if err := os.Remove(d.path(key)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", key, err)
	}
	return nil
}

// Owns — ключ выдан этому владельцу, а не подсмотрен у другого.
func Owns(owner uuid.UUID, key string) bool {
	name, ok := strings.CutPrefix(key, owner.String()+"/")
	return ok && filepath.IsLocal(name) && !strings.ContainsAny(name, `/\`)
}

func URL(key string) string {
	if key == "" {
		return ""
	}
	return URLPrefix + key
}

// Handler отдаёт файлы, но не списки каталогов: в них видны чужие ключи.
func (d *Dir) Handler() http.Handler {
	files := http.StripPrefix(URLPrefix, http.FileServer(http.Dir(d.root)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if info, err := os.Stat(d.path(strings.TrimPrefix(r.URL.Path, URLPrefix))); err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		files.ServeHTTP(w, r)
	})
}

// path не выпускает ключ за пределы хранилища.
func (d *Dir) path(key string) string {
	return filepath.Join(d.root, filepath.Clean("/"+filepath.FromSlash(key)))
}
