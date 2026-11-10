import { state, isAdmin, setStatus, currentRoom } from './state.js?v=__ASSET_VERSION__';
import { loadRooms } from './rooms.js?v=__ASSET_VERSION__';
import { refreshPushPanel } from './push.js?v=__ASSET_VERSION__';

const accountBtn = document.getElementById('account-btn');
const accountModal = document.getElementById('account-modal');
const roomSettingsBtn = document.getElementById('room-settings-btn');
const roomSettingsModal = document.getElementById('room-settings-modal');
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
  if (tabId === 'notifications') {
    refreshPushPanel();
  }
}

tabButtons.forEach((btn) => {
  btn.addEventListener('click', () => switchTab(btn.dataset.tab));
});

function openAccountModal() {
  accountModal.classList.remove('hidden');
  accountModal.setAttribute('aria-hidden', 'false');
  setStatus(passwordStatus, '', null);
  setStatus(createUserStatus, '', null);
  switchTab('password');
}

export function closeAccountModal() {
  accountModal.classList.add('hidden');
  accountModal.setAttribute('aria-hidden', 'true');
}

async function openRoomSettings() {
  if (!isAdmin() || !state.currentRoomId) return;
  const room = currentRoom();
  if (!room) return;
  if (state.users.length === 0) {
    await loadUsers();
  }
  roomSettingsModal.classList.remove('hidden');
  roomSettingsModal.setAttribute('aria-hidden', 'false');
  await loadRoomAccess(room);
}

export function closeRoomSettings() {
  roomSettingsModal.classList.add('hidden');
  roomSettingsModal.setAttribute('aria-hidden', 'true');
}

export function roomSettingsOpen() {
  return !roomSettingsModal.classList.contains('hidden');
}

accountBtn.addEventListener('click', openAccountModal);
accountModal.querySelectorAll('[data-close-modal]').forEach((el) => {
  el.addEventListener('click', closeAccountModal);
});
roomSettingsBtn.addEventListener('click', openRoomSettings);
roomSettingsModal.querySelectorAll('[data-close-room-settings]').forEach((el) => {
  el.addEventListener('click', closeRoomSettings);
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

export async function loadUsers() {
  const res = await fetch('/api/users');
  if (!res.ok) return;
  state.users = await res.json();
  renderUserList();
}

function roleLabel(role) {
  return role === 'admin' ? 'Admin' : 'Üye';
}

async function refreshAfterUserChange() {
  await loadUsers();
  const room = currentRoom();
  if (room) await loadRoomAccess(room);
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
        if (res.ok) await refreshAfterUserChange();
      });
      actions.appendChild(roleBtn);

      const del = document.createElement('button');
      del.type = 'button';
      del.className = 'danger-btn';
      del.textContent = 'Sil';
      del.addEventListener('click', async () => {
        if (!confirm(`${user.username} silinsin mi?`)) return;
        const res = await fetch(`/api/users/${user.id}`, { method: 'DELETE' });
        if (res.ok || res.status === 204) await refreshAfterUserChange();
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
  await refreshAfterUserChange();
});

export async function loadRoomAccess(room) {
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
    state.hooks.applyRoleUI();
  }
});
