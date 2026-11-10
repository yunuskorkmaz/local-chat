import { getJSON } from './api.js?v=__ASSET_VERSION__';
import { state, isMine, canWriteInCurrentRoom, isChatVisible } from './state.js?v=__ASSET_VERSION__';
import { markRead, noteMessage } from './rooms.js?v=__ASSET_VERSION__';
import { openViewer } from './viewer.js?v=__ASSET_VERSION__';
import { attachBubbleActions, buildReactions, buildQuote, clearTyping } from './interactions.js?v=__ASSET_VERSION__';

const messageList = document.getElementById('message-list');

const PAGE_SIZE = 50;
const NEWER_PAGE_SIZE = 100;
const MAX_NEWER_ROUNDS = 10;

// Listenin tepesindeki görünmez işaret; görünür olunca önceki sayfa yüklenir.
const olderSentinel = document.createElement('div');
olderSentinel.className = 'older-sentinel';
olderSentinel.setAttribute('aria-hidden', 'true');
const olderStatus = document.createElement('div');
olderStatus.className = 'list-status';
olderStatus.textContent = 'Önceki mesajlar yükleniyor…';

const olderObserver = 'IntersectionObserver' in window
  ? new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting) && state.currentRoomId) loadOlder(state.currentRoomId);
  }, { root: messageList, rootMargin: '200px 0px 0px 0px' })
  : null;
olderObserver?.observe(olderSentinel);

// replace: odayı sıfırdan, son sayfayla yükler. replace olmadan yalnız son
// görülen mesajdan sonrakiler çekilir (yeniden bağlanma, uygulamaya dönüş).
export async function loadMessages(roomId, { replace }) {
  if (!replace) return loadNewer(roomId);

  // Belirteç yalnız tam yüklemede artar: daha önce açılmış bir odanın geç
  // gelen yanıtı, kullanıcının şu an baktığı odanın üstüne yazamaz.
  const token = ++state.roomLoadToken;
  state.initialLoadPending = true;
  state.catchingUp = false;
  // Önceki odanın mesajları ve sayfa imleçleri bu odaya hiç taşınmaz.
  clearMessages();
  showListStatus('Mesajlar yükleniyor…');
  let messages = null;
  try {
    messages = await getJSON(`/api/rooms/${roomId}/messages?limit=${PAGE_SIZE}`);
  } catch {
    messages = null;
  }
  if (token !== state.roomLoadToken) return; // daha yeni bir yükleme sürüyor
  state.initialLoadPending = false;
  if (state.currentRoomId !== roomId) return;

  clearMessages();
  if (!messages) {
    showLoadError(roomId);
    return;
  }
  state.loadedRoomId = roomId;
  state.hasOlder = messages.length >= PAGE_SIZE;
  messages.forEach((msg) => renderMessage(msg));
  flushPendingMessages(roomId);
  showEmptyState();
  scrollToBottom();
  noteRead();
}

function showListStatus(text) {
  const status = document.createElement('p');
  status.className = 'list-status';
  status.textContent = text;
  messageList.appendChild(status);
}

function showLoadError(roomId) {
  const box = document.createElement('div');
  box.className = 'load-error';
  const text = document.createElement('p');
  text.textContent = 'Mesajlar yüklenemedi. Bağlantını kontrol et.';
  const retry = document.createElement('button');
  retry.type = 'button';
  retry.className = 'text-btn';
  retry.textContent = 'Tekrar dene';
  retry.addEventListener('click', () => loadMessages(roomId, { replace: true }));
  box.append(text, retry);
  messageList.appendChild(box);
}

// Açık oda yüklü, görünür ve en alttaysa okunan son mesajı bildirir.
export function noteRead() {
  if (state.loadedRoomId !== state.currentRoomId) return;
  if (!isChatVisible() || !isScrolledToBottom()) return;
  markRead(state.currentRoomId, state.newestId);
}

// Socket'ten ya da gönderim yanıtından gelen yeni mesaj. Oda yüklenirken ya
// da kaçırılanlar çekilirken gelenler sıra bozulmasın diye bekletilir.
export function receiveMessage(msg, { animate = true } = {}) {
  noteMessage(msg);
  if (msg.room_id !== state.currentRoomId) return false;
  clearTyping(msg.sender_name);
  if (state.initialLoadPending || state.catchingUp || state.loadedRoomId !== msg.room_id) {
    state.pendingMessages.push(msg);
    return false;
  }
  const atBottom = isScrolledToBottom();
  const rendered = renderMessage(msg, { animate });
  if (rendered && (atBottom || isMine(msg))) scrollToBottom();
  noteRead();
  return rendered;
}

