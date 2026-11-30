/* Service worker MAU cho Web Push cua chat-service (docs/frontend.md#web-push).
 *
 * FE copy file nay ve origin cua minh (vd /sw.js) — service worker va dang ky push
 * thuoc ve origin cua TRANG WEB, khong phai origin cua chat-service.
 * Chi can sua openUrl() cho dung route cua app.
 *
 * Payload server gui (JSON):
 *   { type: "notification", title, body, tag: "notif-<id>", createdAt,
 *     unreadNotifications: 3,               // co the thieu
 *     notification: { id, text, messageId, conversationId, groupId, threadRootId, payload } }
 *   `notification` giong het payload frame WS `notification`.
 */

// Mo dung cho khi bam vao thong bao — SUA cho khop route cua app.
function openUrl(n) {
  const scope = self.registration.scope; // vd https://app.example.com/
  if (!n || !n.id) return scope;
  const q = new URLSearchParams({ notification: n.id });
  if (n.groupId || n.conversationId) q.set('group', n.groupId || n.conversationId);
  if (n.threadRootId) q.set('thread', n.threadRootId);
  if (n.messageId) q.set('message', n.messageId);
  return scope + '?' + q.toString();
}

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));

self.addEventListener('push', event => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch (_) {
    data = { body: event.data ? event.data.text() : '' };
  }
  const n = data.notification || {};

  event.waitUntil((async () => {
    const wins = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    // Bao cac tab dang mo (vd cap nhat chuong khi WS dang mat ket noi).
    for (const w of wins) w.postMessage({ type: 'chat.push', payload: data });

    if (typeof data.unreadNotifications === 'number' && self.navigator.setAppBadge) {
      self.navigator.setAppBadge(data.unreadNotifications).catch(() => {});
    }

    // Nguoi dung dang nhin app: app da nhan frame WS `notification` va tu hien toast
    // -> khong bat them thong bao he dieu hanh (trinh duyet cho phep khi co tab dang focus).
    if (wins.some(w => w.focused)) return;

    await self.registration.showNotification(data.title || 'ABC Workspace', {
      body: data.body || n.text || '',
      tag: data.tag || (n.id ? 'notif-' + n.id : undefined),
      timestamp: Date.parse(data.createdAt || n.createdAt) || Date.now(),
      data: { notification: n, url: openUrl(n) },
      // icon: '/icons/192.png', badge: '/icons/badge-72.png',
    });
  })());
});

self.addEventListener('notificationclick', event => {
  event.notification.close();
  const { url, notification } = event.notification.data || {};

  event.waitUntil((async () => {
    const wins = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    // Da co tab cua app: dua len truoc va bao no mo dung nhom / thread.
    for (const w of wins) {
      if (new URL(w.url).origin === self.location.origin && 'focus' in w) {
        await w.focus();
        w.postMessage({ type: 'chat.push.click', notification });
        return;
      }
    }
    await self.clients.openWindow(url || self.registration.scope);
  })());
});

// Trinh duyet tu doi dang ky (hiem). SW khong co token nen chi bao tab dang mo
// dang ky lai; khong co tab nao thi lan mo app sau ChatPush.sync() se lam.
self.addEventListener('pushsubscriptionchange', event => {
  event.waitUntil((async () => {
    const wins = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    for (const w of wins) w.postMessage({ type: 'chat.push.resubscribe' });
  })());
});
