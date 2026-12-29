package handler_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"testing"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/upload"
	"mahasigma/backend/internal/usecase"
)

type packageUploadServiceStub struct{}

func (packageUploadServiceStub) ListPublic(context.Context, int, int) (usecase.PublicPackagePage, error) {
	return usecase.PublicPackagePage{}, nil
}
func (packageUploadServiceStub) GetPublic(context.Context, string) (entity.PackageWithTryouts, error) {
	return entity.PackageWithTryouts{}, nil
}
func (packageUploadServiceStub) ListAdmin(context.Context, string, int, int) (usecase.PackagePage, error) {
	return usecase.PackagePage{}, nil
}
func (packageUploadServiceStub) GetAdmin(context.Context, int64) (entity.PackageWithTryouts, error) {
	return entity.PackageWithTryouts{}, nil
}
func (packageUploadServiceStub) Create(context.Context, entity.Package) (entity.Package, error) {
	return entity.Package{}, nil
}
func (packageUploadServiceStub) Update(context.Context, int64, entity.PackageUpdate) (entity.Package, error) {
	return entity.Package{}, nil
}
func (packageUploadServiceStub) Delete(context.Context, int64) error { return nil }
func (packageUploadServiceStub) ReplaceTryouts(context.Context, int64, []int64) (entity.PackageWithTryouts, error) {
	return entity.PackageWithTryouts{}, nil
}

func TestAdminUploadHandlerSavesSniffedImagesAndRejectsInvalidParts(t *testing.T) {
	directory := t.TempDir()
	store, err := upload.NewStore(directory)
	if err != nil {
		t.Fatal("create upload store")
	}
	router := handler.NewPackageRoutes(handler.NewPackagesHandler(packageUploadServiceStub{}, store))

	images := []struct {
		name    string
		content []byte
		mime    string
	}{
		{name: "jpeg", content: encodeUploadTestImage(t, "jpeg"), mime: "image/jpeg"},
		{name: "png", content: encodeUploadTestImage(t, "png"), mime: "image/png"},
		{name: "webp", content: uploadTestWebPImage(t), mime: "image/webp"},
	}
	filenames := make(map[string]bool)
	for _, image := range images {
		t.Run(image.name, func(t *testing.T) {
			response := uploadRequest(t, router, image.content, "file", "../../client-name.jpg", image.mime)
			var got api.UploadResponse
			if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &got) != nil {
				t.Fatalf("upload status = %d, want 201; body=%s", response.Code, response.Body.Bytes())
			}
			if got.Mime != image.mime || got.Size != len(image.content) || got.Filename == "../../client-name.jpg" || got.Url != "/uploads/"+got.Filename {
				t.Fatalf("upload response metadata = %#v", got)
			}
			if filenames[got.Filename] {
				t.Fatalf("duplicate upload filename %q", got.Filename)
			}
			filenames[got.Filename] = true
			stored, err := os.ReadFile(filepath.Join(directory, got.Filename))
			if err != nil || !bytes.Equal(stored, image.content) {
				t.Fatal("uploaded content was not written to the configured directory")
			}
		})
	}

	invalid := []struct {
		name      string
		content   []byte
		field     string
		filename  string
		mime      string
		malformed bool
	}{
		{name: "spoofed mime", content: []byte("plain text"), field: "file", filename: "image.png", mime: "image/png"},
		{name: "jpeg signature only", content: []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}, field: "file", filename: "image.jpg", mime: "image/jpeg"},
		{name: "png signature only", content: []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, field: "file", filename: "image.png", mime: "image/png"},
		{name: "webp signature only", content: []byte("RIFF\x04\x00\x00\x00WEBPVP8 "), field: "file", filename: "image.webp", mime: "image/webp"},
		{name: "truncated jpeg", content: images[0].content[:len(images[0].content)/2], field: "file", filename: "truncated.jpg", mime: "image/jpeg"},
		{name: "truncated png", content: images[1].content[:len(images[1].content)/2], field: "file", filename: "truncated.png", mime: "image/png"},
		{name: "truncated webp", content: images[2].content[:len(images[2].content)/2], field: "file", filename: "truncated.webp", mime: "image/webp"},
		{name: "wrong field", content: images[0].content, field: "other", filename: "image.jpg", mime: "image/jpeg"},
		{name: "missing file", field: "", filename: "", mime: ""},
		{name: "oversized", content: append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{0x01}, upload.MaxFileSize)...), field: "file", filename: "big.jpg", mime: "image/jpeg"},
		{name: "malformed body", content: []byte("--boundary\r\nnot a header"), malformed: true},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			var response *httptest.ResponseRecorder
			if test.malformed {
				request := httptest.NewRequest(http.MethodPost, "/v1/admin/uploads", bytes.NewReader(test.content))
				request.Header.Set("Content-Type", "multipart/form-data; boundary=boundary")
				response = httptest.NewRecorder()
				router.ServeHTTP(response, request)
			} else {
				response = uploadRequest(t, router, test.content, test.field, test.filename, test.mime)
			}
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("upload status = %d, want 422; body=%s", response.Code, response.Body.Bytes())
			}
		})
	}
}

func encodeUploadTestImage(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 30, G: 140, B: 220, A: 255})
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

func uploadTestWebPImage(t *testing.T) []byte {
	t.Helper()
	content, err := base64.StdEncoding.DecodeString("UklGRrIBAABXRUJQVlA4TKUBAAAvSsAYAA8w//M///MfeJAkbXvaSG7m8Q3GfYSBJekwQztm/IcZlgwnmWImn2BK7aFmBtnVir6q//8VOkFE/xm4baTIu8c48ArEo6+B3zFKYln3pqClSCKX0begFTAXFOLXHSyF8cCNcZEG4OywuA4KVVfJCiArU7GAgJI8+lJP/OKMT/fBAjevg1cYB7YVkFuWga2lyPi5I0HFy5YTpWIHg0RZpkniRVW9odHAKOwosWuOGdxIyn2OvaCDvhg/we6TwadPBPbqBV58MsLmMJ8yZnOWk8SRz4N+QoyPL+MnamzMvcE1rHNEr91F9GKZPVUcS9w7PhhH36suB9qPeYb/oLk6cuTiJ0wOK3m5h1cKjW6EVZCYMK7dxcKCBdgP9HkKr9gkAO2P8GKZGWVdIAatQa+1IDpt6qyorVwdy01xdW8Jkfk6xjEXmVQQ+HQdFr6OKhIN34dXWq0+0qr6EJSCeeVLH9+gvGTLyqM65PQ44ihzlTXxQKjKbAvshXgir7Lil9w4L2bvMycmjQcqXaMCO6BlY28i+FOLzbfI1vEqxAhotocAAA==")
	if err != nil {
		t.Fatal("decode valid WebP test fixture")
	}
	return content
}

func uploadRequest(t *testing.T, router http.Handler, content []byte, field, filename, mime string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if field != "" {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="`+field+`"; filename="`+filename+`"`)
		if mime != "" {
			header.Set("Content-Type", mime)
		}
		part, err := writer.CreatePart(header)
		if err != nil {
			t.Fatal("create multipart image field")
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal("write multipart image field")
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal("close multipart body")
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/admin/uploads", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
