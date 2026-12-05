package flac

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func Test_padTrackNumber(t *testing.T) {
	for in, want := range map[string]string{"3": "03", "3/12": "03/12", "12": "12", "A1": "A1"} {
		if got := padTrackNumber(in); got != want {
			t.Errorf("padTrackNumber(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeTag(t *testing.T) {
	for in, want := range map[string]string{"%a": "ARTIST", "%aa": "ALBUMARTIST", "artist": "ARTIST", "Title": "TITLE"} {
		got, err := NormalizeTag(in)
		if err != nil || got != want {
			t.Errorf("NormalizeTag(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeTag("%zz"); err == nil {
		t.Errorf("expected error for unknown short tag")
	}
}

// copyFixture copies a test flac into a temp dir, skipping the test if metaflac is unavailable.
func copyFixture(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("metaflac"); err != nil {
		t.Skip("metaflac not installed")
	}
	src, err := os.Open("../../test/flacs/tests_populated.flac")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	dst := filepath.Join(t.TempDir(), "test.flac")
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, src); err != nil {
		t.Fatal(err)
	}
	_ = out.Close()
	return dst
}

func TestFetchMetadata_normalizesCaseAndMultiValues(t *testing.T) {
	file := copyFixture(t)
	if out, err := exec.Command("metaflac", "--remove-tag=ARTIST", "--remove-tag=TRACKNUMBER", "--set-tag=artist=One", "--set-tag=Artist=Two", "--set-tag=TRACKNUMBER=3/12", file).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	got, err := FetchMetadata(file, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got["ARTIST"] != "One; Two" {
		t.Errorf("ARTIST = %q", got["ARTIST"])
	}
	if _, found := got["artist"]; found {
		t.Errorf("lower case tag name leaked")
	}
	if got["TRACKNUMBER"] != "03/12" {
		t.Errorf("TRACKNUMBER = %q", got["TRACKNUMBER"])
	}
}

func TestSetMetadata(t *testing.T) {
	file := copyFixture(t)

	if err := SetMetadata(file, map[string]string{"%a": "New Artist", "genre": ""}, false); err != nil {
		t.Fatal(err)
	}
	got, err := FetchMetadata(file, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got["ARTIST"] != "New Artist" {
		t.Errorf("ARTIST = %q", got["ARTIST"])
	}
	if _, found := got["GENRE"]; found {
		t.Errorf("GENRE should have been deleted")
	}
	if got["ALBUM"] != "Album" {
		t.Errorf("unrelated tag changed: ALBUM = %q", got["ALBUM"])
	}

	if err := SetMetadata(file, map[string]string{"FOO": "bar"}, false); err == nil {
		t.Errorf("expected unknown tag to be refused")
	}
}

func TestSetPicture(t *testing.T) {
	file := copyFixture(t)

	if err := SetPicture(file, "../../test/flacs/album/paprika.jpg"); err != nil {
		t.Fatal(err)
	}
	images, err := GetFlacImages(file)
	if err != nil || len(images) != 1 {
		t.Fatalf("expected one picture, got %d (%v)", len(images), err)
	}

	// an invalid picture must fail and keep the existing picture
	notAnImage := filepath.Join(t.TempDir(), "x.jpg")
	_ = os.WriteFile(notAnImage, []byte("nope"), 0o644)
	if err := SetPicture(file, notAnImage); err == nil {
		t.Errorf("expected error for invalid image")
	}
	if images, _ := GetFlacImages(file); len(images) != 1 {
		t.Errorf("existing picture was lost")
	}
	if entries, _ := os.ReadDir(filepath.Dir(file)); len(entries) != 1 {
		t.Errorf("temporary file left behind: %v", entries)
	}
}
