# mksetupini-go user guide

English · [中文](usage.zh-CN.md)

## 1. What it does

`mksetupini` scans a local Cygwin release area (package tarballs plus `.hint` files) and writes
`setup.ini` — the package index read by the Cygwin installer `setup-x86_64.exe` — and, optionally,
`setup.xz` / `setup.zst` / `setup.bz2`. With it, any local directory or intranet HTTP server can be
used as a custom Cygwin mirror.

It is a Go port of `mksetupini` from Cygwin's calm:

- one static binary (`CGO_ENABLED=0`), no Python and no glibc requirements; runs on CentOS 7;
- with `--strict`, output is byte-identical to calm (except the timestamp lines);
- by default it runs in **lenient mode**: problems calm treats as fatal only produce warnings, and a usable setup.ini is still written.

## 2. Installation

### 2.1 Prebuilt binaries

```sh
# CentOS 7 / any x86_64 Linux
install -m 755 mksetupini-linux-amd64 /usr/local/bin/mksetupini
mksetupini --version
```

| File | Platform |
|---|---|
| `mksetupini-linux-amd64` | x86_64 Linux (incl. CentOS 7) |
| `mksetupini-linux-arm64` | aarch64 Linux |
| `mksetupini-windows-amd64.exe` | Windows x64 |

### 2.2 Building from source

Requires Go ≥ 1.25 on the build machine only.

```sh
git clone <this repo> mksetupini-go && cd mksetupini-go
make test          # run all tests
make build         # bin/mksetupini for the host platform
make dist          # static binaries for three platforms in dist/
# without make:
./build.sh 0.4.0   # the argument becomes the --version string
```

`make` takes the version from `git describe --tags` (e.g. `v0.4.0`).

## 3. Release area layout

Same layout as the official mirrors:

```
/srv/cygwin/                         ← --releasearea
├── x86_64/
│   ├── setup.ini                    ← generated index (--inifile)
│   ├── setup.zst / setup.xz         ← optional (--compress)
│   └── release/
│       ├── bash/
│       │   ├── bash-5.2.21-1.tar.xz
│       │   ├── bash-5.2.21-1.hint
│       │   ├── bash-5.2.21-1-src.tar.xz
│       │   ├── bash-5.2.21-1-src.hint
│       │   └── sha512.sum           ← optional; its hashes are used when present
│       └── ...
└── noarch/
    └── release/...                  ← architecture-independent packages
```

Notes:

- every tarball needs a `.hint` with the same base name (in lenient mode a version without one is skipped with a warning);
- `.tar.xz / .tar.zst / .tar.gz / .tar.bz2` are supported;
- tarball paths are written to the `install:` lines relative to `--releasearea`, so clients must see the same layout.

## 4. Generating the index

Typical invocation:

```sh
mksetupini --arch x86_64 \
           --releasearea /srv/cygwin \
           --inifile /srv/cygwin/x86_64/setup.ini \
           --compress xz,zst \
           --setup-version 2.926
```

Then verify it:

```sh
mksetupini --check-ini /srv/cygwin/x86_64/setup.zst   # prints OK when setup.exe can parse it
```

### 4.1 Options

| Option | Meaning |
|---|---|
| `--arch ARCH` | Required. `x86_64`, `aarch64` or `x86` |
| `-u, --inifile FILE` | Required. Output file, usually `<releasearea>/<arch>/setup.ini` |
| `--releasearea DIR` | Release area root, default `/var/ftp/pub/cygwin` |
| `--compress xz,zst,bz2` | Also write compressed copies. **setup.exe prefers setup.zst > setup.xz > setup.bz2 > setup.ini** |
| `--setup-version VER` | Value for `setup-version:` (setup.exe uses it to suggest upgrading itself) |
| `--release NAME` | Value for `release:` |
| `--disable-check LIST` | Checks to disable, comma separated or repeated: `missing-curr`, `missing-depended-package`, `missing-obsoleted-package`, `missing-required-package`, `curr-most-recent`, `missing-build-depended-package` |
| `--strict` | Apply calm's rules exactly: any error means no setup.ini |
| `--ignore-errors` | Only with `--strict`: continue after errors while reading packages |
| `--check-ini FILE` | Do not generate; check an existing setup.ini / .xz / .zst / .bz2 for characters setup.exe cannot parse. Exit code 1 if any are found |
| `--no-aarch64-restriction` | calm only lists base-related packages on aarch64; this lifts that restriction |
| `--timestamp SECS` | Fixed generation time (also read from `SOURCE_DATE_EPOCH`) for reproducible output |
| `--stats` | Print category statistics |
| `-v` / `-vv` | INFO / DEBUG logging (problems downgraded by lenient mode show up with `-v`) |
| `--version` | Print the version |

