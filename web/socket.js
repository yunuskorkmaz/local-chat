import { state, isGuest, guestName } from './state.js?v=__ASSET_VERSION__';
import { loadMessages, receiveMessage, updateMessage, notify } from './messages.js?v=__ASSET_VERSION__';
import { setConnectionDown } from './connection.js?v=__ASSET_VERSION__';
import { showTyping } from './interactions.js?v=__ASSET_VERSION__';

export function disconnectSocket() {
  state.socketGeneration += 1;
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = null;
  if (state.socket) {
    state.socket.close();
    state.socket = null;
  }
}

// Her bağlantı bir nesil numarası taşır: eski bir socket'in (örn. oda
// değiştirirken kapatılanın) olayları, güncel socket'le çakışacak yeniden
// bağlanmalar planlamak yerine yok sayılır.
export function connectSocket(roomId) {
  disconnectSocket();
  const generation = state.socketGeneration;
  const protocol = location.protocol === 'https:' ? 'wss' : 'ws';
  let socket;
  try {
    const guest = isGuest() ? `?guest_name=${encodeURIComponent(guestName())}` : '';
    socket = new WebSocket(`${protocol}://${location.host}/ws/rooms/${roomId}${guest}`);
  } catch {
    scheduleReconnect(roomId, generation);
    return;
  }
  state.socket = socket;

  socket.addEventListener('open', () => {
    if (generation !== state.socketGeneration) return;
    const wasDropped = state.reconnectAttempt > 0;
    state.reconnectAttempt = 0;
    setConnectionDown(false);
    // Kopan bağlantı yayın kaçırmış olabilir, birikeni çek.
    if (wasDropped) loadMessages(roomId, { replace: false });
    if (document.visibilityState !== 'visible') sendVisibility(false);
  });

  socket.addEventListener('message', (event) => {
    if (generation !== state.socketGeneration) return;
    let msg;
    try {
      msg = JSON.parse(event.data);
    } catch {
      return;
    }
    if (msg.event === 'typing') {
      if (msg.name) showTyping(msg.name);
      return;
    }
    if (msg.event === 'message_updated') {
      if (msg.message) updateMessage(msg.message);
      return;
    }
    receiveMessage(msg);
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
  if (state.reconnectAttempt >= 2) setConnectionDown(true);
  const delay = Math.min(1000 * 2 ** (state.reconnectAttempt - 1), 15000);
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = setTimeout(() => {
    if (state.currentRoomId === roomId) connectSocket(roomId);
  }, delay);
}

const TYPING_SEND_INTERVAL_MS = 3000;
let lastTypingSent = 0;

// Yazarken en fazla 3 sn'de bir sunucuya "yazıyor" ipucu gider; sunucu da
// kendi hız sınırını uygular.
export function sendTyping() {
  const now = Date.now();
  if (now - lastTypingSent < TYPING_SEND_INTERVAL_MS || !socketIsOpen()) return;
  lastTypingSent = now;
  state.socket.send(JSON.stringify({ event: 'typing' }));
}

// Sayfa arka plana geçince sunucu bunu bilsin: o odanın push bildirimleri
// donmuş bir socket yüzünden yutulmasın.
export function sendVisibility(visible) {
  if (socketIsOpen()) state.socket.send(JSON.stringify({ event: 'visibility', visible }));
}

window.addEventListener('offline', () => {
  if (state.currentRoomId) setConnectionDown(true);
});
window.addEventListener('online', () => setConnectionDown(false));

document.addEventListener('visibilitychange', () => sendVisibility(document.visibilityState === 'visible'));

export function socketIsOpen() {
  return !!state.socket && state.socket.readyState === WebSocket.OPEN;
}

// Mobil tarayıcılar arka plandaki socket'i her zaman close olayı atmadan
// dondurur; uygulama öne gelince bağlantı yeniden kontrol edilir.
export function resumeIfStale() {
  if (!state.currentRoomId || document.visibilityState !== 'visible') return;
  if (socketIsOpen()) {
    loadMessages(state.currentRoomId, { replace: false });
    return;
  }
  state.reconnectAttempt = 0;
  connectSocket(state.currentRoomId);
  loadMessages(state.currentRoomId, { replace: false });
}
