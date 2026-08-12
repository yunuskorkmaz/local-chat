const state = {
  me: { role: 'guest' },
  theme: localStorage.getItem('chatTheme') || null,
  rooms: [],
  currentRoomId: null,
  socket: null,
  guestMode: false,
  users: [],
  guestName: localStorage.getItem('chatGuestName') || '',
  seenMessageIds: new Set(),
  socketGeneration: 0,
  reconnectTimer: null,
  reconnectAttempt: 0,
  roomLoadToken: 0,
  initialLoadPending: false,
  pendingMessages: [],
};

const GUEST_ADJECTIVES = ['Mavi', 'Yeşil', 'Mor', 'Turuncu', 'Gümüş', 'Altın', 'Kırmızı', 'Pembe', 'Lacivert', 'Bakır'];
const GUEST_ANIMALS = ['Kedi', 'Kunduz', 'Baykuş', 'Tilki', 'Panda', 'Ceylan', 'Şahin', 'Balina', 'Zürafa', 'Kirpi'];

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
const sendError = document.getElementById('send-error');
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

// Guests keep a stable nickname in localStorage so the same device always
// shows up under the same name across visits.
function guestName() {
  if (!state.guestName) {
    const adjective = GUEST_ADJECTIVES[Math.floor(Math.random() * GUEST_ADJECTIVES.length)];
    const animal = GUEST_ANIMALS[Math.floor(Math.random() * GUEST_ANIMALS.length)];
    const suffix = Math.floor(Math.random() * 90) + 10;
    state.guestName = `${adjective} ${animal} ${suffix}`;
    localStorage.setItem('chatGuestName', state.guestName);
  }
  return state.guestName;
}

function myName() {
  if (isGuest()) return guestName();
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
    whoami.textContent = guestName() + ' · misafir';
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
  guestName();
  showApp();
});

