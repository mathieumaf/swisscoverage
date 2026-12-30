# Data sources

Which data swisscoverage uses, where it comes from and under which terms. Read
this before adding a source or changing a parser.

## The rule

A source is acceptable when we know where it comes from and may redistribute
it: official open data, documents obtained under the Freedom of Information
Act, or contributions of documented origin.

**Data scraped from another map, website or app is never acceptable**, whatever
its quality. Do not open a pull request that contains any.

## At a glance

| Source                                                               | What we take                                   | Terms                                 | Attribution to show                                                                                               |
| -------------------------------------------------------------------- | ---------------------------------------------- | ------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| [OFCOM public file](#ofcom-public-file)                              | ~23,000 sites, daily                           | Open government data, cite the source | "Source: Federal Office of Communications OFCOM"                                                                  |
| [OFCOM antenna database](#ofcom-antenna-database)                    | Cells: frequency, direction, height, dates     | Freedom of Information Act            | "Source: Federal Office of Communications OFCOM, antenna database, obtained under the Freedom of Information Act" |
| [OpenFreeMap](#base-map-openfreemap)                                 | The base map, loaded by the browser            | OSM, BSD-3, CC BY 4.0                 | "OpenFreeMap © OpenMapTiles Data from OpenStreetMap"                                                              |
| [swisstopo search](#address-search-swisstopo)                        | Addresses, postcodes, municipalities           | swisstopo free geodata (OGD)          | "© swisstopo"                                                                                                     |
| [swisstopo boundaries](#municipal-and-cantonal-boundaries-swisstopo) | Municipalities, their canton and their outline | swisstopo free geodata (OGD)          | "© swisstopo"                                                                                                     |

The API and the pages give these texts as written. The map's credits, where
room is short, name OFCOM's two sources in one shorter credit: see
[the map's credits](#the-maps-credits).

## OFCOM public file

The base dataset: mobile phone base stations.

|         |                                                                                                                                                                                                          |
| ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Dataset | `ch.bakom.standorte-mobilfunkanlagen`, on [data.geo.admin.ch](https://data.geo.admin.ch/browser/index.html#/collections/ch.bakom.standorte-mobilfunkanlagen)                                             |
| Format  | One GeoJSON file, about 28 MB, coordinates in LV95 (EPSG:2056)                                                                                                                                           |
| Update  | Daily. OFCOM keeps no history                                                                                                                                                                            |
| Terms   | Open government data: free use, [the source must be given](https://opendata.swiss/en/terms-of-use/#terms_by): author, title and link to the dataset (read 8 Dec 2026)                                    |
| Notes   | [OFCOM's explanations](https://www.bakom.admin.ch/en/explanations-on-overview-map)                                                                                                                       |
| Archive | Every version since 23 Nov 2026 in [swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data), listed in `ofcom/mobile-stations/snapshots.ndjson`. The import reads the archive, never OFCOM |
| Parser  | `backend/internal/ofcom/mobile_stations.go`                                                                                                                                                              |

**Fields.** One feature per site. Each property is a display string, repeated
with `_de`, `_fr`, `_it` and `_en`; the parser reads the English ones.

| Property      | Content                      | Values seen                                                                                     |
| ------------- | ---------------------------- | ----------------------------------------------------------------------------------------------- |
| `station`     | Operator and station code    | `Swisscom DIBH`, `Sunrise ZH601-1`, `Salt LU_0615A`, `SBB AU-WAE-02202`, or a bare `DTM-SCHL`   |
| `koord`       | LV95 as text, = the geometry | `2692356,1233045`                                                                               |
| `typ`         | Kind of site                 | `Outdoor > 6 Werp`, `Outdoor ≤ 6 Werp`, `Indoor ≤ 6 Werp`, `Tunnel`, `Temporary station`, empty |
| `power`       | Power class                  | very low (≤ 6 W), low (≤ 500 W), medium (≤ 5,000 W), high (> 5,000 W)                           |
| `techno`      | Technologies                 | Any of 2G, 3G, 4G, 5G                                                                           |
| `adaptiv`     | Adaptive antennas            | Empty, or `Partially adaptive operation`                                                        |
| `bewilligung` | Permit                       | `Site data sheet <date>`, an exemption under NISV Annex 1 No. 64, or empty                      |
| `agw`         | Installation limit value     | `Installation limit value 4.0 V/m` (5.0, 6.0), `… - V/m`, or empty                              |

**Know before using it** (snapshot of 23 Nov 2026, 22,777 sites):

- **One point per site**, at the first mast. Other masts are not published.
- **Power is a class** (of ERP90), not a value. Sites below 1 W are not
  published.
- **A label is not unique**: it can appear at several positions. Label plus
  position was unique.
- **Not only the three operators**: about 1,200 SBB railway sites (2G), and 20
  bare codes near the border, grouped under `other`.
- **About a hundred sites have no type.** Technologies are per site, not per
  antenna.
- **Missing:** frequency bands, directions, exact power, height,
  commissioning dates, cell ids. Those are in the antenna database.

## OFCOM antenna database

OFCOM's database of what operators must report, per cell. Not published, but
obtainable under the Freedom of Information Act (LTrans / BGÖ):

- The Federal Administrative Court ruled in 2023 that access must be granted
  for 5G sites ([A-516/2022](https://entscheide.weblaw.ch/cache.php?link=12-09-2023-A-516-2022),
  final).
- In June 2025 the Federal Data Protection and Information Commissioner
  recommended access to more columns
  ([recommendation, in French](https://www.oeffentlichkeitsgesetz.ch/downloads/dokumente/2025/2025_06_06_OFCOM_Banque%20de%20donn%C3%A9es%20antennes%205G.pdf)).
- Documents obtained this way may be used freely, within copyright and data
  protection law
  ([Commissioner's guidance](https://www.edoeb.admin.ch/fr/acces-aux-documents-officiels)).

|         |                                                                                                                                                                       |
| ------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| From    | OFCOM, Section Electromagnetic Compatibility                                                                                                                          |
| Access  | On request, one workbook per operator by e-mail. Asked again every 3 to 6 months                                                                                      |
| Format  | `.xlsx`, one sheet `Tabelle1`, one row per cell, columns A to AA, LV95                                                                                                |
| Guide   | "Erläuterungen der Tabelle aus der ANT-DB", 4 Dec 2026, reference BAKOM-D-03003501/274                                                                                |
| Terms   | Official documents released under the Freedom of Information Act: free use within copyright and data protection law                                                   |
| Archive | One release per delivery in `swisscoverage-data`, listed in `ofcom/antenna-database/deliveries.ndjson`, without the names Excel records ([decision 41](decisions.md)) |
| Parser  | `ParseAntennaDatabase` in `backend/internal/ofcom`; `swisscoverage parse` reads a workbook                                                                            |

### Deliveries

| Received    | Operator | State of    | Cells   | Tech       | Empty columns          |
| ----------- | -------- | ----------- | ------- | ---------- | ---------------------- |
| 4 Dec 2026  | Swisscom | 12 Oct 2026 | 116,412 | 4G, 5G     | K, W                   |
| 4 Dec 2026  | Sunrise  | 2 Sep 2026  | 60,525  | 3G, 4G, 5G | A, D, K, M, N, T, W, Y |
| 11 Dec 2026 | Salt     | 12 Oct 2026 | 72,362  | 3G, 4G, 5G | B, K, W                |
| 11 Dec 2026 | Sunrise  | 12 Oct 2026 | 60,454  | 3G, 4G, 5G | B, K, W                |

Asked again on 5 Dec 2026: Salt's file, Sunrise's six other empty columns, and
columns AB to AG. On 11 Dec 2026 OFCOM sent Salt's file and a new one of
Sunrise, of the state of 12 October, with those six columns; its column B,
filled in the file of 2 September, is empty there. OFCOM is consulting the
operators on AB to AG. The operators refuse K (power) and W (correction
factor); a case on them is pending before the Federal Administrative Court,
and the request for them waits for its judgment. Swisscom's file also came
split into parts, which are not kept.

### Columns

Names shortened from OFCOM's guide; values from the deliveries of 4 and 11
Dec 2026. "Sunrise" is its file of 12 Oct 2026, unless a value says the file
of 2 Sep.

| Col. | Name                         | Content                         | Values seen                                                                                                                                                                      |
| ---- | ---------------------------- | ------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A    | Name der Funkstelle          | Place and address               | free text, `Bern Spitalgasse 33`, `Z rich` (Swisscom); with a parcel or a pylon, `Linthal im Nussbühl, Parzelle 864`. Sunrise 2 Sep: empty                                       |
| B    | Beso Ant.                    | Note on the site                | Swisscom: `Macrocell`, `180+180`, `inh+tun`. Sunrise 2 Sep: 35 phrases such as `Macro Foreign Country`; 1,227 empty. Salt, Sunrise: empty                                        |
| C    | Stationscode/Zelle           | Station code, space, cell       | `HOSO 8P`, `THSS -C` (Swisscom); `AG001-2 AZ1`, femtocells `400000127L 012` (Sunrise)                                                                                            |
| D    | EINSCHUB_NR                  | Hardware sequence number        | Swisscom: always `1`. Salt `1`, `2`. Sunrise `1` to `22`. Sunrise 2 Sep: empty                                                                                                   |
| E    | Standard                     | Channel designation             | 6 to 42, **not an ARFCN**: each maps to a band (`15` = 800 MHz, `42` = 5G 3.6 GHz)                                                                                               |
| F    | Technology                   | Technology                      | `3G` (Salt, Sunrise), `4G`, `5G`                                                                                                                                                 |
| G    | Operator                     | Operator                        | one per file                                                                                                                                                                     |
| H    | Sendefrequenz                | Transmission frequency          | `806 MHz`, `3649.98 MHz`; 19 values (Swisscom, Sunrise), 11 (Salt); 13 Sunrise femtocells `18750 kHz`, in no band                                                                |
| I, J | X, Y                         | East, north (LV95)              | whole metres                                                                                                                                                                     |
| K    | Power [W] ERP                | Transmit power                  | withheld                                                                                                                                                                         |
| L    | Azimut                       | Main direction                  | `0°` to `359°`                                                                                                                                                                   |
| M, N | Horizontal, vertical diagram | Antenna diagram (HCM)           | `WIEN 033EA06`. Sunrise 2 Sep: empty                                                                                                                                             |
| O    | Antennenhöhe über Grund      | Height above ground             | `22.6 m`; 112 Swisscom and 60 Sunrise cells below zero                                                                                                                           |
| P    | Ortshöhe über Meer           | Altitude                        | `440 m`                                                                                                                                                                          |
| Q    | Kanton                       | Canton                          | two letters; also `FL` (258 Swisscom), `D` and `AUT` (32 Sunrise, 46 Salt), `F` (8 Salt, near Geneva)                                                                            |
| R    | Inbetriebnahmedatum          | Commissioning date              | Excel day number (`44672`) or text (`01 Dec 2021`); `1` for 477 Sunrise cells                                                                                                    |
| S    | Adaptive Mode                | Adaptive on/off                 | `0`, `1`                                                                                                                                                                         |
| T    | Power Lock                   | Power limitation on/off         | `0`, `1`. Sunrise 2 Sep: empty                                                                                                                                                   |
| U    | SubArray Size                | Sub-arrays used                 | `1`, `2`, `4`, `16`, `32`; given for 13,584 Swisscom, 4,013 Sunrise and every Salt cell                                                                                          |
| V    | PCI                          | Cell identity (4G, 5G)          | 0 to 1007; empty for 3G                                                                                                                                                          |
| W    | Correction factor            | Adaptive antenna correction, dB | withheld                                                                                                                                                                         |
| X    | StartupDate StDBL            | Start per site data sheet       | a date in either form; `1` for 20 Swisscom cells; empty for 4,400 to 6,300 per operator                                                                                          |
| Y    | InstallationsLimitValue      | Installation limit value, V/m   | `4`, `5`, `6`; empty for 20,977 Swisscom, 6,669 Sunrise, 5,458 Salt cells. Sunrise 2 Sep: empty                                                                                  |
| Z    | DateStDBLinUse               | Date of the data sheet in force | Excel day number; `1` for 19,382 Swisscom, 1,729 Sunrise, 14 Salt; or `Not required for smaller or equal 6 Werp`, `Not required for tunnel`, `Not required for temporary` (Salt) |
| AA   | ZellenTyp                    | Type of station                 | `Outdoor bigger 6 Werp`, `Outdoor smaller or equal 6 Werp`, `Indoor smaller or equal 6 Werp`, `Tunnel`, `Temporary station`, `Femtocell`; 446 Sunrise empty                      |

The guide also lists AB to AG, never delivered yet: channel number, tilt,
polarisation, scrambling code (3G), pilot attenuation (3G) and reference
signal attenuation (4G).

### Know before using it

- **The station code finds the public site, and the position confirms it.**
  Column C before the space is the public file's station code. Of the public
  sites of 29 Nov 2026, the delivery has the code of 99.3 % (Swisscom) and
  98.1 % (Sunrise), and a cell at the exact position for 98.9 % and 96.5 %.
  Of those of 10 Dec 2026, the files of 12 Oct have the code of 99.8 % (Salt)
  and 98.5 % (Sunrise), and a cell at the exact position for 96.0 % and
  97.1 %.
  Between 23 Nov and 6 Dec 2026 the public file moved about 2,700 Swisscom
  sites by one or two metres: on 6 Dec, the exact position finds 72.3 % of
  Swisscom's sites, and the code within 100 m 98.9 %
  ([decision 43](decisions.md)).
- **It holds more sites than the public file:** about 2,200 Swisscom, 1,600
  Sunrise and 300 Salt codes, mostly indoor, tunnel and femtocells.
- **A cell code is not unique.** Swisscom repeats 81 codes twice. Sunrise
  repeats 7,817 codes, 7,803 twice and 14 four times, mostly 4G rows that
  differ by frequency and commissioning date. 74 rows are exact duplicates.
  Code plus frequency identifies a cell ([decision 40](decisions.md)), but
  113 pairs still differ by canton or limit value. Salt repeats 10,197 codes,
  all but 7 twice, by frequency; 50 pairs still differ by canton or limit
  value, and no row repeats another.
- **Each operator's file has its own date**, 40 days apart in the first
  delivery. A later file of the same operator may hold other columns:
  Sunrise's of 12 Oct has six that its file of 2 Sep lacked, and lost B.
- **Values are display text**: units included, dates in two forms.
- **Swisscom's addresses lost their accents** (`Z rich`, `Gen ve`), kept as
  written.
- **Not only Switzerland**: a few cells in Liechtenstein, Germany, Austria and
  France.
- **Placeholders, not data**: `1` as a date in R, X and Z; `18750 kHz`.

### How the parser reads it

One cell per row, in sheet order, with its row number, and warnings. It
refuses a workbook with several sheets, 1904 dates, or unexpected headers for
C, F, G, I and J.

- **Columns by letter**, as Sunrise leaves empty columns' headers blank.
- **Text** (A, B, C, M, N) kept as written. Excel escapes such as `_x000D_`
  become their character. An unknown canton is left empty, with a warning.
- **At most 1,000 characters** in each value of A, B, C, M, N and Q, counted
  once escapes are read: about 15 times the longest seen, an address of 65. A
  longer one refuses the workbook, naming its row, column and length, never
  the value: no real file comes near it, so the file is broken, not a new
  label.
- **Units read off**: frequency in kHz exactly (`3649.98 MHz` = 3,649,980),
  azimuth in degrees, heights in metres. Dates become `YYYY-MM-DD`; `1` means
  no date.
- **Z** is a date, or, for its three sentences, the reason no data sheet is
  required: `low_power`, `tunnel` or `temporary`.
  **AA** becomes a kind: `outdoor`, `outdoor_low_power`, `indoor`, `tunnel`,
  `temporary`, `femtocell`, or `unknown`.
- **Band** from the frequency: 700, 800, 900, 1400, 1800, 2100, 2600 or 3600
  MHz.
- **Unknown values** keep the cell, set nil or empty, with a warning. A column
  it does not read (K, W, after AA) raises one warning with its row count.
- **No position, or far from Switzerland**: the row is left out with a
  warning; more than ten far away refuse the file.

### What the site publishes

Every column delivered, as the parser reads it, the address (A) included: it
says where the antenna stands, as the position does. On 5 Dec 2026 Swisscom's
10,919 addresses were checked for personal names: one names a person, as a
farm's designation, and the maintainer decided to publish it as delivered.
On 12 Dec 2026 Salt's 4,579 and Sunrise's 5,222 were checked the same way:
the check found none in Sunrise's; Salt's name a person at 12 sites (228 rows), mostly
the farmer or owner of the land, such as `Berikon Fam. Kneuss, Mattenhof`,
and the maintainer decided to publish them as delivered too.

Rows may serve as test data: `backend/internal/ofcom/testdata` holds rows of
the archived workbooks. The names of who created and saved a workbook, and its
save folder, are removed before archiving ([decision 41](decisions.md)) and
never published. Check every new column and delivery for personal data before
publishing it.

Its credit shows wherever cells do: under a station's cells on its page, and
in the map's credits while the map draws them. See
[the map's credits](#the-maps-credits).

### How a delivery is archived

- The maintainer runs `scripts/delivery.sh` of `swisscoverage-data` on each
  workbook, creates a release `antenna-database-<day received>`, and uploads
  the copies and OFCOM's guide. No workflow fetches these files.
- The index, `ofcom/antenna-database/deliveries.ndjson`, arrives through a
  pull request. Each file, the guide included, has a line with the day it
  arrived, its release, its file name, its SHA-256, its content, OFCOM's reference, and the
  name and SHA-256 of the file as sent; a workbook's line also gives the
  operator, its state date, its rows and the columns it fills. `check.sh`
  checks every line.
- A file that arrives later goes into a new release, never into an existing
  one: Salt's, and Sunrise's second, are in `antenna-database-2026-12-11`.
- `backend/internal/archive` checks the index as `check.sh` does, and also
  refuses a field it does not know or given twice, and a day that does not
  exist. It returns a workbook, at most 64 MB, only when its SHA-256 is the
  index's. The import loads each operator's workbooks from it
  ([decision 45](decisions.md#45-each-operators-files-are-a-series-of-their-own)).
- The e-mails are not kept: they carry names and addresses, and OFCOM's
  reference is enough. Split parts of a complete file are not kept either.

## Base map (OpenFreeMap)

The map's background. The site draws stations on top and reads nothing else
from it.

|           |                                                                                                                                                                                                                  |
| --------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Publisher | OpenFreeMap, run by Hyperknot Software Kft. (Hungary)                                                                                                                                                            |
| Data      | Vector tiles from OpenStreetMap, OpenMapTiles schema; Natural Earth relief at small scales                                                                                                                       |
| Style     | Liberty, `https://tiles.openfreemap.org/styles/liberty`; in the dark theme Dark, `https://tiles.openfreemap.org/styles/dark`, retouched                                                                          |
| Access    | Public, no key, no registration, no cookies, no view limit                                                                                                                                                       |
| Terms     | [Terms of service](https://openfreemap.org/tos/), [privacy policy](https://openfreemap.org/privacy/), read 26 Nov 2026                                                                                           |
| Licences  | Data © OpenStreetMap contributors; OpenMapTiles code BSD-3-Clause, design CC BY 4.0 (Dark: from OpenMapTiles' Dark Matter, © MapTiler and OpenMapTiles contributors, © CartoDB); Noto Sans SIL OFL 1.1; Maki CC0 |
| Used by   | `web/src/map/`: the browser loads style, tiles, fonts and sprites from `tiles.openfreemap.org`                                                                                                                   |

Attribution to show: "OpenFreeMap © OpenMapTiles Data from OpenStreetMap",
with links. The tiles declare it, and MapLibre shows it next to OFCOM's, as
written: OpenStreetMap's credit, linked to its copyright page, is what
[OSMF's attribution guidelines](https://osmfoundation.org/wiki/Licence/Attribution_Guidelines)
(adopted 25 Jun 2021, read 8 Dec 2026) ask for.

- **The dark theme changes Dark's colours** in the browser
  (`web/src/map/baseMapStyle.ts`), as its design licence (CC BY 4.0)
  allows; the map's credit is the same as Liberty's. Its licence asks for
  the design's credit to be reachable from the map: the About page, linked
  from the map, names Dark Matter, its authors and its licence, and says
  the site changes its colours.
- **No guarantee.** Free, funded by donations, may stop. Self-hosting is the
  way out.
- **Visitors' requests reach a third party**, through Cloudflare. Access logs
  hold no IP; error logs may for 7 days, and abuse handling for up to 30.
- **No bulk fetching** beyond 3,000 tiles offline. The project downloads none.

## Address search (swisstopo)

Turns an address, a postcode or a municipality into a place on the map. The
site moves the map there and reads nothing else.

|           |                                                                                                                                                                                                                          |
| --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Publisher | swisstopo, for the Federal Spatial Data Infrastructure (FSDI)                                                                                                                                                            |
| Service   | `https://api3.geo.admin.ch/rest/services/ech/SearchServer`, `type=locations` ([docs](https://docs.geo.admin.ch/access-data/search.html))                                                                                 |
| Data      | Only `address` (building addresses), `zipcode` (towns), `gg25` (municipalities of swissBOUNDARIES3D)                                                                                                                     |
| Access    | Public, free, no key, no registration                                                                                                                                                                                    |
| Terms     | [FSDI terms](https://www.geo.admin.ch/en/general-terms-of-use-fsdi) (since 1 Jan 2025) and [swisstopo free geodata terms](https://www.swisstopo.admin.ch/en/terms-of-use-free-geodata-and-geoservices), read 28 Nov 2026 |
| Licence   | swisstopo free geodata (OGD): use, redistribution and commercial use allowed; cite the source                                                                                                                            |
| Used by   | `web/src/map/places.ts`: the browser sends what the visitor types to `api3.geo.admin.ch`                                                                                                                                 |

Attribution to show: "© swisstopo", wherever the results are shown: the site
shows it under the places found and in the map's attribution. The free geodata
terms list it, as "©swisstopo", among the source references to give.

- **Fair use**: 40 requests a minute and 21 million a year, without saying
  whether per address or per application. Web apps averaging 20,000 users a
  day count as fair use; bots with high query rates are to be avoided, and
  excessive use may be restricted or refused. The site asks after three
  characters and a pause, and only when the text changes.
- **Other origins left out**: `gazetteer` mixes in transport stops under other
  terms; `parcel`, `district`, `kantone` are not useful here.
- **Visitors' searches reach a third party.** The
  [Federal Administration](https://www.admin.ch/gov/en/start/terms-and-conditions.html)
  logs IP, date, time and request, kept as long as their purpose requires.
  Nothing is sent before the visitor types.
- **No guarantee.** Breaking changes are announced a month ahead on the
  [geoadmin-api list](https://groups.google.com/group/geoadmin-api). When it
  fails, the search still finds labels.
- **Labels are HTML** (`<b>`): the site reads them as text, never as HTML.

## Municipal and cantonal boundaries (swisstopo)

Says in which municipality and canton a site stands. OFCOM's public file does
not.

|           |                                                                                                                                                                                                                                                                                                                                                                                                                           |
| --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Publisher | Federal Office of Topography swisstopo                                                                                                                                                                                                                                                                                                                                                                                    |
| Dataset   | swissBOUNDARIES3D, [product page](https://www.swisstopo.admin.ch/en/landscape-model-swissboundaries3d), [`ch.swisstopo.swissboundaries3d`](https://data.geo.admin.ch/browser/index.html#/collections/ch.swisstopo.swissboundaries3d) on data.geo.admin.ch                                                                                                                                                                 |
| Format    | GeoPackage, about 38 MB zipped, LV95 (EPSG:2056); also Shapefile, File Geodatabase and INTERLIS                                                                                                                                                                                                                                                                                                                           |
| Update    | Every year, as on 1 January, published in mid-December. A special edition when municipalities merge during the year. Every edition since 2016 stays available                                                                                                                                                                                                                                                             |
| Terms     | [Terms of use for free geodata](https://www.swisstopo.admin.ch/en/terms-of-use-free-geodata-and-geoservices): may be used, distributed, made accessible, processed and used commercially; the source must be given. [Its record on geocat.ch](https://www.geocat.ch/geonetwork/srv/eng/catalog.search#/metadata/86cb844f-296b-40cb-b972-5b1ae8028f7c): "Opendata BY: Open use. Must provide the source". Read 30 Dec 2026 |

Attribution to show: "© swisstopo", one of the source references the terms
list, wherever counts per canton or municipality are shown.

- **The edition in use:** `swissboundaries3d_2027-01`, of 1 January 2027, with
  the mergers of that day: 2,098 municipalities, 11 parts of cantons that
  belong to none (ten lakes or parts of lakes, and the forest Staatswald Galm)
  and 2 that several municipalities of Ticino own together. SHA-256 of the zip,
  as swisstopo's catalogue gives it:
  `08bb5e796115f4180f0e4bc467544cb4ae72098cf770cf0322b4caa0f3466727`.
- **What the repository holds:** `backend/internal/boundaries/boundaries.ndjson.gz`,
  5.6 MB: those territories' number, name, canton and outline, without heights,
  rounded to the centimetre. The source is accurate to 0.5 m. Neither the
  site, the import nor CI calls swisstopo for it.
- **Left out:** the source also outlines Liechtenstein, Büsingen and Campione
  d'Italia. A site there is outside Switzerland, like any other in no canton.
- **To update it,** once a year or after a special edition: download the zipped
  GeoPackage once from data.geo.admin.ch, compare its SHA-256 with the
  catalogue's, run `bun backend/internal/boundaries/pack.ts <the zip>`, change
  the edition here and in the tests, and check that the totals still add up to
  the snapshot's. The next deployment loads it
  ([decision 59](decisions.md#59-cantons-and-municipalities-from-the-position)).
  A database keeps the edition it holds: to correct one already deployed, add a
  migration that empties `boundary_edition`, and `migrate` loads the file again.
- **Checked against the antenna database** on 30 Dec 2026: of 21,283 sites with
  a cell within 2 m whose column Q names a place, 98.6 % are in the canton it names. The rest are
  mostly labels that cannot be right, such as `GE` for a site in Graubünden.

## Not used yet

Other OFCOM datasets on the same portal: `ch.bakom.mobilnetz-3g`, `-4g`, `-5g`
(network availability) and `ch.bakom.radio-fernsehsender` (radio and TV
transmitters).

## Adding a source

Open an issue first: who publishes it, under which terms, how often it changes,
and how it is kept up to date. A source behind a login, a key or a manual
download needs a plan for that before any code.

## The map's credits

The map of every station names each source in its credits, in the bottom
right corner, in the visitor's language:

| Credit                                                              | Source                                      |
| ------------------------------------------------------------------- | ------------------------------------------- |
| "© swisstopo"                                                       | Address search                              |
| "Data: OFCOM", OFCOM linked to the public file's dataset            | OFCOM public file                           |
| "Data: OFCOM (sites; cells: antenna database, FoIA)", the same link | Both, in place of the above, with the cells |
| "OpenFreeMap © OpenMapTiles Data from OpenStreetMap", with links    | Base map, as its tiles declare it           |

- **Short, not lost.** OFCOM is named by its official abbreviation (BAKOM,
  UFCOM); the link's title gives its full name and the dataset's title
  ("Mobile phone base stations", as geo.admin.ch names it in each language),
  and the link leads to the dataset. The page around the map still says
  "Source: Federal Office of Communications OFCOM", as the API's responses
  do. FoIA is the Freedom of Information Act (LTrans, BGÖ, LTras).
- **One OFCOM credit.** The credit with the cells holds the one without:
  MapLibre shows only the longer one while the cells are drawn.
- **Visible where they fit.** OpenMapTiles' guidance on
  [attribution](https://openmaptiles.org/docs/terminology/attribution/) (read
  8 Dec 2026) puts the credit behind an information icon only "if the map is
  too small for a visible credit". On a map wider than 640 px, the credits
  stay unfolded.
- **Behind a button on a small map.** There MapLibre shows them unfolded when
  the map opens; they fold at the visitor's first pan, zoom or click, or after
  five seconds, and an "i" button unfolds them again. OSMF's guidelines allow
  a credit to collapse "automatically on map interaction such as panning,
  clicking, or zooming" or "automatically after five seconds", provided the
  user can still find it "from an '(i)' button in the corner of the map". The
  map at the head of a station's page, which nobody can move, folds them after
  five seconds, on a phone only.
