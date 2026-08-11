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
const whoami = document.getElementById('whoami');
const accountBtn = document.getElementById('account-btn');
const accountModal = document.getElementById('account-modal');
const accountTabBar = document.getElementById('account-tab-bar');
const roomSettingsBtn = document.getElementById('room-settings-btn');
const roomSettingsModal = document.getElementById('room-settings-modal');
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
const adminTabs = document.querySelectorAll('.admin-tab');
const tabButtons = document.querySelectorAll('#account-modal .tab-btn');
const tabPanels = document.querySelectorAll('#account-modal [data-tab-panel]');
const userList = document.getElementById('user-list');
const createUserForm = document.getElementById('create-user-form');
const newUsername = document.getElementById('new-username');
const newPassword = document.getElementById('new-password');
const newRole = document.getElementById('new-role');
const createUserStatus = document.getElementById('create-user-status');
const changePasswordForm = document.getElementById('change-password-form');
const newOwnPassword = document.getElementById('new-own-password');
const newOwnPassword2 = document.getElementById('new-own-password2');
const passwordStatus = document.getElementById('password-status');
const roomAccessTitle = document.getElementById('room-access-title');
const guestCanView = document.getElementById('guest-can-view');
const guestCanWrite = document.getElementById('guest-can-write');
const memberCheckboxes = document.getElementById('member-checkboxes');
const saveAccessBtn = document.getElementById('save-access-btn');
const accessStatus = document.getElementById('access-status');
const roomSettingsTitle = document.getElementById('room-settings-title');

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
  return (state.me.role === 'admin' || state.me.role === 'member') && !state.guestMode;
}

function myName() {
  if (isGuest()) return 'Misafir';
  return state.me.username || '';
}

function setStatus(el, text, kind) {
  if (!text) {
    el.classList.add('hidden');
    el.textContent = '';
    el.classList.remove('error', 'ok');
    return;
  }
  el.textContent = text;
  el.classList.remove('hidden', 'error', 'ok');
  if (kind) el.classList.add(kind);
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
  closeAccountModal();
  closeRoomSettings();
  setStatus(loginError, '', null);
}

function canWriteInCurrentRoom() {
  if (isAdmin() || (isLoggedIn() && state.me.role === 'member')) {
    return true; // member write gated by room visibility already
  }
  if (!isGuest()) return false;
  const room = state.rooms.find((r) => r.id === state.currentRoomId);
  return !!(room && room.guest_can_write);
}

function applyRoleUI() {
  const guest = isGuest();
  const admin = isAdmin();
  const loggedIn = isLoggedIn();
  const canWrite = !guest || canWriteInCurrentRoom();

  messageForm.classList.toggle('hidden', !canWrite);
  attachBtn.classList.toggle('hidden', !canWrite);
  newRoomForm.classList.toggle('hidden', !admin);
  logoutBtn.classList.toggle('hidden', !loggedIn);
  accountBtn.classList.toggle('hidden', !loggedIn);
  adminTabs.forEach((tab) => tab.classList.toggle('hidden', !admin));
  accountTabBar.classList.toggle('single-tab', !admin);
  roomSettingsBtn.classList.toggle('hidden', !admin || !state.currentRoomId);

  if (loggedIn) {
    whoami.classList.remove('hidden');
    whoami.textContent = state.me.username + (admin ? ' · admin' : '');
  } else if (guest) {
    whoami.classList.remove('hidden');
    whoami.textContent = 'Misafir';
  } else {
    whoami.classList.add('hidden');
    whoami.textContent = '';
  }
}

