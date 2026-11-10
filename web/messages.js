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

  if (replace) clearMessages();
  const atBottom = isScrolledToBottom();
  let rendered = messages.reduce((count, msg) => count + (renderMessage(msg) ? 1 : 0), 0);
  if (replace) {
    rendered += flushPendingMessages(roomId);
    showEmptyState();
  }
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
  state.lastRendered = null;
}

const GROUP_WINDOW_SECONDS = 300;

// Yeni mesajın bir önceki mesajla aynı balon grubunda olup olmadığını ve
// araya gün ayracı gerekip gerekmediğini söyler.
export function groupPosition(prev, msg) {
  if (!prev) return { startsGroup: true, newDay: true };
  const newDay = new Date(prev.created_at * 1000).toDateString() !== new Date(msg.created_at * 1000).toDateString();
  const startsGroup = newDay ||
    prev.sender_name !== msg.sender_name ||
    msg.created_at - prev.created_at > GROUP_WINDOW_SECONDS;
  return { startsGroup, newDay };
}

export function dayLabel(unixSeconds, now = Date.now()) {
  const day = new Date(unixSeconds * 1000);
  const today = new Date(now);
  if (day.toDateString() === today.toDateString()) return 'Bugün';
  const yesterday = new Date(now);
  yesterday.setDate(yesterday.getDate() - 1);
  if (day.toDateString() === yesterday.toDateString()) return 'Dün';
  return day.toLocaleDateString('tr-TR', { day: 'numeric', month: 'long', weekday: 'long' });
}

function showEmptyState() {
  if (messageList.querySelector('.bubble')) return;
  const empty = document.createElement('p');
  empty.className = 'message-list-empty';
  empty.textContent = 'Henüz mesaj yok. İlk mesajı sen yaz.';
  messageList.appendChild(empty);
}

function clearEmptyState() {
  messageList.querySelector('.message-list-empty')?.remove();
}

// Mesaj eklendiyse true, zaten gösteriliyorsa false döner. Aynı mesaj iki kez
// gelebilir: bir kez POST yanıtından ya da geçmiş yenilemesinden, bir kez
// socket yayınından.
export function renderMessage(msg, { animate = false } = {}) {
  if (msg.id != null) {
    if (state.seenMessageIds.has(msg.id)) return false;
    state.seenMessageIds.add(msg.id);
  }
  clearEmptyState();
  const nodes = buildMessageNodes(state.lastRendered, msg);
  if (animate) nodes[nodes.length - 1].classList.add('enter');
  messageList.append(...nodes);
  state.lastRendered = msg;
  return true;
}

// Bir mesajın balonunu ve (gerekiyorsa) önündeki gün ayracını ve gönderen
// adını üretir. Eski sayfa eklerken de aynı kural kullanılır.
export function buildMessageNodes(prev, msg) {
  const nodes = [];
  const { startsGroup, newDay } = groupPosition(prev, msg);
  const mine = isMine(msg);

  if (newDay) {
    const sep = document.createElement('div');
    sep.className = 'day-separator';
    sep.textContent = dayLabel(msg.created_at);
    nodes.push(sep);
  }
  if (startsGroup && !mine) {
    const who = document.createElement('div');
    who.className = 'sender-name';
    who.textContent = msg.sender_name;
    nodes.push(who);
  }

  const bubble = document.createElement('div');
  bubble.className = 'bubble ' + (mine ? 'self' : 'other') + (startsGroup ? ' group-start' : '');
  if (msg.id != null) bubble.dataset.messageId = String(msg.id);

  const time = document.createElement('span');
  time.className = 'bubble-time';
  time.textContent = formatTime(msg.created_at);

  if (msg.type === 'file' && msg.file) {
    bubble.appendChild(renderFile(msg));
  } else {
    const text = document.createElement('span');
    renderTextContent(text, msg.content);
    bubble.appendChild(text);
  }
  bubble.appendChild(time);
  nodes.push(bubble);
  return nodes;
}

function renderFile(msg) {
  const wrap = document.createElement('div');
  wrap.className = 'file-link';
  const link = document.createElement('a');
  link.href = `/api/files/${msg.file.id}`;
  link.textContent = '📎 ' + msg.file.original_name;
  link.target = '_blank';
  link.rel = 'noopener';
  wrap.appendChild(link);

  if (canWriteInCurrentRoom() && navigator.share) {
    const shareBtn = document.createElement('button');
    shareBtn.type = 'button';
    shareBtn.className = 'share-btn';
    shareBtn.textContent = '↗';
    shareBtn.title = 'Paylaş';
    shareBtn.setAttribute('aria-label', 'Paylaş');
    shareBtn.addEventListener('click', () => {
      navigator.share({
        title: msg.file.original_name,
        url: `${location.origin}/api/files/${msg.file.id}`,
      }).catch(() => {});
    });
    wrap.appendChild(shareBtn);
  }
  return wrap;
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
