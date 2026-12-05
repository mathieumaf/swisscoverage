# Data sources

Which data swisscoverage uses, where it comes from, what it contains and under
which terms. Read this before adding a source or changing a parser.

## The rule

A source is acceptable when we know where it comes from and are allowed to
redistribute it: official open data, documents obtained under the Freedom of
Information Act, or contributions whose origin is documented.

Data taken from another map, website or app by scraping is never acceptable,
whatever its quality. Do not open a pull request that contains any.

## Mobile phone base stations (OFCOM, public)

The base dataset of the project.

|              |                                                                                                                               |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------- |
| Publisher    | Federal Office of Communications (OFCOM / BAKOM)                                                                              |
| Dataset      | `ch.bakom.standorte-mobilfunkanlagen`                                                                                         |
| Download     | [data.geo.admin.ch](https://data.geo.admin.ch/browser/index.html#/collections/ch.bakom.standorte-mobilfunkanlagen) (STAC API) |
| Format       | One GeoJSON file of about 28 MB, coordinates in LV95 (EPSG:2056)                                                              |
| Update       | Daily                                                                                                                         |
| Terms        | Open government data: free use, [the source must be given](https://opendata.swiss/en/terms-of-use/#terms_by)                  |
| Explanations | [OFCOM's notes on the overview map](https://www.bakom.admin.ch/en/explanations-on-overview-map)                               |
| Parser       | `backend/internal/ofcom/mobile_stations.go`                                                                                   |

Attribution to use: "Source: Federal Office of Communications OFCOM".

OFCOM replaces the file every day and keeps no history. Every version since
23 November 2026 is kept in
[swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data), which
lists them in `ofcom/mobile-stations/snapshots.ndjson`. The import
(`swisscoverage ingest`) reads that list and loads the original files; it
never downloads from OFCOM itself.

### Fields

Each feature is one site. Every property is a display string, repeated with the
suffixes `_de`, `_fr`, `_it` and `_en`. The parser reads the English ones.

| Property      | Content                                         | Values seen                                                                                                |
| ------------- | ----------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `station`     | Operator and station code                       | `Swisscom DIBH`, `Sunrise ZH601-1`, `Salt LU_0615A`, `SBB AU-WAE-02202`, or a bare code such as `DTM-SCHL` |
| `koord`       | LV95 coordinates as text, equal to the geometry | `2692356,1233045`                                                                                          |
| `typ`         | Kind of site                                    | `Outdoor > 6 Werp`, `Outdoor ≤ 6 Werp`, `Indoor ≤ 6 Werp`, `Tunnel`, `Temporary station`, or empty         |
| `power`       | Power class                                     | very low (up to 6 W), low (up to 500 W), medium (up to 5,000 W), high (over 5,000 W)                       |
| `techno`      | Technologies in service                         | Any combination of 2G, 3G, 4G, 5G                                                                          |
| `adaptiv`     | Adaptive antennas                               | Empty, or `Partially adaptive operation`                                                                   |
| `bewilligung` | Permit information                              | `Site data sheet <date>`, a sentence stating the site is exempt under NISV Annex 1 No. 64, or empty        |
| `agw`         | Installation limit value                        | `Installation limit value 4.0 V/m` (also 5.0 and 6.0), `Installation limit value - V/m`, or empty          |

### What to know before using it

Counts are from the snapshot of 23 November 2026, which held 22,777 sites.

- **One point per site.** The position is that of the first mast. Other masts
  on the same or a neighbouring roof are not published.
- **The power is a class, not a value.** It is the class of ERP90, the highest
  cumulated power in a 90° sector.
- **Sites below 1 W are not published.**
- **The station label is not unique.** One label can appear at several
  positions. The pair of label and position was unique in the snapshot.
- **About a hundred sites have no type.**
- **Not only the three operators.** SBB's railway network accounts for about
  1,200 sites, all 2G. Twenty sites near the border carry a bare code without
  an operator name; the parser groups them under `other`.
- **Technologies are per site**, not per antenna.

### What it does not contain

Frequency bands, the direction of each antenna, exact powers, antenna height,
commissioning dates and cell identifiers.

## OFCOM antenna database (on request)

OFCOM keeps a database of operating data that the operators must report. It
holds what the public file lacks: frequencies, direction, power, antenna
diagram, height and commissioning date, per antenna.

It is not published, but it can be obtained under the Freedom of Information
Act (LTrans / BGÖ):

- The Federal Administrative Court ruled in 2023 that access must be granted
  for 5G sites ([judgment A-516/2022](https://entscheide.weblaw.ch/cache.php?link=12-09-2023-A-516-2022),
  final).
- In June 2025 the Federal Data Protection and Information Commissioner
  recommended access to a wider set of columns
  ([recommendation, in French](https://www.oeffentlichkeitsgesetz.ch/downloads/dokumente/2025/2025_06_06_OFCOM_Banque%20de%20donn%C3%A9es%20antennes%205G.pdf)).
- Documents obtained this way may be used freely, within copyright and data
  protection law
  ([Commissioner's guidance](https://www.edoeb.admin.ch/fr/acces-aux-documents-officiels)).

|           |                                                                                                                                                                                          |
| --------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Publisher | Federal Office of Communications (OFCOM / BAKOM), Section Electromagnetic Compatibility                                                                                                  |
| Dataset   | Extracts of OFCOM's antenna database: the operating data of each cell                                                                                                                    |
| Access    | On request under the Freedom of Information Act. OFCOM sends one spreadsheet per operator by e-mail, a large one also split into parts. The project asks again every three to six months |
| Format    | Excel workbook (`.xlsx`), one sheet named `Tabelle1`, one row per cell, columns A to AA; coordinates in LV95                                                                             |
| Guide     | OFCOM's description of the columns, "Erläuterungen der Tabelle aus der ANT-DB", 4 December 2026, reference BAKOM-D-03003501/274                                                          |
| Terms     | Official documents released under the Freedom of Information Act, to which anyone may have the same access: free use within copyright and data protection law                            |
| Archive   | One release per delivery in `swisscoverage-data`, listed in `ofcom/antenna-database/deliveries.ndjson`, each workbook without the names Excel records ([decision 41](decisions.md))      |
| Parser    | `backend/internal/ofcom` (`ParseAntennaDatabase`); `swisscoverage parse` reads a workbook                                                                                                |

Attribution to use: "Source: Federal Office of Communications OFCOM, antenna
database, obtained under the Freedom of Information Act".

### Deliveries

A request asks for the current extract, all operators, all technologies and
all columns. Each operator's file carries the state of its own day, given in
its file name.

| Received        | Operator | State of         | Cells   | Technologies | Columns left empty     |
| --------------- | -------- | ---------------- | ------- | ------------ | ---------------------- |
| 4 December 2026 | Swisscom | 12 October 2026  | 116,412 | 4G, 5G       | K, W                   |
| 4 December 2026 | Sunrise  | 2 September 2026 | 60,525  | 3G, 4G, 5G   | A, D, K, M, N, T, W, Y |
| not yet         | Salt     |                  |         |              |                        |

OFCOM sent the extract it had given another requester. Swisscom's
complete file also came split into parts, each a part of the complete file,
one of which never arrived; the figures here are those of the complete
files. Salt's file did not arrive. Sunrise's six other empty columns, Salt's file and columns AB to AG
were asked for again on 5 December 2026. The operators refuse columns K
(power) and W (correction factor), and a case on them is pending before the
Federal Administrative Court; the request for those two waits for its
judgment.

### Columns

The names are those of OFCOM's guide, shortened, and the content is what the guide says
of each column. The values are those of the delivery of 4 December 2026.

| Col. | Name                         | Content                                              | Values seen                                                                                                                                                                                                                                                                                 |
| ---- | ---------------------------- | ---------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A    | Name der Funkstelle          | Place, without postcode, and address                 | Swisscom: free text, 10,919 different, such as `Bern Spitalgasse 33`, `Oberwald Furkatunnel TS 8 KM` or `Z rich`. Sunrise: empty                                                                                                                                                            |
| B    | Beso Ant.                    | Optional note on the site: tunnel, roof, forest edge | Swisscom: `Macrocell`, `Microcell`, `Picocell`, or azimuths and the abbreviations `inh`, `tun` and `omni` joined by `+`, such as `180+180` or `inh+tun`. Sunrise: 35 phrases, such as `Macro On top of tower or building`, `Micro Inhouse LE 6Werp` or `Macro Foreign Country`; 1,227 empty |
| C    | Stationscode/Zelle           | Station code and cell                                | The station code, a space, then the cell: `HOSO 8P`, `THSS -C` (Swisscom); `AG001-2 AZ1`, and `400000127L 012` for femtocells (Sunrise)                                                                                                                                                     |
| D    | EINSCHUB_NR                  | Sequence number of the transmitting hardware         | Swisscom: always `1`. Sunrise: empty                                                                                                                                                                                                                                                        |
| E    | Standard                     | Channel designation, after the ARFCN or the UARFCN   | A number from 6 to 42, not an ARFCN: each goes with one band or one group of bands, such as `15` with 800 MHz, `6` with 1800 MHz, `41` with 5G below 3 GHz and `42` with 5G around 3.6 GHz                                                                                                  |
| F    | Technology                   | Mobile technology                                    | `3G` (Sunrise only), `4G`, `5G`                                                                                                                                                                                                                                                             |
| G    | Operator                     | Operator                                             | `Swisscom`, `Sunrise`: one per file                                                                                                                                                                                                                                                         |
| H    | Sendefrequenz                | Transmission frequency                               | Text with its unit, such as `806 MHz` or `3649.98 MHz`; 19 values per operator. 12 of Sunrise's femtocells give `18750 kHz`, which is in no mobile band                                                                                                                                     |
| I, J | X, Y                         | East and north coordinates (LV95)                    | Whole metres, within Switzerland's LV95 extent                                                                                                                                                                                                                                              |
| K    | Power [W] ERP                | Transmit power currently set                         | Withheld                                                                                                                                                                                                                                                                                    |
| L    | Azimut                       | Main direction of the antenna                        | Text in degrees, from `0°` to `359°`; `0°` is the most frequent                                                                                                                                                                                                                             |
| M, N | Horizontal, vertical diagram | Normalised antenna diagram, after the HCM agreement  | Swisscom: codes such as `WIEN 033EA06`. Sunrise: empty                                                                                                                                                                                                                                      |
| O    | Antennenhöhe über Grund      | Height of the antenna above ground                   | Text in metres, such as `22.6 m`; 112 of Swisscom's cells and 55 of Sunrise's below zero                                                                                                                                                                                                    |
| P    | Ortshöhe über Meer           | Altitude of the site                                 | Text in metres, such as `440 m`                                                                                                                                                                                                                                                             |
| Q    | Kanton                       | Canton of the site                                   | Two letters; also `FL`, Liechtenstein, for 258 of Swisscom's cells, and `D` and `AUT`, Germany and Austria, for 32 of Sunrise's                                                                                                                                                             |
| R    | Inbetriebnahmedatum          | Commissioning date of the cell                       | A date written either as a day number of Excel's calendar, such as `44672` for 21 April 2022, or as text, such as `01 Dec 2021`, in the same column; `1`, the first day of Excel's calendar, for 480 of Sunrise's cells                                                                     |
| S    | Adaptive Mode                | Adaptive mode on: 1, off: 0                          | `0` or `1`                                                                                                                                                                                                                                                                                  |
| T    | Power Lock                   | Automatic power limitation on: 1, off: 0             | Swisscom: `0` or `1`. Sunrise: empty                                                                                                                                                                                                                                                        |
| U    | SubArray Size                | Number of sub-arrays the antenna uses                | `1`, `2`, `4`, `16` or `32`; given for 13,584 of Swisscom's cells and 3,959 of Sunrise's                                                                                                                                                                                                    |
| V    | PCI                          | Cell identity, 4G and 5G only                        | 0 to 1007; empty for Sunrise's 3G cells                                                                                                                                                                                                                                                     |
| W    | Correction factor            | Correction applied to adaptive antennas, in dB       | Withheld                                                                                                                                                                                                                                                                                    |
| X    | StartupDate StDBL            | Start of operation according to the site data sheet  | A date in either form; `1` for 20 of Swisscom's cells; empty for about 6,000 cells of each operator                                                                                                                                                                                         |
| Y    | InstallationsLimitValue      | Installation limit value, in V/m                     | Swisscom: `4`, `5` or `6`, empty for 20,977 cells. Sunrise: empty                                                                                                                                                                                                                           |
| Z    | DateStDBLinUse               | Date of the site data sheet in force                 | A day number of Excel's calendar; `1` for 19,382 of Swisscom's cells and 1,507 of Sunrise's; at Sunrise also `Not required for smaller or equal 6 Werp` and `Not required for tunnel`                                                                                                       |
| AA   | ZellenTyp                    | Type of station                                      | `Outdoor bigger 6 Werp`, `Outdoor smaller or equal 6 Werp`, `Indoor smaller or equal 6 Werp`, `Tunnel`, `Temporary station` (Swisscom), `Femtocell` (Sunrise); empty for 229 of Sunrise's cells                                                                                             |

The guide also lists columns AB to AG, which no delivery has held: channel
number, tilt, polarisation, scrambling code (3G), attenuation of the pilot
channel (3G) and of the reference signal (4G).

### What to know before using it

- **The station code finds the public site, and the position confirms it.**
  The part of column C before the space is the station code of the public
  file's `station`, without the operator. Of the public file's sites on 29
  November 2026, the delivery has the station code of 99.3 % of Swisscom's
  and 98.1 % of Sunrise's, and a cell at the site's exact position for
  98.9 % of Swisscom's and 96.5 % of Sunrise's.
- **It holds more sites than the public file.** About 2,200 of Swisscom's
  station codes and 1,600 of Sunrise's are not in the public file of 29
  November 2026; most of their cells are indoor cells, cells in tunnels and
  femtocells.
- **A cell code is not unique.** At Swisscom, 81 codes appear twice. At
  Sunrise, 7,817 codes repeat, 7,803 twice and 14 four times, almost all of
  them 4G rows that differ only by their frequency and their commissioning
  date; 74 rows are identical to another. With its frequency, a code
  identifies a cell ([decision 40](decisions.md)), but 113 such pairs still
  come in rows that differ: by the canton for Sunrise's 32 and 12 of
  Swisscom's, by the installation limit value for Swisscom's 69 others.
- **Each operator's file has its own date**, 40 days apart in the first
  delivery.
- **Values are display text.** Frequencies, heights, altitudes and azimuths
  carry their unit; dates come in two forms.
- **Swisscom's addresses lost their accents and umlauts**, each replaced by a
  space, `Z rich`, `Gen ve`, and in a few addresses by garbled characters.
  The project keeps them as written.
- **Not only Switzerland.** A few cells stand in Liechtenstein, Germany or
  Austria, as column Q says.
- **Some values are placeholders**, not data: `1` as a date in columns R, X
  and Z, and `18750 kHz` as a frequency.
- **The guide and the files differ on column E**, whose values are not
  channel numbers.

### How the parser reads it

`ParseAntennaDatabase` takes the bytes of one workbook and returns one cell
per row, in the sheet's order, with its row number, and the warnings. It
reads the workbook with the standard library, and refuses one with several
sheets, dates counted from 1904, or headers other than those of columns C,
F, G, I and J.

- **Columns by their letter**, as the guide names them: Sunrise leaves the
  headers of its empty columns blank.
- **Values as written, then read.** Text columns (A, B, C, M, N) are
  kept as written, spaces included; the canton (Q) is kept when it is one
  the parser knows, and left empty with a warning otherwise. Excel's
  escapes in text, such as `_x000D_` for a carriage return, are read as the
  character they stand for. Units are read off: the frequency in
  kHz, exactly (`3649.98 MHz` is 3,649,980), the azimuth in degrees, the
  heights in metres. Dates, as day numbers or as text, become YYYY-MM-DD;
  the day number `1` is read as no date. Column Z's two sentences become
  the reason no site data sheet is required: `low_power` or `tunnel`.
  Column AA becomes a kind: `outdoor`, `outdoor_low_power`, `indoor`,
  `tunnel`, `temporary`, `femtocell`, or `unknown` when blank.
- **The band** is read from the frequency, after the bands Switzerland
  assigns: 700, 800, 900, 1400, 1800, 2100, 2600 and 3600 MHz. `18750 kHz`
  is in none.
- **What it does not recognise** keeps the cell, with the value nil or
  empty and a warning, as in the parser of the public file. A column it
  does not read, K, W or any after AA, raises one warning with the number
  of rows that fill it: OFCOM may deliver them later.
- **A row without a position, or far from Switzerland**, is left out, with
  a warning; more than ten far from Switzerland refuse the file, as in the
  parser of the public file.

`swisscoverage parse` reads a workbook as it reads the public file. On the
delivery of 4 December 2026 it reads every row of both files without a
warning.

### What the site publishes

Every column delivered, as the parser reads it, the address of column A
included: it says where the antenna stands, as the position does. On 5
December 2026, Swisscom's 10,919 addresses were searched for forms of
address and common first names, and a sample was read: one names a person,
as the designation of a farm. The maintainer decided to publish it as OFCOM
delivered it.

Rows of a delivery may serve as test data: the samples under
`backend/internal/ofcom/testdata` are rows of the archived workbooks. The
workbooks as OFCOM sends them also carry the names of the people who
created and last saved them, and the folder they were saved in, which names
a user's home folder. The archive keeps them without either
([decision 41](decisions.md)), and the site publishes neither.

## Base map (OpenFreeMap)

The background of the map: roads, places, water, forests, relief. The site
draws OFCOM's stations on top of it and reads nothing else from it.

|           |                                                                                                                                                       |
| --------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Publisher | OpenFreeMap, run by Hyperknot Software Kft. (Hungary)                                                                                                 |
| Data      | Vector tiles built from OpenStreetMap with the OpenMapTiles schema; Natural Earth relief at small scales                                              |
| Style     | Liberty, `https://tiles.openfreemap.org/styles/liberty`, a fork of OSM Liberty                                                                        |
| Access    | Public instance, no key, no registration, no cookies; no limit on map views                                                                           |
| Terms     | [Terms of service](https://openfreemap.org/tos/) and [privacy policy](https://openfreemap.org/privacy/), read on 26 November 2026                     |
| Licences  | Data © OpenStreetMap contributors; OpenMapTiles schema and styles: code BSD-3-Clause, design CC BY 4.0; Noto Sans fonts: SIL OFL 1.1; Maki icons: CC0 |
| Used by   | `web/src/map/`: the visitor's browser loads the style, the tiles, the fonts and the sprites from `tiles.openfreemap.org`                              |

Attribution to show: "OpenFreeMap © OpenMapTiles Data from OpenStreetMap",
with links. The tiles declare it themselves and MapLibre shows it in the
map's attribution, next to OFCOM's.

What to know:

- **No guarantee.** The public instance is free, financed by donations, and
  may change or stop without notice. OpenFreeMap can also be self-hosted, from
  the images it publishes: that is the way out if the public instance goes.
- **Visitors' requests go to a third party.** Each visitor's browser asks
  OpenFreeMap, through Cloudflare, for the tiles of the area they look at.
  OpenFreeMap's access logs hold no IP address; its error logs may, for seven
  days, and it may log addresses for up to 30 days to handle a security
  incident or abuse.
- **Fetching tiles in bulk is forbidden**, beyond offline downloads of at most
  3,000 tiles. The project downloads none: only visitors' browsers load them,
  as they move the map.

## Search by address (swisstopo)

What turns an address, a postcode or a municipality into a place on the map.
The site moves the map there and reads nothing else from it.

|           |                                                                                                                                                                                                                                                                                             |
| --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Publisher | Federal Office of Topography (swisstopo), for the Federal Spatial Data Infrastructure (FSDI)                                                                                                                                                                                                |
| Service   | Location search of the geo.admin.ch API, `https://api3.geo.admin.ch/rest/services/ech/SearchServer` with `type=locations` ([documentation](https://docs.geo.admin.ch/access-data/search.html))                                                                                              |
| Data      | Three origins only: `address`, the official directory of building addresses; `zipcode`, the official directory of towns and cities; `gg25`, the municipalities of swissBOUNDARIES3D                                                                                                         |
| Access    | Public, free of charge, no key, no registration                                                                                                                                                                                                                                             |
| Terms     | [FSDI general terms of use and operating conditions](https://www.geo.admin.ch/en/general-terms-of-use-fsdi), in force since 1 January 2025, and [swisstopo's terms for free geodata](https://www.swisstopo.admin.ch/en/terms-of-use-free-geodata-and-geoservices), read on 28 November 2026 |
| Licence   | swisstopo's free geodata (OGD): use, redistribution and commercial use allowed; the source must be given                                                                                                                                                                                    |
| Used by   | `web/src/map/places.ts`: the visitor's browser sends what they type in the search to `api3.geo.admin.ch`                                                                                                                                                                                    |

Attribution to show: "© swisstopo", wherever the results of the search are
shown. The site shows it under the places found, and in the map's
attribution.

What to know:

- **Fair use.** The REST services allow 40 requests a minute and 21 million a
  year; the terms do not say whether per address or per application. They
  count "the integration of geoservices in web applications
  with an average of 20,000 users per day" as fair use, ask to avoid bots
  with high query rates, and may restrict or refuse access in case of
  excessive use. The site asks only once the visitor has typed three
  characters and paused, and asks again only when the text changes.
- **The other origins are left out.** `gazetteer` mixes swissNAMES3D with the
  public transport stops of the Federal Office of Transport, whose terms are
  not read here; `parcel`, `district` and `kantone` are not useful to find a
  place on this map.
- **Visitors' searches go to a third party.** The browser of each visitor
  sends the text they type to the Confederation's servers. The
  [Federal Administration's privacy policy](https://www.admin.ch/gov/en/start/terms-and-conditions.html)
  says that its web pages and web services log the IP address, the date, the
  time and the request, kept as long as their purpose requires; the FSDI
  terms say nothing more about the API. Nothing is sent before the visitor
  types.
- **No guarantee.** The service is provided on a best-effort basis, and
  changes that are not backwards compatible are announced one month in
  advance on the
  [geoadmin-api mailing list](https://groups.google.com/group/geoadmin-api).
  When it fails, the search still finds stations by their label.
- **Labels are HTML.** Each result's `label` carries tags such as `<b>`. The
  site reads it as text, never as HTML.

## Other OFCOM datasets

Published on the same portal and not used yet:

- `ch.bakom.mobilnetz-3g`, `-4g`, `-5g`: availability of mobile networks.
- `ch.bakom.radio-fernsehsender`: radio and television transmitters, updated
  daily.

## Adding a source

Open an issue first. Say who publishes the data, under which terms, how often
it changes, and how it would be kept up to date. A source that needs a login,
an API key or a manual download needs a plan for that before any code.
