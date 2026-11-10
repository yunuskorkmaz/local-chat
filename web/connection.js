// Bağlantı durumu şeridi: sunucuya ulaşılamıyorsa üstte küçük bir uyarı çıkar.
const banner = document.getElementById('offline-banner');

export function setConnectionDown(down) {
  banner.classList.toggle('hidden', !down);
}
