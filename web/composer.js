import { state, isGuest, guestName, canWriteInCurrentRoom } from './state.js?v=__ASSET_VERSION__';
import { renderMessage, scrollToBottom } from './messages.js?v=__ASSET_VERSION__';

const messageForm = document.getElementById('message-form');
const messageInput = document.getElementById('message-input');
const sendError = document.getElementById('send-error');
const attachBtn = document.getElementById('attach-btn');
const fileInput = document.getElementById('file-input');
const sendBtn = document.getElementById('send-btn');

// Masaüstünde Enter gönderir, Shift+Enter satır atlatır; dokunmatik
// klavyede Enter her zaman satır atlatır, gönderme düğmeyle yapılır.
const enterSends = window.matchMedia('(pointer: fine)').matches;

// Boş alan CSS'teki tek satır yüksekliğine döner; panel gizliyken
// scrollHeight 0 olduğu için ölçüm yalnız içerik varken yapılır.
export function autosizeInput() {
  messageInput.style.height = '';
  if (messageInput.value && messageInput.scrollHeight > messageInput.clientHeight) {
    messageInput.style.height = `${messageInput.scrollHeight + 2}px`;
  }
  sendBtn.disabled = messageInput.value.trim() === '';
}

messageInput.addEventListener('input', autosizeInput);
messageInput.addEventListener('keydown', (e) => {
  if (e.key !== 'Enter' || e.shiftKey || e.isComposing || !enterSends) return;
  e.preventDefault();
  messageForm.requestSubmit();
});
autosizeInput();

messageForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!canWriteInCurrentRoom()) return;
  const content = messageInput.value.trim();
  if (!content || !state.currentRoomId) return;
  const roomId = state.currentRoomId;
  messageInput.value = '';
  autosizeInput();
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
    if (state.currentRoomId === roomId && renderMessage(msg, { animate: true })) scrollToBottom();
  } catch {
    messageInput.value = content;
    autosizeInput();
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
    if (state.currentRoomId === roomId && renderMessage(msg, { animate: true })) scrollToBottom();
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