logoutBtn.addEventListener('click', async () => {
  await fetch('/api/logout', { method: 'POST' });
  state.currentRoomId = null;
  disconnectSocket();
  state.seenMessageIds.clear();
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

  state.pendingMessages = [];
  connectSocket(room.id);
  await loadMessages(room.id, { replace: true });

  if (isAdmin() && !roomSettingsModal.classList.contains('hidden')) {
    await loadRoomAccess(room);
  }
}

// Fetching is guarded by a token so a slow response for a previously opened
// room can never overwrite the room the user is looking at now.
async function loadMessages(roomId, { replace }) {
  const token = ++state.roomLoadToken;
  if (replace) state.initialLoadPending = true;
  let messages;
  try {
    const res = await fetch(`/api/rooms/${roomId}/messages`);
    if (!res.ok) return;
    messages = await res.json();
  } catch {
    return;
  } finally {
    if (replace && token === state.roomLoadToken) {
      state.initialLoadPending = false;
      if (!messages) flushPendingMessages(roomId);
    }
  }
  if (token !== state.roomLoadToken || state.currentRoomId !== roomId) return;

  if (replace) {
    messageList.innerHTML = '';
    state.seenMessageIds.clear();
  }
  const atBottom = isScrolledToBottom();
  let rendered = messages.reduce((count, msg) => count + (renderMessage(msg) ? 1 : 0), 0);
  if (replace) rendered += flushPendingMessages(roomId);
  if (replace || (rendered > 0 && atBottom)) scrollToBottom();
}

// Broadcasts that land while the history is loading would otherwise be wiped
// by the redraw, so they are buffered and appended afterwards.
function flushPendingMessages(roomId) {
  return state.pendingMessages
    .splice(0)
    .filter((msg) => msg.room_id === roomId)
    .reduce((count, msg) => count + (renderMessage(msg) ? 1 : 0), 0);
}

backToRooms.addEventListener('click', () => {
  app.classList.remove('show-chat');
});

function disconnectSocket() {
  state.socketGeneration += 1;
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = null;
  if (state.socket) {
    state.socket.close();
    state.socket = null;
  }
}

// Every connection carries a generation number: handlers from an old socket
// (e.g. one closed while switching rooms) are ignored instead of scheduling
// reconnects that would fight with the current socket.
function connectSocket(roomId) {
  disconnectSocket();
  const generation = state.socketGeneration;
  const protocol = location.protocol === 'https:' ? 'wss' : 'ws';
  let socket;
  try {
    socket = new WebSocket(`${protocol}://${location.host}/ws/rooms/${roomId}`);
  } catch {
    scheduleReconnect(roomId, generation);
    return;
  }
  state.socket = socket;

  socket.addEventListener('open', () => {
    if (generation !== state.socketGeneration) return;
    const wasDropped = state.reconnectAttempt > 0;
    state.reconnectAttempt = 0;
    // A dropped connection may have missed broadcasts, so pull the backlog.
    if (wasDropped) loadMessages(roomId, { replace: false });
  });

  socket.addEventListener('message', (event) => {
    if (generation !== state.socketGeneration) return;
    let msg;
    try {
      msg = JSON.parse(event.data);
    } catch {
      return;
    }
    if (state.initialLoadPending) {
      state.pendingMessages.push(msg);
      notify(msg);
      return;
    }
    const atBottom = isScrolledToBottom();
    if (renderMessage(msg) && (atBottom || isMine(msg))) scrollToBottom();
    notify(msg);
  });

  socket.addEventListener('close', () => {
    if (generation !== state.socketGeneration) return;
    state.socket = null;
    scheduleReconnect(roomId, generation);
  });
}

function scheduleReconnect(roomId, generation) {
  if (generation !== state.socketGeneration) return;
  if (state.currentRoomId !== roomId) return;
  state.reconnectAttempt += 1;
  const delay = Math.min(1000 * 2 ** (state.reconnectAttempt - 1), 15000);
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = setTimeout(() => {
    if (state.currentRoomId === roomId) connectSocket(roomId);
  }, delay);
}

function socketIsOpen() {
  return !!state.socket && state.socket.readyState === WebSocket.OPEN;
}

// Mobile browsers freeze sockets in the background without always firing a
// close event, so re-check the connection whenever the app comes back.
function resumeIfStale() {
  if (!state.currentRoomId || document.visibilityState !== 'visible') return;
  if (socketIsOpen()) {
    loadMessages(state.currentRoomId, { replace: false });
    return;
  }
  state.reconnectAttempt = 0;
  connectSocket(state.currentRoomId);
  loadMessages(state.currentRoomId, { replace: false });
}

document.addEventListener('visibilitychange', resumeIfStale);
window.addEventListener('online', resumeIfStale);
window.addEventListener('focus', resumeIfStale);

messageForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!canWriteInCurrentRoom()) return;
  const content = messageInput.value.trim();
  if (!content || !state.currentRoomId) return;
  const roomId = state.currentRoomId;
  messageInput.value = '';
  try {
    const res = await fetch(`/api/rooms/${roomId}/messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ content, guest_name: isGuest() ? guestName() : undefined }),
    });
    if (!res.ok) throw new Error(String(res.status));
    // Render from the response so the sender sees the message even if the
    // socket is down; the broadcast copy is de-duplicated by id.
    const msg = await res.json();
    if (state.currentRoomId === roomId && renderMessage(msg)) scrollToBottom();
  } catch {
    messageInput.value = content;
    showSendError('Mesaj gönderilemedi, tekrar dene');
  }
});

attachBtn.addEventListener('click', () => {
  if (!canWriteInCurrentRoom()) return;
  fileInput.click();
});

fileInput.addEventListener('change', async () => {
  if (!canWriteInCurrentRoom()) return;
  const file = fileInput.files[0];
  if (!file || !state.currentRoomId) return;
  const roomId = state.currentRoomId;
  const form = new FormData();
  form.append('file', file);
  if (isGuest()) form.append('guest_name', guestName());
  fileInput.value = '';
  try {
    const res = await fetch(`/api/rooms/${roomId}/files`, { method: 'POST', body: form });
    if (!res.ok) throw new Error(String(res.status));
    const msg = await res.json();
    if (state.currentRoomId === roomId && renderMessage(msg)) scrollToBottom();
  } catch {
    showSendError('Dosya gönderilemedi, tekrar dene');
  }
});

function showSendError(text) {
  sendError.textContent = text;
  sendError.classList.remove('hidden');
  clearTimeout(showSendError.timer);
  showSendError.timer = setTimeout(() => sendError.classList.add('hidden'), 4000);
}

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

// Returns true when the message was appended, false when it was already shown.
// The same message can arrive twice: once from the POST response or a backlog
// refresh, once from the socket broadcast.
function renderMessage(msg) {
  if (msg.id != null) {
    if (state.seenMessageIds.has(msg.id)) return false;
    state.seenMessageIds.add(msg.id);
  }

  const bubble = document.createElement('div');
  bubble.className = 'bubble ' + (isMine(msg) ? 'self' : 'other');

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
  return true;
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

// The server appends a suffix when a guest nickname collides with a real
// account, so own messages are matched on both forms.
function isMine(msg) {
  const name = myName();
  if (!name) return false;
  return msg.sender_name === name || msg.sender_name === `${name} (misafir)`;
}

function isScrolledToBottom() {
  const distance = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight;
  return distance < 80;
}

function notify(msg) {
  if (document.visibilityState === 'visible') return;
  if (isMine(msg)) return;
  if (!('Notification' in window)) return;
  if (Notification.permission === 'granted') {
    new Notification(msg.sender_name, { body: msg.type === 'file' ? '📎 dosya gönderdi' : msg.content });
  }
}

if ('Notification' in window && Notification.permission === 'default') {
  document.addEventListener('click', () => Notification.requestPermission(), { once: true });
}

if ('serviceWorker' in navigator) {
  const hadController = !!navigator.serviceWorker.controller;
  // The version query also defeats proxies that cache .js aggressively and
  // would otherwise pin the app to an old service worker.
  const version = document.querySelector('meta[name="asset-version"]')?.content || 'dev';
  navigator.serviceWorker.register(`/sw.js?v=${version}`).catch(() => {});
  // Pick up a new build immediately, but never on the very first install.
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (hadController) location.reload();
  });
}

init();
