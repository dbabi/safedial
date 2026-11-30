package hack

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func pixels(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return img
}

// TestMascotReproducible: hack/mascot.py draws the committed mascot files. PNGs compare by pixel, since zlib versions
// may compress the same pixels differently; text files by byte.
func TestMascotReproducible(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	dir := t.TempDir()
	if out, err := exec.Command(py, "-I", "mascot.py", dir).CombinedOutput(); err != nil {
		t.Fatalf("mascot.py: %v\n%s", err, out)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) == 0 {
		t.Fatal("mascot.py wrote nothing")
	}
	for _, f := range files {
		name := filepath.Base(f)
		committed := filepath.Join("..", "mascot", name)
		if filepath.Ext(name) != ".png" {
			got, _ := os.ReadFile(f)
			want, err := os.ReadFile(committed)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("mascot/%s differs from what hack/mascot.py draws; rerun it and commit", name)
			}
			continue
		}
		got, want := pixels(t, f), pixels(t, committed)
		if got.Bounds() != want.Bounds() {
			t.Errorf("mascot/%s: size %v, the script draws %v", name, want.Bounds(), got.Bounds())
			continue
		}
		b := got.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if got.At(x, y) != want.At(x, y) {
					t.Errorf("mascot/%s: pixel (%d,%d) differs from what hack/mascot.py draws; rerun it and commit", name, x, y)
					y = b.Max.Y
					break
				}
			}
		}
	}
}
