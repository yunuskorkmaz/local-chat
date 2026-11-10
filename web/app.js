import {
  state, writeStorage, isGuest, isAdmin, isLoggedIn, guestName, setStatus, canWriteInCurrentRoom,
} from './state.js?v=__ASSET_VERSION__';
import {
  loadRooms, renderRoomList, paintMagnet, applyRoomColor, roomLabel, startRoomRefresh, stopRoomRefresh,
} from './rooms.js?v=__ASSET_VERSION__';
import { loadMessages, noteRead } from './messages.js?v=__ASSET_VERSION__';
import { connectSocket, disconnectSocket, resumeIfStale } from './socket.js?v=__ASSET_VERSION__';
import {
  closeAccountModal, closeRoomSettings, roomSettingsOpen, loadUsers, loadRoomAccess,
} from './admin.js?v=__ASSET_VERSION__';
import './install.js?v=__ASSET_VERSION__';
import { syncPush, detachPush, updateMuteButton } from './push.js?v=__ASSET_VERSION__';
import { setConnectionDown } from './connection.js?v=__ASSET_VERSION__';
import { cancelComposerMode } from './composer.js?v=__ASSET_VERSION__';
import { resetTyping, closeMenu } from './interactions.js?v=__ASSET_VERSION__';

const loginScreen = document.getElementById('login-screen');
const loginForm = document.getElementById('login-form');
const loginUsername = document.getElementById('login-username');
const loginPassword = document.getElementById('login-password');
const loginError = document.getElementById('login-error');
const guestContinue = document.getElementById('guest-continue');
const app = document.getElementById('app');
const whoami = document.getElementById('whoami');
const accountBtn = document.getElementById('account-btn');
const accountTabBar = document.getElementById('account-tab-bar');
const roomSettingsBtn = document.getElementById('room-settings-btn');
const newRoomForm = document.getElementById('new-room-form');
const chatPanel = document.getElementById('chat-panel');
const messageForm = document.getElementById('message-form');
const currentRoomName = document.getElementById('current-room-name');
const currentRoomAvatar = document.getElementById('current-room-avatar');
const backToRooms = document.getElementById('back-to-rooms');
const themeToggle = document.getElementById('theme-toggle');
const attachBtn = document.getElementById('attach-btn');
const logoutBtn = document.getElementById('logout-btn');
const adminTabs = document.querySelectorAll('.admin-tab');

state.hooks.applyRoleUI = applyRoleUI;
state.hooks.openRoom = openRoom;

// Varsayılan tema koyu; kullanıcı açığı seçerse tercih saklanır. İlk boyamada
// yanıp sönme olmasın diye index.html'deki satır içi script de aynısını yapar.
applyTheme();

function applyTheme() {
  document.documentElement.setAttribute('data-theme', state.theme === 'light' ? 'light' : 'dark');
}

themeToggle.addEventListener('click', () => {
  const current = document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark';
  const next = current === 'dark' ? 'light' : 'dark';
  document.documentElement.setAttribute('data-theme', next);
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', next === 'dark' ? '#172022' : '#F2F4F1');
  state.theme = next;
  writeStorage('chatTheme', next);
});

async function init() {
  writeStorage('chatName', null);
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
  roomSettingsBtn.classList.toggle('hidden', !admin || !state.currentRoomId);
  updateMuteButton();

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

async function showApp() {
  loginScreen.classList.add('hidden');
  app.classList.remove('hidden');
  applyRoleUI();
  await loadRooms();
  startRoomRefresh();
  syncPush();
  openRoomFromLink();
  if (isAdmin()) {
    await loadUsers();
  }
}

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
  await detachPush();
  await fetch('/api/logout', { method: 'POST' });
  state.currentRoomId = null;
  stopRoomRefresh();
  disconnectSocket();
  setConnectionDown(false);
  state.seenMessageIds.clear();
  state.me = { role: 'guest' };
  state.guestMode = false;
  state.rooms = [];
  state.users = [];
  app.classList.remove('show-chat');
  chatPanel.classList.add('hidden');
  showLogin();
});

// /?room=<id> (bildirimden ya da paylaşılan bağlantıdan) o odayı açar.
function openRoomFromLink() {
  const params = new URLSearchParams(location.search);
  const id = Number(params.get('room'));
  if (!id) return;
  history.replaceState(null, '', location.pathname);
  const room = state.rooms.find((r) => r.id === id);
  if (room) openRoom(room);
}

// Açık uygulamaya bildirim tıklaması service worker'dan haber verir.
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.addEventListener('message', (event) => {
    const data = event.data || {};
    if (data.type === 'open-room') {
      const room = state.rooms.find((r) => r.id === data.roomId);
      if (room) openRoom(room);
    } else if (data.type === 'refresh-rooms') {
      loadRooms();
    }
  });
}

async function openRoom(room) {
  state.currentRoomId = room.id;
  currentRoomName.textContent = roomLabel(room.name);
  paintMagnet(currentRoomAvatar, room);
  applyRoomColor(chatPanel, room.id);
  chatPanel.classList.remove('hidden');
  app.classList.add('show-chat');
  applyRoleUI();
  renderRoomList();

  state.pendingMessages = [];
  cancelComposerMode();
  resetTyping();
  closeMenu();
  connectSocket(room.id);
  await loadMessages(room.id, { replace: true });

  if (isAdmin() && roomSettingsOpen()) {
    await loadRoomAccess(room);
  }
}

backToRooms.addEventListener('click', () => {
  app.classList.remove('show-chat');
  loadRooms();
});

document.addEventListener('visibilitychange', noteRead);

document.addEventListener('visibilitychange', resumeIfStale);
window.addEventListener('online', resumeIfStale);
window.addEventListener('focus', resumeIfStale);

// Giriş yapmış kullanıcılar izni Hesap → Bildirimler'den verir. Misafirlerin
// push'u olmadığı için sekme içi bildirim izni ilk dokunuşta istenir.
if ('Notification' in window && Notification.permission === 'default') {
  document.addEventListener('click', () => {
    if (isGuest()) Notification.requestPermission();
  }, { once: true });
}

if ('serviceWorker' in navigator) {
  const hadController = !!navigator.serviceWorker.controller;
  // Sürüm sorgusu .js'i agresif önbelleğe alan proxy'lerin uygulamayı eski
  // bir service worker'a sabitlemesini de engeller.
  const version = document.querySelector('meta[name="asset-version"]')?.content || 'dev';
  navigator.serviceWorker.register(`/sw.js?v=${version}`).catch(() => {});
  // Yeni sürümü hemen al, ama ilk kurulumda asla yeniden yükleme.
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (hadController) location.reload();
  });
}

init();
