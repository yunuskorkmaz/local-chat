import { getJSON, sendJSON } from './api.js?v=__ASSET_VERSION__';
import { updateMuteButton } from './push.js?v=__ASSET_VERSION__';
import { state, isGuest, isMine, isChatVisible, readStorage, writeStorage } from './state.js?v=__ASSET_VERSION__';

const roomList = document.getElementById('room-list');
const newRoomForm = document.getElementById('new-room-form');
const newRoomInput = document.getElementById('new-room-name');

// Buzdolabı magnetleri: her oda id'sine göre sabit bir renk alır. Metin
// renkleri WCAG AA (4.5:1) kontrastını tutacak şekilde seçildi.
const MAGNET_COLORS = [
  { bg: '#D9A21B', fg: '#1E2A2C' }, // mustard
  { bg: '#B23A5E', fg: '#FFFFFF' }, // rose
  { bg: '#4A7531', fg: '#FFFFFF' }, // moss
  { bg: '#256C9C', fg: '#FFFFFF' }, // sky
  { bg: '#8A4F8F', fg: '#FFFFFF' }, // plum
  { bg: '#1D7067', fg: '#FFFFFF' }, // teal
];

export function roomColor(roomId) {
  return MAGNET_COLORS[Math.abs(Number(roomId) || 0) % MAGNET_COLORS.length];
}

const segmenter = typeof Intl !== 'undefined' && Intl.Segmenter
  ? new Intl.Segmenter('tr', { granularity: 'grapheme' })
  : null;

// Ad emoji ile başlıyorsa avatarda o emoji, değilse ilk harf görünür.
export function roomAvatar(name) {
  const trimmed = (name || '').trim();
  const first = segmenter
    ? (segmenter.segment(trimmed)[Symbol.iterator]().next().value?.segment || '')
    : Array.from(trimmed)[0] || '';
  if (/\p{Extended_Pictographic}/u.test(first)) {
    return { emoji: first, letter: '' };
  }
  return { emoji: null, letter: first.toLocaleUpperCase('tr-TR') || '#' };
}

// Avatar emojisi adın başındaysa listede ad tekrar etmesin.
export function roomLabel(name) {
  const avatar = roomAvatar(name);
  if (!avatar.emoji) return name;
  return name.trim().slice(avatar.emoji.length).trim() || name;
}

export function paintMagnet(el, room) {
  const color = roomColor(room.id);
  const avatar = roomAvatar(room.name);
  el.style.setProperty('--room', color.bg);
  el.style.setProperty('--room-text', color.fg);
  el.textContent = avatar.emoji || avatar.letter;
}

export function applyRoomColor(el, roomId) {
  const color = roomColor(roomId);
  el.style.setProperty('--room', color.bg);
  el.style.setProperty('--room-text', color.fg);
}

const REFRESH_INTERVAL_MS = 20000;
const READ_DEBOUNCE_MS = 500;

export async function loadRooms() {
  let rooms;
  try {
    rooms = await getJSON('/api/rooms');
  } catch {
    return;
  }
  state.rooms = rooms;
  if (isGuest()) seedGuestReads();
  renderRoomList();
}

// Oda listesini düzenli yeniler: diğer odalara gelen mesajlar socket'e
// düşmediği için rozetler buradan güncellenir.
export function startRoomRefresh() {
  if (state.roomRefreshTimer) return;
  state.roomRefreshTimer = setInterval(() => {
    if (document.visibilityState === 'visible') loadRooms();
  }, REFRESH_INTERVAL_MS);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') loadRooms();
  });
}

export function stopRoomRefresh() {
  clearInterval(state.roomRefreshTimer);
  state.roomRefreshTimer = null;
}

// Misafirin okundu bilgisi yalnız bu cihazda tutulur. İlk kez görülen oda,
// sunucudaki kullanıcılar gibi, geçmişi okunmuş sayılır.
function guestReadKey(roomId) {
  return `chatLastRead:${roomId}`;
}

function seedGuestReads() {
  state.rooms.forEach((room) => {
    if (readStorage(guestReadKey(room.id)) == null) {
      writeStorage(guestReadKey(room.id), String(room.latest_message_id || 0));
    }
  });
}

function guestHasUnread(room) {
  const lastRead = Number(readStorage(guestReadKey(room.id)) || 0);
  return (room.latest_message_id || 0) > lastRead;
}

// Açık oda için okunan son mesajı kaydeder. Sunucuya giden istek
// birleştirilir; rozet yerelde hemen sıfırlanır.
export function markRead(roomId, messageId) {
  if (!messageId) return;
  const room = state.rooms.find((r) => r.id === roomId);
  if (room && room.unread_count) {
    room.unread_count = 0;
    renderRoomList();
  }
  if (isGuest()) {
    const prev = Number(readStorage(guestReadKey(roomId)) || 0);
    if (messageId > prev) {
      writeStorage(guestReadKey(roomId), String(messageId));
      renderRoomList();
    }
    return;
  }
  const pending = state.pendingRead;
  if (pending && pending.roomId !== roomId) flushRead();
  if (!state.pendingRead || messageId > state.pendingRead.messageId) {
    state.pendingRead = { roomId, messageId };
  }
  clearTimeout(state.readTimer);
  state.readTimer = setTimeout(flushRead, READ_DEBOUNCE_MS);
}

function flushRead() {
  clearTimeout(state.readTimer);
  const pending = state.pendingRead;
  state.pendingRead = null;
  if (!pending) return;
  sendJSON('POST', `/api/rooms/${pending.roomId}/read`, { message_id: pending.messageId }).catch(() => {});
}

