// Mesaj etkileşimleri: eylem menüsü, tepkiler, alıntı ve "yazıyor" göstergesi.
import { sendJSON } from './api.js?v=__ASSET_VERSION__';
import {
  state, isGuest, isAdmin, isLoggedIn, guestName, canWriteInCurrentRoom,
} from './state.js?v=__ASSET_VERSION__';
import { updateMessage, jumpToMessage } from './messages.js?v=__ASSET_VERSION__';
import { setReply, startEdit, showComposerError } from './composer.js?v=__ASSET_VERSION__';

const REACTIONS = ['👍', '❤️', '😂', '😮', '😢', '🙏'];
const LONG_PRESS_MS = 450;
const LONG_PRESS_SLOP_PX = 10;
const TYPING_TTL_MS = 5000;

const menu = document.getElementById('message-menu');
const menuReactions = document.getElementById('menu-reactions');
const menuActions = document.getElementById('menu-actions');
const typingIndicator = document.getElementById('typing-indicator');

// Tepki sahibi: hesaplar id ile, misafirler takma adla. Sunucu takma ad bir
// hesapla çakışırsa "(misafir)" ekler, o yüzden iki biçim de aranır.
function myReactorKeys() {
  if (isGuest()) {
    const name = guestName();
    return [`g:${name}`, `g:${name} (misafir)`];
  }
  return [`u:${state.me.id}`];
}

function iReacted(reaction) {
  const mine = myReactorKeys();
  return reaction.reactor_keys.some((k) => mine.includes(k));
}

export function buildQuote(reply) {
  const quote = document.createElement('button');
  quote.type = 'button';
  quote.className = 'quote';
  quote.dataset.replyId = String(reply.id);
  const name = document.createElement('span');
  name.className = 'quote-name';
  name.textContent = reply.sender_name;
  const text = document.createElement('span');
  text.className = 'quote-text';
  text.textContent = reply.deleted ? 'Silinmiş mesaj' : reply.preview;
  quote.append(name, text);
  quote.addEventListener('click', () => jumpToMessage(reply.id));
  return quote;
}

export function buildReactions(msg) {
  const row = document.createElement('div');
  row.className = 'reactions';
  msg.reactions.forEach((reaction) => {
    const chip = document.createElement('button');
    chip.type = 'button';
    chip.className = 'reaction-chip' + (iReacted(reaction) ? ' mine' : '');
    chip.textContent = `${reaction.emoji} ${reaction.count}`;
    chip.setAttribute('aria-pressed', iReacted(reaction) ? 'true' : 'false');
    chip.addEventListener('click', () => {
      if (canWriteInCurrentRoom()) toggleReaction(msg, reaction.emoji);
    });
    row.appendChild(chip);
  });
  return row;
}

async function toggleReaction(msg, emoji) {
  const current = (state.messagesById.get(msg.id) || msg).reactions || [];
  const existing = current.find((r) => r.emoji === emoji);
  const remove = !!existing && iReacted(existing);
  const guestQuery = isGuest() ? `?guest_name=${encodeURIComponent(guestName())}` : '';
  try {
    const updated = await sendJSON(
      remove ? 'DELETE' : 'PUT',
      `/api/messages/${msg.id}/reactions/${encodeURIComponent(emoji)}${guestQuery}`,
    );
    if (updated) updateMessage(updated);
  } catch {
    showComposerError('Tepki gönderilemedi. Bağlantını kontrol edip tekrar dene.');
  }
}

function ownsMessage(msg) {
  return isLoggedIn() && msg.sender_user_id != null && msg.sender_user_id === state.me.id;
}

async function deleteMessage(msg) {
  if (!confirm('Bu mesaj silinsin mi?')) return;
  try {
    const updated = await sendJSON('DELETE', `/api/messages/${msg.id}`);
    if (updated) updateMessage(updated);
  } catch {
    showComposerError('Mesaj silinemedi. Bağlantını kontrol edip tekrar dene.');
  }
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const area = document.createElement('textarea');
    area.value = text;
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    try { document.execCommand('copy'); } catch { /* kopyalama desteklenmiyor */ }
    area.remove();
  }
}

// Menüde görünecek eylemleri mesajın durumuna ve kullanıcının yetkisine göre
// seçer; yetkisi olmadığı eylemi hiç göstermez.
export function actionsFor(msg) {
  const actions = [];
  if (msg.deleted) return actions;
  if (canWriteInCurrentRoom()) actions.push({ label: 'Yanıtla', run: () => setReply(msg) });
  if (msg.type === 'text' && msg.content) actions.push({ label: 'Kopyala', run: () => copyText(msg.content) });
  if (msg.type === 'text' && ownsMessage(msg)) actions.push({ label: 'Düzenle', run: () => startEdit(msg) });
  if (ownsMessage(msg) || isAdmin()) actions.push({ label: 'Sil', danger: true, run: () => deleteMessage(msg) });
  return actions;
}

let menuReturnFocus = null;

