const roomList = document.getElementById('share-room-list');
const status = document.getElementById('share-status');
const name = localStorage.getItem('chatName');

async function init() {
  if (!name) {
    status.textContent = 'Önce ana sayfada bir isim seç.';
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

  if (fileResponse) {
    const blob = await fileResponse.blob();
    const fileName = fileResponse.headers.get('X-File-Name') || 'paylasilan-dosya';
    const form = new FormData();
    form.append('sender', name);
    form.append('file', blob, fileName);
    await fetch(`/api/rooms/${roomId}/files`, { method: 'POST', body: form });
    await cache.delete('/shared-file');
  } else if (textResponse) {
    const text = await textResponse.text();
    await fetch(`/api/rooms/${roomId}/messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sender: name, content: text }),
    });
    await cache.delete('/shared-text');
  }

  status.textContent = 'Gönderildi!';
  setTimeout(() => { location.href = '/'; }, 800);
}

init();