// Açık odaya gelen mesaj, listeyi beklemeden önizlemeye ve sıraya yansır.
export function noteMessage(msg) {
  const room = state.rooms.find((r) => r.id === msg.room_id);
  if (!room || (room.latest_message_id || 0) >= msg.id) return;
  room.latest_message_id = msg.id;
  if (!isMine(msg) && !(room.id === state.currentRoomId && isChatVisible())) {
    room.unread_count = (room.unread_count || 0) + 1;
  }
  room.last_message = { sender_name: msg.sender_name, preview: localPreview(msg), created_at: msg.created_at };
  state.rooms.sort((a, b) => (b.latest_message_id || 0) - (a.latest_message_id || 0));
  renderRoomList();
}

function localPreview(msg) {
  if (msg.type === 'file' && msg.file) {
    return msg.file.is_image ? '📷 Fotoğraf' : `📎 ${msg.file.original_name}`;
  }
  const text = (msg.content || '').split(/\s+/).filter(Boolean).join(' ');
  const chars = Array.from(text);
  return chars.length > 80 ? chars.slice(0, 79).join('') + '…' : text;
}

export function totalUnread() {
  return state.rooms.reduce((sum, r) => sum + (visibleUnread(r) || 0), 0);
}

// Açık ve görünür odanın rozeti, sunucu okundu bilgisini almadan önce de
// gösterilmez.
function visibleUnread(room) {
  if (room.id === state.currentRoomId && isChatVisible()) return 0;
  return room.unread_count || 0;
}

function updateAppBadge() {
  const total = totalUnread();
  try {
    if (total > 0 && navigator.setAppBadge) navigator.setAppBadge(total).catch(() => {});
    else if (navigator.clearAppBadge) navigator.clearAppBadge().catch(() => {});
  } catch {
    // rozet desteklenmiyorsa sessizce geç
  }
}

export function relativeTime(unixSeconds, now = Date.now()) {
  const date = new Date(unixSeconds * 1000);
  const today = new Date(now);
  if (date.toDateString() === today.toDateString()) {
    return date.toLocaleTimeString('tr-TR', { hour: '2-digit', minute: '2-digit' });
  }
  const yesterday = new Date(now);
  yesterday.setDate(yesterday.getDate() - 1);
  if (date.toDateString() === yesterday.toDateString()) return 'dün';
  if (now - date.getTime() < 6 * 24 * 3600 * 1000) {
    return date.toLocaleDateString('tr-TR', { weekday: 'short' });
  }
  return date.toLocaleDateString('tr-TR', { day: 'numeric', month: 'short' });
}

export function renderRoomList() {
  roomList.innerHTML = '';
  if (state.rooms.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'room-list-empty';
    empty.textContent = 'Henüz görebileceğin bir oda yok.';
    roomList.appendChild(empty);
  } else {
    state.rooms.forEach((room) => roomList.appendChild(renderRoomItem(room)));
  }
  updateAppBadge();
  updateMuteButton();
}

function renderRoomItem(room) {
  const item = document.createElement('button');
  item.type = 'button';
  item.className = 'room-item';
  if (room.id === state.currentRoomId) {
    item.classList.add('active');
    item.setAttribute('aria-current', 'true');
  }
  applyRoomColor(item, room.id);

  const unread = visibleUnread(room);
  const guestDot = isGuest() && !(room.id === state.currentRoomId && isChatVisible()) && guestHasUnread(room);
  if (unread > 0 || guestDot) item.classList.add('unread');

  const magnet = document.createElement('span');
  magnet.className = 'magnet';
  magnet.setAttribute('aria-hidden', 'true');
  paintMagnet(magnet, room);

  const body = document.createElement('span');
  body.className = 'room-body';

  const top = document.createElement('span');
  top.className = 'room-top';
  const name = document.createElement('span');
  name.className = 'room-name';
  name.textContent = roomLabel(room.name);
  top.appendChild(name);
  if (room.last_message) {
    const time = document.createElement('span');
    time.className = 'room-time';
    time.textContent = relativeTime(room.last_message.created_at);
    top.appendChild(time);
  }
  body.appendChild(top);

  const bottom = document.createElement('span');
  bottom.className = 'room-bottom';
  const preview = document.createElement('span');
  preview.className = 'room-preview';
  if (room.last_message) {
    const who = isMine({ sender_name: room.last_message.sender_name }) ? 'Sen' : room.last_message.sender_name;
    preview.textContent = `${who}: ${room.last_message.preview}`;
  } else {
    preview.textContent = 'Henüz mesaj yok';
  }
  bottom.appendChild(preview);
  if (unread > 0) {
    const badge = document.createElement('span');
    badge.className = 'unread-badge';
    badge.textContent = unread > 99 ? '99+' : String(unread);
    badge.setAttribute('aria-label', `${unread} okunmamış mesaj`);
    bottom.appendChild(badge);
  } else if (guestDot) {
    const dot = document.createElement('span');
    dot.className = 'unread-dot';
    dot.setAttribute('aria-label', 'Yeni mesaj var');
    bottom.appendChild(dot);
  }
  body.appendChild(bottom);

  item.append(magnet, body);
  item.addEventListener('click', () => state.hooks.openRoom(room));
  return item;
}

newRoomForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  const name = newRoomInput.value.trim();
  if (!name) return;
  try {
    await sendJSON('POST', '/api/rooms', { name });
  } catch {
    return;
  }
  newRoomInput.value = '';
  await loadRooms();
});
