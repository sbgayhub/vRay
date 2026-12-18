# Releasing vRay

vRay uses MyGO's signed update format. The GitHub release workflow runs when a
tag named `v<version>` is pushed and requires the tag to match `version` in
`mygo.json`.

Before the first release, add these repository secrets:

- `MYGO_UPDATER_PRIVATE_KEY`: the complete `mygo-update.key` generated for the
  public key already stored in `mygo.json`. Do not replace or regenerate this
  key unless the update chain is intentionally being reset.
- Optional `MACOS_CERTIFICATE`, `MACOS_CERTIFICATE_PASSWORD`, `APPLE_ID`,
  `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD`: Developer ID signing and Apple
  notarization.
- Optional `WINDOWS_CERTIFICATE`, `WINDOWS_CERTIFICATE_PASSWORD`: Authenticode
  signing for the Windows executable and installer.

Add the release notes to `CHANGELOG.md` under a heading such as
`## [0.2.1] - 2026-10-30`, update `mygo.json`, commit both, then push the tag:

```sh
git tag v0.2.1
git push origin v0.2.1
```

The workflow creates a draft release, builds and uploads macOS, Windows and
Linux packages with signed update manifests, then publishes the release after
every platform succeeds. A local unsigned package can be built with:

```sh
mygo build -platform "windows/amd64"
```
