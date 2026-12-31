# mise-scoop (WIP)

Verified on Linux with mise 2026.12.22 (`ls-remote`, `install` of ripgrep/jq/fd: bucket zip download, hash check, extract, PATH). Not yet run on Windows.

mise vfox **backend plugin**: `mise use scoop:<app>` installs a Scoop-bucket package without Scoop.

```
mise plugins install scoop https://github.com/BBDXF/oh-my-mise  # subdir plugin path TBD
mise use -g scoop:ripgrep
```

## MVP scope
- Buckets: Main, Extras, Versions, fetched as GitHub zips (no git; goes through mise `url_replacements` mirrors).
- Only the bucket's current version is installable.
- Supported: `url`(+array, `#/rename`), `hash` (required), `architecture`, `extract_dir`, `extract_to`,
  `bin` (PATH only, no shims), `env_add_path`, `env_set`, `notes`. zip/tar.* natively; 7z etc. need 7-Zip.
- Rejected with a clear message: `installer`, `pre_install`, `post_install`, `innosetup`, msi, hash-as-URL.

## Test
`lua test/manifest_test.lua` (pure logic only). Hooks need Windows + mise to verify.
