package image_test

import (
	"encoding/base64"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/songquanpeng/one-api/common/client"
	img "github.com/songquanpeng/one-api/common/image"

	"github.com/stretchr/testify/assert"
	_ "golang.org/x/image/webp"
)

type CountingReader struct {
	reader    io.Reader
	BytesRead int
}

func (r *CountingReader) Read(p []byte) (n int, err error) {
	n, err = r.reader.Read(p)
	r.BytesRead += n
	return n, err
}

type imageFixture struct {
	name       string
	format     string
	mimeType   string
	width      int
	height     int
	base64Data string
}

func (f imageFixture) bytes(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(f.base64Data)
	if err != nil {
		t.Fatalf("failed to decode base64 fixture %s: %v", f.name, err)
	}
	return data
}

func (f imageFixture) dataURL() string {
	return "data:" + f.mimeType + ";base64," + f.base64Data
}

var fixtures = []imageFixture{
	{
		name:       "gif",
		format:     "gif",
		mimeType:   "image/gif",
		width:      7,
		height:     5,
		base64Data: "R0lGODlhBwAFAPAAAP8AAP///yH5BAAAAAAALAAAAAAHAAUAAAIFhI+puwUAOw==",
	},
	{
		name:       "jpeg",
		format:     "jpeg",
		mimeType:   "image/jpeg",
		width:      7,
		height:     5,
		base64Data: "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAMCAgICAgMCAgIDAwMDBAYEBAQEBAgGBgUGCQgKCgkICQkKDA8MCgsOCwkJDRENDg8QEBEQCgwSExIQEw8QEBD/2wBDAQMDAwQDBAgEBAgQCwkLEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBD/wAARCAAFAAcDAREAAhEBAxEB/8QAFAABAAAAAAAAAAAAAAAAAAAACP/EABQQAQAAAAAAAAAAAAAAAAAAAAD/xAAVAQEBAAAAAAAAAAAAAAAAAAAHCf/EABQRAQAAAAAAAAAAAAAAAAAAAAD/2gAMAwEAAhEDEQA/ADoDFU3/2Q==",
	},
	{
		name:       "png",
		format:     "png",
		mimeType:   "image/png",
		width:      7,
		height:     5,
		base64Data: "iVBORw0KGgoAAAANSUhEUgAAAAcAAAAFAQMAAACzVGSbAAAAIGNIUk0AAHomAACAhAAA+gAAAIDoAAB1MAAA6mAAADqYAAAXcJy6UTwAAAAGUExURf8AAP///0EdNBEAAAABYktHRAH/Ai3eAAAAB3RJTUUH6gUVBQYHGtlKVwAAACV0RVh0ZGF0ZTpjcmVhdGUAMjAyNi0wNS0yMVQwNTowNjowNyswMDowMO8lTUQAAAAldEVYdGRhdGU6bW9kaWZ5ADIwMjYtMDUtMjFUMDU6MDY6MDcrMDA6MDCeePX4AAAAKHRFWHRkYXRlOnRpbWVzdGFtcAAyMDI2LTA1LTIxVDA1OjA2OjA3KzAwOjAwyW3UJwAAAAtJREFUCNdjYIABAAAKAAHn+Nr6AAAAAElFTkSuQmCC",
	},
	{
		name:       "webp",
		format:     "webp",
		mimeType:   "image/webp",
		width:      7,
		height:     5,
		base64Data: "UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoHAAUAAgA0JaACdLoB+AADsAD+8MQL/yC5YXXI1/8gP+QH/ID/+PIAAAA=",
	},
}

func TestMain(m *testing.M) {
	client.Init()
	m.Run()
}

func TestDecode(t *testing.T) {
	for _, fixture := range fixtures {
		t.Run("Decode:"+fixture.format, func(t *testing.T) {
			reader := &CountingReader{reader: strings.NewReader(string(fixture.bytes(t)))}
			decodedImage, format, err := image.Decode(reader)
			assert.NoError(t, err)
			if err != nil {
				return
			}

			size := decodedImage.Bounds().Size()
			assert.Equal(t, fixture.format, format)
			assert.Equal(t, fixture.width, size.X)
			assert.Equal(t, fixture.height, size.Y)
			assert.Positive(t, reader.BytesRead)
		})
	}

	for _, fixture := range fixtures {
		t.Run("DecodeConfig:"+fixture.format, func(t *testing.T) {
			reader := &CountingReader{reader: strings.NewReader(string(fixture.bytes(t)))}
			config, format, err := image.DecodeConfig(reader)
			assert.NoError(t, err)
			assert.Equal(t, fixture.format, format)
			assert.Equal(t, fixture.width, config.Width)
			assert.Equal(t, fixture.height, config.Height)
			assert.Positive(t, reader.BytesRead)
		})
	}
}

func TestBase64(t *testing.T) {
	for _, fixture := range fixtures {
		t.Run("Decode:"+fixture.format, func(t *testing.T) {
			body := base64.NewDecoder(base64.StdEncoding, strings.NewReader(fixture.base64Data))
			reader := &CountingReader{reader: body}
			decodedImage, format, err := image.Decode(reader)
			assert.NoError(t, err)
			if err != nil {
				return
			}

			size := decodedImage.Bounds().Size()
			assert.Equal(t, fixture.format, format)
			assert.Equal(t, fixture.width, size.X)
			assert.Equal(t, fixture.height, size.Y)
			assert.Positive(t, reader.BytesRead)
		})
	}

	for _, fixture := range fixtures {
		t.Run("DecodeConfig:"+fixture.format, func(t *testing.T) {
			body := base64.NewDecoder(base64.StdEncoding, strings.NewReader(fixture.base64Data))
			reader := &CountingReader{reader: body}
			config, format, err := image.DecodeConfig(reader)
			assert.NoError(t, err)
			assert.Equal(t, fixture.format, format)
			assert.Equal(t, fixture.width, config.Width)
			assert.Equal(t, fixture.height, config.Height)
			assert.Positive(t, reader.BytesRead)
		})
	}
}

func TestGetImageSize(t *testing.T) {
	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodHead {
					w.Header().Set("Content-Type", fixture.mimeType)
					return
				}
				w.Header().Set("Content-Type", fixture.mimeType)
				_, _ = w.Write(fixture.bytes(t))
			}))
			defer server.Close()

			width, height, err := img.GetImageSize(server.URL)
			assert.NoError(t, err)
			assert.Equal(t, fixture.width, width)
			assert.Equal(t, fixture.height, height)
		})
	}
}

func TestGetImageSizeFromBase64(t *testing.T) {
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			width, height, err := img.GetImageSizeFromBase64(fixture.base64Data)
			assert.NoError(t, err)
			assert.Equal(t, fixture.width, width)
			assert.Equal(t, fixture.height, height)
		})
	}
}

func TestGetImageSizeFromDataURL(t *testing.T) {
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			width, height, err := img.GetImageSize(fixture.dataURL())
			assert.NoError(t, err)
			assert.Equal(t, fixture.width, width)
			assert.Equal(t, fixture.height, height)
		})
	}
}
