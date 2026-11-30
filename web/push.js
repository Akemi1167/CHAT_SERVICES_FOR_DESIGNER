/* Helper MAU bat / tat Web Push voi chat-service (docs/frontend.md#web-push).
 *
 *   <script src="push.js"></script>   ->  window.ChatPush
 *
 *   // Sau moi lan bootstrap (KHONG hoi quyen, chi lam moi dang ky neu da duoc cho phep):
 *   await ChatPush.sync({ base, token, config: bootstrap.push, swUrl: '/sw.js' });
 *   // Nut "Bat thong bao" (phai la thao tac cua nguoi dung):
 *   await ChatPush.enable({ base, token, config: bootstrap.push, swUrl: '/sw.js' });
 *   // Dang xuat — goi TRUOC khi xoa token:
 *   await ChatPush.disable({ base, token, swUrl: '/sw.js' });
 */
(function () {
  const API = '/api/client/v1/chat';

  function isSupported() {
    return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
  }

  function permission() {
    return 'Notification' in window ? Notification.permission : 'unsupported';
  }

  // VAPID public key (base64url) -> Uint8Array cho applicationServerKey.
  function keyBytes(b64) {
    const pad = '='.repeat((4 - (b64.length % 4)) % 4);
    const raw = atob((b64 + pad).replace(/-/g, '+').replace(/_/g, '/'));
    return Uint8Array.from(raw, c => c.charCodeAt(0));
  }

  function sameKey(buf, bytes) {
    if (!buf) return false;
    const a = new Uint8Array(buf);
    return a.length === bytes.length && a.every((v, i) => v === bytes[i]);
  }

  async function api(base, token, path, body) {
    const res = await fetch((base || '') + API + path, {
      method: body ? 'POST' : 'GET',
      headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
      body: body ? JSON.stringify(body) : undefined,
    });
    const json = await res.json().catch(() => ({}));
    if (!res.ok) {
      const err = new Error(json.message || res.statusText);
      err.code = json.code;
      err.status = res.status;
      throw err;
    }
    return json.element;
  }

  async function loadConfig(base, token, config) {
    return config || api(base, token, '/push/config');
  }

  // sync: goi MOI lan mo app. Da cho phep thi dam bao trinh duyet dang ky voi dung
  // VAPID key hien tai va server biet dang ky do (POST lap lai la vo hai).
  async function sync({ base = '', token, config, swUrl = '/sw.js' } = {}) {
    if (!isSupported() || permission() !== 'granted') return null;
    const cfg = await loadConfig(base, token, config);
    if (!cfg || !cfg.enabled || !cfg.publicKey) return null;

    const reg = await navigator.serviceWorker.register(swUrl);
    await navigator.serviceWorker.ready;
    const key = keyBytes(cfg.publicKey);
    let sub = await reg.pushManager.getSubscription();
    // Server doi VAPID key -> dang ky cu khong dung duoc nua.
    if (sub && !sameKey(sub.options.applicationServerKey, key)) {
      await sub.unsubscribe();
      sub = null;
    }
    if (!sub) {
      sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
    }
    await api(base, token, '/push/subscribe', sub.toJSON());
    return sub;
  }

  // enable: hoi quyen roi dang ky. Safari / Firefox chi cho hoi trong handler click.
  async function enable(opts = {}) {
    if (!isSupported()) throw new Error('Trình duyệt không hỗ trợ Web Push');
    const perm = await Notification.requestPermission();
    if (perm !== 'granted') return null;
    return sync(opts);
  }

  // disable: go dang ky tren server + trinh duyet (dang xuat / nguoi dung tat).
  async function disable({ base = '', token, swUrl = '/sw.js' } = {}) {
    if (!isSupported()) return;
    const reg = await navigator.serviceWorker.getRegistration(swUrl);
    const sub = reg && (await reg.pushManager.getSubscription());
    if (!sub) return;
    try {
      await api(base, token, '/push/unsubscribe', { endpoint: sub.endpoint });
    } finally {
      await sub.unsubscribe();
    }
  }

  window.ChatPush = { isSupported, permission, sync, enable, disable, api };
})();
