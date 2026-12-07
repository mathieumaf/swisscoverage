package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/archive"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

const ingestUsage = `Usage: swisscoverage ingest [arguments]

Loads into the database what the archive holds and the database does not
yet. First the snapshots of OFCOM's public file, oldest first: for each one
it downloads the file OFCOM published, checks it against the checksum of the
archive's index, parses it, and records what changed since the snapshot
before. Then the operators' workbooks of OFCOM's antenna database, each
whole: for each one it downloads the archived copy, checks its checksum,
parses it, checks its rows against the deliveries' index, and records it
with its cells. A workbook refused stops that workbook only: the others are
loaded, then the command fails, naming each one refused. It does nothing
when the database is up to date, and it can be run again after a failure.

The address of the database is read from DATABASE_URL.

Arguments:
`

// How many warnings of one snapshot or workbook are printed in full.
const printedWarnings = 20

// A snapshot dated later than this from now is refused. Once loaded, it would
// make every real snapshot look older than the latest one, and stop them all.
const clockMargin = 24 * time.Hour

// allowances are what a person allowed with -allow-drop: snapshots by their
// publication time, workbooks by the SHA-256 of their archived copy.
type allowances struct {
	snapshots []time.Time
	workbooks []string
}

// parse reads one value of -allow-drop: a publication time, or a
// SHA-256 in hexadecimal. The two cannot be mistaken for each other.
func (a *allowances) parse(value string) error {
	if workbookChecksum.MatchString(value) {
		a.workbooks = append(a.workbooks, value)
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return fmt.Errorf("-allow-drop takes a publication time such as 2026-11-24T22:01:55.936174Z, "+
			"or a workbook's SHA-256 in lowercase hexadecimal, not %q", value)
	}
	a.snapshots = append(a.snapshots, parsed)
	return nil
}

var workbookChecksum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// runIngest is the "ingest" command.
func runIngest(
	ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string,
) int {
	flags := flag.NewFlagSet("ingest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, ingestUsage)
		flags.PrintDefaults()
	}
	indexURL := flags.String("index", archive.DefaultIndexURL,
		"address of the archive's index of snapshots")
	deliveriesURL := flags.String("deliveries", archive.DefaultDeliveriesURL,
		"address of the archive's index of the antenna database's deliveries")
	releasesURL := flags.String("releases", archive.DefaultReleasesURL,
		"address under which the archive's files are found, as <release>/<file>")
	var allowed []string
	flags.Func("allow-drop",
		"a snapshot to load even though it has less than half the sites of the one before,\n"+
			"by its publication `time`, or a workbook to load even though it has less than half\n"+
			"the rows of the one before or fewer cells than half its rows, by its SHA-256:\n"+
			"as the refusal printed it. May be given more than once",
		func(value string) error {
			allowed = append(allowed, value)
			return nil
		})
	if status, ok := parseArgs(flags, args, 0); !ok {
		return status
	}
	// Without a value, or with an empty one, nothing is allowed.
	var allowDrop allowances
	for _, value := range allowed {
		if value == "" {
			continue
		}
		if err := allowDrop.parse(value); err != nil {
			fmt.Fprintf(stderr, "swisscoverage ingest: %s\n", printable(err.Error()))
			return 2
		}
	}

	source := &archive.Client{
		IndexURL:      *indexURL,
		DeliveriesURL: *deliveriesURL,
		ReleasesURL:   *releasesURL,
		HTTP:          &http.Client{Timeout: 5 * time.Minute},
	}
	if err := ingest(ctx, source, allowDrop, stdout, stderr, getenv); err != nil {
		// An error can quote the file it stopped at, or the archive's answer.
		// Each workbook refused has a line of its own.
		for _, each := range eachError(err) {
			fmt.Fprintf(stderr, "swisscoverage ingest: %s\n", printable(each.Error()))
		}
		return 1
	}
	return 0
}

// eachError returns the errors joined in err, one by one.
func eachError(err error) []error {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}
	var all []error
	for _, each := range joined.Unwrap() {
		all = append(all, eachError(each)...)
	}
	return all
}

// ingest loads what is pending: the snapshots, then the workbooks. Each
// series is the archive's own, and a cell is linked to its site only when it
// is read (decision 44): a snapshot refused does not stop the workbooks.
func ingest(
	ctx context.Context, source *archive.Client, allowDrop allowances,
	stdout, stderr io.Writer, getenv func(string) string,
) error {
	database, err := openStore(ctx, getenv)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := database.CheckSchema(ctx); err != nil {
		return err
	}

	snapshots := ingestSnapshots(ctx, database, source, allowDrop.snapshots, stdout, stderr)
	workbooks := ingestWorkbooks(ctx, database, source, allowDrop.workbooks, time.Now(), stdout, stderr)
	return errors.Join(snapshots, workbooks)
}

