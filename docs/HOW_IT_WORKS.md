# How it works

- **Network:** only `https://tradedistrict.app`. It fetches the addon manifest, the addon zip and hourly price data.
- **Files:** it writes `Interface\AddOns\TradeDistrict` and `Interface\AddOns\TradeDistrict_Data`. It reads the
  Windows registry and common folders to find the game. Nothing else on disk is changed.
- **Settings page:** served on `127.0.0.1` only, protected by a random key created each run.
- **Not touched:** the game process, memory, account, passwords, characters or chat.
- **No analytics, no auto-start.**

Releases are built by `.github/workflows/release.yml` on `v*` tags, from the tagged commit, and published with a
SHA-256 file. See [CODE_SIGNING_POLICY.md](../CODE_SIGNING_POLICY.md).
