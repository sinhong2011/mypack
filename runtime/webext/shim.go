package webext

// shimJS runs inside the generated userscript's function, after
// __MYPACK_WEXT__ (the configuration) and __MYPACK_WEXT_BODIES__ (one
// function per content_scripts entry with JS). It builds the chrome object
// and runs every entry that matches the page at its run_at.
const shimJS = `var W = __MYPACK_WEXT__;
var href = String(location.href);
var isTop = true; try { isTop = window.top === window; } catch (e) { isTop = false; }
function wtest(r) { try { return new RegExp(r.s, r.i ? 'i' : '').test(href); } catch (e) { return false; } }
function wwarn(what, e) { console.warn('[mypack] extension "' + W.manifest.name + '": ' + what, e === undefined ? '' : e); }
function wclone(v) { return v === undefined ? undefined : JSON.parse(JSON.stringify(v)); }
function wready(fn) {
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', fn, { once: true });
  else fn();
}

function makeEvent() {
  var ls = [];
  return {
    addListener: function (f) { if (typeof f === 'function' && ls.indexOf(f) < 0) ls.push(f); },
    removeListener: function (f) { var i = ls.indexOf(f); if (i >= 0) ls.splice(i, 1); },
    hasListener: function (f) { return ls.indexOf(f) >= 0; },
    hasListeners: function () { return ls.length > 0; },
    _fire: function () {
      var args = arguments, out = [];
      ls.slice().forEach(function (f) { try { out.push(f.apply(null, args)); } catch (e) { wwarn('a listener threw', e); } });
      return out;
    }
  };
}

var chrome = {};
var runtime = { id: W.id, lastError: undefined };
// A callback gets the result; an error sets runtime.lastError while it runs.
// Without a callback the call returns a promise, as browser.* does.
function settle(p, cb) {
  if (typeof cb !== 'function') return p;
  p.then(function (v) { cb(v); }, function (e) {
    runtime.lastError = { message: (e && e.message) || String(e) };
    try { cb(); } finally { runtime.lastError = undefined; }
  });
}

// storage: local and sync live in the script's GM values (one prefix each),
// session in the page only.
var storageChanged = makeEvent();
var session = {};
function area(name) {
  var pre = 'chrome.storage.' + name + ':';
  var NONE = {};
  var changed = makeEvent();
  function has(k) {
    if (name === 'session') return Object.prototype.hasOwnProperty.call(session, k);
    return GM_getValue(pre + k, NONE) !== NONE;
  }
  function read(k) { return name === 'session' ? wclone(session[k]) : GM_getValue(pre + k); }
  function keys() {
    if (name === 'session') return Object.keys(session);
    return GM_listValues().filter(function (k) { return k.indexOf(pre) === 0; }).map(function (k) { return k.slice(pre.length); });
  }
  function write(k, v) {
    if (name === 'session') { session[k] = wclone(v); return Promise.resolve(); }
    return Promise.resolve(GM_setValue(pre + k, v));
  }
  function drop(k) {
    if (name === 'session') { delete session[k]; return Promise.resolve(); }
    return Promise.resolve(GM_deleteValue(pre + k));
  }
  function fire(changes) {
    if (!Object.keys(changes).length) return;
    changed._fire(changes);
    storageChanged._fire(changes, name);
  }
  function get(q) {
    var out = {}, list;
    if (q === null || q === undefined) list = keys();
    else if (typeof q === 'string') list = [q];
    else if (Array.isArray(q)) list = q.map(String);
    else if (typeof q === 'object') {
      Object.keys(q).forEach(function (k) { out[k] = has(k) ? read(k) : wclone(q[k]); });
      return Promise.resolve(out);
    } else return Promise.reject(new Error('Invalid storage key'));
    list.forEach(function (k) { if (has(k)) out[k] = read(k); });
    return Promise.resolve(out);
  }
  function set(items) {
    if (!items || typeof items !== 'object') return Promise.reject(new Error('storage.' + name + '.set needs an object'));
    var changes = {}, ps = [];
    Object.keys(items).forEach(function (k) {
      var v = items[k];
      if (v === undefined) return;
      var c = { newValue: wclone(v) };
      if (has(k)) c.oldValue = read(k);
      changes[k] = c;
      ps.push(write(k, v));
    });
    fire(changes);
    return Promise.all(ps).then(function () {});
  }
  function remove(ks) {
    if (typeof ks === 'string') ks = [ks];
    var changes = {}, ps = [];
    (ks || []).forEach(function (k) {
      k = String(k);
      if (!has(k)) return;
      changes[k] = { oldValue: read(k) };
      ps.push(drop(k));
    });
    fire(changes);
    return Promise.all(ps).then(function () {});
  }
  return {
    get: function (q, cb) { if (typeof q === 'function') { cb = q; q = null; } return settle(get(q), cb); },
    set: function (items, cb) { return settle(set(items), cb); },
    remove: function (ks, cb) { return settle(remove(ks), cb); },
    clear: function (cb) { return settle(remove(keys()), cb); },
    getBytesInUse: function (ks, cb) {
      if (typeof ks === 'function') { cb = ks; ks = null; }
      return settle(get(ks).then(function (o) {
        var n = 0;
        Object.keys(o).forEach(function (k) { n += k.length + JSON.stringify(o[k]).length; });
        return n;
      }), cb);
    },
    onChanged: changed,
    QUOTA_BYTES: name === 'sync' ? 102400 : 10485760
  };
}
chrome.storage = { local: area('local'), sync: area('sync'), session: area('session'), onChanged: storageChanged };

// runtime
runtime.getManifest = function () { return wclone(W.manifest); };
runtime.getURL = function (p) {
  p = String(p || '').replace(/^\/+/, '');
  var n = W.files[p.split(/[?#]/)[0]];
  if (n) { var u = GM_getResourceURL(n); if (u) return u; }
  return 'chrome-extension://' + W.id + '/' + p;
};
runtime.onMessage = makeEvent();
runtime.onConnect = makeEvent();
runtime.onInstalled = makeEvent();
runtime.onStartup = makeEvent();
runtime.sendMessage = function () {
  var a = Array.prototype.slice.call(arguments);
  var cb = typeof a[a.length - 1] === 'function' ? a.pop() : undefined;
  // No background context runs in MyPack, so no extension page can answer.
  return settle(Promise.reject(new Error('Could not establish connection. Receiving end does not exist.')), cb);
};
runtime.getPlatformInfo = function (cb) {
  var ua = navigator.userAgent, os = /Mac/.test(ua) ? 'mac' : /Win/.test(ua) ? 'win' : /Android/.test(ua) ? 'android' : 'linux';
  return settle(Promise.resolve({ os: os, arch: 'x86-64', nacl_arch: 'x86-64' }), cb);
};
chrome.runtime = runtime;
chrome.extension = { getURL: runtime.getURL, inIncognitoContext: false };

// i18n
function uiLang() { return String(navigator.language || W.defaultLocale || 'en').replace('-', '_'); }
function messagesFor(name) {
  var l = uiLang(), tries = [l, l.split('_')[0], W.defaultLocale];
  for (var i = 0; i < tries.length; i++) {
    var m = W.messages[tries[i]];
    if (m && m[name]) return m[name];
  }
  return null;
}
function getMessage(name, subs) {
  name = String(name || '').toLowerCase();
  if (name === '@@extension_id') return W.id;
  if (name === '@@ui_locale') return uiLang();
  if (name === '@@bidi_dir') return 'ltr';
  var m = messagesFor(name);
  if (!m) return '';
  if (subs === undefined || subs === null) subs = [];
  else if (!Array.isArray(subs)) subs = [subs];
  var ph = {};
  Object.keys(m.placeholders || {}).forEach(function (k) { ph[k.toLowerCase()] = m.placeholders[k].content; });
  var sub = function (s) { return s.replace(/\$(\d)/g, function (_, d) { var v = subs[+d - 1]; return v === undefined ? '' : String(v); }); };
  return m.message.replace(/\$([A-Za-z0-9_@]+)\$/g, function (all, k) {
    var c = ph[k.toLowerCase()];
    return c === undefined ? all : sub(c);
  }).replace(/\$\$/g, '$');
}
chrome.i18n = {
  getMessage: getMessage,
  getUILanguage: function () { return uiLang().replace('_', '-'); },
  getAcceptLanguages: function (cb) { return settle(Promise.resolve((navigator.languages || [navigator.language]).slice()), cb); }
};

// Any other namespace is not there. Reading one says so in the console once.
var said = {};
['tabs', 'windows', 'scripting', 'webRequest', 'declarativeNetRequest', 'cookies', 'contextMenus', 'action',
 'browserAction', 'pageAction', 'alarms', 'notifications', 'permissions', 'identity', 'downloads', 'history',
 'bookmarks', 'offscreen', 'sidePanel', 'commands', 'webNavigation', 'management'].forEach(function (n) {
  Object.defineProperty(chrome, n, { configurable: true, enumerable: false, get: function () {
    if (!said[n]) { said[n] = true; wwarn('chrome.' + n + ' is not available in MyPack'); }
    return undefined;
  } });
});

function runEntry(e) {
  var go = function () {
    (e.css || []).forEach(function (i) {
      GM_addStyle(String(W.css[i]).replace(/__MSG_(\w+)__/g, function (all, k) { return getMessage(k) || all; }));
    });
    if (e.js < 0) return;
    try { __MYPACK_WEXT_BODIES__[e.js].call(window, chrome, chrome); } catch (err) { wwarn('a content script failed', err); }
  };
  if (e.runAt === 'document-start') go();
  else if (e.runAt === 'document-end') wready(go);
  else wready(function () { setTimeout(go, 0); });
}
W.entries.forEach(function (e) {
  if (!isTop && !e.allFrames) return;
  for (var i = 0; i < e.inc.length; i++) if (!wtest(e.inc[i])) return;
  for (var j = 0; j < (e.exc || []).length; j++) if (wtest(e.exc[j])) return;
  runEntry(e);
});
`
