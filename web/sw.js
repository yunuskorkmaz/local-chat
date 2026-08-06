const SHARE_CACHE = 'share-target-cache';

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (event.request.method === 'POST' && url.pathname === '/share-target') {
    event.respondWith(handleShare(event.request));
  }
});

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
