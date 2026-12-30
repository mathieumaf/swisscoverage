# Changelog

## [0.8.0](https://github.com/mathieumaf/swisscoverage/compare/v0.7.0...v0.8.0) (2026-12-30)


### Features

* **api:** serve the counts of every snapshot, as JSON and CSV ([#95](https://github.com/mathieumaf/swisscoverage/issues/95)) ([1ee25a2](https://github.com/mathieumaf/swisscoverage/commit/1ee25a279d6b9dc22c7a91f639f9b4e7a762bc74))
* count each operator's cells, per technology ([#98](https://github.com/mathieumaf/swisscoverage/issues/98)) ([d62bef7](https://github.com/mathieumaf/swisscoverage/commit/d62bef7a1ce9169b7341df4d528dd9353e610b76))
* count the sites of each canton and municipality ([#107](https://github.com/mathieumaf/swisscoverage/issues/107)) ([4ea632c](https://github.com/mathieumaf/swisscoverage/commit/4ea632cc1b93e7544bc40aa05c7ea2dc87fd9a88))
* download every cell as a CSV file ([#106](https://github.com/mathieumaf/swisscoverage/issues/106)) ([7a53bd2](https://github.com/mathieumaf/swisscoverage/commit/7a53bd2251b9fcadf7aa6efd3c9f551c66d1782f))
* download every station as a CSV file ([#104](https://github.com/mathieumaf/swisscoverage/issues/104)) ([67b2fe9](https://github.com/mathieumaf/swisscoverage/commit/67b2fe95ad8f5d30f5651ecff7fb4488303f8d04))
* **web:** chart the number of sites over time ([#97](https://github.com/mathieumaf/swisscoverage/issues/97)) ([2f4983f](https://github.com/mathieumaf/swisscoverage/commit/2f4983fb5be4f628a448eec55db1f15b193c158b))


### Bug Fixes

* **deps:** Bump @fontsource-variable/manrope from 5.3.2 to 6.0.0 in /web ([#103](https://github.com/mathieumaf/swisscoverage/issues/103)) ([86a4c9f](https://github.com/mathieumaf/swisscoverage/commit/86a4c9f72f67cc5238a479110d7534b985f93177))
* **deps:** Bump github.com/jackc/pgx/v5 ([#100](https://github.com/mathieumaf/swisscoverage/issues/100)) ([9c17ed8](https://github.com/mathieumaf/swisscoverage/commit/9c17ed81e986948b4d480777927913fbae5db62f))
* **deps:** Bump the web-production-dependencies group ([#102](https://github.com/mathieumaf/swisscoverage/issues/102)) ([92b8220](https://github.com/mathieumaf/swisscoverage/commit/92b8220837b0e828e35c9c74806cc19423394890))

## [0.7.0](https://github.com/mathieumaf/swisscoverage/compare/v0.6.0...v0.7.0) (2026-12-24)


### Features

* **api:** serve what changed between two days ([#92](https://github.com/mathieumaf/swisscoverage/issues/92)) ([49fd201](https://github.com/mathieumaf/swisscoverage/commit/49fd201959908bc20989454b65e3ea4e7bc97806))
* **web:** show what changed between two days, on a map and as a list ([#94](https://github.com/mathieumaf/swisscoverage/issues/94)) ([ea0ae4e](https://github.com/mathieumaf/swisscoverage/commit/ea0ae4e462d463c145c95a31f9969666c8ba35b9))

## [0.6.0](https://github.com/mathieumaf/swisscoverage/compare/v0.5.0...v0.6.0) (2026-12-22)


### Features

* **ofcom:** read Salt's file and Sunrise's second, with France and temporary stations ([#80](https://github.com/mathieumaf/swisscoverage/issues/80)) ([489be8c](https://github.com/mathieumaf/swisscoverage/commit/489be8c3883aed9d36a9d96c249071e6e975a98d))
* **web:** give the map the screen on a phone ([#91](https://github.com/mathieumaf/swisscoverage/issues/91)) ([10bdf58](https://github.com/mathieumaf/swisscoverage/commit/10bdf58eed11764baf183e0de25eb941be91045b))


### Bug Fixes

* **deps:** Bump the web-production-dependencies group ([#85](https://github.com/mathieumaf/swisscoverage/issues/85)) ([01f007c](https://github.com/mathieumaf/swisscoverage/commit/01f007c56f524400affbb895d4ef19611d657f01))
* **deps:** Bump the web-production-dependencies group across 1 directory with 3 updates ([#89](https://github.com/mathieumaf/swisscoverage/issues/89)) ([56b2987](https://github.com/mathieumaf/swisscoverage/commit/56b29879b45ef0ac76f49edfea6aa9efd2458912))

## [0.5.0](https://github.com/mathieumaf/swisscoverage/compare/v0.4.0...v0.5.0) (2026-12-09)


### Features

* **web:** a dark map at night, and a theme menu ([#78](https://github.com/mathieumaf/swisscoverage/issues/78)) ([bc0da17](https://github.com/mathieumaf/swisscoverage/commit/bc0da17770ec6de40191923121d4bfeff202fb0d))


### Bug Fixes

* **deps:** Bump the web-production-dependencies group ([#73](https://github.com/mathieumaf/swisscoverage/issues/73)) ([d78e5ee](https://github.com/mathieumaf/swisscoverage/commit/d78e5ee8aac26b5e13d78e05d20ace51e76c863d))
* **web:** draw each sector 60 m long, so a city's no longer cover each other ([#79](https://github.com/mathieumaf/swisscoverage/issues/79)) ([5a6c3cc](https://github.com/mathieumaf/swisscoverage/commit/5a6c3ccc030479bb6105196cf65de28feda3cfbd))
* **web:** draw the cells from zoom 9, where the stations' clusters end ([#75](https://github.com/mathieumaf/swisscoverage/issues/75)) ([1702156](https://github.com/mathieumaf/swisscoverage/commit/170215618fa98781945aead1042bfd0eccae8beb))
* **web:** hide a station's sectors with its point when filters hide it ([#77](https://github.com/mathieumaf/swisscoverage/issues/77)) ([9ecde21](https://github.com/mathieumaf/swisscoverage/commit/9ecde21216c5c5efe43fa6fa6208cfe8ce003742))
* **web:** shorter map credits, behind a button on a small map ([#76](https://github.com/mathieumaf/swisscoverage/issues/76)) ([7c39226](https://github.com/mathieumaf/swisscoverage/commit/7c392269a801d0d262a7c8d996a0babbd48535d4))

## [0.4.0](https://github.com/mathieumaf/swisscoverage/compare/v0.3.0...v0.4.0) (2026-12-08)


### Features

* **api:** serve the cells as vector tiles (step 15) ([#64](https://github.com/mathieumaf/swisscoverage/issues/64)) ([5665774](https://github.com/mathieumaf/swisscoverage/commit/56657742bdfb687867da08a24d5e471ca095a472))
* **web:** a sector per direction, and a station's cells on its sheet (step 15) ([#68](https://github.com/mathieumaf/swisscoverage/issues/68)) ([a8231e3](https://github.com/mathieumaf/swisscoverage/commit/a8231e3bf0ce95df8a2d9ac15067b4ae2d608b4a))
* **web:** draw the cells on the map, with band filters (step 15) ([#67](https://github.com/mathieumaf/swisscoverage/issues/67)) ([adeb4ba](https://github.com/mathieumaf/swisscoverage/commit/adeb4ba11b26a582d5516f367043e18a9a725c1b))
* **web:** show a station's cells on its page (step 15) ([#63](https://github.com/mathieumaf/swisscoverage/issues/63)) ([983db1a](https://github.com/mathieumaf/swisscoverage/commit/983db1a33194044e0c4718872cc9c0c6f35278b7))


### Bug Fixes

* **deploy:** watch the cells and run the import check every hour ([#66](https://github.com/mathieumaf/swisscoverage/issues/66)) ([4b09b09](https://github.com/mathieumaf/swisscoverage/commit/4b09b091404a1fe3597016abc6ce5c0115ec0097))

## [0.3.0](https://github.com/mathieumaf/swisscoverage/compare/v0.2.0...v0.3.0) (2026-12-07)


### Features

* **api:** serve the cells, per station, by area and per file (step 14) ([#59](https://github.com/mathieumaf/swisscoverage/issues/59)) ([7226b9b](https://github.com/mathieumaf/swisscoverage/commit/7226b9b195cfb070139d6e2831837ce4fda09606))
* **archive:** read the antenna database deliveries (step 14) ([#53](https://github.com/mathieumaf/swisscoverage/issues/53)) ([9545106](https://github.com/mathieumaf/swisscoverage/commit/95451062d52ac3868e536cb63ca1c5f126f68868))
* **ingest:** load the cells of OFCOM's antenna files (step 14) ([#58](https://github.com/mathieumaf/swisscoverage/issues/58)) ([ea9aca7](https://github.com/mathieumaf/swisscoverage/commit/ea9aca777989f56a22e730e450090868cc26c284))
* **ingest:** plan which antenna files to load (step 14) ([#56](https://github.com/mathieumaf/swisscoverage/issues/56)) ([f670c0d](https://github.com/mathieumaf/swisscoverage/commit/f670c0d12731bc01737dac5f2b51492049da3450))
* **store:** keep the cells of OFCOM's antenna files (step 14) ([#57](https://github.com/mathieumaf/swisscoverage/issues/57)) ([f97bfb4](https://github.com/mathieumaf/swisscoverage/commit/f97bfb4bac4b3f48d7229f18f02be397bad2b168))


### Bug Fixes

* **ofcom:** refuse a workbook with a text value over 1,000 characters ([#61](https://github.com/mathieumaf/swisscoverage/issues/61)) ([a40d8d0](https://github.com/mathieumaf/swisscoverage/commit/a40d8d0c88a729f84d00eb318773f63bba30dbd8))

## [0.2.0](https://github.com/mathieumaf/swisscoverage/compare/v0.1.0...v0.2.0) (2026-12-07)


### Features

* **ofcom:** read the workbooks of OFCOM's antenna database, and steps 12 and 13 done ([#49](https://github.com/mathieumaf/swisscoverage/issues/49)) ([69bcc99](https://github.com/mathieumaf/swisscoverage/commit/69bcc997efab6746071b953d27f997cff194c0af))


### Bug Fixes

* **deps:** Bump maplibre-gl from 6.19.0 to 6.20.0 in /web in the web-production-dependencies group ([#41](https://github.com/mathieumaf/swisscoverage/issues/41)) ([9bdc025](https://github.com/mathieumaf/swisscoverage/commit/9bdc0250a4609d1d3abd7136122bd105270eb50b))

## 0.1.0 (2026-12-05)


### Features

* a database role per program, probes, and the website's own address for the API ([#31](https://github.com/mathieumaf/swisscoverage/issues/31)) ([95ab349](https://github.com/mathieumaf/swisscoverage/commit/95ab349c4f571f5f9d111e550977f6fe1a7a4e53))
* a new look for the website, the map first ([#18](https://github.com/mathieumaf/swisscoverage/issues/18)) ([c8a0c1c](https://github.com/mathieumaf/swisscoverage/commit/c8a0c1ce29bfecb4756258382cb3854802403721))
* a page per station with its history, and a page about the site ([#15](https://github.com/mathieumaf/swisscoverage/issues/15)) ([535a10e](https://github.com/mathieumaf/swisscoverage/commit/535a10e4eca2647c3f618199e07262c4ffbadb22))
* a page that documents the API, generated from its contract ([#19](https://github.com/mathieumaf/swisscoverage/issues/19)) ([b6a43fe](https://github.com/mathieumaf/swisscoverage/commit/b6a43fe8fe0ee1f23f1c7b3294ba876546b20edd))
* add the database and the import that loads the archive into it ([#5](https://github.com/mathieumaf/swisscoverage/issues/5)) ([14cb3b9](https://github.com/mathieumaf/swisscoverage/commit/14cb3b9dc7d7ea4bf1cf1803f53bd48fe2effb0c))
* **ci:** releases prepared by release-please, with versioned images and charts, and step 6 done ([#45](https://github.com/mathieumaf/swisscoverage/issues/45)) ([1418c56](https://github.com/mathieumaf/swisscoverage/commit/1418c5691355351e357f768cf941b96f6ce2ae23))
* **deploy:** deployments through GitHub after the maintainer's approval, with rollbacks in the right order, and an alert when the import falls behind ([#38](https://github.com/mathieumaf/swisscoverage/issues/38)) ([4d193e7](https://github.com/mathieumaf/swisscoverage/commit/4d193e7bca8233c4db3ffe814e63bb62a81754b8))
* **deploy:** the API, the website and the daily import in the chart, over HTTPS behind the Gateway, each held to what it needs ([#36](https://github.com/mathieumaf/swisscoverage/issues/36)) ([81969d5](https://github.com/mathieumaf/swisscoverage/commit/81969d5e4bd85192945ceb6b2b7090e806469ed2))
* **deploy:** the database's Helm chart, with backups proved by a restore, and the migrations before each upgrade ([#35](https://github.com/mathieumaf/swisscoverage/issues/35)) ([e8c588d](https://github.com/mathieumaf/swisscoverage/commit/e8c588de088bd22d33d8a35ae95bb3a35a714ea6))
* **deploy:** the public cluster at Infomaniak, set up and tried, with GitHub's access held to deploying the programs ([#37](https://github.com/mathieumaf/swisscoverage/issues/37)) ([57c1165](https://github.com/mathieumaf/swisscoverage/commit/57c11651bc77bbccc06deb5a282d1f66a55abb0d))
* **deploy:** the site online through Cloudflare, with a trusted certificate, an origin that answers Cloudflare alone, and no stale 404 in its cache ([#39](https://github.com/mathieumaf/swisscoverage/issues/39)) ([9d31232](https://github.com/mathieumaf/swisscoverage/commit/9d312325734cfe4cf8dda4b0bbeec0bc5419415c))
* filter the map and find a station by its label ([#11](https://github.com/mathieumaf/swisscoverage/issues/11)) ([524a84c](https://github.com/mathieumaf/swisscoverage/commit/524a84ccf9112b5ccecf0cfbc56353a3b5a9c707))
* find an address, a postcode or a municipality on the map ([#14](https://github.com/mathieumaf/swisscoverage/issues/14)) ([6aee19a](https://github.com/mathieumaf/swisscoverage/commit/6aee19ad6466268693b1dec2f09002bd12713ab0))
* lay the project foundations ([4c6040f](https://github.com/mathieumaf/swisscoverage/commit/4c6040f3b693c9c862f2a7f1c2548ddfb066b04e))
* port the parser to Go and add the parse command ([#4](https://github.com/mathieumaf/swisscoverage/issues/4)) ([fb02d5d](https://github.com/mathieumaf/swisscoverage/commit/fb02d5dc0f2d494128912d1b4cc83700de2337ee))
* serve the public, read-only API and its contract ([#6](https://github.com/mathieumaf/swisscoverage/issues/6)) ([2c63ad3](https://github.com/mathieumaf/swisscoverage/commit/2c63ad313151e0e3f8bc7e9e3ccf29efa04ee761))
* show every station on a map, with a sheet per station ([#9](https://github.com/mathieumaf/swisscoverage/issues/9)) ([f9c92ae](https://github.com/mathieumaf/swisscoverage/commit/f9c92ae98147c37a21cb27e019bdf88b87dddaae))
* start the website, rendered on a server, in four languages ([#7](https://github.com/mathieumaf/swisscoverage/issues/7)) ([2e9158c](https://github.com/mathieumaf/swisscoverage/commit/2e9158cedf9b8d356aeca4a55b23e331e465f23a))
* style the website with Tailwind CSS ([#10](https://github.com/mathieumaf/swisscoverage/issues/10)) ([5b2b4b5](https://github.com/mathieumaf/swisscoverage/commit/5b2b4b55b34eb25263b1c955e4f3578cf4ff8875))
* the backend and web images, run in CI and published from main ([#27](https://github.com/mathieumaf/swisscoverage/issues/27)) ([f0bf4e3](https://github.com/mathieumaf/swisscoverage/commit/f0bf4e31d7af47d699993909b7551c475f94529d))


### Bug Fixes

* a station whose label holds a line break or is long reads back by its id ([#26](https://github.com/mathieumaf/swisscoverage/issues/26)) ([62e64b8](https://github.com/mathieumaf/swisscoverage/commit/62e64b822505c5b0cf9c69051013794c027e905a))
* **api:** answer 404, not 500, for a station id that is not text ([#21](https://github.com/mathieumaf/swisscoverage/issues/21)) ([3c8eab2](https://github.com/mathieumaf/swisscoverage/commit/3c8eab290b4ed0c63de1c73c72784ab6f37c8681))
* **ci:** keep the charts' comments and quotes at a release, and move appVersion with it ([#47](https://github.com/mathieumaf/swisscoverage/issues/47)) ([42dc0d8](https://github.com/mathieumaf/swisscoverage/commit/42dc0d803a18815425525e1bfdf62fa4927db8bc))
* **cmd:** print what a file says as text, not as terminal control sequences ([#22](https://github.com/mathieumaf/swisscoverage/issues/22)) ([f1f8316](https://github.com/mathieumaf/swisscoverage/commit/f1f8316c7fa684b4a13967d034937ddd45eb6d51))
* **deploy:** write the database image out in full, so Dependabot can update it ([#33](https://github.com/mathieumaf/swisscoverage/issues/33)) ([5c3db28](https://github.com/mathieumaf/swisscoverage/commit/5c3db2876687a9df6d4fd4eeddd37c45e72a1254))
* **deps:** Bump maplibre-gl from 6.18.0 to 6.19.0 in /web in the web-production-dependencies group ([#13](https://github.com/mathieumaf/swisscoverage/issues/13)) ([8ec66ca](https://github.com/mathieumaf/swisscoverage/commit/8ec66ca3cd1e4b0c491a7502fa938c4728c8fc2f))
* **ofcom:** keep a station whose label holds a NUL instead of stopping the import ([#20](https://github.com/mathieumaf/swisscoverage/issues/20)) ([30322d1](https://github.com/mathieumaf/swisscoverage/commit/30322d16a4680b3953b57bf7fbfdb4b551941dcc))
* report every label the station parser does not recognise ([#2](https://github.com/mathieumaf/swisscoverage/issues/2)) ([4b5ba1e](https://github.com/mathieumaf/swisscoverage/commit/4b5ba1ef3460e6b1e74510415446417a4030b91f))
* stop publishing positions far from Switzerland, and refuse a file with many ([#25](https://github.com/mathieumaf/swisscoverage/issues/25)) ([c29fdc6](https://github.com/mathieumaf/swisscoverage/commit/c29fdc6f827820bce68bf8b48009c8acf8d0ca85))
