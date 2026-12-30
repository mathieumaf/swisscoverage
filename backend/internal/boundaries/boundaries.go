// Package boundaries holds the municipalities of Switzerland and the canton
// of each, with their outline, from swisstopo's swissBOUNDARIES3D
// (docs/data-sources.md). It is a file in the program: nothing is downloaded,
// neither by a visit nor by an import. pack.ts makes the file from another
// edition (decision 59).
package boundaries

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// One JSON object per line: the edition, then its territories.
//
//go:embed boundaries.ndjson.gz
var file []byte

// Kind is what a territory is.
type Kind string

const (
	// Municipality is a municipality.
	Municipality Kind = "municipality"
	// Cantonal is a part of a canton that belongs to no municipality, such as
	// a lake.
	Cantonal Kind = "cantonal"
	// Common is a territory that several municipalities own together.
	Common Kind = "common"
)

// Kinds returns every kind of territory.
func Kinds() []Kind { return []Kind{Municipality, Cantonal, Common} }

// Cantons returns the code of each canton, in the federal order.
func Cantons() []string {
	return []string{
		"ZH", "BE", "LU", "UR", "SZ", "OW", "NW", "GL", "ZG", "FR", "SO", "BS", "BL",
		"SH", "AR", "AI", "SG", "GR", "AG", "TG", "TI", "VD", "VS", "NE", "GE", "JU",
	}
}

// Edition is one edition of the boundaries. Its territories cover
// Switzerland, without a gap.
type Edition struct {
	// Name is the year and month the boundaries are those of, such as
	// "2027-01". A later edition's name sorts after.
	Name string `json:"edition"`
	// Source is the file published by swisstopo, and SHA256 its checksum.
	Source string `json:"source"`
	SHA256 string `json:"sha256"`
	// Territories is in order of number.
	Territories []Territory `json:"-"`
}

// Territory is a municipality, or a territory that belongs to none.
type Territory struct {
	// Number is the federal number, which identifies the territory within an
	// edition.
	Number int    `json:"number"`
	Canton string `json:"canton"`
	Kind   Kind   `json:"kind"`
	Name   string `json:"name"`
	// Outline is a multipolygon in LV95 (EPSG:2056), as TWKB.
	Outline []byte `json:"outline"`
}

// Read returns the edition this program holds.
func Read() (Edition, error) {
	edition, err := read(bytes.NewReader(file))
	if err != nil {
		return Edition{}, fmt.Errorf("reading the boundaries: %w", err)
	}
	return edition, nil
}

func read(from io.Reader) (Edition, error) {
	text, err := gzip.NewReader(from)
	if err != nil {
		return Edition{}, err
	}
	lines := json.NewDecoder(bufio.NewReader(text))
	var header struct {
		Edition
		Territories int `json:"territories"`
	}
	if err := lines.Decode(&header); err != nil {
		return Edition{}, err
	}
	edition := header.Edition
	for {
		var territory Territory
		if err := lines.Decode(&territory); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return Edition{}, err
		}
		edition.Territories = append(edition.Territories, territory)
	}
	if len(edition.Territories) != header.Territories {
		return Edition{}, fmt.Errorf("%d territories, and the first line says %d",
			len(edition.Territories), header.Territories)
	}
	return edition, nil
}
