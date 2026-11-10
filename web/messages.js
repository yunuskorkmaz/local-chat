import { getJSON } from './api.js?v=__ASSET_VERSION__';
import { state, isMine, canWriteInCurrentRoom } from './state.js?v=__ASSET_VERSION__';

const messageList = document.getElementById('message-list');

// İstek bir belirteçle korunur: daha önce açılmış bir odanın geç gelen
// yanıtı, kullanıcının şu an baktığı odanın üstüne yazamaz.
export async function loadMessages(roomId, { replace }) {
  const token = ++state.roomLoadToken;
  if (replace) state.initialLoadPending = true;
  let messages;
  try {
    messages = await getJSON(`/api/rooms/${roomId}/messages`);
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

// Geçmiş yüklenirken gelen yayınlar yeniden çizimde silinmesin diye
// tamponlanır ve sonra eklenir.
export function flushPendingMessages(roomId) {
  return state.pendingMessages
    .splice(0)
    .filter((msg) => msg.room_id === roomId)
    .reduce((count, msg) => count + (renderMessage(msg) ? 1 : 0), 0);
}

export function clearMessages() {
  messageList.innerHTML = '';
  state.seenMessageIds.clear();
}

// Mesaj eklendiyse true, zaten gösteriliyorsa false döner. Aynı mesaj iki kez
// gelebilir: bir kez POST yanıtından ya da geçmiş yenilemesinden, bir kez
// socket yayınından.
export function renderMessage(msg) {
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

export function formatTime(unixSeconds) {
  return new Date(unixSeconds * 1000).toLocaleTimeString('tr-TR', { hour: '2-digit', minute: '2-digit' });
}

export function scrollToBottom() {
  messageList.scrollTop = messageList.scrollHeight;
}

export function isScrolledToBottom() {
  const distance = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight;
  return distance < 80;
}

export function notify(msg) {
  if (document.visibilityState === 'visible') return;
  if (isMine(msg)) return;
  if (!('Notification' in window)) return;
  if (Notification.permission === 'granted') {
    new Notification(msg.sender_name, { body: msg.type === 'file' ? '📎 dosya gönderdi' : msg.content });
  }
}
