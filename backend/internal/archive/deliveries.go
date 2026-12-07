package archive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Where the archive of the public instance lists the files of OFCOM's antenna
// database. They are attached to the same releases as the snapshots'
// originals, under DefaultReleasesURL.
const DefaultDeliveriesURL = "https://raw.githubusercontent.com/mathieumaf/swisscoverage-data/main/ofcom/antenna-database/deliveries.ndjson"

// The most a workbook may weigh. The delivery of 4 Dec 2026 holds Swisscom's
// at 15.9 MB for 116,412 rows and Sunrise's at 5.8 MB for 60,525. Four times
// the largest leaves room for the columns not delivered yet (K, W, AB to AG),
// for a larger network, and for Salt's, and still fits in memory, where the
// checksum and then the parser read it whole.
const maxWorkbookBytes = 64 << 20

// The most a text of the index may hold: OFCOM's reference and the name of
// the file as sent.
const maxTextBytes = 256

// What a delivered file holds, as the index says.
const (
	// ContentCells is an operator's workbook, one row per cell.
	ContentCells = "cells"
	// ContentGuide is OFCOM's description of the columns.
	ContentGuide = "guide"
)

// The operators whose workbooks the index may list.
var deliveryOperators = map[string]bool{"swisscom": true, "sunrise": true, "salt": true}

var (
	deliveryReleasePattern = regexp.MustCompile(`^antenna-database-\d{4}-\d{2}-\d{2}$`)
	deliveryFilePattern    = regexp.MustCompile(`^antenna-database_[a-z]+_\d{4}-\d{2}-\d{2}\.(xlsx|pdf)$`)
	columnPattern          = regexp.MustCompile(`^[A-Z]{1,2}$`)
)

// DeliveryFile is one line of the deliveries' index: a file OFCOM sent under
// the Freedom of Information Act, and where the archive keeps it.
type DeliveryFile struct {
	// Received is the day the file arrived, at midnight UTC.
	Received time.Time
	// Release and File name the file as archived: the release it is attached
	// to, named after Received, and its name there.
	Release, File string
	// SHA256 is the checksum of the archived file, in hexadecimal.
	SHA256 string
	// Content is ContentCells or ContentGuide.
	Content string
	// Reference is OFCOM's reference for the delivery.
	Reference string
	// Original is the file as OFCOM sent it. A workbook differs from it: the
	// archive takes out the names Excel records (decision 41).
	Original OriginalFile

	// For a workbook only, zero for the guide.

	// Operator is "swisscom", "sunrise" or "salt".
	Operator string
	// State is the day of the state of the data, as OFCOM's file name gives
	// it, at midnight UTC.
	State time.Time
	// Rows is the number of rows, the header left out.
	Rows int
	// Columns are the columns that hold a value in at least one row, by
	// letter, as the index gives them.
	Columns []string
}

// OriginalFile is a file as OFCOM sent it.
type OriginalFile struct {
	// File is its name, as sent.
	File string
	// SHA256 is its checksum, in hexadecimal.
	SHA256 string
}

// Workbooks returns the operators' workbooks among files, in their order.
func Workbooks(files []DeliveryFile) []DeliveryFile {
	var workbooks []DeliveryFile
	for _, file := range files {
		if file.Content == ContentCells {
			workbooks = append(workbooks, file)
		}
	}
	return workbooks
}

// Deliveries returns the files of the deliveries' index, in its order: by
// the day they arrived, then by name.
func (c *Client) Deliveries(ctx context.Context) ([]DeliveryFile, error) {
	if c.DeliveriesURL == "" {
		return nil, errors.New("reading the deliveries' index: no address given")
	}
	data, err := c.get(ctx, c.DeliveriesURL, maxIndexBytes)
	if err != nil {
		return nil, fmt.Errorf("reading the deliveries' index: %w", err)
	}
	files, err := ParseDeliveries(data)
	if err != nil {
		return nil, fmt.Errorf("reading the deliveries' index: %w", err)
	}
	return files, nil
}

