# mypack — Implementation Architecture

Stack: **Go + MyGo**
(github.com/egoist/mygo v0.9.0, pure Go, no cgo). Native UI Builder, prebuilt
MyGo WebView runtime + configuration injection, SQLite state, CLI + MCP stdio.
MyGo API reference for contributors: `docs/mygo-api-digest.md`.

Toolchain: Go ≥ 1.27.3 (`GOTOOLCHAIN=auto` fetches it). Module: `mypack.dev/mypack`.
Everything must build with `CGO_ENABLED=0` (SQLite via `modernc.org/sqlite`).

## Layout

```
cmd/mypack/              Native GUI entry (MyGo native UI). `mypack` with args → CLI
cmd/mypack-cli/          Headless CLI entry (same code as `mypack <cmd>`)
cmd/mypack-native-host/  Browser-companion Native Messaging host
runtime/cmd/mypack-runtime/  Generated-app runtime (prebuilt, downloaded on demand)
pkg/config/              mypack.json schema, defaults, validation, migration, Pake import
internal/domain/         Entities: Project, BuildJob, Artifact, Installation …
internal/appservice/     Service interface (api.go) + implementation (service.go)
internal/storage/        SQLite (WAL) persistence, revisions, audit log
internal/metadata/       Website title / favicon / manifest fetch (timeouts, size caps)
internal/icons/          PNG/ICO decode, resize, .icns / .ico writers, default icon
internal/runtimemanager/ Signed registry manifest (Ed25519), download, verify, cache
internal/builder/        Pipeline + platform assemblers (darwin/windows/linux)
internal/installer/      Install & Open, update (atomic swap), repair, uninstall
internal/i18n/           7 locales: en, zh-Hant, zh-Hans, yue-Hant-HK, es, fr, ja
internal/desktop/        GUI: design tokens (design), motion-first kit (kit), screens (app), menubar
internal/cli/            CLI commands, --json output contract, exit codes
internal/mcp/            MCP stdio server (JSON-RPC 2.0)
internal/companion/      Native-messaging protocol for the browser extension
apps/browser-companion/  Chrome/Edge MV3 extension, WXT + SolidJS (7 locales)
scripts/                 release-runtimes.sh, bundle-runtime.sh (installer-shipped host runtime)
```

## Generated-app runtime contract (Builder ⇄ Runtime)

The runtime is ONE prebuilt binary per `os-arch` that knows nothing about a
specific website. The Builder injects identity + config:

| Platform | Executable | Config | Icon |
|---|---|---|---|
| macOS | `<Name>.app/Contents/MacOS/<Name>` | `Contents/Resources/mypack.json` | `Contents/Resources/AppIcon.icns` + `icon.png` (+ `Assets.car` for Icon Composer icons) |
| Windows | `<Name>/<Name>.exe` | `<Name>/resources/mypack.json` | `resources/icon.png`, `icon.ico` |
| Linux | `<Name>/<name>` | `<Name>/resources/mypack.json` | `resources/icon.png` + `.desktop` |

Runtime lookup order for config: `$MYPACK_CONFIG` → `../Resources/mypack.json`
(relative to executable) → `./resources/mypack.json` → `./mypack.json`.
Injection files are inlined into `mypack.json` at assembly time (no paths at runtime).

