# Trade District tray client

A small Windows tray app for [Trade District](https://tradedistrict.app), the WoW: Forever auction house tool.
It is open source so you can see exactly what runs on your PC.

## What it does
- Finds your WoW: Forever install (registry, then common folders).
- Installs the **TradeDistrict** addon into `Interface\AddOns` and keeps it up to date.
- Downloads hourly auction house prices from `https://tradedistrict.app` and writes them to
  `Interface\AddOns\TradeDistrict_Data` so the addon can show them in game.
- Shows a tray icon with the last sync status and a local settings page (opens in your browser,
  only reachable from your own PC, protected by a random per-run key).

## What it does not do
- It does not read or send your game account, password, characters, chat or any game memory.
- It does not touch the game process. It only reads and writes files in the AddOns folder.
- By default it makes **no requests except to `tradedistrict.app`** (price data, the addon package, version check).
- It does not collect analytics or install itself to start with Windows.

## Install
Download the latest `TradeDistrict-windows-amd64.exe` (older versions keep their version in the name) from [Releases](../../releases/latest)
(also linked from <https://tradedistrict.app/download>). Step-by-step help: [docs/INSTALL.md](docs/INSTALL.md). Check its SHA-256 against the value in the release notes:

```powershell
Get-FileHash .\TradeDistrict-*-windows-amd64.exe -Algorithm SHA256
```

Release builds are produced by GitHub Actions from the tagged source (see `.github/workflows/release.yml`),
so the file you download is built from the code in this repository. See [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md)
for how signing works.

## Documentation
- [Install and first run](docs/INSTALL.md)
- [Troubleshooting](docs/TROUBLESHOOTING.md)
- [How it works and what it touches](docs/HOW_IT_WORKS.md)
- [Code signing policy](CODE_SIGNING_POLICY.md)

## Build
Needs Go 1.26 or newer.

```bash
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$(cat VERSION)" -o TradeDistrict.exe .
```

## License
MIT, see [LICENSE](LICENSE). The Trade District addon and website are separate projects and are not covered by this license.
Not affiliated with Blizzard Entertainment.