// ingestSnapshots loads the snapshots the database does not hold yet, in
// order, and stops at the first it cannot load. allowDrop lists the
// publication times of the snapshots that may have less than half the sites
// of the one before.
func ingestSnapshots(
	ctx context.Context, database *store.Store, source *archive.Client, allowDrop []time.Time,
	stdout, stderr io.Writer,
) error {
	index, err := source.Index(ctx)
	if err != nil {
		return err
	}
	loaded, err := database.Snapshots(ctx)
	if err != nil {
		return err
	}
	pending, err := pendingSnapshots(index, loaded)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		fmt.Fprintf(stdout, "Nothing to load: the database holds the %s of the archive.\n",
			count(len(index), "snapshot"))
		return nil
	}

	loadedNow := 0
	for _, snapshot := range pending {
		published := snapshot.PublishedAt.Format(time.RFC3339)
		if snapshot.PublishedAt.After(time.Now().Add(clockMargin)) {
			return fmt.Errorf("the snapshot published at %s is dated more than a day in the future",
				published)
		}
		data, err := source.Download(ctx, snapshot)
		if err != nil {
			return err
		}
		parsed, err := ofcom.ParseMobileStations(data)
		if err != nil {
			return fmt.Errorf("the snapshot published at %s: %w", published, err)
		}
		// The index counts the features of the file, the stations the parser
		// leaves out for their position included.
		sites := parsed.Features
		if sites != snapshot.Sites {
			return fmt.Errorf("the snapshot published at %s has %d sites, and the index says %d",
				published, sites, snapshot.Sites)
		}

		result, err := database.LoadSnapshot(ctx, store.Snapshot{
			PublishedAt: snapshot.PublishedAt,
			SHA256:      snapshot.SHA256,
			Sites:       sites,
		}, parsed.Stations, slices.ContainsFunc(allowDrop, snapshot.PublishedAt.Equal))
		var tooFew *store.TooFewSitesError
		switch {
		case errors.Is(err, store.ErrAlreadyLoaded):
			// Another run loaded it since this one read the database.
			fmt.Fprintf(stdout, "%s: already loaded by another run\n", published)
			continue
		case errors.As(err, &tooFew):
			// The whole time, to the microsecond: it names one snapshot.
			return fmt.Errorf("the snapshot published at %s has %w: check the file, "+
				"then run again with -allow-drop %s to load it", published, err,
				snapshot.PublishedAt.Format(time.RFC3339Nano))
		case err != nil:
			return fmt.Errorf("the snapshot published at %s: %w", published, err)
		}
		loadedNow++

		fmt.Fprintf(stdout, "%s: %d sites, %d appeared, %d disappeared, %d changed, %d warnings\n",
			published, sites, result.Appeared, result.Disappeared, result.Changed,
			len(parsed.Warnings)+len(result.Duplicates))
		printWarnings(stderr, published, parsed.Warnings, result.Duplicates, 0)
	}
	fmt.Fprintf(stdout, "Loaded %s. The database holds the %s of the archive.\n",
		count(loadedNow, "snapshot"), count(len(index), "snapshot"))
	return nil
}