let scrollReadTimer = null;
messageList.addEventListener('scroll', () => {
  // Kullanıcının en altta olup olmadığı yalnız kaydırınca değişir; sonradan
  // büyüyen bir resim bu bilgiyi bozmasın diye burada saklanır.
  state.stuckToBottom = isScrolledToBottom();
  clearTimeout(scrollReadTimer);
  scrollReadTimer = setTimeout(noteRead, 150);
}, { passive: true });

// Son görülen mesajdan sonrakileri sayfa sayfa çeker. Uzun bir kopukluktan
// sonra fazla birikmişse odayı baştan yükler.
export async function loadNewer(roomId) {
  if (state.initialLoadPending || state.catchingUp) return;
  if (state.loadedRoomId !== roomId || state.newestId == null) {
    return loadMessages(roomId, { replace: true });
  }
  const token = state.roomLoadToken;
  state.catchingUp = true;
  let outcome = 'failed';
  try {
    for (let round = 0; round < MAX_NEWER_ROUNDS; round++) {
      const messages = await getJSON(`/api/rooms/${roomId}/messages?after=${state.newestId}&limit=${NEWER_PAGE_SIZE}`);
      if (token !== state.roomLoadToken || state.currentRoomId !== roomId) {
        outcome = 'stale';
        return;
      }
      const atBottom = isScrolledToBottom();
      const rendered = messages.reduce((count, msg) => count + (renderMessage(msg) ? 1 : 0), 0);
      if (messages.length > 0) noteMessage(messages[messages.length - 1]);
      if (rendered > 0 && atBottom) scrollToBottom();
      if (messages.length < NEWER_PAGE_SIZE) {
        outcome = 'done';
        await refreshVisibleWindow(roomId, token);
        return;
      }
    }
    outcome = 'too-many';
  } catch {
    outcome = 'failed';
  } finally {
    state.catchingUp = false;
    if (outcome !== 'stale' && token === state.roomLoadToken) {
      // Beklerken gelen canlı mesajlar, çekilenlerden sonra sıralı eklenir.
      const atBottom = isScrolledToBottom();
      if (flushPendingMessages(roomId) > 0 && atBottom) scrollToBottom();
      noteRead();
    }
  }
  if (outcome === 'too-many') loadMessages(roomId, { replace: true });
}

// Uzakta kalınan sürede yapılan düzenleme, silme ve tepkiler yeni mesaj
// çekmekle gelmez; son pencere yeniden alınıp değişenler yerinde güncellenir.
async function refreshVisibleWindow(roomId, token) {
  let latest;
  try {
    latest = await getJSON(`/api/rooms/${roomId}/messages?limit=${PAGE_SIZE}`);
  } catch {
    return;
  }
  if (token !== state.roomLoadToken || state.currentRoomId !== roomId) return;
  const signature = (m) => JSON.stringify([m.edited_at || 0, !!m.deleted, m.reactions || []]);
  latest.forEach((msg) => {
    const shown = state.messagesById.get(msg.id);
    if (shown && signature(shown) !== signature(msg)) updateMessage(msg);
  });
}

export async function loadOlder(roomId) {
  if (!state.hasOlder || state.olderLoading || state.oldestId == null) return;
  if (state.loadedRoomId !== roomId || !isChatVisible()) return;
  const token = state.roomLoadToken;
  state.olderLoading = true;
  olderSentinel.after(olderStatus);
  let messages;
  try {
    messages = await getJSON(`/api/rooms/${roomId}/messages?before=${state.oldestId}&limit=${PAGE_SIZE}`);
  } catch {
    messages = null;
  } finally {
    state.olderLoading = false;
    olderStatus.remove();
  }
  if (!messages || token !== state.roomLoadToken || state.currentRoomId !== roomId) return;
  // Yeni bir şey getirmeyen sayfa da sonu sayılır; aksi halde görünür kalan
  // işaret aynı isteği durmadan tekrarlardı.
  const added = prependMessages(messages);
  if (messages.length < PAGE_SIZE || !added) state.hasOlder = false;
  // Sayfa ekranı doldurmadıysa işaret hâlâ görünür; gözlemci yeniden
  // tetiklenmeyeceği için elle devam edilir.
  if (state.hasOlder && sentinelVisible()) loadOlder(roomId);
}

