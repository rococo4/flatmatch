package photostore

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
)

const (
	URLPrefix = "/media/"
	MaxFiles  = 40

	maxSide  = 4096
	maxRatio = 10
	draftAge = time.Hour
)

type Dir struct{ root string }

var extensions = map[string]string{"jpeg": ".jpg", "png": ".png"}

func NewDir(root string) (*Dir, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("create photo directory %s: %w", root, err)
	}
	return &Dir{root: root}, nil
}

func (d *Dir) Save(owner uuid.UUID, content []byte) (string, error) {
	ext, err := extension(content)
	if err != nil {
		return "", err
	}
	key := owner.String() + "/" + uuid.NewString() + ext
	name := d.path(key)
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		return "", fmt.Errorf("create directory for %s: %w", key, err)
	}
	files, err := os.ReadDir(filepath.Dir(name))
	if err != nil {
		return "", fmt.Errorf("count photos of %s: %w", owner, err)
	}
	if len(files) >= MaxFiles {
		return "", entity.ErrTooManyPhotos
	}
	if err := os.WriteFile(name, content, 0o640); err != nil {
		return "", fmt.Errorf("write %s: %w", key, err)
	}
	return key, nil
}

func (d *Dir) Read(key string) ([]byte, error) { return os.ReadFile(d.path(key)) }

func (d *Dir) Has(key string) bool {
	info, err := os.Stat(d.path(key))
	return err == nil && !info.IsDir()
}

func (d *Dir) Delete(key string) error {
	if err := os.Remove(d.path(key)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", key, err)
	}
	return nil
}

func (d *Dir) Sweep(owner uuid.UUID, keep []string) error {
	files, err := os.ReadDir(d.path(owner.String()))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("list photos of %s: %w", owner, err)
	}
	for _, file := range files {
		key := owner.String() + "/" + file.Name()
		info, err := file.Info()
		if err != nil || slices.Contains(keep, key) || time.Since(info.ModTime()) < draftAge {
			continue
		}
		if err := d.Delete(key); err != nil {
			return err
		}
	}
	return nil
}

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

func (d *Dir) path(key string) string {
	return filepath.Join(d.root, filepath.Clean("/"+filepath.FromSlash(key)))
}

func extension(content []byte) (string, error) {
	size, format, err := image.DecodeConfig(bytes.NewReader(content))
	long, short := max(size.Width, size.Height), min(size.Width, size.Height)
	if err != nil || short < 1 || long > maxSide || long > maxRatio*short {
		return "", entity.ErrBadImage
	}
	return extensions[format], nil
}
