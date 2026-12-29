package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// jpegWithOrientation encodes a w×h JPEG and inserts an EXIF block with the
// given orientation and a fake GPS marker string.
func jpegWithOrientation(t *testing.T, w, h, o int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	// TIFF: little endian, IFD at 8, one entry: orientation (SHORT).
	tiff := []byte("II*\x00\x08\x00\x00\x00")
	entry := make([]byte, 2+12+4)
	binary.LittleEndian.PutUint16(entry[0:], 1)
	binary.LittleEndian.PutUint16(entry[2:], 0x0112)
	binary.LittleEndian.PutUint16(entry[4:], 3)
	binary.LittleEndian.PutUint32(entry[6:], 1)
	binary.LittleEndian.PutUint16(entry[10:], uint16(o))
	tiff = append(tiff, entry...)
	tiff = append(tiff, []byte("GPSSECRET")...)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(seg)+2))
	app1 = append(app1, seg...)
	b := buf.Bytes()
	return append(append(append([]byte{}, b[:2]...), app1...), b[2:]...)
}

func TestProcessJPEGOrientationResizeAndStrip(t *testing.T) {
	in := jpegWithOrientation(t, 3000, 1000, 6)
	if exifOrientation(in) != 6 {
		t.Fatal("test image has no orientation")
	}
	out, ext, err := Process(in)
	if err != nil {
		t.Fatal(err)
	}
	if ext != ".jpg" {
		t.Errorf("ext %s", ext)
	}
	if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("GPSSECRET")) {
		t.Error("metadata not stripped")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 800 || cfg.Height != 2400 {
		t.Errorf("size %dx%d, want 800x2400 (resized and rotated)", cfg.Width, cfg.Height)
	}
}

func TestProcessPNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 20))
	var buf bytes.Buffer
	png.Encode(&buf, img)
	out, ext, err := Process(buf.Bytes())
	if err != nil || ext != ".png" {
		t.Fatalf("ext %s err %v", ext, err)
	}
	cfg, _, _ := image.DecodeConfig(bytes.NewReader(out))
	if cfg.Width != 10 || cfg.Height != 20 {
		t.Errorf("size %dx%d", cfg.Width, cfg.Height)
	}
}

func TestProcessRejects(t *testing.T) {
	heic := append([]byte{0, 0, 0, 24}, []byte("ftypheic0000")...)
	if _, _, err := Process(heic); err != ErrHEIC {
		t.Errorf("heic: %v", err)
	}
	if _, _, err := Process([]byte("<svg></svg>")); err != ErrUnsupported {
		t.Errorf("svg: %v", err)
	}
	// A JPEG extension does not matter: the bytes are sniffed.
	if _, _, err := Process([]byte("GIF89a......")); err != ErrUnsupported {
		t.Errorf("gif: %v", err)
	}
}

func TestSlugifyAndFreeName(t *testing.T) {
	cases := map[string]string{"IMG_4021": "img-4021", "Plaça de la Vila": "placa-de-la-vila", "---": "image", "Col·legi Ñu": "collegi-nu"}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "photo.jpg"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "photo-2.jpg"), nil, 0o644)
	if got := FreeName(dir, "Photo.JPEG", ".jpg"); got != "photo-3.jpg" {
		t.Errorf("got %s", got)
	}
}
