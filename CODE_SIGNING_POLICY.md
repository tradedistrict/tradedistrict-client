# Code signing policy

Release binaries of the Trade District client are built by GitHub Actions from a tagged commit of this repository.
Releases are currently **unsigned** (an application to the SignPath Foundation was declined for lack of public
adoption; we may reapply later). Windows may warn about an unknown publisher; verify the SHA-256 shown in the
release notes instead. If signing is added, every release will still be approved manually first.

## Roles
- **Author, reviewer and approver:** [@hannibalxc](https://github.com/hannibalxc), who owns the repository and approves every release.

## Rules
- Only binaries built by the release workflow from this repository's source are submitted for signing.
- Every release is approved manually before it is signed.
- Multi-factor authentication is required for the repository and the organization.
- The client contains no proprietary components; its dependencies are listed in `go.mod`.

## Privacy
This program talks only to `https://tradedistrict.app` to fetch price data, the addon package and version
information. It does not send personal data and has no analytics. See <https://tradedistrict.app/privacy>.
