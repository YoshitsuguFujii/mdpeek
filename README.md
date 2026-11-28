# mdpeek

[日本語はこちら](README_jp.md)

`mdpeek <file.md>` is a CLI for macOS that converts Markdown to static HTML and opens it in a new Google Chrome tab. Each run saves a separate HTML file, so you can compare it with earlier tabs while they keep what they showed. It uses no HTTP server and no background process.

Markdown is converted with the GitHub Flavored Markdown extension of [goldmark](https://github.com/yuin/goldmark). It supports Japanese text, tables, task lists, code blocks, links, and images.

## Installation

You need Go 1.23 or later and Chrome installed at `/Applications/Google Chrome.app`. You can install it on another Mac without cloning the repository.

```sh
go install github.com/YoshitsuguFujii/mdpeek@latest
mdpeek ./notes/design.md
```

If you see `mdpeek: command not found`, add the Go install directory to `PATH`. If you have not set `GOBIN`, it is usually this directory:

```sh
export PATH="$(go env GOPATH)/bin:$PATH"
```

If you have set `GOBIN`, add that directory to `PATH`. You can check it with `go env GOBIN`.

To update to a newer release, run the same `go install github.com/YoshitsuguFujii/mdpeek@latest`. To use `main` after the latest tag explicitly, specify `@main`. To pin a version, specify a published tag or commit as `@<version>`.

To install or build from source, run these in the root of the repository:

```sh
go install .
go build -o mdpeek .
```

## Usage

```sh
mdpeek README.md
mdpeek ./docs/仕様.md
mdpeek /absolute/path/to/notes.markdown
mdpeek --title "Review notes" ./notes/design.md
```

Pass one UTF-8 `.md` or `.markdown` file as the argument. The command prints the path of the generated HTML and exits. If you edit the Markdown and run it again, it makes a **new tab** and a new HTML file every time. Reloading an earlier tab still shows the Markdown as it was then.

Put `--title` before the file to change the HTML title that the browser tab shows. Without it, the file name is used. The top of the preview always shows the original file name.

If Chrome is not running or has no window, mdpeek opens Chrome in the background. If Chrome is running, it adds a new tab. The first time, macOS may ask you to allow control of Chrome.

The preview shows the original file name and path. Relative links and images are resolved from the location of the Markdown file, and links within the page move within the preview. When you scroll down a long page, a "↑" button to go back to the top appears at the bottom right.

## Where previews are saved

Generated HTML files stay in `~/.cache/mdpeek/preview-*.html`. You can change the location with `MDPEEK_OUTPUT_DIR`.

```sh
MDPEEK_OUTPUT_DIR=/tmp/mdpeek-previews mdpeek ./notes/design.md
```

Earlier HTML files are not deleted automatically. Remove the files you no longer need by hand. A tab that shows a deleted HTML file cannot show it after a reload. Images refer to the original files, so changing or deleting an original image changes what earlier tabs show too. The HTML contains the Markdown text, so take care when you share or back up the output directory.

The CSS and the short script for the back-to-top button are included in the HTML. Conversion does not call any external CDN, and no preview server is started.

## Mermaid diagrams

` ```mermaid ` code blocks are drawn as diagrams (SVG) in the preview. `~~~mermaid`, ` ```Mermaid `, and blocks inside lists and quotes are drawn too. The HTML of a document without mermaid blocks does not change.

- When macOS is in dark mode, diagrams are drawn with dark colors (if you switch while a preview is open, open it again to apply it).
- Wide diagrams are not shrunk; they scroll horizontally inside their block.
- A block with a syntax error shows its original source and the reason for the failure in that block only. The other diagrams and the text are still shown.
- Diagrams are drawn by the mermaid bundled in the HTML, with no network access. The CSP is not relaxed, and HTML or `%%{init}%%` settings written in a diagram source cannot run scripts.

The bundled version is `@mermaid-js/tiny@12.3.0` (the small build of mermaid 12.3.0), kept unmodified as `assets/mermaid.min.js`. Its version, source, integrity value, and SHA-256 are recorded in `assets/MERMAID_VERSION`.

### Unsupported diagrams and features

The bundled small build does not support the following diagrams and features. A block that uses one of them shows an error in that block only.

- Mind maps (`mindmap`)
- Architecture diagrams (`architecture-beta`)
- The ELK layout
- Math rendering
- Anything that must be fetched from outside, such as icon packs (the CSP forbids network access)

### File size

A preview of a document with mermaid blocks embeds mermaid and its license notices, so one HTML file is about 3MB (about 2.9MB for mermaid and less than 0.1MB for the notices). Preview HTML files are not deleted automatically, so each time you open a document with diagrams, about 3MB more stays in `~/.cache/mdpeek` (or `MDPEEK_OUTPUT_DIR`). The size of documents without diagrams does not change.

### Licenses

The license notices of mermaid and the packages bundled in it are here:

- `assets/mermaid.LICENSE`: the license of mermaid itself (MIT)
- `assets/mermaid.NOTICE.txt`: the name, version, and full license text of every bundled package. For DOMPurify, Apache-2.0 is chosen from `(MPL-2.0 OR Apache-2.0)`
- `assets/mermaid.bundled.txt`: the list of bundled packages (`name@version`)

`mermaid.NOTICE.txt` is also embedded in the binary, and a preview HTML with diagrams includes it as a comment at the start of the script. If you redistribute only a built binary to others, include the license notices in `assets/` with it.

### Updating and checking for vulnerabilities (for maintainers)

The scripts for updating and checking run on the maintainer's machine with Node and npm. You do not need Node to use mdpeek.

To update the bundled mermaid, follow these steps:

1. Run `node scripts/update-mermaid.mjs update <version>` (for example, `update 12.3.0`). If the integrity check of the downloaded files, the license allow list, or `npm audit` fails, it stops without changing `assets/`
2. Check the published vulnerabilities of the new version in GitHub Advisory, and review the diff of `assets/mermaid.NOTICE.txt`
3. Run `go test ./...` and the browser tests
4. Commit `assets/`

You can check the bundled version for vulnerabilities at any time with `node scripts/update-mermaid.mjs audit`. It runs `npm audit` on every bundled package, and if it finds a vulnerability, it shows the package and the fixed version and exits with a nonzero status. There is no CI, so run it by hand.

## Security and limitations

- The HTML is written to a temporary file before it is published, and a lock orders concurrent runs. On an input error, no partial HTML is published.
- Raw HTML and dangerous URLs in Markdown are disabled by goldmark's defaults. The file name and the original path are HTML-escaped, and the preview sets a Content Security Policy.
- The input file and the local images and links it refers to must exist on that machine. The Markdown text stays as a snapshot, but images themselves are not copied.
- Chrome is assumed to be installed at `/Applications/Google Chrome.app`. Opening a browser on Linux or Windows is not supported.
- If Chrome cannot be opened, the error message still shows the path of the saved HTML.

## Development checks

```sh
go test ./...
go vet ./...
go build -o mdpeek .
```

The browser tests, which check mermaid diagrams in a real Chrome, are in a Go module separate from mdpeek itself (they need Go 1.25 or later) and run only when you ask for them:

```sh
cd browsertest && go test ./...
```

They use Chrome at `/Applications/Google Chrome.app`. If it is elsewhere, set `MDPEEK_TEST_CHROME` to the path of the executable. If Chrome is not found, the tests are skipped with the reason (shown by `go test -v`).
