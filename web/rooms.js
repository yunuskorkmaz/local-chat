import { getJSON, sendJSON } from './api.js?v=__ASSET_VERSION__';
import { state } from './state.js?v=__ASSET_VERSION__';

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

export async function loadRooms() {
  try {
    state.rooms = await getJSON('/api/rooms');
  } catch {
    return;
  }
  renderRoomList();
}

export function renderRoomList() {
  roomList.innerHTML = '';
  if (state.rooms.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'room-list-empty';
    empty.textContent = 'Henüz görebileceğin bir oda yok.';
    roomList.appendChild(empty);
    return;
  }
  state.rooms.forEach((room) => roomList.appendChild(renderRoomItem(room)));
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
  body.appendChild(top);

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
