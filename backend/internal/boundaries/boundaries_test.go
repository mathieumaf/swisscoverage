package boundaries

import (
	"bytes"
	"compress/gzip"
	"slices"
	"strings"
	"testing"
)

// The file holds the whole edition: swisstopo's page says how many
// municipalities each one has.
func TestRead(t *testing.T) {
	edition, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if edition.Name != "2027-01" || len(edition.SHA256) != 64 || !strings.Contains(edition.Source, edition.Name) {
		t.Errorf("got edition %q from %q (%q)", edition.Name, edition.Source, edition.SHA256)
	}
	kinds, cantons, last := map[Kind]int{}, map[string]bool{}, 0
	for _, territory := range edition.Territories {
		kinds[territory.Kind]++
		cantons[territory.Canton] = true
		if !slices.Contains(Cantons(), territory.Canton) || !slices.Contains(Kinds(), territory.Kind) ||
			territory.Name == "" || len(territory.Outline) == 0 {
			t.Errorf("territory %d: canton %q, kind %q, name %q, outline of %d bytes", territory.Number,
				territory.Canton, territory.Kind, territory.Name, len(territory.Outline))
		}
		if territory.Number <= last {
			t.Errorf("territory %d comes after %d", territory.Number, last)
		}
		last = territory.Number
	}
	if kinds[Municipality] != 2098 || kinds[Cantonal] != 11 || kinds[Common] != 2 || len(cantons) != 26 {
		t.Errorf("got %v in %d cantons", kinds, len(cantons))
	}
}

// A file cut short, or not what it says, is refused rather than read in part.
func TestReadRefusesABrokenFile(t *testing.T) {
	packed := func(text string) []byte {
		var out bytes.Buffer
		writer := gzip.NewWriter(&out)
		writer.Write([]byte(text))
		writer.Close()
		return out.Bytes()
	}
	for name, content := range map[string][]byte{
		"empty":     nil,
		"cut short": file[:len(file)/2],
		"a territory missing": packed(`{"edition":"2027-01","territories":2}` + "\n" +
			`{"number":1,"canton":"ZH","kind":"municipality","name":"Aeugst am Albis","outline":""}` + "\n"),
	} {
		if _, err := read(bytes.NewReader(content)); err == nil {
			t.Errorf("%s: read without an error", name)
		}
	}
}