function switchTab(tabId) {
  if (tabId === 'users' && !isAdmin()) {
    tabId = 'password';
  }
  tabButtons.forEach((btn) => {
    const active = btn.dataset.tab === tabId;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  tabPanels.forEach((panel) => {
    const active = panel.dataset.tabPanel === tabId;
    panel.classList.toggle('hidden', !active);
    if (active) panel.removeAttribute('hidden');
    else panel.setAttribute('hidden', '');
  });
  if (tabId === 'users' && isAdmin()) {
    loadUsers();
  }
}

tabButtons.forEach((btn) => {
  btn.addEventListener('click', () => switchTab(btn.dataset.tab));
});

async function showApp() {
  loginScreen.classList.add('hidden');
  app.classList.remove('hidden');
  applyRoleUI();
  await loadRooms();
  if (isAdmin()) {
    await loadUsers();
  }
}

function openAccountModal() {
  accountModal.classList.remove('hidden');
  accountModal.setAttribute('aria-hidden', 'false');
  setStatus(passwordStatus, '', null);
  setStatus(createUserStatus, '', null);
  switchTab('password');
}

function closeAccountModal() {
  accountModal.classList.add('hidden');
  accountModal.setAttribute('aria-hidden', 'true');
}

async function openRoomSettings() {
  if (!isAdmin() || !state.currentRoomId) return;
  const room = state.rooms.find((r) => r.id === state.currentRoomId);
  if (!room) return;
  if (state.users.length === 0) {
    await loadUsers();
  }
  roomSettingsModal.classList.remove('hidden');
  roomSettingsModal.setAttribute('aria-hidden', 'false');
  await loadRoomAccess(room);
}

function closeRoomSettings() {
  roomSettingsModal.classList.add('hidden');
  roomSettingsModal.setAttribute('aria-hidden', 'true');
}

accountBtn.addEventListener('click', openAccountModal);
accountModal.querySelectorAll('[data-close-modal]').forEach((el) => {
  el.addEventListener('click', closeAccountModal);
});
roomSettingsBtn.addEventListener('click', openRoomSettings);
roomSettingsModal.querySelectorAll('[data-close-room-settings]').forEach((el) => {
  el.addEventListener('click', closeRoomSettings);
});

loginForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  setStatus(loginError, '', null);
  const res = await fetch('/api/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      username: loginUsername.value.trim(),
      password: loginPassword.value,
    }),
  });
  if (!res.ok) {
    setStatus(loginError, 'Giriş başarısız', 'error');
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

changePasswordForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  const p1 = newOwnPassword.value;
  const p2 = newOwnPassword2.value;
  if (p1 !== p2) {
    setStatus(passwordStatus, 'Şifreler eşleşmiyor', 'error');
    return;
  }
  const res = await fetch('/api/me/password', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ password: p1 }),
  });
  if (!res.ok) {
    setStatus(passwordStatus, 'Şifre değiştirilemedi', 'error');
    return;
  }
  newOwnPassword.value = '';
  newOwnPassword2.value = '';
  setStatus(passwordStatus, 'Şifre güncellendi', 'ok');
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
  applyRoleUI();
  renderRoomList();

  const res = await fetch(`/api/rooms/${room.id}/messages`);
  const messages = await res.json();
  messageList.innerHTML = '';
  messages.forEach(renderMessage);
  scrollToBottom();

  connectSocket(room.id);

  if (isAdmin() && !roomSettingsModal.classList.contains('hidden')) {
    await loadRoomAccess(room);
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
  if (!canWriteInCurrentRoom()) return;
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
  if (!canWriteInCurrentRoom()) return;
  fileInput.click();
});

