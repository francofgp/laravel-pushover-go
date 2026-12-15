package pushover

import (
	"runtime"
	"testing"
)

func TestItRecognizesTheImageSignatures(t *testing.T) {
	for contents, want := range map[string]string{
		"GIF89a...":                            "image/gif",
		"\xff\xd8\xff\xe0...":                  "image/jpeg",
		"\x89PNG\r\n\x1a\n....":                "image/png",
		"FWS...":                               "application/x-shockwave-flash",
		"CWS...":                               "application/x-shockwave-flash",
		"8BPS...":                              "image/psd",
		"BM....":                               "image/bmp",
		"\xff\x4f\xff\x51":                     "application/octet-stream",
		"II\x2a\x00....":                       "image/tiff",
		"MM\x00\x2a....":                       "image/tiff",
		"\x00\x00\x00\x0cjP  \x0d\x0a\x87\x0a": "image/jp2",
		"FORM....ILBM":                         "image/iff",
		"\x00\x00\x01\x00....":                 "image/vnd.microsoft.icon",
		"RIFF\x00\x00\x00\x00WEBPVP8 ":         "image/webp",
		"\x00\x00\x00\x1cftypavif\x00\x00\x00\x00avifmif1miaf": "image/avif",
		"\x00\x00\x00\x18ftypmif1\x00\x00\x00\x00avifmiaf":     "image/avif",
	} {
		if got := imageType([]byte(contents)); got != want {
			t.Errorf("imageType(%q) = %q, want %q", contents, got, want)
		}
	}
}

func TestItRejectsOtherFiles(t *testing.T) {
	for _, contents := range []string{
		"%PDF-1.7",
		"hello",
		"",
		"RIFF\x00\x00\x00\x00WAVEfmt ",
		"RIFF",
		"\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp41",
		"\x00\x00\x00\x08ftypavif",
		"\x00\x00\x00\x0cftypmif1\x00\x00\x00\x00avif",
	} {
		if got := imageType([]byte(contents)); got != "" {
			t.Errorf("imageType(%q) = %q, want none", contents, got)
		}
	}
}

func TestItTakesTheBaseNameLikePHP(t *testing.T) {
	windows := `C:\images\photo.png`
	if runtime.GOOS == "windows" {
		windows = "photo.png"
	}
	for path, want := range map[string]string{
		"/var/images/photo.png":              "photo.png",
		"https://example.com/a/b.jpg?size=2": "b.jpg?size=2",
		"photo.png":                          "photo.png",
		"images/":                            "images",
		"/":                                  "",
		`C:\images\photo.png`:                windows,
	} {
		if got := basename(path); got != want {
			t.Errorf("basename(%q) = %q, want %q", path, got, want)
		}
	}
}