export function openMenu(msg, opener) {
  const current = state.messagesById.get(msg.id) || msg;
  const actions = actionsFor(current);
  const canReact = !current.deleted && canWriteInCurrentRoom();
  if (actions.length === 0 && !canReact) return;

  menuReactions.replaceChildren();
  menuReactions.classList.toggle('hidden', !canReact);
  if (canReact) {
    REACTIONS.forEach((emoji) => {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'menu-reaction';
      button.textContent = emoji;
      button.setAttribute('aria-label', `${emoji} ile tepki ver`);
      button.addEventListener('click', () => {
        closeMenu();
        toggleReaction(current, emoji);
      });
      menuReactions.appendChild(button);
    });
  }

  menuActions.replaceChildren();
  actions.forEach((action) => {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'menu-action' + (action.danger ? ' danger' : '');
    button.textContent = action.label;
    button.setAttribute('role', 'menuitem');
    button.addEventListener('click', () => {
      closeMenu();
      action.run();
    });
    menuActions.appendChild(button);
  });

  menuReturnFocus = opener || document.activeElement;
  menu.hidden = false;
  requestAnimationFrame(() => menu.classList.add('open'));
  document.addEventListener('keydown', onMenuKey);
  (menu.querySelector('button') || menu).focus?.();
}

export function closeMenu() {
  if (menu.hidden) return;
  menu.classList.remove('open');
  menu.hidden = true;
  document.removeEventListener('keydown', onMenuKey);
  menuReturnFocus?.focus?.();
  menuReturnFocus = null;
}

function onMenuKey(e) {
  if (e.key === 'Escape') closeMenu();
}

menu.querySelector('.menu-scrim').addEventListener('click', closeMenu);

// Balona uzun basma (dokunmatik), sağ tık ve üzerine gelince beliren ⋯
// düğmesi aynı menüyü açar.
export function attachBubbleActions(bubble, msg) {
  const more = document.createElement('button');
  more.type = 'button';
  more.className = 'bubble-more';
  more.textContent = '⋯';
  more.setAttribute('aria-label', 'Mesaj işlemleri');
  more.addEventListener('click', (e) => {
    e.stopPropagation();
    openMenu(msg, more);
  });
  bubble.appendChild(more);

  let timer = null;
  let startX = 0;
  let startY = 0;
  let longPressedAt = 0;
  const cancel = () => {
    clearTimeout(timer);
    timer = null;
  };
  bubble.addEventListener('pointerdown', (e) => {
    // Fotoğraf ve alıntı da düğmedir ama menü açabilmeli; bağlantılar ve
    // diğer düğmeler (tepki çipi, paylaş) kendi işini yapar.
    if (e.pointerType === 'mouse' || e.target.closest('a, button:not(.image-bubble):not(.quote)')) return;
    startX = e.clientX;
    startY = e.clientY;
    cancel();
    timer = setTimeout(() => {
      timer = null;
      longPressedAt = Date.now();
      if (navigator.vibrate) navigator.vibrate(15);
      openMenu(msg, bubble);
    }, LONG_PRESS_MS);
  });
  bubble.addEventListener('pointermove', (e) => {
    if (timer && Math.hypot(e.clientX - startX, e.clientY - startY) > LONG_PRESS_SLOP_PX) cancel();
  });
  ['pointerup', 'pointercancel', 'pointerleave'].forEach((type) => bubble.addEventListener(type, cancel));
  // Uzun basış bırakılınca gelen tıklama fotoğrafı açmasın, alıntıya kaymasın.
  bubble.addEventListener('click', (e) => {
    if (Date.now() - longPressedAt < 700) {
      e.preventDefault();
      e.stopPropagation();
    }
  }, true);
  bubble.addEventListener('contextmenu', (e) => {
    e.preventDefault();
    openMenu(msg, bubble);
  });
}

// "Ayşe yazıyor…" göstergesi. Bir kişiden 5 sn sinyal gelmezse ya da o kişi
// mesaj gönderirse kalkar.
function renderTyping() {
  const names = [...state.typing.keys()];
  if (names.length === 0) {
    typingIndicator.classList.add('hidden');
    typingIndicator.textContent = '';
    return;
  }
  let text;
  if (names.length === 1) text = `${names[0]} yazıyor…`;
  else if (names.length === 2) text = `${names[0]} ve ${names[1]} yazıyor…`;
  else text = `${names.length} kişi yazıyor…`;
  typingIndicator.textContent = text;
  typingIndicator.classList.remove('hidden');
}

export function showTyping(name) {
  clearTimeout(state.typing.get(name));
  state.typing.set(name, setTimeout(() => clearTyping(name), TYPING_TTL_MS));
  renderTyping();
}

export function clearTyping(name) {
  if (!state.typing.has(name)) return;
  clearTimeout(state.typing.get(name));
  state.typing.delete(name);
  renderTyping();
}

export function resetTyping() {
  state.typing.forEach((timer) => clearTimeout(timer));
  state.typing.clear();
  renderTyping();
}
