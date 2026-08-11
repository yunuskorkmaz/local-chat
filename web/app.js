const state = {
  me: { role: 'guest' },
  theme: localStorage.getItem('chatTheme') || null,
  rooms: [],
  currentRoomId: null,
  socket: null,
  guestMode: false,
  users: [],
};

const loginScreen = document.getElementById('login-screen');
const loginForm = document.getElementById('login-form');
const loginUsername = document.getElementById('login-username');
const loginPassword = document.getElementById('login-password');
const loginError = document.getElementById('login-error');
const guestContinue = document.getElementById('guest-continue');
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
const logoutBtn = document.getElementById('logout-btn');
const adminPanel = document.getElementById('admin-panel');
const userList = document.getElementById('user-list');
const createUserForm = document.getElementById('create-user-form');
const newUsername = document.getElementById('new-username');
const newPassword = document.getElementById('new-password');
const newRole = document.getElementById('new-role');
const roomAccessSection = document.getElementById('room-access-section');
const roomAccessTitle = document.getElementById('room-access-title');
const guestCanView = document.getElementById('guest-can-view');
const memberCheckboxes = document.getElementById('member-checkboxes');
const saveAccessBtn = document.getElementById('save-access-btn');
const accessStatus = document.getElementById('access-status');

applyTheme();

function applyTheme() {
  if (state.theme) {
    document.documentElement.setAttribute('data-theme', state.theme);
  }
}

function isGuest() {
  return state.me.role === 'guest' || state.guestMode;
}

function isAdmin() {
  return state.me.role === 'admin' && !state.guestMode;
}

function isLoggedIn() {
  return state.me.role === 'admin' || state.me.role === 'member';
}

function myName() {
  return state.me.username || '';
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
  localStorage.removeItem('chatName');
  const res = await fetch('/api/me');
  state.me = await res.json();
  if (state.me.role === 'guest') {
    showLogin();
    return;
  }
  state.guestMode = false;
  showApp();
}

function showLogin() {
  loginScreen.classList.remove('hidden');
  app.classList.add('hidden');
  loginError.classList.add('hidden');
  loginError.textContent = '';
}

function applyRoleUI() {
  const guest = isGuest();
  const admin = isAdmin();
  const loggedIn = isLoggedIn() && !state.guestMode;

  messageForm.classList.toggle('hidden', guest);
  attachBtn.classList.toggle('hidden', guest);
  newRoomForm.classList.toggle('hidden', !admin);
  adminPanel.classList.toggle('hidden', !admin);
  logoutBtn.classList.toggle('hidden', !loggedIn);
}

async function showApp() {
  loginScreen.classList.add('hidden');
  app.classList.remove('hidden');
  applyRoleUI();
  await loadRooms();
  if (isAdmin()) {
    await loadUsers();
  }
}

loginForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  loginError.classList.add('hidden');
  const res = await fetch('/api/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      username: loginUsername.value.trim(),
      password: loginPassword.value,
    }),
  });
  if (!res.ok) {
    loginError.textContent = 'Giriş başarısız';
    loginError.classList.remove('hidden');
    return;
  }
  state.me = await res.json();
  state.guestMode = false;
  loginPassword.value = '';
  showApp();
});

guestContinue.addEventListener('click', () => {
  state.me = { role: 'guest' };
  state.guestMode = true;
  showApp();
});

logoutBtn.addEventListener('click', async () => {
  await fetch('/api/logout', { method: 'POST' });
  state.currentRoomId = null;
  if (state.socket) {
    state.socket.close();
    state.socket = null;
  }
  state.me = { role: 'guest' };
  state.guestMode = false;
  state.rooms = [];
  state.users = [];
  app.classList.remove('show-chat');
  chatPanel.classList.add('hidden');
  showLogin();
});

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

  if (isAdmin()) {
    await loadRoomAccess(room);
  } else {
    roomAccessSection.classList.add('hidden');
  }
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
  if (isGuest()) return;
  const content = messageInput.value.trim();
  if (!content || !state.currentRoomId) return;
  messageInput.value = '';
  await fetch(`/api/rooms/${state.currentRoomId}/messages`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content }),
  });
});

