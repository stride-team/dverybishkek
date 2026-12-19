// Package media is the image pipeline: signature check, EXIF auto-rotation, metadata removal
// (by re-encoding), average colour, AVIF + WebP variants and an untouched original.
package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/disintegration/imaging"
	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
	_ "golang.org/x/image/webp"

	"gaus/api/internal/model"
)

var Widths = []int{320, 480, 640, 800, 1080, 1440, 1920}

const (
	MaxBytes    = 20 << 20
	MaxPixels   = 40_000_000
	webpQuality = 80
	avifQuality = 58
	avifSpeed   = 8
	// AVIFMaxWidth caps AVIF encoding; measured at 1920 px it stays well under 8 s (see docs/API.md).
	AVIFMaxWidth = 1920
)

var (
	ErrUnsupported = errors.New("Допустимы только JPEG, PNG и WebP")
	ErrTooBig      = errors.New("Файл больше 20 МБ")
	ErrTooManyPx   = errors.New("Изображение больше 40 мегапикселей")
	ErrCorrupt     = errors.New("Не удалось прочитать изображение")
)

type Result struct {
	SHA      string
	Dir      string // directory name under MEDIA_DIR (first 32 hex of sha)
	Width    int
	Height   int
	Color    string
	Src      string
	Original string // path of the stored original, relative to MEDIA_DIR
	Variants []model.MediaVariant
	WebPTime map[int]time.Duration
	AVIFTime map[int]time.Duration
}

type Processor struct {
	Dir     string
	Workers int
}

// Sniff returns the file extension by signature (not by the declared type).
func Sniff(b []byte) (string, bool) {
	switch {
	case len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "jpg", true
	case len(b) > 8 && bytes.Equal(b[:8], []byte("\x89PNG\r\n\x1a\n")):
		return "png", true
	case len(b) > 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "webp", true
	}
	return "", false
}

func DirFor(sha string) string { return sha[:32] }

func (p *Processor) Process(data []byte) (*Result, error) {
	if len(data) > MaxBytes {
		return nil, ErrTooBig
	}
	ext, ok := Sniff(data)
	if !ok {
		return nil, ErrUnsupported
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, ErrCorrupt
	}
	if cfg.Width*cfg.Height > MaxPixels {
		return nil, ErrTooManyPx
	}
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, ErrCorrupt
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	dir := DirFor(sha)
	ow, oh := img.Bounds().Dx(), img.Bounds().Dy()

	r := &Result{SHA: sha, Dir: dir, Width: ow, Height: oh, WebPTime: map[int]time.Duration{}, AVIFTime: map[int]time.Duration{}}
	r.Color = averageColor(img)

	outDir := filepath.Join(p.Dir, dir)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	origRel := filepath.Join("_orig", sha+"."+ext)
	if err := writeAtomic(filepath.Join(p.Dir, origRel), data); err != nil {
		return nil, err
	}
	r.Original = origRel

	var widths []int
	for _, w := range Widths {
		if w <= ow {
			widths = append(widths, w)
		}
	}
	if len(widths) == 0 {
		widths = []int{ow}
	}
	base := img
	if maxw := widths[len(widths)-1]; ow > maxw {
		base = imaging.Resize(img, maxw, 0, imaging.Lanczos)
	}
	img = nil

	type job struct {
		w   int
		fmt string
	}
	var jobs []job
	for _, w := range widths {
		jobs = append(jobs, job{w, "webp"})
		if w <= AVIFMaxWidth {
			jobs = append(jobs, job{w, "avif"})
		}
	}
	// biggest first so the slow ones start early
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].w > jobs[j].w })

	resized := map[int]image.Image{}
	for _, w := range widths {
		if base.Bounds().Dx() == w {
			resized[w] = base
		} else {
			resized[w] = imaging.Resize(base, w, 0, imaging.Lanczos)
		}
	}

	workers := p.Workers
	if workers <= 0 {
		workers = 3
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	ch := make(chan job)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				im := resized[j.w]
				var buf bytes.Buffer
				start := time.Now()
				var err error
				if j.fmt == "webp" {
					err = webp.Encode(&buf, im, webp.Options{Quality: webpQuality, Method: 4})
				} else {
					err = avif.Encode(&buf, im, avif.Options{Quality: avifQuality, QualityAlpha: avifQuality, Speed: avifSpeed})
				}
				if err == nil {
					err = writeAtomic(filepath.Join(outDir, fmt.Sprintf("%d.%s", j.w, j.fmt)), buf.Bytes())
				}
				el := time.Since(start)
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = fmt.Errorf("кодирование %s %d: %w", j.fmt, j.w, err)
				}
				if j.fmt == "webp" {
					r.WebPTime[j.w] = el
				} else {
					r.AVIFTime[j.w] = el
				}
				mu.Unlock()
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	for _, w := range widths {
		h := int(float64(oh)*float64(w)/float64(ow) + 0.5)
		if h < 1 {
			h = 1
		}
		if w <= AVIFMaxWidth {
			r.Variants = append(r.Variants, model.MediaVariant{Width: w, Height: h, Format: "avif", URL: fmt.Sprintf("/media/%s/%d.avif", dir, w)})
		}
		r.Variants = append(r.Variants, model.MediaVariant{Width: w, Height: h, Format: "webp", URL: fmt.Sprintf("/media/%s/%d.webp", dir, w)})
	}
	r.Src = fmt.Sprintf("/media/%s/%d.webp", dir, widths[len(widths)-1])
	return r, nil
}

func averageColor(img image.Image) string {
	px := imaging.Resize(img, 1, 1, imaging.Box)
	c := px.NRGBAAt(0, 0)
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
