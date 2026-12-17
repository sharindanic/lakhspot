// LakhSpot service worker: keeps the app shell, the plate detector and its
// model on the phone so the app opens instantly from the home screen.
// It never caches /api/ (prices, garage, photos, login): those always go to
// the Mac, and a scan still needs the Mac to be reachable.
const CACHE = 'lakhspot-shell-v1';
const SHELL = ['/', '/manifest.webmanifest', '/icon.svg', '/icon-192.png'];

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches.keys().then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))).then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (req.method !== 'GET' || url.origin !== self.location.origin || url.pathname.startsWith('/api/')) return;

  const put = (res) => {
    if (res.ok && res.status === 200) caches.open(CACHE).then((c) => c.put(req.mode === 'navigate' ? '/' : req, res.clone()));
    return res;
  };
  // Files whose names change when their content changes: cache first.
  if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/ort/') || url.pathname.startsWith('/models/')) {
    e.respondWith(caches.match(req).then((hit) => hit || fetch(req).then(put)));
    return;
  }
  // The page itself and icons: newest from the Mac, saved copy if it is unreachable.
  e.respondWith(fetch(req).then(put).catch(() => caches.match(req.mode === 'navigate' ? '/' : req).then((hit) => hit || Response.error())));
});
