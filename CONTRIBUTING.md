# Contributing to mr-ducksafe

Thank you for helping. Issues and pull requests are welcome in English or Turkish.

The most useful contribution is **adding an application**: it needs no Go knowledge and takes about ten minutes.

## Add an application

1. Run `mr-ducksafe scan --show-unmatched` and pick a program from the list. Note its exact name.
2. Search the product at [nvd.nist.gov/products/cpe/search](https://nvd.nist.gov/products/cpe/search). You need the first five parts, for example `cpe:2.3:a:videolan:vlc_media_player`.
3. Open one of its recent CVEs on NVD and look at the affected versions. They must be **ranges in the same format as the installed version** ("up to (excluding) 3.0.21"). If NVD only lists single versions or names such as "2019", the application cannot be checked reliably, so please do not add it.
4. Add an entry to `internal/matcher/data/mappings.yaml`:

   ```yaml
   - registry_name: "App Name"          # exact name, or registry_name_pattern: "^App Name.*"
     publisher: "Vendor"
     identifier:
       type: cpe
       value: "cpe:2.3:a:vendor:product"
     version_normalize: "semver"        # semver | fourpart | calver
     version_from_name: "(\\d+\\.\\d+)" # optional: read the version from the name
     winget_id: "Vendor.Product"        # optional: see `winget search "App Name"`
     update_url: "https://..."          # optional: download page
   ```

5. Check it (`--online` asks NVD whether every CPE exists; it is much faster with an `NVD_API_KEY`):

   ```sh
   go run ./cmd/mr-ducksafe mapping check internal/matcher/data/mappings.yaml --online
   go run ./cmd/mr-ducksafe scan --app "App Name"
   ```

## Change the code

You need Go (version in `go.mod`). Before opening a pull request:

```sh
go vet ./...
go test ./...
golangci-lint run
```

- Add a test that fails without your change.
- User-facing text lives in `internal/i18n/messages.go` and needs both English and Turkish. If you only speak one, say so in the pull request.
- An application that could not be checked must never look clean. Please keep it that way.
- For larger features, open an issue first so we can agree on the approach.

## Report a wrong result

A false alarm or a missed vulnerability is a bug. Please include the application name and version as shown by `mr-ducksafe scan --details`, and the CVE ID.

Security problems in mr-ducksafe itself: see [SECURITY.md](SECURITY.md).
