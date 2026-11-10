// "Ana ekrana ekle" önerisi. Android/masaüstünde tarayıcının kendi yükleme
// istemi, iOS Safari'de (istem yok) yönerge gösterilir.
import { readStorage, writeStorage } from './state.js?v=__ASSET_VERSION__';

const banner = document.getElementById('install-banner');
const text = document.getElementById('install-text');
const installBtn = document.getElementById('install-btn');
const dismissBtn = document.getElementById('install-dismiss');
const DISMISS_KEY = 'chatInstallDismissed';

let deferredPrompt = null;

function isStandalone() {
  return window.matchMedia('(display-mode: standalone)').matches || navigator.standalone === true;
}

function isIOS() {
  const ua = navigator.userAgent;
  return /iphone|ipad|ipod/i.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
}

function show(message, withButton) {
  if (isStandalone() || readStorage(DISMISS_KEY)) return;
  text.textContent = message;
  installBtn.classList.toggle('hidden', !withButton);
  banner.classList.remove('hidden');
}

function hide() {
  banner.classList.add('hidden');
}

window.addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault();
  deferredPrompt = e;
  show('Uygulamayı yükle: ana ekrandan aç, bildirim al.', true);
});

window.addEventListener('appinstalled', () => {
  deferredPrompt = null;
  hide();
});

installBtn.addEventListener('click', async () => {
  if (!deferredPrompt) return;
  deferredPrompt.prompt();
  try {
    await deferredPrompt.userChoice;
  } catch {
    // kullanıcı istemi kapattı
  }
  deferredPrompt = null;
  hide();
});

dismissBtn.addEventListener('click', () => {
  writeStorage(DISMISS_KEY, '1');
  hide();
});

// iOS'ta yükleme istemi yoktur; bildirim de yalnız ana ekrandaki uygulamada çalışır.
if (isIOS() && !isStandalone()) {
  show('Ana ekrana eklemek için Paylaş düğmesine, sonra "Ana Ekrana Ekle"ye dokun.', false);
}
