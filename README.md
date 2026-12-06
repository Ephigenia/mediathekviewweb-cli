# MediathekViewWeb CLI

Search MediathekViewWeb and print video URLs, one per line. Go 1.21 or newer is
required; no browser cookies or third-party Go packages are needed.

## Usage

Search for a title or topic. By default, the CLI prints the best available
video URL for each result, one URL per line:

```console
$ go run ./cmd/mediathekviewweb -query zacki -size 2
http://tvdlzdf-a.akamaihd.net/dach/tivi/20/09/200916_1835_verfolgungsjagd_zaz/3/200916_1835_verfolgungsjagd_zaz_3360k_p36v15.mp4
http://tvdlzdf-a.akamaihd.net/dach/tivi/20/09/200915_1835_keine_angst_zaz/3/200915_1835_keine_angst_zaz_3360k_p36v15.mp4
```

Search results change over time. By default, the search matches the `topic` and
`title` fields, sorts by `timestamp` in descending order, and includes future
broadcasts. Use `-search-fields`, `-sort-by`, `-sort-order`, and `-future=false` to
change these. Pagination is controlled by `-offset` and `-size` (1-1000 results
per request).

Combine `-channel` and `-topic` filters with each other or with `-query`. At
least one of these options is required:

```console
$ go run ./cmd/mediathekviewweb -channel ard -topic tatort -size 1
https://ctv-videos.daserste.de/int/2026/04/19/DEGSM465724/DEGSM465724_15812_sendeton_1920x1080-50p-5000kbit.mp4
```

Each filter adds a separate API query on the `channel` or `topic` field;
`-search-fields` controls the fields matched by `-query` (previously `-fields`).
Omitted or empty
filters are ignored.

Use `-quality` to choose which video URLs to print. The default, `best`, selects
HD, then normal, then low. Choose `normal`, `low`, or `hd` for one quality, or
`all` to print every available URL in normal, low, HD order. Missing URLs are
skipped:

```console
$ go run ./cmd/mediathekviewweb -query zacki -size 1 -quality all
http://tvdlzdf-a.akamaihd.net/dach/tivi/20/09/200916_1835_verfolgungsjagd_zaz/3/200916_1835_verfolgungsjagd_zaz_2360k_p35v15.mp4
https://nrodlzdf-a.akamaihd.net/dach/tivi/20/09/200916_1835_verfolgungsjagd_zaz/3/200916_1835_verfolgungsjagd_zaz_808k_p11v15.mp4
http://tvdlzdf-a.akamaihd.net/dach/tivi/20/09/200916_1835_verfolgungsjagd_zaz/3/200916_1835_verfolgungsjagd_zaz_3360k_p36v15.mp4
```

Use `-fields` to select the output fields in the desired order:

```sh
go run ./cmd/mediathekviewweb -query "Shaun das Schaf" -channel kika -fields title,url_video_hd
```

Available fields are `url`, `title`, `topic`, `channel`, `date`, `timestamp`,
`description`, `duration`, `size`, `url_video`, `url_video_low`, `url_video_hd`,
`url_website`, `url_subtitle`, `filmlisteTimestamp`, and `id`. `date` is the
broadcast date in UTC (`YYYY-MM-DD`), derived from `timestamp`; timestamps
are Unix seconds, `duration` is in seconds, and `size` is in bytes. Missing
values are empty. Fields are tab-separated without a header and quoted when
needed (including for tabs and newlines).

The `url` field uses `-quality`; when selected, results without a matching URL
are skipped, and `-quality all` prints one row per available URL. Without `url`,
each result is printed once regardless of quality, and the explicit URL fields
contain their respective API values. The default `-fields url` retains the plain
one-URL-per-line format.

Use `--json` to print the complete API response, including result metadata and
all video URLs, instead of selected fields. `-fields` and `-quality` do not
affect JSON output:

```sh
go run ./cmd/mediathekviewweb -query zacki -size 1 --json
```

Redirect output to save URLs to a file; for example, request 50 results after
the first 100:

```sh
go run ./cmd/mediathekviewweb -query zacki -offset 100 -size 50 > urls.txt
```

To download files using titles as filenames, provide a file with one HTTP(S)
URL and title per line, separated by whitespace. Either order is accepted:

```text
https://example.com/video.mp4 Summen der Bienen
Abspecken mit Shaun    https://example.com/other.mp4
```

```sh
go run ./cmd/download-named urls.txt
```

Tab-separated output from `-fields title,url` or `-fields url,title` is also
accepted, including CSV-quoted titles.

The URL's path supplies the file extension (query parameters are ignored).
Downloads run in parallel in the current directory. Existing files are not
overwritten; invalid lines, duplicate filenames, missing extensions, and failed
downloads are reported as errors. Titles cannot contain control characters,
path separators, or `<`, `>`, `:`, `|`, `?`, or `*`; Windows also disallows
double quotes in filenames.

Run `go run ./cmd/mediathekviewweb -h` for all options, or build a standalone
executable:

```sh
go build -o mediathekviewweb ./cmd/mediathekviewweb
./mediathekviewweb -query zacki
```

## Development

Run `make help` for common tasks. `make build` writes the executable to `bin/`,
and `make run ARGS="-query zacki"` runs it directly.

Install [golangci-lint v2](https://golangci-lint.run/docs/welcome/install/local/),
[govulncheck](https://go.dev/doc/tutorial/govulncheck), and
[GoReleaser v2](https://goreleaser.com/install/) for linting, vulnerability
scanning, and release snapshots. These development tools may require a newer
Go version than the CLI's minimum of Go 1.21.

Use the latest patched Go release for development and release builds:
`govulncheck` also checks the standard library in your active Go toolchain.

```sh
make fmt
make check
make snapshot
```

CI runs linting, tests with race detection, vulnerability scanning, and snapshot
release builds on pull requests and pushes to `main`. Tests run on Linux, macOS,
and Windows, with an additional Go 1.21 compatibility check on Linux. Weekly
scheduled runs check for newly reported vulnerabilities. Dependabot checks Go
modules and GitHub Actions weekly.

## Releases

Push a semantic version tag, such as `v0.1.0`, to run the checks and publish a
GitHub release using GoReleaser. Tags such as `v0.1.0-rc.1` create prereleases.
The workflow uses GitHub's built-in token; no additional release secret is needed.

Releases include Linux, macOS, and Windows binaries for x86-64 and ARM64, plus
Linux and Windows x86 (32-bit) and Linux ARMv7. Unix archives use `.tar.gz`,
Windows archives use `.zip`, and `checksums.txt` contains SHA-256 checksums.
Use `make snapshot` to build the same archives locally in `dist/` without
publishing or creating a tag.

## Project policies

- [Contributing](CONTRIBUTING.md)
- [Security policy](SECURITY.md)
- [Code of conduct](CODE_OF_CONDUCT.md)
