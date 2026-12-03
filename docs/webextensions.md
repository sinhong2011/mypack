# Browser extensions in MyPack

MyPack can run two kinds of extension:

1. **Userscripts** (`// ==UserScript==`), with the hub at
   [sinhong2011/mypack-extensions](https://github.com/sinhong2011/mypack-extensions). See ARCHITECTURE.md, "Userscripts".
2. **Unpacked browser extensions** (a folder with a WebExtension `manifest.json`). This document is about these.
   There are two paths:
   - **The compatibility shim** (this version): this works on all platforms, but it runs only the content-script
     part of the extension.
   - **Native Safari Web Extensions on macOS** (planned): this needs a change in MyGo first. See the second half of
     this document.

## 1. The compatibility shim (`runtime/webext`)

### Install

- CLI: `mypack scripts install <extension-folder> [--app IDENTIFIER]...`
- GUI: Extensions (⌘5) → Add → **From an extension folder**.

`webext.Convert` reads the folder and makes **one generated userscript**. The userscript store installs it like any
other script: it has the same review sheet, the same scope by app, the same on/off switch and the same remove
action. Because of this, apps with runtime 1.0.12 or later run it, and the runtime needs no change. To update the
extension, install the folder again. Do not edit the generated script, because a new install replaces it.

### What is converted

| manifest.json | In the generated userscript |
|---|---|
| `name`, `version`, `description` (also `__MSG_*__` from `default_locale`) | `@name`, `@version`, `@description` |
| `content_scripts[].matches` | `@match` gets all the patterns of all entries. The shim then tests each entry again on the page. |
| `exclude_matches`, `include_globs`, `exclude_globs` | Tested on the page, for each entry, with the same rules as Chrome |
| `js` | The files of one entry are joined into one function, in order, so the top-level `var`s of one file are visible to the next one, as in Chrome |
| `css` | `GM_addStyle` at the `run_at` of the entry, with `__MSG_*__` replaced |
| `run_at` | `@run-at` is the earliest of all entries. Each entry then waits for its own `run_at`. |
| `all_frames` | `@noframes` unless an entry sets `all_frames` |
| `web_accessible_resources` (V2 strings and V3 objects, `*` globs) | `@resource webext-N webext:///<path>`. The store copies these files from the folder at install time (64 files at most, 2 MB each). |
| `_locales/*/messages.json` | Embedded for `chrome.i18n` |
| `key` | `chrome.runtime.id`, made the way Chrome makes it (the SHA-256 of the key, written with the letters a–p). Without a key, the id comes from the extension name. |

### The chrome.* API the shim has

`chrome` and `browser` are the same object. They are **parameters of the function of the script**, not globals.
Because of this, the page's own `window.chrome` does not change, and `window.chrome.runtime` in a content script is
the page's value. An async call returns a promise when you give no callback. When you give a callback, an error
sets `chrome.runtime.lastError` while the callback runs.

- `chrome.storage.local`, `.sync`, `.session`: `get` (null, a string, an array, or an object of defaults), `set`,
  `remove`, `clear`, `getBytesInUse`, `onChanged`. `chrome.storage.onChanged` is also available.
  - `local` and `sync` are kept in the GM values of the script. They are saved per app and per script, in
    `<profile>/userscripts/<id>.json`. `sync` does not sync between computers.
  - `session` is kept only in the page.
  - `onChanged` is sent only in the page that made the change.
- `chrome.runtime`: `id`, `getManifest()`, `getURL()`, `getPlatformInfo()`, `lastError`.
  - `getURL()` gives a `data:` URL for a file in `web_accessible_resources`. For any other file, it gives a
    `chrome-extension://<id>/…` address that does not load.
  - `sendMessage` always fails with Chrome's own error, "Could not establish connection. Receiving end does not
    exist.", because no background context runs.
  - `onMessage`, `onConnect`, `onInstalled` and `onStartup` accept listeners, but no event is ever sent to them.
- `chrome.i18n`: `getMessage` (with `$1`–`$9`, named placeholders and `@@extension_id`, `@@ui_locale` and
  `@@bidi_dir`), `getUILanguage`, `getAcceptLanguages`.
- `chrome.extension.getURL` (Manifest V2).

All other namespaces are `undefined`, so feature detection such as `if (chrome.tabs)` works. When the extension reads
one of the common namespaces, for example `tabs`, `scripting`, `webRequest`, `declarativeNetRequest`, `cookies` or
`contextMenus`, the console shows one warning.

### What does not run

The review sheet and the CLI output show these parts as warnings:

- Background pages and service workers (MV3). Because of this, there is no messaging to the background and no
  `chrome.alarms`.
- The toolbar action, popups, options pages, the side panel, DevTools pages, `commands` and
  `chrome_url_overrides`.
- `declarative_net_request` and `webRequest`. For blocking, use MyPack's content blocking (1.0.7) instead.
- Permissions other than `storage` and `unlimitedStorage`.
- `match_about_blank`. Also, frames run scripts only where the preload of the app reaches them.

### Security

- **No isolated world.** MyGo has no isolated JavaScript worlds, so content scripts run in the page's world, as all
  MyPack userscripts do. The page can see and change what they do, for example by patching prototypes. The review
  sheet says this.
- The generated script asks only for the value APIs, `GM_addStyle` and `GM_getResourceURL`. It never asks for
  `GM_xmlhttpRequest`, so an extension cannot make cross-site requests through MyPack. The Go bridge still checks
  every call against the per-launch token of the script and its `@grant` list.
- Install-time file reads stay inside the extension folder. `Convert` and `Fetcher` refuse `..` paths and symlinks
  that point out of the folder. Each file has a size limit, and the generated script can be 5 MB at most.
- MyPack never downloads extensions from the Chrome Web Store. The user gives a folder on their own computer.
  Packed `.crx` files are not read.

## 2. Native Safari Web Extensions on macOS (design)

### What WebKit has

From Apple's documentation (checked 2026-12-03):

- [`WKWebExtension`](https://developer.apple.com/documentation/webkit/wkwebextension): available in macOS 15.4+ and
  iOS 18.4+. It reads `manifest.json` and the resources of the extension.
  - [`init(resourceBaseURL:)`](https://developer.apple.com/documentation/webkit/wkwebextension/init(resourcebaseurl:))
    is `async throws`. It takes a file URL that points to "either a directory with a manifest.json file or a ZIP
    archive containing a manifest.json file".
  - Because of this, an **unpacked Chrome-style folder loads directly**. It does not need the Safari Web Extension
    converter or an `.appex`. The converter is necessary only to ship an extension through the App Store.
  - There is also an initializer for an app extension bundle.
- [`WKWebExtensionContext`](https://developer.apple.com/documentation/webkit/wkwebextensioncontext): the runtime
  environment of one extension.
  - The app grants and denies permissions and match patterns through it (the `setPermissionStatus…` methods), with
    expiration dates.
  - It has `unsupportedAPIs`, which makes APIs `undefined`, and `webViewConfiguration`, for the extension's own
    pages.
  - The app tells it about tabs (opened, closed, activated and so on).
- [`WKWebExtensionController`](https://developer.apple.com/documentation/webkit/wkwebextensioncontroller): loads and
  unloads contexts. It has a delegate (`WKWebExtensionControllerDelegate`) for windows, tabs, popups and permission
  prompts.
  - You attach it to web views through
    [`WKWebViewConfiguration.webExtensionController`](https://developer.apple.com/documentation/webkit/wkwebviewconfiguration/webextensioncontroller)
    (macOS 15.4+).
  - **You must set it on the configuration before you create the web view.** After the web view exists,
    `WKWebView.configuration` gives only a copy.
- WebKit has its own MV3 background (a service worker, or a non-persistent page), popups and `declarativeNetRequest`.
  These are WebKit's implementation, not Chrome's, so some extensions behave differently. Apple's tab and window
  objects (`WKWebExtensionTab`, `WKWebExtensionWindow`) are protocols, and the app must implement them for the
  `tabs` and `windows` APIs to see MyPack's tabs.

### Why MyPack cannot do it alone (MyGo v0.9.0 / v0.11.1)

- MyGo makes the `WKWebViewConfiguration` in `internal/darwin/window.go` (`createWebView`). It then creates the web
  view at once, with `MyGoWebView initWithFrame:configuration:`.
- `platform.WindowOptions.Native` carries only the configuration that WebKit gives for `window.open`, and it is
  internal. No public option or hook can change the configuration before the web view exists.
- `runtime/app/glass_darwin.go` finds the `WKWebView` under the content view after it is created. That is too late
  for `webExtensionController`.
- The one way without MyGo is to swizzle `-[MyGoWebView initWithFrame:configuration:]` through the Objective-C
  runtime. This changes MyGo's private class for every web view in the process, including MyPack's own settings
  page. It also breaks without warning when MyGo changes. **Do not use it.**

### Proposed MyGo API (draft, not sent upstream)

This is the smallest change that keeps MyGo free of extension policy:

```go
// PageOptions (or WindowOptions)
//
// WebExtensionController is a WKWebExtensionController (macOS 15.4+, iOS 18.4+)
// that MyGo sets on the web view's WKWebViewConfiguration before it creates the
// web view, and on windows that window.open() opens from it. 0: none. Other
// platforms ignore it.
WebExtensionController uintptr

// Window.NativeWebView returns the platform web view (WKWebView, ICoreWebView2,
// WebKitWebView) or 0, so an app can tell a WKWebExtensionController about tabs.
func (w *Window) NativeWebView() uintptr
```

A more general option is a `ConfigureWebView func(native uintptr)` callback that runs just before the web view is
created. MyGo would then not know about extensions at all.

### MyPack side, after MyGo has the hook

1. **Runtime (macOS 15.4+, a runtime check; other systems keep the shim):**
   - Make one `WKWebExtensionController` for each app, with a persistent `WKWebExtensionController.Configuration`
     that has the identifier of the app, so the storage of each app stays separate.
   - For each enabled extension in a new store, `<UserConfigDir>/mypack-apps/webextensions/<id>/`, call
     `+[WKWebExtension extensionWithResourceBaseURL:completionHandler:]`. Then make a `WKWebExtensionContext`, grant
     only what the user accepted at install time, and `loadExtensionContext:error:`.
   - Implement `WKWebExtensionTab` and `WKWebExtensionWindow` over MyPack tabs (`runtime/app/tabs.go`), and send the
     controller `didOpenTab`, `didCloseTab` and `didActivateTab`.
   - The delegate answers permission prompts with "denied" unless the permission was granted at install. It shows
     the popup of the action in a MyGo flyout (a later step).
2. **Builder:** use the same "From an extension folder" item. On macOS 15.4+, it offers **Native (Safari engine)**
   or **Compatible (content scripts only)**. The review sheet lists the extension's `permissions` and
   `host_permissions` from `WKWebExtension.requestedPermissions` and `requestedPermissionMatchPatterns`.
3. **Security:**
   - Native extensions have their own isolated world and the real permission model. This is safer for the page than
     the shim, but the extension gets more power, for example cookies and `declarativeNetRequest`.
   - Grant host access only for the site of the app, and never `<all_urls>` by default.
   - Keep the hub (reviewed and pinned by SHA-256) as the only "official" source. Never download from the Chrome
     Web Store, because of its terms and because CRX signing ties packages to Google.

### Windows and Linux

- WebView2 can load unpacked extensions (`AreBrowserExtensionsEnabled`, then `AddBrowserExtension`). The same MyGo
  hook (the environment options and the profile) would make that possible. This is not designed yet.
- WebKitGTK has no WebExtension support, so Linux keeps the shim.
