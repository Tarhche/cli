# Tarhche CLI

`tarhche` manages a [Tarhche](https://tarhche.com) estate from a terminal, the way `docker` manages containers. It manages everything the web dashboard does: content (pages, comments, users, roles and the rest) and workloads (VMs, containers, images, networks, volumes, stacks and snapshots). It also opens a terminal in a workload, runs commands there, copies files in and out, and forwards a workload's ports to your machine. Run with `--desktop`, or opened as an app is (from Finder or the Dock, Explorer, or a desktop entry), it is a desktop app that uses the same contexts and sessions.

It is one binary per platform. On macOS and Windows it needs nothing beside it. On Linux it needs the C library every mainstream distribution has (glibc), which the desktop app opens its window through, and for the app GTK 4 (see [Linux](#linux-the-desktop-apps-library)); on a musl distribution such as Alpine, use the [Docker image](#docker), whose binary is the CLI alone and static. The binaries of 32-bit machines (`386`, `armv7`) are the CLI alone too.

The same app runs on phones and tablets: see [Android and iOS](#android-and-ios).

## Install

### Release binaries

Every [release](https://github.com/Tarhche/cli/releases) has an archive for each platform, plus a checksums file:

| OS | Architectures | Archive |
| --- | --- | --- |
| macOS | `amd64` (Intel), `arm64` (Apple silicon), `universal` (both) | `tarhche_<version>_darwin_<arch>.tar.gz` |
| Linux | `386`, `amd64`, `armv7`, `arm64` | `tarhche_<version>_linux_<arch>.tar.gz` |
| Windows | `386`, `amd64`, `arm64` | `tarhche_<version>_windows_<arch>.zip` |
| macOS, as an app | `universal` | `tarhche_<version>_darwin_app.zip` (`Tarhche.app`) |
| Android 11 and newer | `arm64` | `tarhche_<version>_android_arm64.apk` |

A Linux archive also holds the desktop app's entry and icon (`tarhche.desktop`, `tarhche.png`).

On Linux or macOS:

```sh
version=1.2.3 os=linux arch=amd64   # the release you want, without its v
base=https://github.com/Tarhche/cli/releases/download/v$version

curl -fsSLO "$base/tarhche_${version}_${os}_${arch}.tar.gz"
curl -fsSLO "$base/tarhche_${version}_checksums.txt"
sha256sum --check --ignore-missing "tarhche_${version}_checksums.txt"   # macOS: shasum -a 256 --check --ignore-missing ...

tar -xzf "tarhche_${version}_${os}_${arch}.tar.gz" tarhche
sudo install tarhche /usr/local/bin/
tarhche --version
```

On Windows, extract `tarhche.exe` from the zip into a directory on your `PATH`.

### The desktop app

The binary is the desktop app too. Started with no command and no terminal of its own, as an app is started, it opens the desktop app instead of printing its help; from a terminal it is the CLI, and `--desktop` opens the app from anywhere.

- **macOS:** unzip `tarhche_<version>_darwin_app.zip` and move `Tarhche.app` to `/Applications`. Finder, the Dock, Launchpad and Spotlight open it as the desktop app. Its binary is the CLI as well, so link it instead of installing a second one:

  ```sh
  sudo ln -sf /Applications/Tarhche.app/Contents/MacOS/tarhche /usr/local/bin/tarhche
  ```

- **Windows:** double-click `tarhche.exe`, or a shortcut to it, to open the desktop app. In a terminal it is the CLI. It is a console program, so a console window may flash for a moment as the app starts.
- **Linux:** with the binary on your `PATH`, install the desktop entry and its icon from the archive. Your desktop then lists Tarhche among its applications:

  ```sh
  install -Dm644 tarhche.desktop ~/.local/share/applications/tarhche.desktop
  install -Dm644 tarhche.png ~/.local/share/icons/hicolor/512x512/apps/tarhche.png
  ```

  Opened from a file manager without a terminal, the binary opens the desktop app as well. Where there is no display, it stays the CLI.

### Docker

```sh
docker run --rm -it ghcr.io/tarhche/cli --help
```

The image holds the CLI alone (no desktop app), a static binary on an empty base. It is published for `linux/amd64`, `linux/arm64`, `linux/386` and `linux/arm/v7`. Its tags are `latest` (the latest release), each release's version (`1.2.3`), and `main` (the latest commit on main). See [In Docker](#in-docker) below for keeping a session.

### With Go

```sh
CGO_ENABLED=0 go install -tags purego github.com/Tarhche/cli/cmd/tarhche@latest
```

This needs Go 1.27 or newer. The `purego` tag lets the desktop app be built without cgo; `-tags nodesktop` instead builds the CLI alone, a static binary that runs without any C library. A build like this reports its version as `dev`.

### macOS

The binaries and the app are not notarized. Anything downloaded with a browser is quarantined, and Gatekeeper refuses to run it. Remove the quarantine once:

```sh
xattr -d com.apple.quarantine /usr/local/bin/tarhche
xattr -dr com.apple.quarantine /Applications/Tarhche.app
```

Files downloaded with `curl`, as shown above, are not quarantined.

### Linux: the desktop app's library

The CLI needs no libraries. Only `--desktop` does: it opens its window through GTK 4, which most desktops have.

| Distribution | Install |
| --- | --- |
| Debian, Ubuntu | `sudo apt install libgtk-4-1` |
| Fedora | `sudo dnf install gtk4` |
| Arch | `sudo pacman -S gtk4` |

The app draws with the graphics card. On a machine without one, `WAILS_FLUIDUI_SOFTWARE=1 tarhche --desktop` lets the processor do it.

### Android and iOS

- **Android:** download `tarhche_<version>_android_arm64.apk` from the [release](https://github.com/Tarhche/cli/releases) on your phone and open it. Android asks whether the browser may install apps, and then whether to install this one. From then on the app [updates itself](#upgrading).
- **iOS:** Apple lets nothing on an iPhone or an iPad that is not signed by a member of its developer program, so there is nothing to install yet. CI builds the app for the iOS Simulator.

CI builds both apps on every change as well, and keeps them with its run for a week (**Artifacts**, at the end of the run's page):

- `android` holds `tarhche.apk`, and the `.aab` Google Play takes. They are signed with a key made for that run, so remove the app before you install another build of it, or a release.
- `ios` holds the app for the iOS Simulator of a Mac with Xcode: unzip it, and `xcrun simctl install booted Tarhche-ios.app`.

## Upgrading

`tarhche upgrade` looks for a newer release, tells what it says, and replaces the running binary with it once you agree:

```sh
tarhche upgrade            # the latest release, asking first
tarhche upgrade --check    # only say whether a newer release is out, and what it says
tarhche upgrade --yes      # upgrade without asking, as a script would
tarhche upgrade 1.2.3      # the release of 1.2.3 instead: a downgrade, or a reinstall of the version running
```

It downloads the archive of the release for your platform from GitHub, checks it against the release's checksums file, and replaces the binary only once all of that succeeded. A binary run from the macOS app bundle (`Tarhche.app/Contents/MacOS/tarhche`) has the whole bundle replaced. On Windows the running `tarhche.exe` is renamed to `tarhche.exe.old` first, since Windows does not let a running program be replaced; the next upgrade removes it.

A binary only root may replace, such as one installed into `/usr/local/bin` with `sudo install`, is upgraded with `sudo tarhche upgrade`; on Windows, a binary under `Program Files` is upgraded from a terminal run as administrator. The Docker image cannot upgrade itself: pull a newer image instead (`docker pull ghcr.io/tarhche/cli`). Release 0.1.0 came before `tarhche upgrade`: from it, install the next release by hand once.

The app upgrades itself too, on a computer and on an Android phone. It asks GitHub for a newer release when it starts and every six hours, tells you once when there is one, and keeps offering it in the navigation. **Check for updates** (in the account menu, which also shows the version running, and on the sign-in screen; on a computer in the tray's menu, and on macOS in the app's menu as well) looks for one at once. It shows what the release says of itself, and downloads, checks and installs it when you ask:

- **On a computer** it replaces the binary, or the app bundle on macOS, and restarts into it. Where only an administrator may write (`/usr/local/bin`, say), it says so: upgrade from a terminal with `sudo tarhche upgrade` instead.
- **On Android** it hands the package to Android, which asks you before it installs it; the first time, it asks you to allow Tarhche to install apps. Your sessions stay.
- **On an iPhone or an iPad** nothing but the App Store may install an app, so it only tells you of the release.

A build of your own (`dev`) never looks by itself.

## Quick start

Sign in to the estate of the current context:

```sh
tarhche login                                            # in a browser
tarhche login -u you@example.com --password-stdin < pw   # or with a password
tarhche info                                             # who you are, and where
```

A context names an estate: its API, its workload ingress and its website. The `default` context is Tarhche itself (`https://backend.tarhche.com`, its website `https://tarhche.com`). Each context keeps its own session. The desktop app opens the website's pages, a public one or an edit page of the web dashboard, and links to nothing of a context that names no website.

```sh
tarhche context create --api https://api.example.com --ingress https://workload.example.com --web https://example.com staging
tarhche context use staging
tarhche context ls
tarhche --context default page ls        # one command against another context
```

Workloads have docker's commands and flags wherever docker has the command:

```sh
tarhche vm ls
tarhche ps                               # your containers, as docker ps
tarhche run [OPTIONS] IMAGE [COMMAND]    # a container in one of your Docker VMs
tarhche logs -f CONTAINER                # its last 50 lines, and what it writes on; --tail all shows them all
tarhche exec -it CONTAINER sh            # a command, with a terminal
tarhche cp ./site CONTAINER:/srv         # files in, and out the other way round
tarhche port-forward CONTAINER 8080:80   # localhost:8080 is the container's port 80
```

A VM has the same, in its group: a terminal of its own, commands, files and ports:

```sh
tarhche vm create --docker --name builds
tarhche vm create --from-snapshot SNAPSHOT
tarhche vm attach builds                 # its shell
tarhche vm exec builds uname -a
tarhche vm cp builds:/var/log/syslog .
tarhche vm port-forward builds 5432      # a port it publishes, or one inside a Docker VM
```

A port a VM publishes is forwarded through the ingress as it is; one it does not, in a Docker VM, is relayed from inside it, which reaches a container's ports too.

Content has a group of commands per resource:

```sh
tarhche page ls                          # your own pages, a row for each language one is in
tarhche page ls -A                       # everybody's, if you may see them
tarhche page inspect CORRELATION_UUID/en # a page in one of its languages
tarhche page revisions CORRELATION_UUID/en   # what it was before
tarhche comment ls --spam                # what was taken for spam, if you may see it
tarhche user ls
tarhche role create -f role.json
```

Listings are tables by default. As with docker, `--format` takes `json` (one item per line), a Go template, or `table` followed by a template for a table with headers. `-q` prints only the IDs:

```sh
tarhche page ls --format json
tarhche vm ls -q
```

Every command has `--help`. Global flags go before the command's name: `--context`/`-c`, `--host`/`-H` (another API), `--ingress`, `--language` (`en` or `fa`), `--debug`/`-D`, and `--config` (default `~/.tarhche`). Each one can also be set with an environment variable (`TARHCHE_CONTEXT`, `TARHCHE_HOST`, ...).

Open the desktop app, or open it as any other app (see [The desktop app](#the-desktop-app)):

```sh
tarhche --desktop
```

It signs in the same way (it shows its own sign-in when the current context has no session), and opens on what the web dashboard opens on: how much there is of everything, what is waiting for you, and the latest pages, comments and messages. It has a page for everything above: containers, VMs and the rest with their logs, terminals, files and forwarded ports, and every content resource the dashboard manages. It offers what your roles allow, and where they let you manage anybody's workloads as well, a tab beside your own shows everybody's.

Files go where you drop them: onto the page of your files to upload them, and into the folder shown of a VM or a container to copy them there. Drag a file out of either, onto your desktop or into another app, to copy it to your computer. Every one of these is a button as well, as it is on a phone.

Sessions are kept in the operating system's keychain, or in a file only you may read (`~/.tarhche/credentials.json`) where there is no keychain. An access token is renewed before it runs out; when a session is gone, a command run in a terminal signs in again in the browser by itself.

### In Docker

A container has no keychain, so the configuration and the session are kept in a file under `/home/tarhche/.tarhche`. Mount a volume there so they outlive the container. A browser cannot reach a sign-in that runs inside a container, so sign in with a password from stdin:

```sh
docker volume create tarhche
printf '%s\n' "$TARHCHE_PASSWORD" | docker run --rm -i -v tarhche:/home/tarhche/.tarhche \
  ghcr.io/tarhche/cli login -u you@example.com --password-stdin
docker run --rm -v tarhche:/home/tarhche/.tarhche ghcr.io/tarhche/cli page ls
```

## Development

Nothing but Docker is needed. Every tool (Go, wails3, golangci-lint, GoReleaser) runs in the `develop` container, through make:

| Command | What it does |
| --- | --- |
| `make image` | builds the development image |
| `make sh` | a shell in it |
| `make test` | the Go tests, with the race detector, as CI runs them |
| `make cover` | `coverage.out`, and the coverage of every function |
| `make lint` | golangci-lint, as `.golangci.yaml` configures it |
| `make build` | `bin/tarhche` for this machine |
| `make build-all` | every released platform, into `dist/` |
| `make desktop` | `make build`, then `./bin/tarhche --desktop` on this machine |
| `make app` | `bin/Tarhche.app` (and its zip) for a Mac of this architecture: `open bin/Tarhche.app` |
| `make icons` | every icon the app ships, rendered from the Tarhche logo (`build/icon.svg`) |
| `make docker` | the production image |
| `make release-check` | checks `.goreleaser.yaml` |
| `make snapshot` | everything a release publishes except the images, into `dist/`, with nothing published |

CI (`.github/workflows/ci.yaml`) runs on every pull request and every push to main. It runs the linters, the tests (coverage in the job summary), a build of every released platform, the image for every platform, a GoReleaser snapshot, and the phone apps.

### Phone apps

`scripts/phone.sh android|ios <version>` builds a phone app into `bin/` from `wails.yaml`. It is the one thing not built in the container: it needs `wails3`, and for Android its SDK (`ANDROID_HOME`, with `platforms;android-36`, `build-tools;36.0.0` and `ndk;29.0.14206865`) and a JDK 21, for iOS a Mac with Xcode.

An Android app is signed with the key called `tarhche` in the PKCS #12 file that `ANDROID_KEYSTORE_FILE` names and `ANDROID_KEYSTORE_PASSWORD` opens, and without them with a key made for that one build. For an iPhone or the App Store, put your identity and provisioning profile in `wails.yaml`, as [Wails describes](https://v3.wails.io/experimental/fluidui/mobile/).

### Releases

Android installs an update only when it is signed with the same key as the app it replaces. So every release is signed with one key, which two of the repository's secrets hold. Make it once:

```sh
keytool -genkeypair -storetype PKCS12 -keystore tarhche.p12 -alias tarhche \
  -keyalg RSA -keysize 4096 -validity 10000 -dname CN=Tarhche        # asks for a password
base64 < tarhche.p12 | gh secret set ANDROID_KEYSTORE --repo Tarhche/cli
gh secret set ANDROID_KEYSTORE_PASSWORD --repo Tarhche/cli           # asks for the same password
```

Keep `tarhche.p12` and its password somewhere safe, out of the repository: with another key, everybody would have to remove the app before they could install the next release. Without the secrets, a release holds no Android package, and its run says so.

To release, push a tag:

```sh
git tag v1.2.3 && git push origin v1.2.3
```

`.github/workflows/release.yaml` then builds the Android package, the binaries, archives and checksums, writes the release notes from the commits, publishes the GitHub release, and pushes `ghcr.io/tarhche/cli:1.2.3` and `:latest`. A tag with a prerelease suffix (`v1.3.0-rc.1`) is published as a prerelease and is not tagged `latest`.

[CLAUDE.md](CLAUDE.md) describes the code's layout and conventions. [docs/streams.md](docs/streams.md) describes the websocket protocol that terminals, commands and forwarded ports use.