// ingestWorkbooks loads the operators' workbooks the database does not hold
// yet, as planCellFiles orders them (decision 45). A workbook refused, or one
// that fails to download, parse or load, stops that workbook only: the
// others are loaded, and then it returns each refusal, joined. allowDrop
// lists the SHA-256 of the workbooks that may have less than half the rows of
// their baseline, or fewer cells than half their rows.
func ingestWorkbooks(
	ctx context.Context, database *store.Store, source *archive.Client, allowDrop []string, now time.Time,
	stdout, stderr io.Writer,
) error {
	index, err := source.Deliveries(ctx)
	if err != nil {
		return err
	}
	held, err := database.CellFiles(ctx)
	if err != nil {
		return err
	}
	loaded := make([]loadedCellFile, 0, len(held))
	for _, file := range held {
		loaded = append(loaded, loadedCellFile{
			Operator: string(file.Operator),
			State:    file.State,
			Received: file.Received,
			SHA256:   file.SHA256,
		})
	}
	plan, err := planCellFiles(index, loaded, now)
	if err != nil {
		return err
	}
	if len(plan.Load) == 0 && len(plan.Refused) == 0 {
		fmt.Fprintf(stdout, "Nothing to load: the database holds %s of the antenna database.\n",
			count(len(held), "workbook"))
		return nil
	}

	var refused []error
	for _, refusal := range plan.Refused {
		refused = append(refused, errors.New(refusal.Reason))
	}
	loadedNow, byAnother := 0, 0
	for _, planned := range plan.Load {
		if err := ctx.Err(); err != nil {
			refused = append(refused, err)
			break
		}
		name := describeLine(planned.File)
		// Downloaded, then checked against the index's SHA-256, before the
		// parser reads a byte of it.
		data, err := source.DownloadWorkbook(ctx, planned.File)
		if err != nil {
			refused = append(refused, fmt.Errorf("%s: %w", name, err))
			continue
		}
		parsed, err := ofcom.ParseAntennaDatabase(data)
		if err != nil {
			refused = append(refused, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if err := checkParsedCellFile(planned, countCellFile(parsed), allowDrop); err != nil {
			refused = append(refused, err)
			continue
		}
		file, err := database.LoadCellFile(ctx, planned.File, parsed)
		switch {
		case errors.Is(err, store.ErrFileAlreadyLoaded):
			// Another run loaded it since this one read the database.
			fmt.Fprintf(stdout, "%s: already loaded by another run\n", name)
			byAnother++
			continue
		case err != nil:
			refused = append(refused, fmt.Errorf("%s: %w", name, err))
			continue
		}
		loadedNow++

		listed, unlisted := antennaWarnings(parsed)
		fmt.Fprintf(stdout, "%s: %d rows, %d cells, %d warnings\n",
			name, file.Rows, file.Cells, len(listed)+unlisted)
		printWarnings(stderr, name, listed, nil, unlisted)
	}
	fmt.Fprintf(stdout, "Loaded %s. The database holds %s of the antenna database.\n",
		count(loadedNow, "workbook"), count(len(held)+loadedNow+byAnother, "workbook"))
	return errors.Join(refused...)
}

// count returns a number with its noun, in the plural unless there is one.
func count(number int, noun string) string {
	if number == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", number, noun)
}

// pendingSnapshots returns the snapshots of the index that are not loaded,
// oldest first. What is loaded must be the beginning of the index, snapshot
// for snapshot: it fails when the index lists a snapshot the database lacks
// before one it holds, when it no longer lists a loaded one, and when a
// loaded one has another checksum there.
func pendingSnapshots(index []archive.Snapshot, loaded []store.Snapshot) ([]archive.Snapshot, error) {
	for position, held := range loaded {
		heldAt := held.PublishedAt.Format(time.RFC3339Nano)
		if position == len(index) {
			return nil, fmt.Errorf("the database holds the snapshot published at %s, and the "+
				"archive's index, which lists %s, does not", heldAt, count(len(index), "snapshot"))
		}
		listed := index[position]
		listedAt := listed.PublishedAt.Format(time.RFC3339Nano)
		switch {
		case listed.PublishedAt.Before(held.PublishedAt):
			return nil, fmt.Errorf("the snapshot published at %s is in the archive's index but not "+
				"in the database, which holds later ones. Snapshots are loaded in order: "+
				"to include it, load the archive into an empty database", listedAt)
		case listed.PublishedAt.After(held.PublishedAt):
			return nil, fmt.Errorf("the database holds the snapshot published at %s, and the "+
				"archive's index does not list it", heldAt)
		case listed.SHA256 != held.SHA256:
			return nil, fmt.Errorf("the snapshot published at %s is loaded with checksum %s, "+
				"and the archive's index now says %s", heldAt, held.SHA256, listed.SHA256)
		}
	}
	return index[len(loaded):], nil
}

// printWarnings reports what the parser did not recognise in a snapshot or a
// workbook, and the sites a snapshot contains twice, each after the name of
// what it is about. unlisted counts the warnings the parser left out of its
// list.
func printWarnings(stderr io.Writer, name string, warnings, duplicates []string, unlisted int) {
	all := make([]string, 0, len(warnings)+len(duplicates))
	all = append(all, warnings...)
	for _, duplicate := range duplicates {
		all = append(all, duplicate+": published more than once, the first is kept")
	}
	for _, warning := range all[:min(len(all), printedWarnings)] {
		fmt.Fprintf(stderr, "%s: warning: %s\n", name, printable(warning))
	}
	if more := len(all) - min(len(all), printedWarnings) + unlisted; more > 0 {
		fmt.Fprintf(stderr, "%s: and %d more warnings\n", name, more)
	}
}
