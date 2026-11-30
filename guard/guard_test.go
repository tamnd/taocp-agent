package guard

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The texts of the tests are written for the tests. They are not from the book.
const source = "A small garden grows tomatoes and beans in the summer, and the gardener waters the plants every morning before the heat of the day arrives over the hills."

func TestWords(t *testing.T) {
	got := Words(`The sum $\sum_{k=0}^n \binom{n}{k} = 2^n$ is Bob's; x y IS-clear.`)
	want := []string{"the", "sum", "is", "bobs", "is", "clear"}
	if !slices.Equal(got, want) {
		t.Errorf("Words = %q, want %q", got, want)
	}
}

func TestShingles(t *testing.T) {
	h, err := NewHasher([]byte("test key"))
	if err != nil {
		t.Fatal(err)
	}
	if hs := h.Shingles("too few words here"); hs != nil {
		t.Errorf("a text of 4 words has %d shingles", len(hs))
	}
	hs := h.Shingles(source)
	if len(hs) != len(Words(source))-Width+1 {
		t.Errorf("%d shingles for %d words", len(hs), len(Words(source)))
	}
	other, _ := NewHasher([]byte("other key"))
	if d := NewData(other.Shingles(source)); d.Matches(hs) != 0 {
		t.Error("two keys give the same hashes")
	}
	d := NewData(hs)
	copied := "Notes. " + "A SMALL garden grows tomatoes, and beans in the\nsummer and the gardener waters the plants every morning." + " More notes of my own."
	if m := d.Matches(h.Shingles(copied)); m <= MaxMatches {
		t.Errorf("a copied passage has %d matches, want more than %d", m, MaxMatches)
	}
	own := "My own words describe a vegetable plot with a watering plan, and they share no long run of words with the other text at all."
	if m := d.Matches(h.Shingles(own)); m != 0 {
		t.Errorf("a new text has %d matches", m)
	}
	if _, err := NewHasher(nil); err == nil {
		t.Error("NewHasher accepts an empty key")
	}
}

func TestFile(t *testing.T) {
	h, _ := NewHasher([]byte("test key"))
	d := NewData(append(h.Shingles(source), h.Shingles(source)...))
	var buf bytes.Buffer
	if _, err := d.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != len(Magic)+HashSize*d.Len() {
		t.Errorf("the file has %d bytes for %d hashes", buf.Len(), d.Len())
	}
	p := filepath.Join(t.TempDir(), "shingles.bin")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	back, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if back.Len() != d.Len() || back.Matches(h.Shingles(source)) != d.Len() {
		t.Error("the list read back is not the list written")
	}
	for name, body := range map[string][]byte{
		"magic":  []byte("XXXX12345"),
		"size":   append([]byte(Magic), 1, 2, 3),
		"order":  append([]byte(Magic), 9, 9, 9, 9, 9, 1, 1, 1, 1, 1),
		"repeat": append([]byte(Magic), 1, 1, 1, 1, 1, 1, 1, 1, 1, 1),
	} {
		bad := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(bad, body, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(bad); err == nil {
			t.Errorf("Read accepts a file with a bad %s", name)
		}
	}
}

func TestLines(t *testing.T) {
	h, _ := NewHasher([]byte("test key"))
	d := NewData(h.Shingles(source))
	text := "First line of my own.\nSecond line of my own.\n" + source + "\nLast line.\n"
	m, lines := d.Lines(h, text)
	if m != d.Len() || len(lines) != 1 || lines[0] != 3 {
		t.Errorf("Lines = %d, %v; want %d, [3]", m, lines, d.Len())
	}
}
