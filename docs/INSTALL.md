# Install and first run

1. Download `TradeDistrict-<version>-windows-amd64.exe` and its `.sha256` file from the
   [latest release](https://github.com/tradedistrict/tradedistrict-client/releases/latest).
2. (Optional) verify it. In PowerShell, in the download folder:
   ```powershell
   Get-FileHash .\TradeDistrict-*-windows-amd64.exe -Algorithm SHA256
   ```
   The value must match the `.sha256` file.
3. Run the exe. The app is **not code-signed yet**, so Windows SmartScreen may show *Windows protected your PC*.
   Choose **More info**, then **Run anyway**. See [CODE_SIGNING_POLICY.md](../CODE_SIGNING_POLICY.md).
4. A tray icon appears near the clock. It finds WoW: Forever, installs the **TradeDistrict** addon and downloads prices.
5. Start the game and type `/td`. After a later sync, type `/reload` to load new prices.

The app does not start with Windows and does not update itself. Run it again after a restart. To update, download the
newest release and replace the old exe.

To remove it: close it from the tray menu, delete the exe, and delete `Interface\AddOns\TradeDistrict` and
`Interface\AddOns\TradeDistrict_Data` if you also want the addon gone.

Prefer no extra program? Install only the addon from
[CurseForge](https://www.curseforge.com/wow/addons/trade-district). It works from your own auction scans.
