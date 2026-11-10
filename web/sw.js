const SHARE_CACHE = 'share-target-cache';
const SHELL_CACHE = 'app-shell-v2';
const SHELL_ASSETS = [
  '/',
  '/index.html',
  '/style.css',
  '/app.js',
  '/state.js',
  '/api.js',
  '/socket.js',
  '/rooms.js',
  '/messages.js',
  '/composer.js',
  '/admin.js',
  '/viewer.js',
  '/interactions.js',
  '/share.html',
  '/share.js',
  '/manifest.json',
  '/icon.svg',
  '/icon-192.png',
  '/apple-touch-icon.png',
  '/install.js',
  '/connection.js',
  '/fonts/bricolage-grotesque-latin-wght-normal.woff2',
  '/fonts/bricolage-grotesque-latin-ext-wght-normal.woff2',
];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(SHELL_CACHE)
      .then((cache) => cache.addAll(SHELL_ASSETS))
      .catch(() => {})
      .then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(
        keys
          .filter((key) => key !== SHELL_CACHE && key !== SHARE_CACHE)
          .map((key) => caches.delete(key))
      ))
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);

  if (event.request.method === 'POST' && url.pathname === '/share-target') {
    event.respondWith(handleShare(event.request));
    return;
  }

  // Messages, uploads and the socket must always hit the network so the cache
  // can never serve stale chat state.
  if (event.request.method !== 'GET') return;
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/ws/')) return;

  if (event.request.mode === 'navigate') {
    event.respondWith(networkFirst(event.request, '/index.html'));
    return;
  }

  if (SHELL_ASSETS.includes(url.pathname)) {
    event.respondWith(networkFirst(event.request, url.pathname));
  }
});

async function networkFirst(request, fallbackKey) {
  const cache = await caches.open(SHELL_CACHE);
  try {
    const response = await fetch(request);
    if (response && response.ok) {
      cache.put(fallbackKey, response.clone());
    }
    return response;
  } catch (err) {
    const cached = await cache.match(fallbackKey) || await cache.match(request);
    if (cached) return cached;
    throw err;
  }
}

async function handleShare(request) {
  const formData = await request.formData();
  const file = formData.get('file');
  const text = formData.get('text') || formData.get('url') || '';

  const cache = await caches.open(SHARE_CACHE);
  if (file && file.size > 0) {
    await cache.put('/shared-file', new Response(file, { headers: { 'X-File-Name': file.name } }));
  }
  if (text) {
    await cache.put('/shared-text', new Response(text));
  }

  return Response.redirect('/share.html', 303);
}
