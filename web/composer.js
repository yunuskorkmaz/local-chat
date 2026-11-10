import { state, isGuest, guestName, canWriteInCurrentRoom } from './state.js?v=__ASSET_VERSION__';
import { receiveMessage } from './messages.js?v=__ASSET_VERSION__';
import { updateMessage } from './messages.js?v=__ASSET_VERSION__';
import { sendTyping } from './socket.js?v=__ASSET_VERSION__';
import { getJSON, sendJSON } from './api.js?v=__ASSET_VERSION__';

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

const modeBar = document.getElementById('composer-mode');
const modeTitle = document.getElementById('composer-mode-title');
const modePreview = document.getElementById('composer-mode-preview');

// Yanıtlama ve düzenleme aynı çubuğu kullanır; ikisi aynı anda olamaz.
export function setReply(msg) {
  cancelComposerMode();
  const preview = msg.type === 'file' ? (msg.file?.is_image ? '📷 Fotoğraf' : `📎 ${msg.file?.original_name || ''}`) : msg.content;
  state.replyTo = { id: msg.id, sender_name: msg.sender_name, preview };
  modeTitle.textContent = `Yanıtlanıyor: ${msg.sender_name}`;
  modePreview.textContent = preview;
  modeBar.classList.remove('hidden');
  messageInput.focus();
}

// Gönderilemeyen yanıtın çubuğu geri gelir; yoksa sonraki mesaj sessizce
// yanıt olarak gider.
function restoreReply(reply) {
  state.replyTo = reply;
  modeTitle.textContent = `Yanıtlanıyor: ${reply.sender_name}`;
  modePreview.textContent = reply.preview;
  modeBar.classList.remove('hidden');
}

export function startEdit(msg) {
  cancelComposerMode();
  state.editing = msg;
  modeTitle.textContent = 'Mesajı düzenle';
  modePreview.textContent = '';
  modeBar.classList.remove('hidden');
  messageInput.value = msg.content;
  autosizeInput();
  messageInput.focus();
}

export function cancelComposerMode() {
  const wasEditing = !!state.editing;
  state.replyTo = null;
  state.editing = null;
  modeBar.classList.add('hidden');
  if (wasEditing) {
    messageInput.value = '';
    autosizeInput();
  }
}

document.getElementById('composer-mode-cancel').addEventListener('click', cancelComposerMode);

messageInput.addEventListener('input', () => {
  autosizeInput();
  if (!state.editing && messageInput.value) sendTyping();
});
messageInput.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && (state.editing || state.replyTo)) {
    cancelComposerMode();
    return;
  }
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
  if (state.editing) {
    await submitEdit(content);
    return;
  }
  const replyTo = state.replyTo;
  messageInput.value = '';
  autosizeInput();
  cancelComposerMode();
  try {
    const res = await fetch(`/api/rooms/${roomId}/messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        content,
        guest_name: isGuest() ? guestName() : undefined,
        reply_to_id: replyTo ? replyTo.id : undefined,
      }),
    });
    if (!res.ok) throw new Error(String(res.status));
    // Socket kapalıyken de gönderen mesajını görsün diye yanıttan çizilir;
    // yayından gelen kopya id ile elenir.
    const msg = await res.json();
    receiveMessage(msg);
  } catch {
    messageInput.value = content;
    autosizeInput();
    if (replyTo && state.currentRoomId === roomId) restoreReply(replyTo);
    showSendError('Mesaj gönderilemedi. Bağlantını kontrol edip tekrar dene.');
  }
});

async function submitEdit(content) {
  const msg = state.editing;
  try {
    const updated = await sendJSON('PATCH', `/api/messages/${msg.id}`, { content });
    cancelComposerMode();
    if (updated) updateMessage(updated);
  } catch {
    showSendError('Mesaj düzenlenemedi. Bağlantını kontrol edip tekrar dene.');
  }
}

attachBtn.addEventListener('click', () => {
  if (!canWriteInCurrentRoom()) return;
  fileInput.click();
});

const uploadProgress = document.getElementById('upload-progress');
const uploadLabel = document.getElementById('upload-progress-label');
const uploadFill = document.getElementById('upload-progress-fill');

// Sunucu sınırı açılışta bir kez okunur; bilinmiyorsa istemci kontrol etmez.
let maxFileSizeBytes = null;
getJSON('/api/config').then((cfg) => {
  if (cfg && cfg.max_file_size_bytes > 0) maxFileSizeBytes = cfg.max_file_size_bytes;
}).catch(() => {});

function tooLargeMessage() {
  const mb = maxFileSizeBytes ? Math.floor(maxFileSizeBytes / (1 << 20)) : null;
  return mb ? `Dosya çok büyük (en fazla ${mb} MB)` : 'Dosya çok büyük';
}

function showUploadProgress(fraction) {
  uploadProgress.classList.remove('hidden');
  const percent = Math.round(fraction * 100);
  uploadLabel.textContent = `Gönderiliyor %${percent}`;
  uploadFill.style.width = `${percent}%`;
}

function hideUploadProgress() {
  uploadProgress.classList.add('hidden');
  uploadFill.style.width = '0';
}

// fetch yükleme ilerlemesi vermediği için XMLHttpRequest kullanılır.
function uploadFile(roomId, form) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', `/api/rooms/${roomId}/files`);
    xhr.responseType = 'json';
    xhr.upload.addEventListener('progress', (e) => {
      if (e.lengthComputable) showUploadProgress(e.loaded / e.total);
    });
    xhr.addEventListener('load', () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve(xhr.response);
      else reject(Object.assign(new Error(`HTTP ${xhr.status}`), { status: xhr.status }));
    });
    xhr.addEventListener('error', () => reject(new Error('network')));
    xhr.send(form);
  });
}

fileInput.addEventListener('change', async () => {
  if (!canWriteInCurrentRoom()) return;
  const file = fileInput.files[0];
  fileInput.value = '';
  if (!file || !state.currentRoomId) return;
  if (maxFileSizeBytes && file.size > maxFileSizeBytes) {
    showSendError(tooLargeMessage());
    return;
  }
  const roomId = state.currentRoomId;
  const form = new FormData();
  form.append('file', file);
  if (isGuest()) form.append('guest_name', guestName());
  if (state.replyTo) form.append('reply_to_id', String(state.replyTo.id));
  cancelComposerMode();
  showUploadProgress(0);
  try {
    const msg = await uploadFile(roomId, form);
    receiveMessage(msg);
  } catch (err) {
    showSendError(err.status === 413
      ? tooLargeMessage()
      : 'Dosya gönderilemedi. Bağlantını kontrol edip tekrar dene.');
  } finally {
    hideUploadProgress();
  }
});

export function showComposerError(text) {
  showSendError(text);
}

export function showSendError(text) {
  sendError.textContent = text;
  sendError.classList.remove('hidden');
  clearTimeout(showSendError.timer);
  showSendError.timer = setTimeout(() => sendError.classList.add('hidden'), 4000);
}
