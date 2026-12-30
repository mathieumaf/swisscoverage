package api_test

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// table requests a CSV and returns its lines, each value under its column.
func (f *fixture) table(path, name string) []map[string]string {
	f.t.Helper()
	response, body := f.get(path)
	wantEqual(f.t, "status", response.StatusCode, http.StatusOK)
	wantEqual(f.t, "Content-Type", response.Header.Get("Content-Type"), "text/csv; charset=utf-8")
	wantEqual(f.t, "Content-Disposition", response.Header.Get("Content-Disposition"),
		`attachment; filename="`+name+`"`)
	rows, err := csv.NewReader(strings.NewReader(string(body))).ReadAll()
	if err != nil {
		f.t.Fatal(err)
	}
	lines := []map[string]string{}
	for _, row := range rows[1:] {
		line := map[string]string{}
		for index, column := range rows[0] {
			line[column] = row[index]
		}
		lines = append(lines, line)
	}
	return lines
}

func TestDownloadStations(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, zurich, lugano)
	f.load(storetest.Day2, bernA, bernB, lugano)

	// Ordered by label: the site that left the file is not there.
	lines := f.table("/v1/stations.csv", "swisscoverage-stations.csv")
	wantEqual(t, "stations", len(lines), 3)
	wantEqual(t, "order", []string{lines[0]["name"], lines[1]["name"], lines[2]["name"]},
		[]string{"Salt BE_0001A", "Salt TI_3787A", "Swisscom BMAO"})
	wantEqual(t, "a station", lines[2], map[string]string{
		"id": "2600640_1199640_Swisscom BMAO", "name": "Swisscom BMAO", "operator": "swisscom", "code": "BMAO",
		"lat": "46.9478443", "lon": "7.4470391", "east": "2600640", "north": "1199640",
		"kind": "outdoor", "power_class": "medium", "technologies": "4G 5G", "adaptive": "true",
		"permit_type": "site_data_sheet", "permit_date": "2021-06-03", "installation_limit_value": "5",
		"first_seen": "2026-11-23T22:01:35.611529Z", "published_at": "2026-11-24T22:01:55.936174Z",
		"sha256": strings.Repeat("0", 60) + "1124", "attribution": "Source: Federal Office of Communications OFCOM",
	})
	// What the file does not say is empty, never false nor zero.
	wantEqual(t, "an exempt station",
		[]string{lines[0]["adaptive"], lines[0]["permit_type"], lines[0]["permit_date"], lines[0]["installation_limit_value"]},
		[]string{"", "exempt", "", ""})
	wantEqual(t, "a station without permit", []string{lines[1]["permit_type"], lines[1]["permit_date"]}, []string{"", ""})
}

// The labels are the source's text: a spreadsheet must not run one, and the
// separators of the table must not cut one.
func TestDownloadStationsKeepsLabelsText(t *testing.T) {
	f := newAPI(t)
	label := func(name, code string, east float64) ofcom.MobileStation {
		return storetest.With(storetest.Station(name, east, 1199640), func(s *ofcom.MobileStation) {
			s.Operator = ofcom.OperatorOther
			s.Code = code
			s.Technologies = nil
		})
	}
	const formula, separators = `=HYPERLINK("http://example.com","x")`, `Swisscom "a", b;c`
	f.load(storetest.Day1, label(formula, "-1+1", 2600001), label(separators, "@SUM(1)", 2600002))

	byID := map[string]map[string]string{}
	for _, line := range f.table("/v1/stations.csv", "swisscoverage-stations.csv") {
		byID[line["id"]] = line
	}
	first, second := byID["2600001_1199640_"+formula], byID["2600002_1199640_"+separators]
	wantEqual(t, "a formula", []string{first["name"], first["code"]}, []string{"'" + formula, "'-1+1"})
	wantEqual(t, "separators", []string{second["name"], second["code"]}, []string{separators, "'@SUM(1)"})
	wantEqual(t, "no technology", first["technologies"], "")
}