fileInput.addEventListener('change', async () => {
  if (!canWriteInCurrentRoom()) return;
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

function roleLabel(role) {
  return role === 'admin' ? 'Admin' : 'Üye';
}

function renderUserList() {
  userList.innerHTML = '';
  state.users.forEach((user) => {
    const card = document.createElement('div');
    card.className = 'user-card';

    const main = document.createElement('div');
    main.className = 'user-card-main';
    const name = document.createElement('div');
    name.className = 'user-card-name';
    name.textContent = user.username + (user.id === state.me.id ? ' (sen)' : '');
    const badge = document.createElement('span');
    badge.className = 'role-badge ' + (user.role === 'admin' ? 'admin' : 'member');
    badge.textContent = roleLabel(user.role);
    main.appendChild(name);
    main.appendChild(badge);
    card.appendChild(main);

    if (user.id !== state.me.id) {
      const actions = document.createElement('div');
      actions.className = 'user-card-actions';

      const roleBtn = document.createElement('button');
      roleBtn.type = 'button';
      roleBtn.className = 'ghost-btn';
      roleBtn.textContent = user.role === 'admin' ? 'Üye yap' : 'Admin yap';
      roleBtn.addEventListener('click', async () => {
        const nextRole = user.role === 'admin' ? 'member' : 'admin';
        const res = await fetch(`/api/users/${user.id}`, {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ role: nextRole }),
        });
        if (res.ok) {
          await loadUsers();
          if (state.currentRoomId) {
            const room = state.rooms.find((r) => r.id === state.currentRoomId);
            if (room) await loadRoomAccess(room);
          }
        }
      });
      actions.appendChild(roleBtn);

      const del = document.createElement('button');
      del.type = 'button';
      del.className = 'danger-btn';
      del.textContent = 'Sil';
      del.addEventListener('click', async () => {
        if (!confirm(`${user.username} silinsin mi?`)) return;
        const res = await fetch(`/api/users/${user.id}`, { method: 'DELETE' });
        if (res.ok || res.status === 204) {
          await loadUsers();
          if (state.currentRoomId) {
            const room = state.rooms.find((r) => r.id === state.currentRoomId);
            if (room) await loadRoomAccess(room);
          }
        }
      });
      actions.appendChild(del);
      card.appendChild(actions);
    }

    userList.appendChild(card);
  });
}

createUserForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  setStatus(createUserStatus, '', null);
  const res = await fetch('/api/users', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      username: newUsername.value.trim(),
      password: newPassword.value,
      role: newRole.value,
    }),
  });
  if (!res.ok) {
    const msg = res.status === 409 ? 'Bu kullanıcı adı zaten var' : 'Kullanıcı eklenemedi';
    setStatus(createUserStatus, msg, 'error');
    return;
  }
  newUsername.value = '';
  newPassword.value = '';
  newRole.value = 'member';
  setStatus(createUserStatus, 'Kullanıcı eklendi', 'ok');
  await loadUsers();
  if (state.currentRoomId) {
    const room = state.rooms.find((r) => r.id === state.currentRoomId);
    if (room) await loadRoomAccess(room);
  }
});

async function loadRoomAccess(room) {
  roomSettingsTitle.textContent = 'Oda ayarları';
  roomAccessTitle.textContent = room.name;
  setStatus(accessStatus, '', null);
  const res = await fetch(`/api/rooms/${room.id}/access`);
  if (!res.ok) return;
  const access = await res.json();
  guestCanView.checked = !!access.guest_can_view;
  guestCanWrite.checked = !!access.guest_can_write;
  const memberSet = new Set(access.member_ids || []);
  memberCheckboxes.innerHTML = '';
  const members = state.users.filter((u) => u.role === 'member');
  if (members.length === 0) {
    return;
  }
  members.forEach((user) => {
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
  if (!state.currentRoomId) {
    setStatus(accessStatus, 'Önce bir oda seç', 'error');
    return;
  }
  const memberIds = Array.from(memberCheckboxes.querySelectorAll('input[type="checkbox"]:checked'))
    .map((cb) => Number(cb.value));
  const res = await fetch(`/api/rooms/${state.currentRoomId}/access`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      member_ids: memberIds,
      guest_can_view: guestCanView.checked,
      guest_can_write: guestCanWrite.checked,
    }),
  });
  setStatus(accessStatus, res.ok ? 'Erişim kaydedildi' : 'Kaydedilemedi', res.ok ? 'ok' : 'error');
  if (res.ok) {
    await loadRooms();
    applyRoleUI();
  }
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

    if (canWriteInCurrentRoom() && navigator.share) {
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
