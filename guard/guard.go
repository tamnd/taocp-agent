// Package guard is the leak guard of spec 08.6. It finds text of the book in the files of a public repository.
//
// The owner builds a list of hashes from the private book text: the text is cut into words, each run of 10 words (a shingle) is hashed with HMAC-SHA256 under a secret key, and the first 5 bytes of each hash are kept. The list is public, because a hash under a secret key tells nothing about the text. CI hashes each shingle of a changed file with the same key and counts the hashes that are in the list. A file with more than MaxMatches matches fails.
//
// The guard does not stop a person who wants to leak. It stops an agent that copies a sentence from its context.
package guard

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"
)

const (
	// Width is the number of words of a shingle.
	Width = 10
	// HashSize is the number of bytes of a hash that the list keeps.
	HashSize = 5
	// MaxMatches is the number of matches that a file may have. One or two matches can come from a common phrase or from a collision of the hashes.
	MaxMatches = 2
	// Magic starts the file of the list.
	Magic = "TGD1"
)

// Words returns the words of a text, in the form that the guard hashes. It removes the LaTeX commands such as \frac, makes the letters lower case and keeps only the words of two letters or more. A digit or a sign ends a word.
func Words(text string) []string {
	out, _ := words(text)
	return out
}

// words returns the words of a text and the line of each word, from 1.
func words(text string) ([]string, []int) {
	var out []string
	var lines []int
	var w strings.Builder
	line, start := 1, 1
	flush := func() {
		if w.Len() >= 2 {
			out = append(out, w.String())
			lines = append(lines, start)
		}
		w.Reset()
	}
	rs := []rune(text)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == '\n' {
			line++
		}
		if w.Len() == 0 {
			start = line
		}
		switch {
		case r == '\\':
			flush()
			for i+1 < len(rs) && unicode.IsLetter(rs[i+1]) {
				i++
			}
		case unicode.IsLetter(r):
			w.WriteRune(unicode.ToLower(r))
		case r == '\'' || r == '’':
			// An apostrophe joins the parts of a word: "don't" is one word.
		default:
			flush()
		}
	}
	flush()
	return out, lines
}

// Hasher hashes shingles with a secret key.
type Hasher struct{ key []byte }

// NewHasher returns a hasher with the key. The key must not be empty.
func NewHasher(key []byte) (*Hasher, error) {
	if len(key) == 0 {
		return nil, errors.New("guard: the key is empty")
	}
	return &Hasher{key: slices.Clone(key)}, nil
}

// Hash is the kept part of the hash of a shingle.
type Hash [HashSize]byte

// Shingles returns the hash of each run of Width words of the text, sorted and with no repeat.
func (h *Hasher) Shingles(text string) []Hash {
	hs, _ := h.shingles(text)
	return sortUnique(hs)
}

// shingles returns the hash of each run of Width words in the order of the text, and the line of the first word of each run.
func (h *Hasher) shingles(text string) ([]Hash, []int) {
	ws, lines := words(text)
	if len(ws) < Width {
		return nil, nil
	}
	mac := hmac.New(sha256.New, h.key)
	out := make([]Hash, 0, len(ws)-Width+1)
	for i := 0; i+Width <= len(ws); i++ {
		mac.Reset()
		_, _ = io.WriteString(mac, strings.Join(ws[i:i+Width], " "))
		var x Hash
		copy(x[:], mac.Sum(nil))
		out = append(out, x)
	}
	return out, lines[:len(out)]
}

// Lines returns the number of distinct shingles of the text that are in the list, and the lines where they start, sorted and with no repeat. The lines tell a person where to look, and they show no text.
func (d *Data) Lines(h *Hasher, text string) (int, []int) {
	hs, lines := h.shingles(text)
	seen := map[Hash]bool{}
	var at []int
	for i, x := range hs {
		if d.Has(x) {
			seen[x] = true
			at = append(at, lines[i])
		}
	}
	slices.Sort(at)
	return len(seen), slices.Compact(at)
}

func sortUnique(hs []Hash) []Hash {
	slices.SortFunc(hs, func(a, b Hash) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(hs)
}

// Data is the list of hashes of the book.
type Data struct{ hashes []Hash }

// NewData returns a list with the hashes, sorted and with no repeat.
func NewData(hs []Hash) *Data { return &Data{hashes: sortUnique(slices.Clone(hs))} }

// Len is the number of hashes.
func (d *Data) Len() int { return len(d.hashes) }

// Has reports whether the hash is in the list.
func (d *Data) Has(x Hash) bool {
	_, ok := slices.BinarySearchFunc(d.hashes, x, func(a, b Hash) int { return bytes.Compare(a[:], b[:]) })
	return ok
}

// Matches returns the number of the hashes that are in the list.
func (d *Data) Matches(hs []Hash) int {
	n := 0
	for _, x := range hs {
		if d.Has(x) {
			n++
		}
	}
	return n
}

// WriteTo writes the list: the magic, then the hashes in order.
func (d *Data) WriteTo(w io.Writer) (int64, error) {
	bw := bufio.NewWriter(w)
	n, err := bw.WriteString(Magic)
	total := int64(n)
	if err != nil {
		return total, err
	}
	for _, x := range d.hashes {
		n, err := bw.Write(x[:])
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	return total, bw.Flush()
}

// Read reads a list that WriteTo wrote. It refuses a file with a bad magic, a bad size or hashes out of order.
func Read(path string) (*Data, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the path of the list is a flag
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(b, []byte(Magic)) {
		return nil, fmt.Errorf("%s: the file does not start with %s", path, Magic)
	}
	b = b[len(Magic):]
	if len(b)%HashSize != 0 {
		return nil, fmt.Errorf("%s: the size is not %d bytes and a multiple of %d", path, len(Magic), HashSize)
	}
	d := &Data{hashes: make([]Hash, len(b)/HashSize)}
	for i := range d.hashes {
		copy(d.hashes[i][:], b[i*HashSize:])
		if i > 0 && bytes.Compare(d.hashes[i-1][:], d.hashes[i][:]) >= 0 {
			return nil, fmt.Errorf("%s: the hashes are not sorted at hash %d", path, i)
		}
	}
	return d, nil
}
