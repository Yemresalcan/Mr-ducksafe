<div align="center">

# 🦆 mr-ducksafe

**NVD CVE scanner for Windows-installed software — single binary, straight from the terminal.**

Not 500+ CVEs → ~10 action items. Risk in plain language, fix in one command.

**🇬🇧 English** · [🇹🇷 Türkçe](README.tr.md) · [🌐 Website](https://ducksafe.yesoftware.dev)

[![CI](https://github.com/yemresalcan/mr-ducksafe/actions/workflows/ci.yml/badge.svg)](https://github.com/yemresalcan/mr-ducksafe/actions/workflows/ci.yml)
[![Release](https://github.com/yemresalcan/mr-ducksafe/actions/workflows/release.yml/badge.svg)](https://github.com/yemresalcan/mr-ducksafe/actions/workflows/release.yml)
[![codecov](https://codecov.io/gh/yemresalcan/mr-ducksafe/branch/master/graph/badge.svg)](https://codecov.io/gh/yemresalcan/mr-ducksafe)
[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go)](https://go.dev/)
[![Platform](https://img.shields.io/badge/platform-Windows-blue)]()
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Data](https://img.shields.io/badge/data-NVD%202.0-red)](https://nvd.nist.gov/)

<br>

<img src="docs/demo.gif" alt="Demo: scan finds three vulnerable apps, fix updates them, and a relaxed duck card appears" width="960">

</div>

---

## 🎬 Promo Video

<a href="https://youtu.be/khb8hNfTLYg"><img src="docs/media/thumbnail.png" alt="mr-ducksafe promo video — hundreds of CVEs → a few actions" width="720"></a>

- ▶️ **YouTube (1:59):** [https://youtu.be/khb8hNfTLYg](https://youtu.be/khb8hNfTLYg) — the problem, how it works, live demo, CI usage, privacy (recorded with v0.1, before `fix` and `card`)
- 📱 **Shorts (0:36, vertical):** [docs/media/mr-ducksafe-short.mp4](docs/media/mr-ducksafe-short.mp4)

Both videos are narrated in English. They and the thumbnail are generated in code from the scan output in `scripts/demo/` — see [Regenerating the promo material](#regenerating-the-promo-material).

---

## Why?

The Adobe Acrobat, Chrome, Firefox, Node.js... on your machine — their **old versions** carry serious security vulnerabilities. Nobody wants to track them manually. `mr-ducksafe` automates exactly that:

- 🔍 **Single `.exe`** — no install, no runtime, no account
- 🌐 **The right data source:** [NVD CVE API 2.0](https://nvd.nist.gov/) (official, CPE-based, ideal for desktop)
- 📊 **Guided summary:** grouped per application, most urgent first
- 🔥 **Real urgency:** CVEs that attackers already use ([CISA KEV](https://www.cisa.gov/known-exploited-vulnerabilities-catalog)) or are likely to use soon ([EPSS](https://www.first.org/epss/)) come first
- 🧠 **Risk in plain language:** not "Use-after-free in XSLT" → "the application can be hijacked through a memory error"
- 🛠️ **Action-oriented:** a `winget upgrade` or update link for every finding
- 🗂️ **Local history:** every scan is written to SQLite, accessed with `history` and compared with `diff`
- ⚙️ **CI-friendly:** `--format=json`, `--output FILE`, `--fail-on=high`, `NO_COLOR` support
- 🔒 **Privacy:** scanning is fully local; only `vendor:product` names go to NVD, never your versions

**Platform:** Windows. Linux/macOS may follow later.

---

## How It Works

```
 1. Scan             2. Match              3. Query                 4. Explain
 Windows Registry → 50 curated mappings → NVD CVE API 2.0       → plain-language risk
 (installed apps)     name → CPE            (CPE + version range)    + winget / update link
   143 apps             21 matches          525 CVEs                 14 action items
```

*Numbers from one sample scan of a developer PC — your results will differ.*

1. **Scan** — name, version and publisher of installed software are read from the `HKLM`/`HKCU` Uninstall keys.
2. **Match** — each program is linked to a **CPE** identifier using the rules (exact name or regex) in [`mappings.yaml`](internal/matcher/data/mappings.yaml). Unmatched programs can be listed with `--show-unmatched`.
3. **Query** — every NVD record of each matched CPE is downloaded; each CVE's affected version ranges are compared with the installed version.
4. **Explain** — findings are grouped per application and sorted most-urgent first (known exploited → likely to be exploited → severity); each group gets an urgency, a plain-language risk and a fix command.

### Speed and rate limits

| | NVD request limit | Typical scan (~20 matches) |
|---|---|---|
| no `NVD_API_KEY` | 5 requests / 30 s (~6 s apart) | 2–4 minutes |
| with `NVD_API_KEY` | 50 requests / 30 s (~0.7 s apart) | ~15–20 seconds |

Large products such as Chrome need several requests. Results are kept on disk for 24 hours (`~/.mr-ducksafe/cache`), so the next scan takes about a second; `--refresh` downloads fresh data.

---

## Installation

### Prebuilt binary (recommended)

Download the archive matching your OS from [GitHub Releases](https://github.com/yemresalcan/mr-ducksafe/releases) and put the `mr-ducksafe.exe` (or `mr-ducksafe`) file on your PATH.

Every release ships with a **SHA256 checksum** and an **SBOM** (`*.sbom.json`, CycloneDX).

### Scoop (Windows)

```powershell
# Direct install via manifest URL (no bucket required):
scoop install https://github.com/yemresalcan/mr-ducksafe/releases/latest/download/mr-ducksafe.json
```

> The Scoop manifest will ship as a release artifact in the next version.

### `go install`

With Go 1.25+ installed, one command:

```sh
go install github.com/yemresalcan/mr-ducksafe/cmd/mr-ducksafe@latest
```

> The binary lands in `%USERPROFILE%\go\bin` (or `$GOPATH/bin`); make sure that folder is on your PATH.

### Build from source

Requires Go 1.25+.

```sh
git clone https://github.com/yemresalcan/mr-ducksafe
cd mr-ducksafe
go build -o mr-ducksafe.exe ./cmd/mr-ducksafe
```

### NVD API key (recommended — 10x faster)

[Get a free key](https://nvd.nist.gov/developers/request-an-api-key), then:

```powershell
setx NVD_API_KEY "<key>"
```
> Open a new terminal. `setx` does not affect the current session.

### Uninstall

Delete `mr-ducksafe.exe` and the `%USERPROFILE%\.mr-ducksafe\` folder that holds scan history. Nothing else is written to the registry or the system.

---

## Language (English / Türkçe)

The first time you run mr-ducksafe in a terminal it asks which language to use and remembers the answer. Output, help texts and the plain-language advice are available in English and Turkish.

```sh
mr-ducksafe lang          # show the current language
mr-ducksafe lang tr       # switch to Turkish (saved)
mr-ducksafe scan --lang en          # this run only
```

`MR_DUCKSAFE_LANG=en|tr` also overrides the saved choice. In CI and other non-interactive runs nobody is asked and the default is English. JSON output is the same in both languages.

---

## Quick Usage

```sh
mr-ducksafe scan                       # guided summary
mr-ducksafe fix                        # choose vulnerable apps to update
mr-ducksafe card                       # share your result as a picture
mr-ducksafe scan --details             # full CVE table
mr-ducksafe scan --app "Chrome"        # Chrome only
mr-ducksafe scan -o report.json --format=json  # write to file for CI/scripts
mr-ducksafe scan --fail-on=high        # high+ finding → exit 1 (CI)
mr-ducksafe scan --fail-on=kev         # only fail on CVEs known to be exploited
mr-ducksafe diff                       # what changed since the previous scan
mr-ducksafe history                    # past scan records
mr-ducksafe prune --older-than=30d     # delete old records
```

---

## Sample Output

Illustrative output; your applications and numbers will differ.

```
mr-ducksafe — 3 applications need updating (467 vulnerabilities)

  HIGH  Adobe Acrobat Reader DC  20.012.20043
          279 high · 151 medium · 27 low
          Urgency: Update now — attackers are already using this.
          Exploit: exploited in the wild: CVE-2021-21017, CVE-2023-21608, CVE-2021-28550 +2
          Risk:    Code can be executed on your computer remotely, over the internet.
          Fix:     winget upgrade --id Adobe.Acrobat.Reader.64-bit

  HIGH  Git  2.50.0
          1 high
          Urgency: Update now — attackers are already using this.
          Exploit: exploited in the wild: CVE-2025-48384
          Risk:    This version has serious vulnerabilities; an attacker could harm your system.
          Fix:     winget upgrade --id Git.Git

  CRIT  Mozilla Firefox (x64 en-US)  160.0
          2 critical · 5 high · 2 medium
          Urgency: Update immediately — critical risk.
          Risk:    The application can be hijacked through a memory error.
          Fix:     winget upgrade --id Mozilla.Firefox

  Details: mr-ducksafe scan --details        (full CVE list)
           mr-ducksafe scan --app "<name>"   (single application)
  122 other programs are not recognized and were not checked (--show-unmatched).
```

If an application cannot be looked up (NVD error, unreadable version), the report lists it under "could not be checked" instead of treating it as clean.

---

## Commands

### `scan` — run the scan

```
$ mr-ducksafe scan --help

Scan installed software and produce a CVE report

Flags:
      --app string       only show applications whose name contains this text
      --details          show all CVEs as a table instead of the summary
      --fail-on string   exit 1 when threshold is crossed: kev | critical | high | medium | low
      --format string    output format: table | json | markdown (default "table")
  -o, --output string    write the report to this file (default: stdout)
      --no-epss          do not download exploit probability scores (EPSS)
      --refresh          download fresh data instead of using the 24-hour cache
      --show-unmatched   also show software that could not be matched
```

### `history` — list past scans

```
$ mr-ducksafe history --limit 5

ID  Date                 Status   Time  Findings
12  2026-06-03 14:21:08  success  18s   521
11  2026-06-02 09:14:22  success  21s   519
10  2026-06-01 18:02:11  failed   4s    -
```

### `fix` — update what is vulnerable

```
$ mr-ducksafe fix

2 vulnerable applications can be updated:

  1   Git          2.50.0 → 2.56.1.2   1 vulnerability, attackers already use it
  2   GitHub CLI   2.86.0 → 2.108.0    2 vulnerabilities

Close the applications first. Which ones to update? (1,3 / all / Enter to cancel): 1

Updating Git to 2.56.1.2...
✓ Git updated, 1 vulnerability closed

Saved: C:\Users\you\ducksafe-card.png
```

- Nothing is updated without your choice, and there is no flag to skip the question.
- Updates are installed by [winget](https://learn.microsoft.com/windows/package-manager/winget/), which shows license terms and asks for administrator rights itself.
- Afterwards the PC is scanned again: `✓` means the vulnerabilities are really gone, not just that the installer finished.
- Applications winget cannot update are listed with their download page.
- The [result card](#card--share-your-result) is saved and opened at the end; `--no-card` turns this off.
- `--dry-run` only shows the list; `--app "Git"` limits it to one application.

### `card` — share your result

`mr-ducksafe card` saves and opens a picture (`ducksafe-card.png`, in the current folder) with a duck that shows how your PC is doing. `fix` does this by itself after an update.

| Before `fix` | After `fix` |
|---|---|
| ![A panicking duck: 3 programs have holes that attackers already use](docs/media/card-panicked.png) | ![A relaxed duck with sunglasses: no known vulnerabilities found](docs/media/card-calm.png) |

- **Safe to share:** the card contains only counts. No program names, versions or CVE numbers, and nothing is uploaded.
- **Honest:** the duck only relaxes if every recognized program was checked and nothing was found.
- `-o my-card.png` changes the file name.

### `diff` — see what changed

```
$ mr-ducksafe diff            # the last two scans; or: mr-ducksafe diff <old-id> <new-id>

Scan #12 (2026-12-15 09:14) → #13 (2026-12-22 09:12)

+ 1 new
    GitHub CLI 2.86.0: CVE-2026-48501

✓ 1 fixed
    Git 2.50.0: CVE-2025-48384 KEV

457 still open
```

Applications that were uninstalled, or could not be checked in one of the scans, are listed separately and never counted as fixed. Scans made with v0.1 cannot be compared.

### `mapping check` — validate a mappings file

```sh
mr-ducksafe mapping check internal/matcher/data/mappings.yaml --online
```

For contributors: finds mistakes in `mappings.yaml`; `--online` also checks that NVD knows every CPE.

### `prune` — delete old records

```sh
mr-ducksafe prune --older-than=30d
```

### `version`

```sh
$ mr-ducksafe version
mr-ducksafe v0.3.0
```

### Global flags

| Flag | Description |
|---|---|
| `--db PATH` | SQLite DB path (default: `~/.mr-ducksafe/mr-ducksafe.db`) |
| `--no-color` | Disable colored output (`NO_COLOR` env is also honored) |
| `--verbose` | Detailed logging |

---

## Exit Codes

| Code | Meaning |
|---|---|
| 0 | Success, `--fail-on` threshold not crossed |
| 1 | Threshold crossed (`--fail-on`) or CLI error |
| 2 | Scan error (NVD unreachable, scanner failed), or `--fail-on` was given and some applications could not be checked |

---

## Privacy

- Scanning is fully **local**.
- NVD receives only product names: `GET ?virtualMatchString=cpe:2.3:a:vendor:product` (HTTPS). Versions are compared on your machine.
- EPSS scores are downloaded as one public file for all CVEs, so nobody learns which ones concern you. `--no-epss` turns this off.
- Requests **do not** include machine name, user info, or IP.
- Results live in a local SQLite database at `~/.mr-ducksafe/mr-ducksafe.db`.
- No telemetry whatsoever.

---

## Architecture (overview)

```
cmd/mr-ducksafe ──► internal/cmd (Cobra: scan/fix/card/diff/history/prune/...)
                         │
                         ▼
                  internal/scanengine ──► orchestration (goroutine + semaphore)
                         │
        ┌────────────────┼────────────────┬────────────────┐
        ▼                ▼                ▼                ▼
   internal/      internal/        internal/        internal/
    scanner        matcher          vuln             store
   (Win Reg)    (50 mappings)     (Client iface)    (SQLite)
                                       ├─ nvd       (~/.mr-ducksafe/...)
                                       └─ osv

                  internal/epss    ──► exploit probability scores
                  internal/priority ─► known exploited → likely → severity
                  internal/fix     ──► what can be updated, did it help?
                  internal/winget  ──► list and install updates
                  internal/card    ──► draw the shareable picture
                  internal/diff    ──► compare two scans
                  internal/report  ──► table | json | markdown | summary
                  internal/advice  ──► severity + keyword → risk text
                  internal/tui     ──► banner + spinner
```

**Key principle:** the data source (`vuln.Client`) sits behind an interface. NVD and OSV both implement it, and scanengine doesn't care which one.

---

## Using It in CI/CD

When the `--fail-on` threshold is crossed the process exits with **code 1**, so it turns a pipeline red on its own. Example GitHub Actions workflow (weekly scan on a Windows runner, JSON report kept as an artifact):

```yaml
# .github/workflows/cve-scan.yml
name: cve-scan
on:
  schedule: [{ cron: "0 6 * * 1" }]   # every Monday 06:00 UTC
  workflow_dispatch:
jobs:
  scan:
    runs-on: windows-latest            # or your own self-hosted Windows runner
    steps:
      - uses: actions/setup-go@v5
        with: { go-version: "1.25" }
      - run: go install github.com/yemresalcan/mr-ducksafe/cmd/mr-ducksafe@latest
      - run: mr-ducksafe scan --fail-on=high --format=json -o report.json
        env:
          NVD_API_KEY: ${{ secrets.NVD_API_KEY }}
      - uses: actions/upload-artifact@v4
        if: always()
        with: { name: cve-report, path: report.json }
```

> The real value shows up on self-hosted runners or scheduled tasks (Task Scheduler) that scan **your own machines**; a GitHub-hosted runner only scans its own image.

### JSON output schema

Report produced by `--format=json` (`schemaVersion: "1"`):

```json
{
  "schemaVersion": "1",
  "scanId": 15,
  "startedAt": "2026-06-04T22:56:04+03:00",
  "finishedAt": "2026-06-04T22:56:19+03:00",
  "appsTotal": 143,
  "countsBySeverity": { "critical": 7, "high": 322, "medium": 163, "low": 33 },
  "findings": [
    {
      "appName": "Google Chrome",
      "appVersion": "148.0.7778.179",
      "cveId": "CVE-2026-13798",
      "severity": "critical",
      "fixedVersion": "150.0.7871.46",
      "epss": 0.00443,
      "summary": "Heap buffer overflow in Chromecast in Google Chrome ..."
    }
  ],
  "unmatched": [
    { "name": "Some Internal Tool", "version": "1.2.3", "publisher": "Contoso" }
  ]
}
```

- `severity`: `critical` · `high` · `medium` · `low` (· `unknown`)
- `fixedVersion` and `references` appear only when the data source provides them (empty fields are omitted).
- `kevAdded` (date) appears only when CISA lists the CVE as exploited; `epss` is the exploit probability (0–1).
- `incomplete` lists applications that could not be checked: their result is unknown, not clean.
- `warnings` appears only on partial failures (e.g. a single NVD request failed).
- `--format=markdown` produces a table ready for a PR comment or wiki page.

---

## Supported Applications (50)

<details>
<summary>Show the list</summary>

| Category | Applications |
|---|---|
| Browsers | Google Chrome · Mozilla Firefox · Microsoft Edge · Opera · Brave |
| Office, PDF, email | Adobe Acrobat Reader · Foxit PDF Reader · LibreOffice · Thunderbird |
| Developer tools | Python 3 · Node.js · Git · GitHub CLI · Go · Cursor · Visual Studio Code · IntelliJ IDEA · PyCharm · GoLand · WebStorm · Docker Desktop · Postman · MySQL Workbench · OpenSSL |
| Communication & cloud | Discord · Zoom · Microsoft Teams · Microsoft OneDrive |
| Remote access, network, file transfer | TeamViewer · AnyDesk · PuTTY · FileZilla Client · WinSCP · Wireshark · OpenVPN |
| Media & design | VLC media player · iTunes · IrfanView · Spotify · Steam · Adobe Photoshop · Adobe Illustrator · Adobe Premiere Pro · GIMP · Inkscape · Blender · Audacity |
| Utilities | 7-Zip · Notepad++ · WinRAR |

Source: [`internal/matcher/data/mappings.yaml`](internal/matcher/data/mappings.yaml). Missing an app? Open a [new mapping](#contributing-adding-a-new-mapping) PR.

</details>

---

## FAQ / Troubleshooting

**The scan is very slow.**
Without `NVD_API_KEY`, NVD allows only 5 requests per 30 seconds. A free key makes it ~10x faster (see [NVD API key](#nvd-api-key-recommended--10x-faster)).

**One of my applications is missing from the report.**
It probably could not be matched. Check with `mr-ducksafe scan --show-unmatched`; if it is listed there, open a mapping PR or a [new mapping issue](.github/ISSUE_TEMPLATE/new_mapping.yml).

**The "Fix" line says "Update the application to the latest version" instead of a `winget` command.**
That application's mapping has no `winget_id` yet. Try `mr-ducksafe fix`: it asks winget directly and does not need one.

**Why are Microsoft Office, Java, Slack or OBS Studio not supported?**
NVD either has no entry for them or describes their versions in a way that cannot be compared with the installed one (Office is just "2019"). Reporting them as clean would be wrong, so they are listed as unmatched.

**An old CVE is missing from the report.**
Records older than two years that claim to affect *every* version are skipped: NVD never added version data to them, and they would flag a browser released this week for a bug from 2007.

**Double-clicking `mr-ducksafe.exe` opens a window — is that right?**
Yes. When started from Explorer it runs `mr-ducksafe scan`, shows the report and waits for Enter before closing. For other commands and flags, open a terminal (PowerShell or cmd) and run it there.

**Windows SmartScreen shows a warning.**
Release binaries are not code-signed yet. Verify the archive's SHA256 against `checksums.txt`, then choose "More info → Run anyway".

**`scanner: this operating system is not supported yet` on Linux/macOS.**
Linux/macOS binaries are published, but the software scanner currently only reads the Windows Registry. dpkg/rpm/Homebrew support is not there yet.

**I got exit code 2.**
Scan error — usually NVD was unreachable (network, proxy, NVD maintenance). The cause is printed to stderr on the `scan failed: ...` line.

---

## Known Limitations

- **50 application mappings** — covers top software; the rest show up as "unmatched". Grows through community PRs.
- **Version schemes vary across applications** — the "Fix" column may stay empty (when NVD uses `versionEndIncluding` — like Adobe).
- **Category-based education only (Level A):** explanations derived from severity + keyword, not per individual CVE. LLM-assisted explanations are an idea for later.
- **Apps using build numbers** (e.g. older JetBrains) need a `version_from_name` regex added to `mappings.yaml` (example provided).

---

## Development

```sh
go test ./... -race                     # all tests
go test ./... -coverprofile=cover.out   # coverage
golangci-lint run                       # lint
go run ./cmd/mr-ducksafe mapping check internal/matcher/data/mappings.yaml

# Local cross-platform release smoke (goreleaser must be installed)
goreleaser release --snapshot --clean

# Manual cross-platform build
.\scripts\build.ps1 -Version "0.1.0"
./scripts/build.sh 0.1.0
```

### Regenerating the promo material

The demo at the top is drawn from the program's own output on an example PC, so run this after changing any text that `scan`, `fix` or `card` prints (requires Go, Python 3.10+, Pillow, ffmpeg):

```sh
python scripts/demo/render_gif.py                   # GIFs + website videos, English and Turkish
```

The README thumbnail and the videos under `docs/media/` are generated in code (requires Python 3.10+, Pillow, numpy, ffmpeg):

```sh
python scripts/video/render_video.py                # thumbnail + YouTube + Shorts
python scripts/video/render_video.py thumbnail      # thumbnail only
python scripts/video/render_video.py preview short  # a few preview frames
```

Terminal scenes use English translations (`scripts/demo/en/`) of the real scan output in `scripts/demo/*.txt`; music and sound effects are synthesized with numpy (no licensing issues). Narration runs locally with [Kokoro-82M](https://huggingface.co/hexgrad/Kokoro-82M) (Apache-2.0): `pip install kokoro-onnx`, then download `onnx/model.onnx` and `voices/af_heart.bin` from [onnx-community/Kokoro-82M-v1.0-ONNX](https://huggingface.co/onnx-community/Kokoro-82M-v1.0-ONNX) and point `KOKORO_MODEL` / `KOKORO_VOICES` at them (details at the top of the script). Set `DUCKSAFE_TTS=off` to render without narration. YouTube title/description/chapter text: [docs/media/YOUTUBE.md](docs/media/YOUTUBE.md).

**Documents:**
- Design: [docs/superpowers/specs/2026-05-23-mr-ducksafe-design.md](docs/superpowers/specs/2026-05-23-mr-ducksafe-design.md)
- CLI-only pivot: [docs/superpowers/specs/2026-06-03-cli-only-pivot-design.md](docs/superpowers/specs/2026-06-03-cli-only-pivot-design.md)
- Implementation plan: [docs/superpowers/plans/2026-05-24-mr-ducksafe-mvp.md](docs/superpowers/plans/2026-05-24-mr-ducksafe-mvp.md)

---

## Contributing: Adding a New Mapping

Open a PR against `internal/matcher/data/mappings.yaml`. Each entry:

```yaml
- registry_name: "App Name"          # or registry_name_pattern (regex)
  publisher: "Vendor"
  identifier:
    type: cpe
    value: "cpe:2.3:a:vendor:product"
  version_normalize: "semver"        # semver | fourpart | calver
  version_from_name: "(\\d+\\.\\d+)" # optional — extract version from name
  winget_id: "Vendor.Product"        # optional — remediation command
  update_url: "https://..."          # optional — manual update link
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full steps. Verify CPEs via [nvd.nist.gov/products/cpe/search](https://nvd.nist.gov/products/cpe/search).

Use the [issue templates](.github/ISSUE_TEMPLATE/) to report a bug, request a feature, or suggest a new mapping.

---

## Roadmap

**v0.1** ✅
- Windows Registry scanner, NVD matching, 50 curated mappings
- Guided summary + winget remediation, history, JSON/Markdown output

**v0.2 — results you can trust** ✅
- Every NVD page is read and full version numbers are compared
- Known exploited (KEV) and likely exploited (EPSS) CVEs first
- Applications that could not be checked are shown
- `diff`, 24-hour cache, `mapping check`

**v0.3 — fix it and show it** ✅
- `fix`: update selected applications through winget and verify the result
- `card`: a shareable picture of the result

**v0.4 (planned)**
- `watch`: scheduled scans that notify only about new findings
- `ignore`: silence a CVE with a reason and an end date

**Later**
- 200+ mappings (via community PRs), winget and Scoop packages, HTML report
- Linux and macOS scanners

---

## License

[MIT](LICENSE) — Copyright (c) 2026 Yunus Emre Salcan

---

<div align="center">

**Finding and fixing vulnerabilities should never have been this simple.** 🦆

</div>
