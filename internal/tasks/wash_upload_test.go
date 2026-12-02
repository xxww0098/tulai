package tasks

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/prompts"
)

type inspectUploadStrategy struct {
	submitStrategy
	upload func([]string) error
}

func (s *inspectUploadStrategy) UploadFiles(_ *cdp.Session, paths []string) error {
	return s.upload(paths)
}

func TestCatalogWashRespectsCustomInstructions(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 240, 240))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for i := range 6 {
		top := image.Pt(12+70*(i%3), 12+85*(i/3))
		draw.Draw(img, image.Rect(0, 0, 50, 60).Add(top), image.Black, image.Point{}, draw.Src)
	}
	var body bytes.Buffer
	if err := png.Encode(&body, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "选款.png")
	if err := os.WriteFile(path, body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{prompts.JimengWashPrompt, "按原样保留整套选款"} {
		paths, cleanup, err := prepareWashUploads(&Task{Images: []string{path}, Prompt: prompt})
		if err != nil {
			t.Fatal(err)
		}
		changed := paths[0] != path
		cleanup()
		if changed != (prompt == prompts.JimengWashPrompt) {
			t.Fatalf("prompt %q changed attachment=%v", prompt, changed)
		}
	}
}

func TestSubmitWashCropsOnlyBorderedAttachments(t *testing.T) {
	var sources []string
	var originals [][]byte
	for _, left := range []int{16, 0, 24} {
		img := image.NewRGBA(image.Rect(0, 0, 96, 128))
		draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(left, 0, 96, 128), image.NewUniform(color.RGBA{32, 64, 96, 255}), image.Point{}, draw.Src)
		var enc bytes.Buffer
		if err := jpeg.Encode(&enc, img, nil); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "reference.jpg")
		if err := os.WriteFile(p, enc.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, p)
		originals = append(originals, enc.Bytes())
	}
	uploadErr := errors.New("upload failed")
	for _, tc := range []struct {
		name string
		opts Options
		err  error
	}{
		{"wash", Options{Wash: true}, nil},
		{"failed wash", Options{Wash: true}, uploadErr},
		{"free generation", Options{}, nil},
		{"fission", Options{Fission: true}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := &Task{Images: slices.Clone(sources), Platform: "即梦"}
			var uploaded []string
			s := &inspectUploadStrategy{upload: func(paths []string) error {
				uploaded = slices.Clone(paths)
				if len(paths) != 3 || paths[0] == paths[2] {
					t.Fatalf("missing or colliding attachments: %v", paths)
				}
				for i, path := range paths {
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if !tc.opts.Wash || i == 1 {
						if path != sources[i] || !bytes.Equal(data, originals[i]) {
							t.Fatalf("attachment %d was changed", i)
						}
						continue
					}
					cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
					if err != nil || format != "png" || cfg.Width != []int{80, 96, 72}[i] || cfg.Height != 128 {
						t.Fatalf("attachment %d: %v, %s, %v", i, cfg, format, err)
					}
				}
				return tc.err
			}}
			err := (&Engine{opts: tc.opts}).submitOnce(task, s, nil)
			if !errors.Is(err, tc.err) || len(uploaded) != 3 || !slices.Equal(task.Images, sources) {
				t.Fatalf("submit err %v, uploaded %v, source paths %v", err, uploaded, task.Images)
			}
			for i, path := range sources {
				data, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(data, originals[i]) {
					t.Fatalf("source %d changed: %v", i, err)
				}
				if uploaded[i] != path {
					if _, err := os.Stat(filepath.Dir(uploaded[i])); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("temporary attachment remains: %v", err)
					}
				}
			}
		})
	}
}