// Gizli panelde ölçüler sıfır döner ve işaret hep "görünür" sanılırdı.
function sentinelVisible() {
  if (!isChatVisible() || messageList.getClientRects().length === 0) return false;
  const list = messageList.getBoundingClientRect();
  const mark = olderSentinel.getBoundingClientRect();
  return mark.bottom >= list.top - 200;
}

// Eski sayfayı scroll konumunu koruyarak listenin başına ekler ve sayfanın
// son mesajı ile önceki ilk mesaj arasındaki gruplamayı yeniden hesaplar.
// Eklenecek yeni mesaj yoksa false döner.
function prependMessages(messages) {
  const fresh = messages.filter((m) => !state.seenMessageIds.has(m.id));
  if (fresh.length === 0) return false;
  const fromBottom = messageList.scrollHeight - messageList.scrollTop;

  const fragment = document.createDocumentFragment();
  let prev = null;
  fresh.forEach((msg) => {
    state.seenMessageIds.add(msg.id);
    state.messagesById.set(msg.id, msg);
    fragment.append(...buildMessageNodes(prev, msg));
    prev = msg;
  });

  const oldFirst = state.firstRendered;
  if (oldFirst) {
    const { startsGroup, newDay } = groupPosition(prev, oldFirst);
    const bubble = messageList.querySelector(`.bubble[data-message-id="${oldFirst.id}"]`);
    let node = bubble?.previousElementSibling;
    while (node && (node.classList.contains('sender-name') || node.classList.contains('day-separator'))) {
      const before = node.previousElementSibling;
      if ((node.classList.contains('day-separator') && !newDay) ||
          (node.classList.contains('sender-name') && !startsGroup)) {
        node.remove();
      }
      node = before;
    }
    if (bubble && !startsGroup) bubble.classList.remove('group-start');
  }

  clearEmptyState();
  (olderStatus.isConnected ? olderStatus : olderSentinel).after(fragment);
  state.firstRendered = fresh[0];
  state.oldestId = fresh[0].id;
  messageList.scrollTop = messageList.scrollHeight - fromBottom;
  return true;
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
  messageList.appendChild(olderSentinel);
  state.loadedRoomId = null;
  state.stuckToBottom = true;
  state.seenMessageIds.clear();
  state.messagesById.clear();
  state.lastRendered = null;
  state.firstRendered = null;
  state.oldestId = null;
  state.newestId = null;
  state.hasOlder = false;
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
  if (msg.id != null) state.messagesById.set(msg.id, msg);
  const nodes = buildMessageNodes(state.lastRendered, msg);
  if (animate) nodes[nodes.length - 1].classList.add('enter');
  messageList.append(...nodes);
  state.lastRendered = msg;
  if (!state.firstRendered) state.firstRendered = msg;
  if (msg.id != null) {
    if (state.oldestId == null || msg.id < state.oldestId) state.oldestId = msg.id;
    if (state.newestId == null || msg.id > state.newestId) state.newestId = msg.id;
  }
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

  nodes.push(buildBubble(msg, startsGroup));
  return nodes;
}

