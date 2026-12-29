package upload

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreSaveAcceptsDetectedImageFormatsAndCreatesUniqueNames(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal("create upload store")
	}
	tests := []struct {
		name      string
		content   []byte
		mime      string
		extension string
	}{
		{name: "jpeg", content: encodeTestImage(t, "jpeg"), mime: "image/jpeg", extension: ".jpg"},
		{name: "png", content: encodeTestImage(t, "png"), mime: "image/png", extension: ".png"},
		{name: "webp", content: testWebPImage(t), mime: "image/webp", extension: ".webp"},
	}
	seen := make(map[string]bool)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stored, err := store.Save(test.content)
			if err != nil {
				t.Fatalf("Save() error = %v", err)
			}
			if stored.MIME != test.mime || stored.Size != len(test.content) || !strings.HasSuffix(stored.Filename, test.extension) {
				t.Fatalf("stored metadata = %#v", stored)
			}
			if strings.ContainsAny(stored.Filename, `/\\`) || filepath.Base(stored.Filename) != stored.Filename {
				t.Fatalf("unsafe generated filename %q", stored.Filename)
			}
			if seen[stored.Filename] {
				t.Fatalf("duplicate generated filename %q", stored.Filename)
			}
			seen[stored.Filename] = true
			got, err := os.ReadFile(filepath.Join(store.Directory(), stored.Filename))
			if err != nil || !bytes.Equal(got, test.content) {
				t.Fatal("saved image content does not match input")
			}
		})
	}
}

func TestStoreSaveRejectsUnsupportedAndOversizedContent(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal("create upload store")
	}
	for _, content := range [][]byte{
		[]byte("not an image"),
		{},
		append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{0x00}, MaxFileSize)...),
	} {
		if _, err := store.Save(content); err != ErrInvalidFile {
			t.Fatalf("Save() error = %v, want ErrInvalidFile", err)
		}
	}
}

func TestStoreSaveRejectsSignatureOnlyAndTruncatedImagesWithoutWriting(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal("create upload store")
	}

	images := []struct {
		name    string
		content []byte
	}{
		{name: "jpeg", content: encodeTestImage(t, "jpeg")},
		{name: "png", content: encodeTestImage(t, "png")},
		{name: "webp", content: testWebPImage(t)},
	}
	for _, test := range images {
		t.Run(test.name+" signature only", func(t *testing.T) {
			signature := map[string][]byte{
				"jpeg": {0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00},
				"png":  {0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a},
				"webp": []byte("RIFF\x04\x00\x00\x00WEBPVP8 "),
			}[test.name]
			assertInvalidImageDoesNotWrite(t, store, signature)
		})
		t.Run(test.name+" truncated", func(t *testing.T) {
			assertInvalidImageDoesNotWrite(t, store, test.content[:len(test.content)/2])
		})
	}
}

func assertInvalidImageDoesNotWrite(t *testing.T, store *Store, content []byte) {
	t.Helper()
	if _, err := store.Save(content); err != ErrInvalidFile {
		t.Fatalf("Save() error = %v, want ErrInvalidFile", err)
	}
	entries, err := os.ReadDir(store.Directory())
	if err != nil {
		t.Fatal("read upload directory")
	}
	if len(entries) != 0 {
		t.Fatalf("invalid image left %d file(s) in the upload directory", len(entries))
	}
}

func encodeTestImage(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 180, G: 40, B: 90, A: 255})
		}
	}
	var encoded bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		err = jpeg.Encode(&encoded, img, nil)
	case "png":
		err = png.Encode(&encoded, img)
	default:
		t.Fatalf("unsupported test image format %q", format)
	}
	if err != nil {
		t.Fatalf("encode %s test image: %v", format, err)
	}
	return encoded.Bytes()
}

func testWebPImage(t *testing.T) []byte {
	t.Helper()
	content, err := base64.StdEncoding.DecodeString("UklGRrIBAABXRUJQVlA4TKUBAAAvSsAYAA8w//M///MfeJAkbXvaSG7m8Q3GfYSBJekwQztm/IcZlgwnmWImn2BK7aFmBtnVir6q//8VOkFE/xm4baTIu8c48ArEo6+B3zFKYln3pqClSCKX0begFTAXFOLXHSyF8cCNcZEG4OywuA4KVVfJCiArU7GAgJI8+lJP/OKMT/fBAjevg1cYB7YVkFuWga2lyPi5I0HFy5YTpWIHg0RZpkniRVW9odHAKOwosWuOGdxIyn2OvaCDvhg/we6TwadPBPbqBV58MsLmMJ8yZnOWk8SRz4N+QoyPL+MnamzMvcE1rHNEr91F9GKZPVUcS9w7PhhH36suB9qPeYb/oLk6cuTiJ0wOK3m5h1cKjW6EVZCYMK7dxcKCBdgP9HkKr9gkAO2P8GKZGWVdIAatQa+1IDpt6qyorVwdy01xdW8Jkfk6xjEXmVQQ+HQdFr6OKhIN34dXWq0+0qr6EJSCeeVLH9+gvGTLyqM65PQ44ihzlTXxQKjKbAvshXgir7Lil9w4L2bvMycmjQcqXaMCO6BlY28i+FOLzbfI1vEqxAhotocAAA==")
	if err != nil {
		t.Fatal("decode valid WebP test fixture")
	}
	return content
}
