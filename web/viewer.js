// Tam ekran resim görüntüleyici.
const viewer = document.getElementById('image-viewer');
const viewerImg = document.getElementById('viewer-image');
const viewerName = document.getElementById('viewer-name');
const closeBtn = document.getElementById('viewer-close');
const downloadLink = document.getElementById('viewer-download');
const shareBtn = document.getElementById('viewer-share');

const SWIPE_CLOSE_PX = 80;
let returnFocus = null;
let current = null;
let touchStartY = null;

export function openViewer({ src, name, downloadUrl, opener }) {
  current = { name, downloadUrl };
  returnFocus = opener || document.activeElement;
  viewerImg.src = src;
  viewerImg.alt = name;
  viewerName.textContent = name;
  downloadLink.href = downloadUrl;
  downloadLink.setAttribute('download', name);
  shareBtn.classList.toggle('hidden', !navigator.share);
  viewer.hidden = false;
  requestAnimationFrame(() => viewer.classList.add('open'));
  document.addEventListener('keydown', onKey);
  closeBtn.focus();
}

export function closeViewer() {
  if (viewer.hidden) return;
  viewer.classList.remove('open');
  viewer.hidden = true;
  viewerImg.removeAttribute('src');
  document.removeEventListener('keydown', onKey);
  returnFocus?.focus?.();
  returnFocus = null;
  current = null;
}

function onKey(e) {
  if (e.key === 'Escape') closeViewer();
}

closeBtn.addEventListener('click', closeViewer);
viewer.addEventListener('click', (e) => {
  if (e.target === viewer || e.target.classList.contains('viewer-stage')) closeViewer();
});
viewer.addEventListener('touchstart', (e) => {
  touchStartY = e.touches.length === 1 ? e.touches[0].clientY : null;
}, { passive: true });
viewer.addEventListener('touchend', (e) => {
  if (touchStartY == null) return;
  const dy = e.changedTouches[0].clientY - touchStartY;
  touchStartY = null;
  if (dy > SWIPE_CLOSE_PX) closeViewer();
});
shareBtn.addEventListener('click', () => {
  if (!current || !navigator.share) return;
  navigator.share({ title: current.name, url: new URL(current.downloadUrl, location.origin).href }).catch(() => {});
});
