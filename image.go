package pushover

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/httpclient"
)

// image is an attachment: its contents, file name and content type.
type image struct {
	contents          []byte
	name, contentType string
}

// downloadTimeout is how long a whole image download may take.
const downloadTimeout = 30 * time.Second

// attachment reads the image at path, a file or an http or https URL, and
// reports false when it can't be read, is larger than ImageSizeLimit or isn't
// an image, as PHP's getImageData returns null. A relative path is read from
// the application's base path. Like PHP's empty(), it skips "" and "0".
//
// The only error is httpclient.ErrNotFaked, so that a test whose HTTP fake
// doesn't answer the download fails instead of sending without the image.
func attachment(ctx context.Context, path string) (image, bool, error) {
	if path == "" || path == "0" {
		return image{}, false, nil
	}
	var contents []byte
	if file := localFile(ctx, path); file != "" {
		contents = readFile(file)
	} else {
		var err error
		if contents, err = download(ctx, path); err != nil {
			return image{}, false, err
		}
	}
	if contents == nil {
		return image{}, false, nil
	}
	contentType := imageType(contents)
	if contentType == "" {
		return image{}, false, nil
	}

	return image{contents: contents, name: basename(path), contentType: contentType}, true, nil
}

// localFile returns the file at path, or "" when it isn't a file on disk.
func localFile(ctx context.Context, path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(config.From(ctx).App.BasePath, path)
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}

	return path
}

// readFile returns the file's contents, reading at most one byte past the
// limit, since a file can grow after its size is checked and some files report
// a size of 0.
func readFile(path string) []byte {
	if info, err := os.Stat(path); err != nil || info.Size() > ImageSizeLimit {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	return readLimited(f)
}

// download returns the image at rawURL, streamed and abandoned as soon as it
// passes the size limit or the download takes longer than downloadTimeout.
// It returns an error only for httpclient.ErrNotFaked.
func download(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	res, err := httpclient.Stream(ctx, http.MethodGet, rawURL)
	if errors.Is(err, httpclient.ErrNotFaked) {
		return nil, err
	}
	if err != nil {
		return nil, nil
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 || res.ContentLength > ImageSizeLimit {
		return nil, nil
	}

	return readLimited(res.Body), nil
}

func readLimited(r io.Reader) []byte {
	contents, err := io.ReadAll(io.LimitReader(r, ImageSizeLimit+1))
	if err != nil || len(contents) > ImageSizeLimit {
		return nil
	}

	return contents
}

// basename returns the file name as PHP's basename does: after the last /,
// or also \ on Windows.
func basename(path string) string {
	separators := "/"
	if runtime.GOOS == "windows" {
		separators = `/\`
	}
	trimmed := strings.TrimRight(path, separators)
	if i := strings.LastIndexAny(trimmed, separators); i >= 0 {
		return trimmed[i+1:]
	}

	return trimmed
}

// imageType returns the content type of an image from its first bytes, for
// the types PHP's exif_imagetype recognizes by signature, or "" when the
// contents aren't one of them. WBMP and XBM, which exif_imagetype guesses
// without a signature, aren't recognized.
func imageType(contents []byte) string {
	starts := func(signature string) bool { return bytes.HasPrefix(contents, []byte(signature)) }
	switch {
	case starts("GIF"):
		return "image/gif"
	case starts("\xff\xd8\xff"):
		return "image/jpeg"
	case starts("\x89PNG\r\n\x1a\n"):
		return "image/png"
	case starts("FWS"), starts("CWS"):
		return "application/x-shockwave-flash"
	case starts("8BPS"):
		return "image/psd"
	case starts("BM"):
		return "image/bmp"
	case starts("\xff\x4f\xff"):
		return "application/octet-stream"
	case starts("II\x2a\x00"), starts("MM\x00\x2a"):
		return "image/tiff"
	case starts("\x00\x00\x00\x0cjP  \x0d\x0a\x87\x0a"):
		return "image/jp2"
	case starts("FORM"):
		return "image/iff"
	case starts("\x00\x00\x01\x00"):
		return "image/vnd.microsoft.icon"
	case starts("RIFF") && len(contents) >= 12 && string(contents[8:12]) == "WEBP":
		return "image/webp"
	case isAVIF(contents):
		return "image/avif"
	}

	return ""
}

// isAVIF reports whether contents start with an ISO BMFF ftyp box whose
// brands include AVIF.
func isAVIF(contents []byte) bool {
	if len(contents) < 16 || string(contents[4:8]) != "ftyp" {
		return false
	}
	end := int(min(binary.BigEndian.Uint32(contents[0:4]), uint32(len(contents))))
	if end < 16 {
		return false
	}
	brand := func(b []byte) bool { return string(b) == "avif" || string(b) == "avis" }
	if brand(contents[8:12]) {
		return true
	}
	for i := 16; i+4 <= end; i += 4 {
		if brand(contents[i : i+4]) {
			return true
		}
	}

	return false
}