Profile (website data) lives OUTSIDE the bundle, keyed by `app.profileId`:
macOS `~/Library/Application Support/mypack-apps/<profileId>/`,
Windows `%APPDATA%\mypack-apps\<profileId>\`, Linux `$XDG_DATA_HOME/mypack-apps/<profileId>/`.
Update/Repair never touch it; Uninstall only with explicit clearData.

## Runtime native features (1.0.5)

The runtime preloads a Web API shim (`runtime/inject/webapi.go`) in each app's main frames: `window.Notification`,
`ServiceWorkerRegistration.showNotification` and the Badging API (`navigator.setAppBadge`). They call the bound Go
service `mypack` (`runtime/app/bridge.go`) through MyGo's page-to-Go bridge; every call is checked against the
navigation policy (`Policy.IsAppURL`), so only the app's own pages (not iframes, not sign-in popups) can notify or
badge. A title heuristic (`(3) Inbox`, `Inbox (12)`, `• Slack`) feeds the same badge controller
(`runtime/app/badge.go`). Config: `native.notifications` (allow|ask|deny), `native.badge` (auto|off).

Link routing: the Builder keeps `<UserConfigDir>/mypack-apps/routes.json` (`internal/appservice/routes.go`, schema in
`runtime/routing`). When the navigation policy sends a clicked link to the browser, the runtime first looks for another
installed MyPack app owning the host (`open -a <bundle> <url>` on macOS, `<app> <url>` on Windows/Linux) and the target
app opens it if the URL is internal for it (else the browser; never re-routed). `native.linkRouting` (default true).

`webview.userAgentPreset` (safari|chrome|edge|firefox|mobile-safari|custom) maps to per-OS user agent strings in
`runtime/app/useragent.go`. See `docs/gui-handoff-p0.md` for the GUI surface.

## Window modes (1.0.6)

`window.mode` (window|compact|sidebar|menubar; `runtime/app/modes.go` menu bar, `runtime/app/layout.go` layouts). Menu bar: a tray icon toggles a hidden-not-closed
`mygo.NewFlyout` popover holding the page; accessory activation policy, and the Builder writes `LSUIElement` for
runtime ≥ 1.0.6 (`internal/builder/darwin.go`). Window/compact/sidebar are layouts of the main window the user
switches at runtime (View menu); the sidebar docks full-height to a screen edge. Choice and bounds live in `state.json`. Panel size: `window.panelWidth/panelHeight` (default 400×640).
See `docs/gui-handoff-window-modes.md`.

## Group apps (1.0.6)

`app.group.members` makes one app of several websites (`runtime/app/group.go`): a native window with a rail and one
embedded web view per member, each in session `<profileId>.<memberId>`. Links route between members by host; split
view shows two. The service's `CreateGroup` (`internal/appservice/group.go`) makes groups from Library projects or
addresses and keeps member icons beside the DB. See
`docs/gui-handoff-window-modes.md`.

## Content blocking (1.0.7)

`webview.blocking` (`config.BlockingConfig`): `trackers` blocks mypack's own list of well-known ad and tracker hosts
(and a few tracker endpoints) when a page loads them from another site; `cookieBanners` hides the banners of common
consent tools; `allow` lists sites where neither applies; `hide` is CSS selectors hidden on every page. The runtime
(`runtime/app/blocking.go`) turns it into WebKit content-blocker JSON and compiles it with `mygo.CompileContentRules`
before the first page loads (the engine caches the compiled list across launches); every page and group member gets
it through `pageOptionsIn`. The list is not EasyList, whose licence would carry over to generated apps.

Feature pins: `Config.MinRuntime()` is the earliest runtime a config's features need (window modes and groups 1.0.6,
blocking 1.0.7, tabs 1.0.8, Glass title bar 1.0.9, Glance 1.0.13, Glass window background 1.0.15), and `ApplyDefaults` raises a lower `runtime.version` to it, so turning a feature on in an existing
project never builds an app that quietly lacks it. Pins are never lowered.

## Runtime tiers (1.0.10)

From 1.0.10 every runtime version ships in two tiers, built from the same `runtime/app` package:

- **Full** (`mypack-runtime-<v>-<os>-<arch>.tar.gz`): everything, including the native UI drawn with MyGo's UI
  toolkit: the title-bar strip (`shell.go`), tabs (`tabs.go`), site groups (`group.go`) and the find bar and
  sign-in dialog (`dialogs.go`).
- **Lite** (`…-<arch>-lite.tar.gz`, built with `-tags mypack_lite`): the same app without those files, so the
  UI toolkit, Glass and the GPU, text and font code under them are not linked. Every window is a plain native window
  around one page. `lite.go` stands in for the left-out code and shows the HTTP sign-in prompt as a small local web
  page. About 27% smaller (macOS arm64: 12.8 MB, 5.0 MB gzipped, against 17.5 MB, 6.9 MB). Notifications, badges,
  media keys, downloads, content blocking, redirects, link routing, tray, menu-bar mode and local sites all remain.

`Config.RuntimeTier()` picks Lite unless `FullRuntimeFeatures()` lists one: `titleBarStyle` hidden, overlay or glass
(not frameless), `window.tabs`, `app.group`, `webview.findInPage` or `network.basicAuthUser`. In the runtime manager
a Lite runtime is the key `<os>-<arch>-lite` (`Entry.Tier`), with its own cache directory. `builder.RuntimeKey` chooses
the key for the build and for its download preflight alike: Lite when cached, else Full when cached (never a new
download just to save size), else Lite when the registry lists it, else Full. The registry lists each Full entry before
its Lite twin, because older Builders ignore `tier` and take the first entry of a version and platform.

## Tabs (1.0.8)

`window.tabs` gives the main window a native tab bar (`runtime/app/tabs.go`) and one web view per tab, all in the
app's session. A user-initiated popup with no size (a `target=_blank` link) opens a tab after the current one, or
shows the tab that already has that page; popups that ask for a size stay windows, since sign-in flows need
`window.opener`. Pinned tabs sit first, stay loaded (so they notify and badge) and are not closed by ⌘W. Tabs, pins
and the shown tab are kept in state.json and restored at launch (never in incognito apps); unpinned tabs load when
first shown. Favicons are fetched by the runtime from the page's `<link rel=icon>`. File: New Tab ⌘T, Reopen Closed
Tab ⌘⇧T, Close Tab ⌘W, Close Window ⌘⇧W; View: ⌃Tab / ⌃⇧Tab, ⌘1…⌘9. Not in group apps (validation) or the menu-bar
panel.

## Userscripts (1.0.12)

(Runtime 1.0.11 was published from `main` before the userscript loader landed, so it runs none: extensions need 1.0.12.)

Userscripts in the Greasemonkey format (`// ==UserScript==`) run in every app the user picks, without a rebuild. The
store is one folder shared by all apps, `<UserConfigDir>/mypack-apps/userscripts/` (`runtime/userscript`):
`index.json` (state, scope by app identifier, empty = all apps) and `<id>/script.user.js` with its `@require` and
`@resource` files, downloaded at install time. Running apps never fetch them. `mypack scripts` installs, updates,
scopes, turns on/off and removes scripts. In the GUI, the Extensions page (`internal/desktop/app/extensions.go`, ⌘5)
lists the installed scripts (on/off, update, remove), the hub and install from an address or file. Every install
first shows a review sheet: where the script runs, what it may use and where it may connect. The hub's extensions live
in their own repository, [sinhong2011/mypack-extensions](https://github.com/sinhong2011/mypack-extensions): every change
is a reviewed pull request (CI checks headers, permissions, version bumps and tests), and after a merge its CI publishes
`index.json` on its `hub` branch, each entry pinned to its file at the merged commit with its SHA-256. MyPack fetches that
list like Discover (`catalog.ScriptsRemoteURL`; `catalog/scripts.json` is the copy built in) and refuses a download whose
hash differs. The Installed list says **Hub** only when the installed file's SHA-256 matches the list's.

At launch the runtime reads the scripts for its identifier (`runtime/app/userscripts.go`) and adds a dispatcher to the
preload (`runtime/inject/userscripts.go`). On every main-frame document it tests `location.href` against each
script's `@match`/`@include`/`@exclude` (compiled to regular expressions both Go and JS accept), then runs the script
at its `@run-at` in its own function, with the GM API as parameters. Scripts share the page's JavaScript world
(`unsafeWindow === window`); MyGo has no isolated worlds. `GM_getValue/setValue/deleteValue/listValues`,
`GM_xmlhttpRequest` and `GM_setClipboard` go to the bound `mypack` service with a per-launch token per script. The
token lives only in the preload's closure. Go refuses unknown tokens, pages outside the app (navigation policy) and
APIs the script did not `@grant`. Values are per app and per script in `<profile>/userscripts/<id>.json` and are read
before the script starts, so `GM_getValue` stays synchronous. `GM_xmlhttpRequest` is made by the runtime without the
app's cookies, only to the page's own host or the script's `@connect` hosts (`*` = any). `GM_addStyle`,
`GM_notification` (the Notification shim), `GM_openInTab`, `GM_getResource*`, `GM_info` and the `GM.*` promise forms
work page-side. `GM_registerMenuCommand` is a no-op for now. Examples: the extensions repository above.

An extension may declare Chrome-like options with `// @mypack-options {…}` (inline JSON) or a
`@resource mypack-options` file (usually `options.json` next to the script). Schema version 1
supports `boolean`, `string`, `number` and `select`. MyPack's Extensions details sheet renders
native controls; values are shared across apps in `<userscripts>/<id>/settings.json` and appear
in `GM_getValue` for those keys (needs `@grant GM_getValue`). Reopen apps to apply.

In a built app, Settings → Extensions lists the store's extensions as that app sees them: for its site or not, turned
off in MyPack, not chosen for this app, running now. A "Run in this app" switch keeps the app's own off list in
`<profile>/extensions.json` (`runtime/app/ext_settings.go`). The runtime never writes the shared store. Pages load
extensions at launch, so a change offers Restart App.

### Unpacked browser extensions (Builder only)

`mypack scripts install <folder>` and Extensions → Add → From an extension folder take an unpacked Chrome/Edge
extension (a folder with `manifest.json`, Manifest V2 or V3). `runtime/webext` converts its `content_scripts` into one
generated userscript, which the store installs as any other script, so no runtime change is needed (1.0.12+). The
review sheet lists what does not run. Details, limits and the macOS Safari Web Extension plan:
[docs/webextensions.md](docs/webextensions.md).

## Runtimes from source (development)

`MYPACK_DEV_RUNTIME=1` (or a path to a MyPack checkout) makes the runtime manager build every runtime for this
computer's platform, any version and both tiers, from that checkout with `go build`, using the flags
`scripts/release-runtimes.sh` uses (`internal/runtimemanager/devsource.go`). That way apps built while developing
carry the checkout's runtime code, say `main` before it is published. Source builds go to `<cache>/_dev/<key>/`, never
into the verified cache, so a source build can never pose as a published version later; cross builds still use the
registry. The build log says "Building runtime … from source". `make run` turns it on (`MYPACK_DEV_RUNTIME=0` to
use published runtimes).

## Glance (1.0.13)

`window.glance` (`config.GlanceConfig`), after Zen Browser's Glance: a click on a link with `trigger` held (alt/Option by
default, as in Zen; shift, ctrl, meta) opens it in a card floating over the page (`runtime/app/glance.go`). The preload's click hook
(`runtime/inject/glance.go`) sends the link and its box to the bound service (`mypack.Glance`). The card is a web view laid
out at its resting size (80% of the page area's width) and drawn scaled and moved, so its page never reflows in flight;
it follows Zen's motion: a parabola from the link (40% of the distance, at most 30 points, toward the side with more
room), a spring with bounce 0.2 opening and `1-(1-t)^6` closing over 350 ms, while the page behind goes to 97% and 30%
opacity. Escape, a click beside the card or its close button sends it back into the link; Open grows it to fill the page
area and makes it the page (a tab of its own in a tabbed window, else the window's page loads the URL under it); Copy
Link copies it. `externalLinks` opens links that leave the app in a glance instead of the browser (link routing to another
MyPack app still wins); in a tabbed window, links leaving the app from a pinned tab always do, as Zen's Essentials. `width` (50–95%, default 80) sizes the card and `animation` (smooth = Zen's, quick, relaxed, off)
sets its motion. A built app's Settings has a Glance pane for all of these (key and on/off apply at the next launch, the
rest at once); the Builder shows them under Look. `make try-glance` (`scripts/try-glance.sh`) opens a throwaway app with
Glance on, built from the checkout, without publishing a runtime. A window with glance on always uses the native layout (`shell.go`), even with the default title
bar, so it needs the full runtime tier. Not in group apps, the menu-bar panel or frameless windows.

