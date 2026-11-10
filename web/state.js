// Uygulamanın paylaşılan durumu ve rol yardımcıları. Diğer modüller bu
// nesneyi doğrudan okur ve günceller.
export const state = {
  me: { role: 'guest' },
  theme: readStorage('chatTheme'),
  rooms: [],
  currentRoomId: null,
  socket: null,
  guestMode: false,
  users: [],
  guestName: readStorage('chatGuestName') || '',
  seenMessageIds: new Set(),
  socketGeneration: 0,
  reconnectTimer: null,
  reconnectAttempt: 0,
  roomLoadToken: 0,
  initialLoadPending: false,
  pendingMessages: [],
  lastRendered: null,
  pushEnabled: false,
  messagesById: new Map(),
  replyTo: null,
  editing: null,
  typing: new Map(),
  firstRendered: null,
  oldestId: null,
  newestId: null,
  hasOlder: false,
  olderLoading: false,
  loadedRoomId: null,
  catchingUp: false,
  stuckToBottom: true,
  // Modüller arası döngüsel import'u önlemek için app.js'in doldurduğu
  // geri çağırmalar.
  hooks: {
    applyRoleUI: () => {},
    openRoom: () => {},
  },
};

const GUEST_ADJECTIVES = ['Mavi', 'Yeşil', 'Mor', 'Turuncu', 'Gümüş', 'Altın', 'Kırmızı', 'Pembe', 'Lacivert', 'Bakır'];
const GUEST_ANIMALS = ['Kedi', 'Kunduz', 'Baykuş', 'Tilki', 'Panda', 'Ceylan', 'Şahin', 'Balina', 'Zürafa', 'Kirpi'];

// localStorage özel pencerede ya da engelli site verisinde hata fırlatabilir.
export function readStorage(key) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function writeStorage(key, value) {
  try {
    if (value == null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    // depolama yoksa tercih yalnız bu oturumda geçerli kalır
  }
}

export function isGuest() {
  return state.me.role === 'guest' || state.guestMode;
}

export function isAdmin() {
  return state.me.role === 'admin' && !state.guestMode;
}

export function isLoggedIn() {
  return (state.me.role === 'admin' || state.me.role === 'member') && !state.guestMode;
}

// Misafir aynı cihazda her ziyarette aynı takma adla görünsün diye ad
// localStorage'da tutulur.
export function guestName() {
  if (!state.guestName) {
    const adjective = GUEST_ADJECTIVES[Math.floor(Math.random() * GUEST_ADJECTIVES.length)];
    const animal = GUEST_ANIMALS[Math.floor(Math.random() * GUEST_ANIMALS.length)];
    const suffix = Math.floor(Math.random() * 90) + 10;
    state.guestName = `${adjective} ${animal} ${suffix}`;
    writeStorage('chatGuestName', state.guestName);
  }
  return state.guestName;
}

export function myName() {
  if (isGuest()) return guestName();
  return state.me.username || '';
}

// Misafir adı gerçek bir hesapla çakışınca sunucu ek koyar; kendi mesajlar
// iki biçimle de eşleşir.
export function isMine(msg) {
  const name = myName();
  if (!name) return false;
  return msg.sender_name === name || msg.sender_name === `${name} (misafir)`;
}

export function currentRoom() {
  return state.rooms.find((r) => r.id === state.currentRoomId) || null;
}

export function canWriteInCurrentRoom() {
  if (isAdmin() || (isLoggedIn() && state.me.role === 'member')) {
    return true; // üyenin yazma yetkisi oda görünürlüğüyle zaten sınırlı
  }
  if (!isGuest()) return false;
  const room = currentRoom();
  return !!(room && room.guest_can_write);
}

// Açık oda gerçekten ekranda mı: sekme görünür ve (telefonda) sohbet paneli
// liste ekranının arkasında gizli değil.
export function isChatVisible() {
  if (!state.currentRoomId || document.visibilityState !== 'visible') return false;
  const panel = document.getElementById('chat-panel');
  return !!panel && panel.getClientRects().length > 0;
}

export function setStatus(el, text, kind) {
  if (!text) {
    el.classList.add('hidden');
    el.textContent = '';
    el.classList.remove('error', 'ok');
    return;
  }
  el.textContent = text;
  el.classList.remove('hidden', 'error', 'ok');
  if (kind) el.classList.add(kind);
}
