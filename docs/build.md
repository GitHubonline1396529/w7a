# Build and Package w7a

`w7a` targets Windows 7 SP1, both 32-bit and 64-bit. The project must be built
with **Go 1.20.x**, the last Go release that supports Windows 7. Go 1.21 and
later are not suitable for this target.

## Install Go 1.20.14

The build script can install it locally:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\setup-go120.ps1
```

It downloads `go1.20.14.windows-amd64.zip` and extracts it to:

```text
%LOCALAPPDATA%\w7a\go1.20.14
```

The build script uses this toolchain explicitly, so a broken or newer `go.exe`
elsewhere on `PATH` is ignored.

## Build both w7a executables

```bat
scripts\build-w7a-exe.cmd
```

The script:

1. verifies `go1.20` and the icon resource objects;
2. runs `go test ./...`;
3. builds `dist\w7a\w7a64.exe` (`GOARCH=amd64`);
4. builds `dist\w7a\w7a32.exe` (`GOARCH=386`);
5. copies `config`, `skills`, `docs`, `LICENSE`, `THIRD_PARTY_NOTICES.md`, and the README files once;
6. writes `checksums.txt`.

## Manual build

```bat
set GOROOT=%LOCALAPPDATA%\w7a\go1.20.14
set PATH=%GOROOT%\bin;%PATH%
set CGO_ENABLED=0
set GOOS=windows

go version
go test ./...

set GOARCH=amd64
go build -trimpath -ldflags "-s -w" -o dist\w7a\w7a64.exe .\cmd\w7a

set GOARCH=386
go build -trimpath -ldflags "-s -w" -o dist\w7a\w7a32.exe .\cmd\w7a
```

## Application icon

The icon assets live in `images\icon`:

- `w7a-256.svg`, `w7a-32.svg`, `w7a-16.svg`: editable vector masters for
  large, medium, and 16 px sizes;
- `w7a-16.png`, `w7a-24.png`, ..., `w7a-256.png`: rendered sizes;
- `w7a.ico`: a 16/24/32/48/64/128/256 multi-size icon (BMP frames at 16-64,
  PNG frames at 128/256);
- `preview.png`: dark and light background preview.

The executables embed the icon through Windows resources in `cmd\w7a`:

- `resources\w7a.rc` declares resource ID `1` as the application icon;
- `cmd\w7a\rsrc_windows_amd64.syso` is linked into `w7a64.exe`;
- `cmd\w7a\rsrc_windows_386.syso` is linked into `w7a32.exe`.

Both `.syso` files are checked in, so a normal build needs only Go. After
changing the SVG or ICO (development only; needs Node.js, Python with Pillow,
and `windres`):

```bat
scripts\make-icon.cmd
scripts\make-icon-resource.cmd
```

`make-icon-resource.cmd` rebuilds the two `.syso` files with `windres` from
MSYS2/MinGW. Then run `scripts\build-w7a-exe.cmd` again. Windows may keep an
old icon in its cache after replacing an executable; refreshing the icon cache
or recreating a shortcut resolves that.

## Portable package layout

```text
dist\w7a\
  w7a32.exe
  w7a64.exe
  checksums.txt
  LICENSE
  THIRD_PARTY_NOTICES.md
  README.md
  README.zh_CN.md
  config\
    w7a.example.json
  skills\
    w7a-tool-call\
    win7-compat\
    powershell-2\
    file-tools\
    windows-admin\
    skill-authoring\
  docs\
    quickstart.md
    user-manual-zh.md
    MANUAL-zh.txt
    tools.md
    skills.md
    security.md
    architecture.md
    build.md
    changelog.md
    develop\
      performance-plan.md
    archive\
      rework-plan-v0.5.md
```

Both executables share the same config, skills, logs, and docs. Keep the whole
folder together when copying to a USB drive or another machine.

## Home and workspace

`w7a` uses two different locations:

- **Home**: `W7A_HOME`, or the directory containing the executable. Stores
  `config\w7a.json`, `skills\`, `logs\`, and docs.
- **Workspace**: the current working directory by default. This is where file
  tools operate; override it with `tools.workspace` in `config\w7a.json`.

## Notes for IT review

- No external Go modules are required; the executables use only the Go standard library.
- `w7a32.exe` is a 32-bit Windows executable; `w7a64.exe` is 64-bit.
- Go 1.20 is end-of-life but is the only practical toolchain for Windows 7.
- The agent connects only to the configured OpenAI-compatible endpoint.
- Command execution is enabled by default, but high-risk commands require
  confirmation and are written to `logs\commands.log`.
- Do not rename or encrypt EXE packages to bypass email controls. Use IT review,
  signing, or an internal software share.
- w7a is MIT-licensed; it is a downstream rework of win7-agent by Be-Young.
  Keep the upstream copyright notice in `LICENSE` and the third-party notices
  in `THIRD_PARTY_NOTICES.md` when redistributing.