attachBtn.addEventListener('click', () => {
  if (isGuest()) return;
  fileInput.click();
});

fileInput.addEventListener('change', async () => {
  if (isGuest()) return;
  const file = fileInput.files[0];
  if (!file || !state.currentRoomId) return;
  const form = new FormData();
  form.append('file', file);
  await fetch(`/api/rooms/${state.currentRoomId}/files`, { method: 'POST', body: form });
  fileInput.value = '';
});

async function loadUsers() {
  const res = await fetch('/api/users');
  if (!res.ok) return;
  state.users = await res.json();
  renderUserList();
}

function renderUserList() {
  userList.innerHTML = '';
  state.users.forEach((user) => {
    const row = document.createElement('div');
    row.className = 'user-row';
    const label = document.createElement('span');
    label.textContent = `${user.username} (${user.role === 'admin' ? 'admin' : 'üye'})`;
    row.appendChild(label);
    if (user.id !== state.me.id) {
      const del = document.createElement('button');
      del.type = 'button';
      del.textContent = 'Sil';
      del.addEventListener('click', async () => {
        const res = await fetch(`/api/users/${user.id}`, { method: 'DELETE' });
        if (res.ok || res.status === 204) {
          await loadUsers();
          if (state.currentRoomId) {
            const room = state.rooms.find((r) => r.id === state.currentRoomId);
            if (room) await loadRoomAccess(room);
          }
        }
      });
      row.appendChild(del);
    }
    userList.appendChild(row);
  });
}

createUserForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  const res = await fetch('/api/users', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      username: newUsername.value.trim(),
      password: newPassword.value,
      role: newRole.value,
    }),
  });
  if (res.ok) {
    newUsername.value = '';
    newPassword.value = '';
    newRole.value = 'member';
    await loadUsers();
    if (state.currentRoomId) {
      const room = state.rooms.find((r) => r.id === state.currentRoomId);
      if (room) await loadRoomAccess(room);
    }
  }
});

async function loadRoomAccess(room) {
  roomAccessSection.classList.remove('hidden');
  roomAccessTitle.textContent = room.name;
  accessStatus.textContent = '';
  const res = await fetch(`/api/rooms/${room.id}/access`);
  if (!res.ok) {
    roomAccessSection.classList.add('hidden');
    return;
  }
  const access = await res.json();
  guestCanView.checked = !!access.guest_can_view;
  const memberSet = new Set(access.member_ids || []);
  memberCheckboxes.innerHTML = '';
  state.users
    .filter((u) => u.role === 'member')
    .forEach((user) => {
      const label = document.createElement('label');
      label.className = 'checkbox-row';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.value = String(user.id);
      cb.checked = memberSet.has(user.id);
      label.appendChild(cb);
      label.appendChild(document.createTextNode(user.username));
      memberCheckboxes.appendChild(label);
    });
}

saveAccessBtn.addEventListener('click', async () => {
  if (!state.currentRoomId) return;
  const memberIds = Array.from(memberCheckboxes.querySelectorAll('input[type="checkbox"]:checked'))
    .map((cb) => Number(cb.value));
  const res = await fetch(`/api/rooms/${state.currentRoomId}/access`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      member_ids: memberIds,
      guest_can_view: guestCanView.checked,
    }),
  });
  accessStatus.textContent = res.ok ? 'Kaydedildi' : 'Kaydedilemedi';
});

function renderMessage(msg) {
  const bubble = document.createElement('div');
  bubble.className = 'bubble ' + (msg.sender_name === myName() && myName() ? 'self' : 'other');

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

    if (!isGuest() && navigator.share) {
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
  if (myName() && msg.sender_name === myName()) return;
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
