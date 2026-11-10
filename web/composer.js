import { state, isGuest, guestName, canWriteInCurrentRoom } from './state.js?v=__ASSET_VERSION__';
import { renderMessage, scrollToBottom } from './messages.js?v=__ASSET_VERSION__';

const messageForm = document.getElementById('message-form');
const messageInput = document.getElementById('message-input');
const sendError = document.getElementById('send-error');
const attachBtn = document.getElementById('attach-btn');
const fileInput = document.getElementById('file-input');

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
    // Socket kapalıyken de gönderen mesajını görsün diye yanıttan çizilir;
    // yayından gelen kopya id ile elenir.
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

export function showSendError(text) {
  sendError.textContent = text;
  sendError.classList.remove('hidden');
  clearTimeout(showSendError.timer);
  showSendError.timer = setTimeout(() => sendError.classList.add('hidden'), 4000);
}
