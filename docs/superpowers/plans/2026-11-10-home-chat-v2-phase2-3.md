# Ev Chat v2 — Faz 2 ve 3 Uygulama Planı

**Goal:** Faz 1'in üstüne yanıtla/düzenle/sil/tepki, yazıyor göstergesi, kurulabilir PWA ve Web Push eklemek.

**Spec:** `docs/superpowers/specs/2026-11-10-home-chat-v2-design.md` (bölüm 4, 5, 6, 7). Bu plan yalnız spec'in karar verdiği yerleri tekrar etmez; implementer'ın tek başına veremeyeceği kararları sabitler.

## Sabitler

- Tanımlayıcılar İngilizce; yorum, arayüz metni, commit Türkçe.
- Tepki kümesi: 👍 ❤️ 😂 😮 😢 🙏. `reactor_key`: `u:<user_id>` ya da `g:<sanitize edilmiş misafir adı>`.
- Düzenle/sil yalnız `sender_user_id == ac.UserID` (giriş yapmış); sil için admin de. Misafir mesajı düzenlenemez/silinemez; admin silebilir.
- Silme yumuşak: `deleted_at` dolar, `content` boşalır, tepkiler silinir; dosya mesajında tek işlemde `file_id` NULL → `files` satırı silinir → dosya diskten kaldırılır. `DeleteFile` bu yolda kullanılmaz.
- WS olayları: yeni mesaj çıplak JSON (değişmez); `{"event":"message_updated","message":{…}}`; `{"event":"typing","name":…}`; istemci→sunucu `{"event":"typing"}` ve `{"event":"visibility","visible":bool}`.
- Typing: yalnız `CanWriteRoom` olan bağlantı; bağlantı başına 2 sn'de en fazla bir yayın; `SetReadLimit(256)`.
- Push: `github.com/SherClockHolmes/webpush-go`; VAPID anahtarları `DATA_DIR/vapid.json`; yalnız giriş yapmış kullanıcı abone olur; bastırma = o odayı **görünür** bir socket ile izleyen kullanıcı; eşzamanlılık en fazla 4; 404/410'da abonelik silinir.
- Oda renkleri, koyu tema, sürüm damgası kuralları Faz 1'deki gibi.

## Görevler

1. **Şema + mesaj sorguları (db):** `messages`'a `sender_user_id`, `reply_to_id ... ON DELETE SET NULL`, `edited_at`, `deleted_at` (migrate; ilk eklemede geçmiş `sender_name`↔`username` ile doldurulur); `message_reactions`; `InsertTextMessage/InsertFileMessage` gönderen kimliği ve yanıt id'si alır; `EditMessage`, `DeleteMessage`, `SetReaction`/`RemoveReaction`; `ListMessagesPage` yanıt önizlemesi, tepkiler, silinmiş içeriği boş döner; oda özeti önizlemesi silinmiş için "Bu mesaj silindi".
2. **Mesaj API'si:** `messageResponse` yeni alanlar; `reply_to_id` kabulü (aynı oda); `PATCH/DELETE /api/messages/{id}`; `PUT/DELETE /api/messages/{id}/reactions/{emoji}`; her değişim `message_updated` yayar.
3. **Typing + hub:** `Hub.BroadcastExcept`; istemci kimliği (`user_id`, `visible`) hub'da; typing/visibility frame'leri.
4. **Ön yüz etkileşim:** eylem menüsü (uzun bas / ⋯), yanıt çubuğu ve alıntı, düzenleme, silme, tepki çipleri, typing göstergesi, `message_updated` işleme.
5. **PWA:** PNG ikonlar (192, 512, maskable 512, apple-touch 180), manifest, "Yükle" düğmesi + iOS ipucu, çevrimdışı şeridi, `?room=` derin linki, SW kabuk listesi.
6. **Web Push (sunucu):** VAPID, abonelik + sessize alma tabloları ve uç noktaları, gönderici (alıcı seçimi: görebilen − gönderen − sessize alan − görünür socket'i olan).
7. **Web Push (istemci):** SW `push`/`notificationclick`, hesap menüsünde bildirim anahtarı, oda ⋯ menüsünde sessize alma, sekme içi `Notification` kaldırılır.
8. **Doküman:** README, spec durumu.

## Review Focus

1. Yanıtlanmış dosya mesajı süresi dolunca temizlik takılmamalı (`ON DELETE SET NULL`).
2. Başkasının mesajını düzenleme/silme, misafirin düzenlemesi → 403.
3. Silinmiş mesajın eski içeriği hiçbir yanıtta (liste, yayın, yanıt önizlemesi, oda özeti, push) sızmamalı.
4. Typing frame'i salt-okur misafirden yok sayılır; büyük frame bağlantıyı kapatır.
5. Push: gönderen kendine, sessize alan ve görünür socket'i olan kullanıcıya bildirim almaz.
