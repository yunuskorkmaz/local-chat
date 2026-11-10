// Web Push abonelik akışı. Bildirim izni yalnız kullanıcı anahtarı açınca istenir.
import { getJSON, sendJSON } from './api.js?v=__ASSET_VERSION__';
import { state, isLoggedIn, setStatus } from './state.js?v=__ASSET_VERSION__';

const toggle = document.getElementById('push-toggle');
const statusEl = document.getElementById('push-status');
const muteBtn = document.getElementById('mute-btn');

function standalone() {
  return window.matchMedia('(display-mode: standalone)').matches || navigator.standalone === true;
}

function isIOS() {
  const ua = navigator.userAgent;
  return /iphone|ipad|ipod/i.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
}

export function pushSupported() {
  return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
}

function urlBase64ToUint8Array(value) {
  const padding = '='.repeat((4 - (value.length % 4)) % 4);
  const raw = atob((value + padding).replace(/-/g, '+').replace(/_/g, '/'));
  return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

async function currentSubscription() {
  const registration = await navigator.serviceWorker.ready;
  return registration.pushManager.getSubscription();
}

function subscriptionBody(sub) {
  const json = sub.toJSON();
  return { endpoint: json.endpoint, keys: json.keys };
}

// Giriş sonrası: bu tarayıcıda abonelik varsa sunucuya (yeni hesaba) bağlar.
export async function syncPush() {
  state.pushEnabled = false;
  if (!isLoggedIn() || !pushSupported() || Notification.permission !== 'granted') return;
  try {
    const sub = await currentSubscription();
    if (!sub) return;
    await sendJSON('POST', '/api/push/subscribe', subscriptionBody(sub));
    state.pushEnabled = true;
  } catch {
    // sunucuya ulaşılamadı; sekme içi bildirim yedek olarak kalır
  }
}

// Çıkışta bu cihazın bildirimleri o hesaptan ayrılır; tarayıcı aboneliği
// kalır, sonraki girişte syncPush yeni hesaba bağlar.
export async function detachPush() {
  state.pushEnabled = false;
  if (!pushSupported()) return;
  try {
    const sub = await currentSubscription();
    if (sub) await sendJSON('DELETE', '/api/push/subscribe', { endpoint: sub.endpoint });
  } catch {
    // çıkış engellenmesin
  }
}

async function enablePush() {
  if (isIOS() && !standalone()) {
    throw new Error('ios-not-installed');
  }
  const permission = await Notification.requestPermission();
  if (permission !== 'granted') throw new Error('denied');
  const { public_key: key } = await getJSON('/api/push/key');
  const registration = await navigator.serviceWorker.ready;
  const sub = await registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: urlBase64ToUint8Array(key),
  });
  await sendJSON('POST', '/api/push/subscribe', subscriptionBody(sub));
  state.pushEnabled = true;
}

async function disablePush() {
  const sub = await currentSubscription();
  if (sub) {
    await sendJSON('DELETE', '/api/push/subscribe', { endpoint: sub.endpoint }).catch(() => {});
    await sub.unsubscribe();
  }
  state.pushEnabled = false;
}

export async function refreshPushPanel() {
  if (!pushSupported()) {
    toggle.disabled = true;
    toggle.checked = false;
    setStatus(statusEl, 'Bu tarayıcı bildirimleri desteklemiyor.', null);
    return;
  }
  toggle.disabled = false;
  const sub = await currentSubscription().catch(() => null);
  toggle.checked = !!sub && Notification.permission === 'granted';
  if (Notification.permission === 'denied') {
    setStatus(statusEl, 'Bildirimler engelli. Tarayıcı ayarlarından bu site için izin ver.', 'error');
  } else if (isIOS() && !standalone()) {
    setStatus(statusEl, 'iPhone\'da bildirim için önce uygulamayı ana ekrana ekle: Paylaş → Ana Ekrana Ekle.', null);
  } else {
    setStatus(statusEl, '', null);
  }
}

toggle.addEventListener('change', async () => {
  toggle.disabled = true;
  try {
    if (toggle.checked) await enablePush();
    else await disablePush();
    setStatus(statusEl, toggle.checked ? 'Bildirimler açık.' : 'Bildirimler kapalı.', 'ok');
  } catch (err) {
    toggle.checked = false;
    if (err.message === 'denied') {
      setStatus(statusEl, 'İzin verilmedi. Tarayıcı ayarlarından bu site için bildirimlere izin ver.', 'error');
    } else if (err.message === 'ios-not-installed') {
      setStatus(statusEl, 'iPhone\'da bildirim için önce uygulamayı ana ekrana ekle: Paylaş → Ana Ekrana Ekle.', 'error');
    } else {
      setStatus(statusEl, 'Bildirimler açılamadı. Bağlantını kontrol edip tekrar dene.', 'error');
    }
  } finally {
    toggle.disabled = !pushSupported();
  }
});

// Oda başlığındaki zil: yalnız bu odanın bildirimlerini susturur.
export function updateMuteButton() {
  const room = state.rooms.find((r) => r.id === state.currentRoomId);
  const visible = isLoggedIn() && !!room;
  muteBtn.classList.toggle('hidden', !visible);
  if (!visible) return;
  muteBtn.textContent = room.muted ? '🔕' : '🔔';
  const label = room.muted ? 'Bu odanın bildirimlerini aç' : 'Bu odanın bildirimlerini sustur';
  muteBtn.title = label;
  muteBtn.setAttribute('aria-label', label);
  muteBtn.setAttribute('aria-pressed', room.muted ? 'true' : 'false');
}

muteBtn.addEventListener('click', async () => {
  const room = state.rooms.find((r) => r.id === state.currentRoomId);
  if (!room) return;
  const next = !room.muted;
  try {
    await sendJSON(next ? 'PUT' : 'DELETE', `/api/rooms/${room.id}/mute`);
    room.muted = next;
    updateMuteButton();
  } catch {
    // değişmedi; düğme eski durumda kalır
  }
});