// DownloadWorkbook returns an operator's workbook as the archive keeps it. It
// fails when the file is not the one the index describes, before anything
// reads its content.
func (c *Client) DownloadWorkbook(ctx context.Context, file DeliveryFile) ([]byte, error) {
	if file.Content != ContentCells {
		return nil, fmt.Errorf("%q is not a workbook but %q", file.File, file.Content)
	}
	if !sha256Pattern.MatchString(file.SHA256) {
		return nil, fmt.Errorf("unexpected checksum %q for %q", file.SHA256, file.File)
	}
	// Checked again here: these two values become part of an address.
	if !deliveryReleasePattern.MatchString(file.Release) || !deliveryFilePattern.MatchString(file.File) ||
		!strings.HasSuffix(file.File, ".xlsx") {
		return nil, fmt.Errorf("unexpected file name %q in release %q", file.File, file.Release)
	}
	url := strings.TrimSuffix(c.ReleasesURL, "/") + "/" + file.Release + "/" + file.File
	data, err := c.get(ctx, url, maxWorkbookBytes)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", file.File, err)
	}
	sum := sha256.Sum256(data)
	if actual := hex.EncodeToString(sum[:]); actual != file.SHA256 {
		return nil, fmt.Errorf("%s has checksum %s, and the index says %s", file.File, actual, file.SHA256)
	}
	return data, nil
}

// ParseDeliveries reads the deliveries' index: one JSON object per line, in
// the order of the day the file arrived, then of its name. It checks every
// value, the fields a line may hold, and that order.
func ParseDeliveries(data []byte) ([]DeliveryFile, error) {
	var files []DeliveryFile
	for number, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		file, err := parseDeliveryLine(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", number+1, err)
		}
		if n := len(files); n > 0 {
			before := files[n-1]
			if file.Received.Before(before.Received) ||
				file.Received.Equal(before.Received) && file.File <= before.File {
				return nil, fmt.Errorf("line %d: %s received %s comes after %s received %s: "+
					"the index lists files by the day they arrived, then by name, each once",
					number+1, file.File, file.Received.Format(time.DateOnly),
					before.File, before.Received.Format(time.DateOnly))
			}
		}
		files = append(files, file)
	}
	return files, nil
}

