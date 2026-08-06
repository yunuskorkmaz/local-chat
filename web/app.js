const state = {
  name: localStorage.getItem('chatName') || null,
  theme: localStorage.getItem('chatTheme') || null,
  rooms: [],
  currentRoomId: null,
  socket: null,
};

const nameScreen = document.getElementById('name-screen');
const nameList = document.getElementById('name-list');
const app = document.getElementById('app');
const roomList = document.getElementById('room-list');
const newRoomForm = document.getElementById('new-room-form');
const newRoomInput = document.getElementById('new-room-name');
const chatPanel = document.getElementById('chat-panel');
const messageList = document.getElementById('message-list');
const messageForm = document.getElementById('message-form');
const messageInput = document.getElementById('message-input');
const currentRoomName = document.getElementById('current-room-name');
const backToRooms = document.getElementById('back-to-rooms');
const themeToggle = document.getElementById('theme-toggle');
const attachBtn = document.getElementById('attach-btn');
const fileInput = document.getElementById('file-input');

applyTheme();

function applyTheme() {
  if (state.theme) {
    document.documentElement.setAttribute('data-theme', state.theme);
  }
}

themeToggle.addEventListener('click', () => {
  const current = document.documentElement.getAttribute('data-theme') ||
    (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  const next = current === 'dark' ? 'light' : 'dark';
  document.documentElement.setAttribute('data-theme', next);
  state.theme = next;
  localStorage.setItem('chatTheme', next);
});

async function init() {
  if (!state.name) {
    const res = await fetch('/api/config');
    const cfg = await res.json();
    renderNamePicker(cfg.names);
    return;
  }
  showApp();
}

function renderNamePicker(names) {
  nameList.innerHTML = '';
  names.forEach((n) => {
    const btn = document.createElement('button');
    btn.textContent = n;
    btn.addEventListener('click', () => {
      state.name = n;
      localStorage.setItem('chatName', n);
      showApp();
    });
    nameList.appendChild(btn);
  });
}

async function showApp() {
  nameScreen.classList.add('hidden');
  app.classList.remove('hidden');
  await loadRooms();
}

async function loadRooms() {
  const res = await fetch('/api/rooms');
  state.rooms = await res.json();
  renderRoomList();
}

function renderRoomList() {
  roomList.innerHTML = '';
  state.rooms.forEach((room) => {
    const item = document.createElement('div');
    item.className = 'room-item' + (room.id === state.currentRoomId ? ' active' : '');
    item.textContent = room.name;
    item.addEventListener('click', () => openRoom(room));
    roomList.appendChild(item);
  });
}

newRoomForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  const name = newRoomInput.value.trim();
  if (!name) return;
  const res = await fetch('/api/rooms', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name }),
  });
  if (res.ok) {
    newRoomInput.value = '';
    await loadRooms();
  }
});

async function openRoom(room) {
  state.currentRoomId = room.id;
  currentRoomName.textContent = room.name;
  chatPanel.classList.remove('hidden');
  app.classList.add('show-chat');
  renderRoomList();

  const res = await fetch(`/api/rooms/${room.id}/messages`);
  const messages = await res.json();
  messageList.innerHTML = '';
  messages.forEach(renderMessage);
  scrollToBottom();

  connectSocket(room.id);
}

backToRooms.addEventListener('click', () => {
  app.classList.remove('show-chat');
});

function connectSocket(roomId) {
  if (state.socket) {
    state.socket.close();
  }
  const protocol = location.protocol === 'https:' ? 'wss' : 'ws';
  state.socket = new WebSocket(`${protocol}://${location.host}/ws/rooms/${roomId}`);
  state.socket.addEventListener('message', (event) => {
    const msg = JSON.parse(event.data);
    renderMessage(msg);
    scrollToBottom();
    notify(msg);
  });
  state.socket.addEventListener('close', () => {
    setTimeout(() => {
      if (state.currentRoomId === roomId) {
        connectSocket(roomId);
      }
    }, 2000);
  });
}

messageForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  const content = messageInput.value.trim();
  if (!content || !state.currentRoomId) return;
  messageInput.value = '';
  await fetch(`/api/rooms/${state.currentRoomId}/messages`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ sender: state.name, content }),
  });
});

attachBtn.addEventListener('click', () => fileInput.click());

fileInput.addEventListener('change', async () => {
  const file = fileInput.files[0];
  if (!file || !state.currentRoomId) return;
  const form = new FormData();
  form.append('sender', state.name);
  form.append('file', file);
  await fetch(`/api/rooms/${state.currentRoomId}/files`, { method: 'POST', body: form });
  fileInput.value = '';
});

function renderMessage(msg) {
  const bubble = document.createElement('div');
  bubble.className = 'bubble ' + (msg.sender_name === state.name ? 'self' : 'other');

  const meta = document.createElement('div');
  meta.className = 'meta';
  meta.textContent = msg.sender_name + ' · ' + formatTime(msg.created_at);
  bubble.appendChild(meta);

  if (msg.type === 'file' && msg.file) {
    const wrap = document.createElement('div');
    wrap.className = 'file-link';
    const link = document.createElement('a');
    link.href = `/api/files/${msg.file.id}`;
    link.textContent = '📎 ' + msg.file.original_name;
    link.target = '_blank';
    wrap.appendChild(link);

    if (navigator.share) {
      const shareBtn = document.createElement('button');
      shareBtn.className = 'share-btn';
      shareBtn.textContent = '↗';
      shareBtn.title = 'Paylaş';
      shareBtn.addEventListener('click', () => {
        navigator.share({
          title: msg.file.original_name,
          url: `${location.origin}/api/files/${msg.file.id}`,
        }).catch(() => {});
      });
      wrap.appendChild(shareBtn);
    }
    bubble.appendChild(wrap);
  } else {
    const text = document.createElement('div');
    renderTextContent(text, msg.content);
    bubble.appendChild(text);
  }

  messageList.appendChild(bubble);
}

function renderTextContent(container, text) {
  const urlRegex = /(https?:\/\/[^\s]+)/g;
  let lastIndex = 0;
  let match;
  while ((match = urlRegex.exec(text)) !== null) {
    if (match.index > lastIndex) {
      container.appendChild(document.createTextNode(text.slice(lastIndex, match.index)));
    }
    const link = document.createElement('a');
    link.href = match[0];
    link.textContent = match[0];
    link.target = '_blank';
    link.rel = 'noopener';
    container.appendChild(link);
    lastIndex = match.index + match[0].length;
  }
  if (lastIndex < text.length) {
    container.appendChild(document.createTextNode(text.slice(lastIndex)));
  }
}

function formatTime(unixSeconds) {
  return new Date(unixSeconds * 1000).toLocaleTimeString('tr-TR', { hour: '2-digit', minute: '2-digit' });
}

function scrollToBottom() {
  messageList.scrollTop = messageList.scrollHeight;
}

function notify(msg) {
  if (document.visibilityState === 'visible') return;
  if (msg.sender_name === state.name) return;
  if (!('Notification' in window)) return;
  if (Notification.permission === 'granted') {
    new Notification(msg.sender_name, { body: msg.type === 'file' ? '📎 dosya gönderdi' : msg.content });
  }
}

if ('Notification' in window && Notification.permission === 'default') {
  document.addEventListener('click', () => Notification.requestPermission(), { once: true });
}

if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register('/sw.js').catch(() => {});
}

init();
