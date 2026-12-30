package api

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// How the tables to download are written (decisions 54, 57 and 58).

// csvContentType is the media type of the tables to download.
const csvContentType = "text/csv; charset=utf-8"

// attachment is the header Content-Disposition of a file to save as name.
func attachment(name string) string { return `attachment; filename="` + name + `"` }

// appendRecord appends a line of a CSV file (RFC 4180) to line. Every
// character of a value is kept: encoding/csv, when it ends lines as the RFC
// does, drops a carriage return inside a value and adds one before a line
// feed.
func appendRecord(line []byte, fields []string) []byte {
	for index, field := range fields {
		if index > 0 {
			line = append(line, ',')
		}
		// A space at the start is quoted too: some programs trim it.
		first, _ := utf8.DecodeRuneInString(field)
		if !strings.ContainsAny(field, ",\"\r\n") && !unicode.IsSpace(first) {
			line = append(line, field...)
			continue
		}
		line = append(line, '"')
		line = append(line, strings.ReplaceAll(field, `"`, `""`)...)
		line = append(line, '"')
	}
	return append(line, "\r\n"...)
}

// decimal writes a number in full, without exponent.
func decimal(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// The values the source may leave out are written empty.

func optionalDecimal(value *float64) string {
	if value == nil {
		return ""
	}
	return decimal(*value)
}

func whole[T int | int64](value *T) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(int64(*value), 10)
}

func trueOrFalse(value *bool) string {
	if value == nil {
		return ""
	}
	return strconv.FormatBool(*value)
}

func text[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return string(*value)
}

// notFormula returns a text of the source for a table's cell. A spreadsheet
// runs a cell that starts with one of these characters; an apostrophe before
// it makes it text.
func notFormula(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r\n", rune(text[0])) {
		return "'" + text
	}
	return text
}
