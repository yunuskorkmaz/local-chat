const roomList = document.getElementById('share-room-list');
const status = document.getElementById('share-status');

async function init() {
  const meRes = await fetch('/api/me');
  const me = await meRes.json();
  if (me.role === 'guest') {
    status.innerHTML = 'Önce giriş yap. <a href="/">Ana sayfa</a>';
    return;
  }

  const res = await fetch('/api/rooms');
  const rooms = await res.json();
  if (rooms.length === 0) {
    status.textContent = 'Önce bir oda oluştur.';
    return;
  }

  rooms.forEach((room) => {
    const btn = document.createElement('button');
    btn.textContent = room.name;
    btn.addEventListener('click', () => sendTo(room.id));
    roomList.appendChild(btn);
  });
}

async function sendTo(roomId) {
  status.textContent = 'Gönderiliyor...';
  const cache = await caches.open('share-target-cache');

  const fileResponse = await cache.match('/shared-file');
  const textResponse = await cache.match('/shared-text');

  try {
    if (fileResponse) {
      const blob = await fileResponse.blob();
      const fileName = fileResponse.headers.get('X-File-Name') || 'paylasilan-dosya';
      const form = new FormData();
      form.append('file', blob, fileName);
      const res = await fetch(`/api/rooms/${roomId}/files`, { method: 'POST', body: form });
      if (!res.ok) throw new Error(String(res.status));
      await cache.delete('/shared-file');
    } else if (textResponse) {
      const text = await textResponse.text();
      const res = await fetch(`/api/rooms/${roomId}/messages`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ content: text }),
      });
      if (!res.ok) throw new Error(String(res.status));
      await cache.delete('/shared-text');
    }
  } catch {
    status.textContent = 'Gönderilemedi, tekrar dene.';
    return;
  }

  status.textContent = 'Gönderildi!';
  setTimeout(() => { location.href = '/'; }, 800);
}

init();
