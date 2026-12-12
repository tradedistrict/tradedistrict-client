# Troubleshooting

**Windows says "unknown publisher".** The exe is unsigned. Verify the SHA-256 against the release, then use
*More info* > *Run anyway*.

**Antivirus flags it.** Unsigned Go programs are sometimes flagged by mistake. The source is in this repository and the
release is built by GitHub Actions; you can build it yourself (see the README) and compare.

**It cannot find WoW.** Open the tray menu settings page and set the game folder by hand
(the folder that contains `_forever_`).

**No prices in game.** Check the tray icon for the last sync status, then type `/reload` in game. The data addon
`TradeDistrict_Data` must be enabled on the character select AddOns screen.

**Nothing shows up for a new addon version.** Run the app again. It installs the new addon when it starts.

Still stuck? Open an [issue](https://github.com/tradedistrict/tradedistrict-client/issues) with the tray status text.
Do not include passwords or account details; the app never asks for them.
