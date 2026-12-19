package media

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/disintegration/imaging"
)

func demoPhoto(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../../demo/media/gran-exterior.jpg")
	if err != nil {
		t.Skip("demo photo not available:", err)
	}
	return b
}

func TestSniffAndRejects(t *testing.T) {
	p := &Processor{Dir: t.TempDir()}
	if _, err := p.Process([]byte("hello, I am not an image")); err != ErrUnsupported {
		t.Fatalf("text: %v", err)
	}
	if _, err := p.Process([]byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>")); err != ErrUnsupported {
		t.Fatalf("svg: %v", err)
	}
	if _, err := p.Process(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{1}, 50)...)); err != ErrCorrupt {
		t.Fatalf("corrupt jpeg: %v", err)
	}
	if _, err := p.Process(make([]byte, MaxBytes+1)); err != ErrTooBig {
		t.Fatalf("big: %v", err)
	}
	// declared 41 MP png header: signature + IHDR only is enough for DecodeConfig
	var hdr bytes.Buffer
	hdr.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 7000)
	binary.BigEndian.PutUint32(ihdr[4:], 6000)
	ihdr[8], ihdr[9] = 8, 2
	binary.Write(&hdr, binary.BigEndian, uint32(13))
	hdr.WriteString("IHDR")
	hdr.Write(ihdr)
	crc := crc32.NewIEEE()
	crc.Write([]byte("IHDR"))
	crc.Write(ihdr)
	binary.Write(&hdr, binary.BigEndian, crc.Sum32())
	if _, err := p.Process(hdr.Bytes()); err != ErrTooManyPx {
		t.Fatalf("42 MP: %v", err)
	}
}

func TestProcessDemoPhoto(t *testing.T) {
	dir := t.TempDir()
	p := &Processor{Dir: dir}
	r, err := p.Process(demoPhoto(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Width != 583 || r.Height != 887 {
		t.Fatalf("size %dx%d", r.Width, r.Height)
	}
	if !regexp.MustCompile(`^#[0-9A-F]{6}$`).MatchString(r.Color) {
		t.Fatalf("color %q", r.Color)
	}
	// widths never exceed the original: 320 and 480 only
	got := map[int]map[string]bool{}
	for _, v := range r.Variants {
		if v.Width > r.Width {
			t.Fatalf("upscaled variant %d", v.Width)
		}
		if got[v.Width] == nil {
			got[v.Width] = map[string]bool{}
		}
		got[v.Width][v.Format] = true
		if _, err := os.Stat(filepath.Join(dir, strings.TrimPrefix(v.URL, "/media/"))); err != nil {
			t.Fatalf("variant file missing: %v", err)
		}
	}
	if len(got) != 2 || !got[320]["avif"] || !got[480]["webp"] {
		t.Fatalf("variants: %v", got)
	}
	if r.Src != "/media/"+r.Dir+"/480.webp" {
		t.Fatalf("src %s", r.Src)
	}
	if _, err := os.Stat(filepath.Join(dir, r.Original)); err != nil {
		t.Fatalf("original not stored: %v", err)
	}
}

// jpegWithOrientation inserts an EXIF APP1 segment with the given orientation after SOI.
func jpegWithOrientation(t *testing.T, w, h, orient int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")
	exif[len("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01")+1] = byte(orient)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(exif)+2))
	seg = append(seg, exif...)
	b := buf.Bytes()
	return append(append(append([]byte{}, b[:2]...), seg...), b[2:]...)
}

func TestAutoRotate(t *testing.T) {
	p := &Processor{Dir: t.TempDir()}
	r, err := p.Process(jpegWithOrientation(t, 400, 200, 6)) // 90° CW: becomes portrait
	if err != nil {
		t.Fatal(err)
	}
	if r.Width != 200 || r.Height != 400 {
		t.Fatalf("EXIF orientation not applied: %dx%d", r.Width, r.Height)
	}
	// stripped output must not carry EXIF
	b, _ := os.ReadFile(filepath.Join(p.Dir, r.Dir, "320.webp"))
	if bytes.Contains(b, []byte("Exif")) {
		t.Fatal("metadata left in output")
	}
}

// TestTimings measures a realistic upload (4000×3000 photo-like image). It logs, and fails only above the 8 s AVIF budget.
func TestTimings(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	src, err := imaging.Decode(bytes.NewReader(demoPhoto(t)))
	if err != nil {
		t.Fatal(err)
	}
	big := imaging.Fill(src, 4000, 3000, imaging.Center, imaging.Lanczos)
	rng := rand.New(rand.NewSource(1))
	n := image.NewNRGBA(big.Bounds())
	copy(n.Pix, big.Pix)
	for i := 0; i < len(n.Pix); i += 4 { // sensor-like noise so the encoder has real work
		d := rng.Intn(9) - 4
		for c := 0; c < 3; c++ {
			v := int(n.Pix[i+c]) + d
			if v < 0 {
				v = 0
			} else if v > 255 {
				v = 255
			}
			n.Pix[i+c] = uint8(v)
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, n, &jpeg.Options{Quality: 88})
	t.Logf("input: 4000x3000 JPEG, %d KB", buf.Len()/1024)
	p := &Processor{Dir: t.TempDir()}
	start := time.Now()
	r, err := p.Process(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	total := time.Since(start)
	for _, w := range Widths {
		t.Logf("w=%4d webp=%v avif=%v", w, r.WebPTime[w].Round(time.Millisecond), r.AVIFTime[w].Round(time.Millisecond))
	}
	t.Logf("total (3 workers) = %v", total.Round(time.Millisecond))
	if d := r.AVIFTime[1920]; d > 8*time.Second {
		t.Fatalf("AVIF 1920 took %v (> 8 s): limit AVIF to 1080 px", d)
	}
}
