package upload

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"

	_ "golang.org/x/image/webp"
)

const (
	MaxFileSize = 5 * 1024 * 1024
)

var ErrInvalidFile = errors.New("invalid upload file")

type File struct {
	Filename string
	Size     int
	MIME     string
}

type Store struct {
	dir string
}

func NewStore(dir string) (*Store, error) {
	resolved, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	return &Store{dir: resolved}, nil
}

func (s *Store) Directory() string { return s.dir }

func (s *Store) Save(content []byte) (File, error) {
	if len(content) == 0 || len(content) > MaxFileSize {
		return File{}, ErrInvalidFile
	}
	mime := http.DetectContentType(content[:min(len(content), 512)])
	extension, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
	}[mime]
	if !ok {
		return File{}, ErrInvalidFile
	}
	if !isDecodableImage(content, mime) {
		return File{}, ErrInvalidFile
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return File{}, err
	}

	for range 5 {
		var randomName [16]byte
		if _, err := rand.Read(randomName[:]); err != nil {
			return File{}, err
		}
		filename := hex.EncodeToString(randomName[:]) + extension
		temporaryPath := filepath.Join(s.dir, ".upload-"+filename+".tmp")
		file, err := os.OpenFile(temporaryPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return File{}, err
		}
		created := false
		defer func() {
			if !created {
				_ = os.Remove(temporaryPath)
			}
		}()

		written, writeErr := io.Copy(file, bytes.NewReader(content))
		if writeErr == nil && written != int64(len(content)) {
			writeErr = io.ErrShortWrite
		}
		if writeErr == nil {
			writeErr = file.Sync()
		}
		closeErr := file.Close()
		if writeErr != nil {
			return File{}, writeErr
		}
		if closeErr != nil {
			return File{}, closeErr
		}

		finalPath := filepath.Join(s.dir, filename)
		if err := os.Link(temporaryPath, finalPath); err != nil {
			if errors.Is(err, os.ErrExist) {
				_ = os.Remove(temporaryPath)
				created = true
				continue
			}
			return File{}, err
		}
		if err := os.Remove(temporaryPath); err != nil {
			_ = os.Remove(finalPath)
			return File{}, err
		}
		created = true
		return File{Filename: filename, Size: len(content), MIME: mime}, nil
	}
	return File{}, errors.New("could not allocate a unique upload filename")
}

func isDecodableImage(content []byte, mime string) bool {
	expectedFormat, ok := map[string]string{
		"image/jpeg": "jpeg",
		"image/png":  "png",
		"image/webp": "webp",
	}[mime]
	if !ok {
		return false
	}

	_, format, err := image.Decode(bytes.NewReader(content))
	return err == nil && format == expectedFormat
}