// Tek bir mesaj balonunu üretir; düzenleme, silme ve tepki geldiğinde aynı
// fonksiyonla yerinde yeniden çizilir.
export function buildBubble(msg, startsGroup) {
  const mine = isMine(msg);
  const bubble = document.createElement('div');
  bubble.className = 'bubble ' + (mine ? 'self' : 'other') + (startsGroup ? ' group-start' : '');
  if (msg.id != null) bubble.dataset.messageId = String(msg.id);

  const time = document.createElement('span');
  time.className = 'bubble-time';
  time.textContent = formatTime(msg.created_at) + (msg.edited_at && !msg.deleted ? ' · düzenlendi' : '');

  if (msg.deleted) {
    bubble.classList.add('deleted');
    const text = document.createElement('span');
    text.textContent = 'Bu mesaj silindi';
    bubble.appendChild(text);
    bubble.appendChild(time);
    return bubble;
  }

  if (msg.reply_to) bubble.appendChild(buildQuote(msg.reply_to));
  if (msg.type === 'file' && msg.file && msg.file.is_image) {
    bubble.classList.add('has-image');
    bubble.appendChild(renderImage(msg, bubble));
  } else if (msg.type === 'file' && msg.file) {
    bubble.appendChild(renderFile(msg));
  } else {
    const text = document.createElement('span');
    renderTextContent(text, msg.content);
    bubble.appendChild(text);
  }
  bubble.appendChild(time);
  if (msg.reactions && msg.reactions.length > 0) {
    bubble.classList.add('has-reactions');
    bubble.appendChild(buildReactions(msg));
  }
  attachBubbleActions(bubble, msg);
  return bubble;
}

// Sunucudan gelen değişikliği (düzenleme, silme, tepki) ekrandaki balona
// yansıtır. Balon henüz yüklenmemişse yoksayılır; yükleme son hâli getirir.
export function updateMessage(msg) {
  // Yüklenirken ya da kaçırılanlar çekilirken bekleyen kopya da güncellenir,
  // yoksa eski hâli (silinmiş metin dahil) ekrana basılırdı.
  state.pendingMessages = state.pendingMessages.map((m) => (m.id === msg.id ? msg : m));
  const old = messageList.querySelector(`.bubble[data-message-id="${msg.id}"]`);
  if (!old) return;
  const wasStuck = isScrolledToBottom();
  const next = buildBubble(msg, old.classList.contains('group-start'));
  old.replaceWith(next);
  state.messagesById.set(msg.id, msg);
  if (state.firstRendered?.id === msg.id) state.firstRendered = msg;
  if (state.lastRendered?.id === msg.id) state.lastRendered = msg;
  if (msg.deleted) {
    messageList.querySelectorAll(`.quote[data-reply-id="${msg.id}"]`).forEach((quote) => {
      quote.querySelector('.quote-text').textContent = 'Silinmiş mesaj';
    });
  }
  if (wasStuck) scrollToBottom();
}

// Alıntıya dokunulunca asıl mesaja kayar; yüklü değilse alıntı yalnız görünür.
export function jumpToMessage(id) {
  const target = messageList.querySelector(`.bubble[data-message-id="${id}"]`);
  if (!target) return;
  target.scrollIntoView({ block: 'center', behavior: 'smooth' });
  target.classList.add('flash');
  setTimeout(() => target.classList.remove('flash'), 1200);
}

function renderImage(msg, bubble) {
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'image-bubble';
  button.setAttribute('aria-label', `Fotoğrafı aç: ${msg.file.original_name}`);
  const img = document.createElement('img');
  img.loading = 'lazy';
  img.decoding = 'async';
  img.alt = msg.file.original_name;
  // Resim yüklenince balon büyür; kullanıcı en alttaysa alt kenara yapışık
  // kalsın, yukarı kaydırdıysa yerinden oynatılmasın.
  img.addEventListener('load', () => {
    if (state.stuckToBottom) scrollToBottom();
  });
  // Dosya silinmiş ya da süresi dolmuşsa kırık resim yerine bağlantı kalır.
  img.addEventListener('error', () => {
    bubble.classList.remove('has-image');
    button.replaceWith(renderFile(msg));
  });
  button.addEventListener('click', () => openViewer({
    src: img.currentSrc || img.src,
    name: msg.file.original_name,
    downloadUrl: `/api/files/${msg.file.id}`,
    opener: button,
  }));
  img.src = `/api/files/${msg.file.id}?inline=1`;
  button.appendChild(img);
  return button;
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
  state.stuckToBottom = true;
}

export function isScrolledToBottom() {
  const distance = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight;
  return distance < 80;
}

export function notify(msg) {
  // Push açıkken bildirimi service worker gösterir; çift bildirim olmasın.
  if (state.pushEnabled) return;
  if (document.visibilityState === 'visible') return;
  if (isMine(msg)) return;
  if (!('Notification' in window)) return;
  if (Notification.permission === 'granted') {
    new Notification(msg.sender_name, { body: msg.type === 'file' ? '📎 dosya gönderdi' : msg.content });
  }
}