func parseDeliveryLine(line string) (DeliveryFile, error) {
	var entry struct {
		Received  string `json:"received"`
		Release   string `json:"release"`
		File      string `json:"file"`
		SHA256    string `json:"sha256"`
		Content   string `json:"content"`
		Reference string `json:"reference"`
		Original  *struct {
			File   string `json:"file"`
			SHA256 string `json:"sha256"`
		} `json:"original"`
		Operator *string   `json:"operator"`
		State    *string   `json:"state"`
		Rows     *int      `json:"rows"`
		Columns  *[]string `json:"columns"`
	}
	// A field the reader does not know could change what a line means: it is
	// refused, not ignored.
	decoder := json.NewDecoder(bytes.NewReader([]byte(line)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&entry); err != nil {
		return DeliveryFile{}, fmt.Errorf("not a line of the index: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return DeliveryFile{}, errors.New("not a line of the index: more than one JSON object")
	}

	received, err := parseDay(entry.Received)
	if err != nil {
		return DeliveryFile{}, fmt.Errorf("unexpected day received %q", entry.Received)
	}
	if entry.Release != "antenna-database-"+entry.Received || !deliveryReleasePattern.MatchString(entry.Release) {
		return DeliveryFile{}, fmt.Errorf("unexpected release %q for a file received %s", entry.Release, entry.Received)
	}
	if !deliveryFilePattern.MatchString(entry.File) {
		return DeliveryFile{}, fmt.Errorf("unexpected file name %q", entry.File)
	}
	if !sha256Pattern.MatchString(entry.SHA256) {
		return DeliveryFile{}, fmt.Errorf("unexpected checksum %q", entry.SHA256)
	}
	if !plainText(entry.Reference) {
		return DeliveryFile{}, fmt.Errorf("unexpected reference %q", entry.Reference)
	}
	if entry.Original == nil {
		return DeliveryFile{}, errors.New("no original file")
	}
	if !plainText(entry.Original.File) {
		return DeliveryFile{}, fmt.Errorf("unexpected original file name %q", entry.Original.File)
	}
	if !sha256Pattern.MatchString(entry.Original.SHA256) {
		return DeliveryFile{}, fmt.Errorf("unexpected checksum %q of the original", entry.Original.SHA256)
	}
	file := DeliveryFile{
		Received:  received,
		Release:   entry.Release,
		File:      entry.File,
		SHA256:    entry.SHA256,
		Content:   entry.Content,
		Reference: entry.Reference,
		Original:  OriginalFile{File: entry.Original.File, SHA256: entry.Original.SHA256},
	}

	switch entry.Content {
	case ContentGuide:
		if entry.Operator != nil || entry.State != nil || entry.Rows != nil || entry.Columns != nil {
			return DeliveryFile{}, errors.New("a guide with an operator, a state, rows or columns")
		}
		if !strings.HasSuffix(entry.File, ".pdf") {
			return DeliveryFile{}, fmt.Errorf("a guide named %q, not a PDF", entry.File)
		}
		// The guide is archived as sent.
		if entry.SHA256 != entry.Original.SHA256 {
			return DeliveryFile{}, errors.New("a guide whose checksum is not that of the original")
		}
		return file, nil
	case ContentCells:
		// Read below.
	default:
		return DeliveryFile{}, fmt.Errorf("unexpected content %q", entry.Content)
	}

	// A workbook. The archived copy lost the names Excel records, so it never
	// has the checksum of the original.
	if entry.SHA256 == entry.Original.SHA256 {
		return DeliveryFile{}, errors.New("a workbook whose checksum is that of the original")
	}
	if entry.Operator == nil || !deliveryOperators[*entry.Operator] {
		return DeliveryFile{}, fmt.Errorf("unexpected operator %s", quoted(entry.Operator))
	}
	if entry.State == nil {
		return DeliveryFile{}, errors.New("no state date")
	}
	state, err := parseDay(*entry.State)
	if err != nil {
		return DeliveryFile{}, fmt.Errorf("unexpected state date %q", *entry.State)
	}
	if want := "antenna-database_" + *entry.Operator + "_" + *entry.State + ".xlsx"; entry.File != want {
		return DeliveryFile{}, fmt.Errorf("a workbook named %q, not %q", entry.File, want)
	}
	if entry.Rows == nil || *entry.Rows <= 0 {
		return DeliveryFile{}, errors.New("no number of rows")
	}
	if entry.Columns == nil || len(*entry.Columns) == 0 {
		return DeliveryFile{}, errors.New("no columns")
	}
	seen := map[string]bool{}
	for _, column := range *entry.Columns {
		if !columnPattern.MatchString(column) {
			return DeliveryFile{}, fmt.Errorf("unexpected column %q", column)
		}
		if seen[column] {
			return DeliveryFile{}, fmt.Errorf("column %q given twice", column)
		}
		seen[column] = true
	}
	file.Operator = *entry.Operator
	file.State = state
	file.Rows = *entry.Rows
	file.Columns = *entry.Columns
	return file, nil
}

// parseDay reads a day written YYYY-MM-DD, which must exist.
func parseDay(value string) (time.Time, error) {
	return time.Parse(time.DateOnly, value)
}

// plainText reports whether value is a short text of printable characters,
// without spaces around it.
func plainText(value string) bool {
	if value == "" || len(value) > maxTextBytes || !utf8.ValidString(value) || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

func quoted(value *string) string {
	if value == nil {
		return "none"
	}
	return fmt.Sprintf("%q", *value)
}