### 4.2 Exit codes

| Code | Meaning |
|---|---|
| 0 | Success (possibly with warnings in lenient mode) |
| 1 | Generation failed, or `--check-ini` found problems |
| 2 | Bad arguments, or `--check-ini` could not read the file |

## 5. Lenient vs strict mode

Lenient is the default (since v0.3.0 no calm check is fatal):

- bad package names, versions or filenames: read anyway, or only that file/version is skipped;
- missing hint, duplicate tar or hint for one version, install archive in a source package: that file or version is skipped;
- hint syntax errors are repaired and the hint is used (inner `"` becomes `'`, multi-line sdesc is joined, missing category becomes `Misc`, missing sdesc becomes the package name, invalid UTF-8 becomes U+FFFD);
- missing dependencies, missing source packages, timestamp ordering: warnings only;
- before writing, a safety pass handles non-ASCII characters outside quotes (Unicode whitespace becomes a space, anything else is dropped) and warns with line number and package, so setup.exe can always parse the file.

Use `--strict` when you need calm's exact behaviour.

## 6. Serving Windows clients

### 6.1 Over HTTP

```sh
# any static file server works, e.g.:
cd /srv/cygwin && python3 -m http.server 8080
# or nginx: location /cygwin/ { alias /srv/cygwin/; autoindex on; }
```

On Windows:

```bat
setup-x86_64.exe -X -O -s http://192.168.1.10:8080/
```

### 6.2 From a local directory or share

```bat
setup-x86_64.exe -X -O -s file:///D:/cygwin-mirror/
```

Useful setup.exe options:

| Option | Meaning |
|---|---|
| `-X` | Don't verify the signature (this tool writes no `setup.ini.sig`; required) |
| `-O` | Use only the site given with `-s`; don't fetch the official mirror list |
| `-s URL` | Mirror URL: the directory that contains `x86_64/` |
| `-q` | Unattended install |
| `-P pkg1,pkg2` | Extra packages to install |
| `-R C:\cygwin64` | Installation root |
| `-l D:\cygpkgs` | Local package download directory |

## 7. Keeping it up to date

```sh
# /etc/cron.d/mksetupini: rebuild every hour
0 * * * * root /usr/local/bin/mksetupini --arch x86_64 --releasearea /srv/cygwin --inifile /srv/cygwin/x86_64/setup.ini --compress xz,zst >>/var/log/mksetupini.log 2>&1
```

## 8. Troubleshooting

**setup.exe: `syntax error, unexpected $end, expecting COMMA or NL`**
setup.ini contains a non-ASCII character outside quotes (typically a non-breaking space in a hint's `requires:`). Fixed in v0.4.0: upgrade and regenerate. `mksetupini --check-ini setup.zst` shows the line and package.

**Changed packages don't show up in setup.exe**
1. An old `setup.zst` / `setup.xz` (e.g. synced from an official mirror) is still in the directory and setup.exe prefers it. Generate with `--compress xz,zst` or delete the old files (the tool warns when it finds them).
2. setup.exe caches setup.ini per mirror under its local package directory (`-l`, by default next to setup.exe). Delete the matching `http%3a%2f%2f...` directory and try again.

**`package 'xxx' doesn't have any versions`**
The package has hints but no tarballs (or all of them were skipped). It is left out of setup.ini; run with `-v` to see why.

**Lots of missing-dependency warnings**
Common with a partial mirror; generation still succeeds, but clients can't install the missing packages. Silence them with `--disable-check missing-required-package`.

## 9. Differences from calm

| Item | Notes |
|---|---|
| Lenient by default | See section 5; `--strict` matches calm |
| `--pkglist`, `--spell`, signing | Not implemented |
| SPDX license validation | Not implemented (doesn't affect setup.ini) |
| Places where calm crashes | Reported as normal errors |
| Directory traversal order | Sorted by name (only affects log order) |
| Missing release area | Error (calm writes an empty setup.ini) |
| Extras | `--compress`, `--check-ini`, `--timestamp`, `--no-aarch64-restriction` |

## 10. Development and tests

```sh
go test ./...
# differential test against Python calm (needs a calm checkout and its Python deps)
export PYTHONPATH=/path/to/calm
python3 testdata/gen/gen_tree.py /tmp/tree 1
testdata/gen/difftest.sh bin/mksetupini /path/to/calm python3 /tmp/tree
```

- `testdata/calm/`: calm's test release area and the outputs calm produces for it;
- `testdata/fixtures/`: calm's results for version comparison, dependency strings and hint parsing;
- `testdata/tarcases/`: archive edge cases;
- `testdata/gen/`: random tree generator and the differential test script.
