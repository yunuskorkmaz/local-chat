import { state, isMine } from './state.js?v=__ASSET_VERSION__';
import { loadMessages, renderMessage, isScrolledToBottom, scrollToBottom, notify } from './messages.js?v=__ASSET_VERSION__';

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
    // Kopan bağlantı yayın kaçırmış olabilir, birikeni çek.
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
    if (renderMessage(msg, { animate: true }) && (atBottom || isMine(msg))) scrollToBottom();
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