## Moving apps between computers

A `.mypack` file (`internal/appservice/library.go`) holds one or more apps: each config plus the pictures a config only
points at (the icon, the image beneath an Icon Studio style, a group's site icons), with local paths stripped.
`ExportLibrary` writes one; `ImportLibrary` adds its apps keeping their identifier and profile id, skipping apps
already in the Library unless asked to replace them (a replaced app keeps its local project id, so builds and installs
stay linked). GUI: File > Export Library… / Import Apps…, a project's Export…; CLI: `mypack export`, `mypack import`.

Library sync (`internal/appservice/sync.go`) keeps one `.mypack` file per app under `<SyncFolder>/apps/` in a
folder a sync service shares (iCloud Drive by default). Each sync compares every app here, its file there and the hash
both had at the last sync (settings key `sync.state`): the side that changed wins, the later edit when both did.
Moving an app to the Trash writes a tombstone that moves it to the Trash elsewhere; restoring brings it back. A sync
never deletes for good, builds or installs. The GUI syncs at launch, every two minutes and a few seconds after a
Library change; `mypack sync` runs one.

## Icon studio

`app.icon.style` (`config.IconStyle`) dresses an icon up: a glyph (the icon's image, up to 3 letters, or an emoji), a
background (`auto` colours from the image, `solid`, `gradient`, `glass`, or `none` = the image as it is), the glyph's
size and tint, and a badge ribbon. `icons.Styled` (`internal/icons/style.go`) draws it on the same squircle grid as
`icons.Default`, so the later steps (MacAppIcon, ICO, Linux PNGs) need nothing new. Emoji come from Apple Color Emoji's
`sbix` bitmaps (`internal/icons/emoji.go`), so they are drawn on macOS only; elsewhere the name's initial is used.

Where the style is drawn: the Builder draws it over `Request.IconPNG` (so CLI builds of a mypack.json get it too). The
service keeps a styled project's `IconPNG` as the finished icon, so the Library and installs show it, and keeps the
image beneath in `icons/<projectId>.png` beside the DB (`internal/appservice/iconstyle.go`); builds are given that
image, `UpdateProject` redraws when the style or name changes, and `ProjectIconImage` returns it to the GUI's studio
(`internal/desktop/app/iconstudio.go`).

## Icon Composer icons

`app.icon.path` may name an Icon Composer document (a `.icon` folder, macOS 26+), picked in the GUI's Choose Icon… or
written in a mypack.json / Pake `icon`. The macOS assembler compiles it with `xcrun actool` into `Assets.car` and
`AppIcon.icns` and sets `CFBundleIconName`, so the generated app follows the icon appearance the user picked (Default,
Dark, Clear, Tinted); older macOS uses the `.icns`. The Library, `icon.png` and the Windows/Linux icons use its default
look, rendered with Icon Composer's `ictool` (`internal/icons/iconcomposer.go`). It needs Xcode 26+: without it, or
when an icon studio style is set (the style wins), the build warns and uses the plain picture. Exports and Library sync
carry only that picture, since the path is local.

## Runtime registry

`registry.json` (schemaVersion 1) + `registry.json.sig` (Ed25519 over the exact bytes).
Root public key embedded in Builder (`internal/runtimemanager/trust.go`).
Archive: `mypack-runtime-<version>-<os>-<arch>.tar.gz` containing the single binary.
Windows and Linux installers ship the matching archive and a copy of the signed
manifest in `Resources/runtimes`. macOS ships `registry.json` and a Mach-O helper
at `Contents/Resources/bin/mypack-runtime` (`resources/darwin-<arch>/bin`, which
`mygo build` signs with the app so notarization passes). First launch copies
those into the cache (`SeedFromDir`). The remote registry is fetched only for a
version or platform that is not already cached. Verify: signature → sha256 + size → safe extract
to temp → atomic rename into `<cache>/runtimes/<version>/<os-arch>/`, with a
`.verified` marker.
Cache: macOS `~/Library/Caches/mypack/runtimes`, Windows `%LOCALAPPDATA%\mypack\cache\runtimes`,
Linux `${XDG_CACHE_HOME:-~/.cache}/mypack/runtimes`.
Dev registry: `scripts/release-runtimes.sh` builds all 7 targets into `dist/registry/`
and signs with the dev key in `dist/keys/` (never committed). Default registry URL is
configurable (`settings.registryUrl`, env `MYPACK_REGISTRY`); `file://` supported.

## State

SQLite at `<user config dir>/mypack/mypack.db` (WAL, busy_timeout 5s).
GUI/CLI/MCP are separate processes sharing it; every project write bumps
`revision` and checks expected revision. Activity log records actor/action/result.

## Build pipeline

preparing (only for JS projects) → validating → resolving → downloading → assembling → customizing → signing →
packaging → verifying → publishing. Work happens in a temp dir; publish is an
atomic rename into `<outputDir>/<Name>/<os-arch>/`. A failed/cancelled build never
touches the previous artifact. macOS: ad-hoc `codesign --force --deep -s -` after
all resources are final (ADR-019); non-macOS hosts cannot produce macOS targets (capability matrix).

### JS project builds (preparing stage)

A folder with `package.json` becomes a `dir` source with `source.project` + `source.build`
(`packageManager`, `script`, `outDir`). Before the engine runs, the service builds it:
the build needs a human approval keyed by the fingerprint (package manager, script, project
path), stored per project in `settings` (`projectbuild.<projectId>`); MCP can never approve.
It runs `<pm> run <script>` (after `install`/`ci` when `node_modules` is missing) with explicit
args, no shell, in the project root, 15 min timeout, killing the process group on cancel. The
engine never sees `source.project`/`source.build`. See `docs/gui-handoff-project-build.md`.

## Error contract

`domain.Error{Code, Message, Cause, Remediation, Field}`. Stable codes, e.g.
`INVALID_CONFIG`, `REVISION_CONFLICT`, `RUNTIME_DOWNLOAD_REQUIRED`, `RUNTIME_VERIFY_FAILED`,
`RUNTIME_NOT_FOUND`, `TARGET_UNSUPPORTED`, `BUILD_CANCELLED`, `SIGNING_FAILED`,
`INSTALL_CONFLICT`, `NOT_FOUND`, `NOT_MANAGED`, `PROJECT_BUILD_REQUIRED`, `PROJECT_BUILD_FAILED`,
`PROJECT_OUTPUT_MISSING`, `NODE_NOT_FOUND`, `APPROVAL_REQUIRED`. CLI exit codes: 0 ok, 1 generic,
2 usage, 3 validation, 4 runtime/network, 5 build failed, 6 approval required, 130 cancelled.
