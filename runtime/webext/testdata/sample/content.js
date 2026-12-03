seen.lib = SAMPLE_LIB;
seen.id = chrome.runtime.id;
seen.sameBrowser = browser === chrome;
seen.name = chrome.runtime.getManifest().name;
seen.greet = chrome.i18n.getMessage('greet', ['Leo']);
seen.img = chrome.runtime.getURL('/img/dot.svg').slice(0, 15);
seen.other = chrome.runtime.getURL('page.html');
seen.tabs = typeof chrome.tabs;
seen.pageChrome = window.chrome === 'page-chrome';
chrome.storage.onChanged.addListener(function (c, area) { seen.changed = [area, Object.keys(c), c.count.oldValue, c.count.newValue]; });
chrome.storage.local.get({ count: 0, missing: 'def' }, function (o) {
  seen.before = o;
  chrome.storage.local.set({ count: o.count + 1 }).then(function () {
    return chrome.storage.local.get(null);
  }).then(function (all) {
    seen.after = all;
    return chrome.storage.sync.get('count');
  }).then(function (s) {
    seen.sync = s;
    chrome.runtime.sendMessage({ hi: 1 }, function (r) { seen.lastError = chrome.runtime.lastError && chrome.runtime.lastError.message; });
    return chrome.runtime.sendMessage({ hi: 2 }).catch(function (e) { seen.rejected = e.message; });
  });
});
// a final line comment
