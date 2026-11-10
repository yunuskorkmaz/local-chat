import { getJSON, sendJSON } from './api.js?v=__ASSET_VERSION__';
import { state } from './state.js?v=__ASSET_VERSION__';

const roomList = document.getElementById('room-list');
const newRoomForm = document.getElementById('new-room-form');
const newRoomInput = document.getElementById('new-room-name');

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
  state.rooms.forEach((room) => {
    const item = document.createElement('div');
    item.className = 'room-item' + (room.id === state.currentRoomId ? ' active' : '');
    item.textContent = room.name;
    item.addEventListener('click', () => state.hooks.openRoom(room));
    roomList.appendChild(item);
  });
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
