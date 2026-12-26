# Frontend — hợp đồng cho web chat

> Mới vào dự án? Đọc [FLOW.md](FLOW.md) trước — nó có sơ đồ cả ba bên và lệnh chạy thử
> từng luồng. File này là chi tiết hợp đồng cho FE.

Mọi thứ FE cần: hai bề mặt API khác nhau ở đâu, giao thức WebSocket, thứ tự gọi API
theo từng tình huống, và một giao diện mẫu chạy thật để đối chiếu.

Chi tiết từng endpoint → [backend.md](backend.md)

## Nội dung

- [Hợp đồng FE](#hợp-đồng-fe)
- [Giao thức WebSocket](#giao-thức-websocket)
- [Upload tệp](#upload-tệp) — gửi ảnh, video, tệp (S3)
- [Web Push](#web-push) — thông báo ra hệ điều hành, kể cả khi đã đóng tab
- [Thứ tự gọi API theo từng tình huống](#thứ-tự-gọi-api-theo-từng-tình-huống)
- [Giao diện mẫu chạy thật](#giao-diện-mẫu-chạy-thật)

---

## Hợp đồng FE

Tài liệu dành riêng cho đội làm web chat. Mọi payload trong đây là **response thật** lấy từ service
đang chạy, không phải ví dụ bịa.

- Giao thức realtime chi tiết: [Giao thức WebSocket](#giao-thức-websocket)
- Danh sách endpoint đầy đủ: [Danh sách API](backend.md#danh-sách-api)
- Hợp đồng với CMS: [Tích hợp CMS (Designer Bot)](backend.md#tích-hợp-cms-designer-bot)

---

### 1. Hai chế độ — FE viết code một lần

| | **Fake** (đang chạy, chưa cần CMS) | **CMS** (khi backend CMS sẵn sàng) |
|---|---|---|
| Base URL | `http://localhost:8080` | như cấu hình triển khai |
| Token | `make token SUB=an NAME="An" ROLE=order` | CMS phát: `POST /api/client/v1/workspace/auth/login` |
| Nhóm | FE tự tạo bằng API | CMS tạo sẵn, FE chỉ đọc |
| Card yêu cầu | do Chat dựng (task nội bộ) | do CMS dựng, đã lọc nút theo người xem |

**Đường dẫn và payload giống hệt nhau giữa 2 chế độ**, nên làm UI với chế độ fake trước, lúc đổi sang
CMS chỉ thay nguồn token. Đổi `CMS_ENABLED` là việc của backend.

Hai bộ API cùng tồn tại — chọn **một** bộ rồi dùng xuyên suốt:

| Bộ | Đường dẫn | Envelope | Kiểu tên field | Dùng khi |
|---|---|---|---|---|
| **A** | `/api/v1/*` | `{data, meta}` | `snake_case` | FE tự do chọn; tiện test bằng Postman |
| **B** | `/api/client/v1/chat/*` | `{statusCode, code, message, element}` | `camelCase` | **khớp hợp đồng CMS** — nên dùng nếu sau này đội CMS/FE khác cùng đọc |

Bên dưới ghi cả hai, ký hiệu **(A)** / **(B)**.

---

### 2. Xác thực

Mọi request: `Authorization: Bearer <token>`.
WebSocket: `ws://host/api/client/v1/chat/ws?token=<token>` — **cùng access token với REST**, field trả về camelCase trùng tên REST (`text`, `createdAt`, `threadRootId`)
(browser không set được header khi mở WebSocket — **token phải nằm trong URL**).

Token hết hạn/sai → `401`. Chế độ CMS thì FE gọi `POST /workspace/auth/refresh` của CMS lấy token mới
rồi mở lại WebSocket; Chat **không có** login/logout/refresh.

Lấy thông tin mình: **(A)** `GET /api/v1/me` · **(B)** `GET /api/client/v1/chat/auth/me`

```json
{ "data": { "user_id": "416448b2-…", "external_id": "fake-binh",
            "name": "Binh (Design)", "role": "designer" } }
```

`role` dùng để hiển thị: `admin` | `assistant` | `designer` | `order`. **Quyền thao tác luôn do
server quyết định** — đừng ẩn/hiện nút dựa trên role, hãy dựa vào `card.actions` (mục 6).

---

### 3. Quy ước chung

**Phân trang bằng cursor, không dùng offset.** Mọi API list nhận `?limit=30&cursor=…` và trả con trỏ
trang kế tiếp:

Hai bề mặt API có **tên khoá khác nhau** — dùng đúng bề mặt bạn đang gọi:

| Bề mặt | Vỏ response | Con trỏ trang |
|---|---|---|
| `/api/v1/*` (nội bộ, snake_case) | `{data, meta}` | `meta.next_cursor`, `meta.has_more` |
| `/api/client/v1/chat/*` (**hợp đồng CMS, FE dùng cái này**) | `{statusCode, code, message, element}` | `element.pageInfo.nextCursor`, `element.pageInfo.hasMore` |

```json
// /api/v1
{ "data": [ … ], "meta": { "next_cursor": "MTc5NDY1…", "has_more": true } }

// /api/client/v1/chat
{ "statusCode": 200, "code": "SUCCESS", "element": {
    "messages": [ … ], "pageInfo": { "nextCursor": "MTc5NDY1…", "hasMore": true } } }
```

Hết trang khi `hasMore` / `has_more` = `false`. Timeline tin nhắn trả **mới nhất trước**; riêng danh sách phản hồi
(mục 5) trả **cũ → mới** để render thread từ trên xuống.

**Lỗi** luôn có `code` ổn định — bắt theo `code`, đừng so sánh `message`:

```json
{ "error": { "code": "not_conversation_member",
             "message": "Ban khong thuoc cuoc hoi thoai nay",
             "details": null } }
```

| `code` | Nghĩa / xử lý ở FE |
|---|---|
| `unauthenticated` | token sai/hết hạn → làm mới token, mở lại WS |
| `not_conversation_member` | không thuộc nhóm → quay về danh sách nhóm |
| `invalid_uuid`, `invalid_id` | sai id truyền lên |
| `empty_message` | nội dung rỗng và không có tệp |
| `invalid_reply_to_id` / `invalid_thread_id` | tin được trả lời không thuộc nhóm đang mở |
| `action_not_allowed` | người dùng không được phép bấm nút đó trên card |
| `route_not_found` | gọi sai đường dẫn (thường do biến rỗng ghép vào URL) |

**ID**: tất cả là UUID. Riêng nhóm ở chế độ CMS có thêm `chatId` dạng `wg_<hex>` — API nhận **cả hai**,
truyền cái nào cũng được. Nghĩa là `…/chat/groups/:id/messages` thì `:id` =
`wg_95f6fdbfaa17593e` (CMS) **hoặc** `0a142c1f-82c5-…` (UUID nhóm, chế độ fake).

---

### 4. Nhóm

| Việc | (A) | (B) |
|---|---|---|
| Danh sách nhóm + `unread_count` | `GET /api/v1/conversations?limit=30&type=&source=&q=` | `GET …/chat/bootstrap?search=&types=` (kèm `me`, `pinnedGroups`, `notifications`) |
| Chi tiết + thành viên | `GET /api/v1/conversations/:id` | có sẵn trong `bootstrap` |
| Tạo nhóm *(chỉ chế độ fake)* | `POST /api/v1/conversations` `{"type":"group","name":"…","member_user_ids":[…]}` | — (CMS tạo) |
| Thêm thành viên *(chỉ fake)* | `POST /api/v1/conversations/:id/members` | — |
| Đồng bộ lại từ CMS | — | `POST …/chat/groups/refresh` |

Một nhóm trả về (rút gọn):

```json
{ "id": "02c255c5-…", "type": "group", "name": "To Design (fake)", "source": "local",
  "last_message_at": "2026-11-18T13:58:32Z", "unread_count": 2,
  "members": [ { "user_id": "291fb0b6-…", "role": "member",
                 "user": { "display_name": "Cuong (Design)", "avatar_url": "",
                           "role": "designer", "presence": "offline" } } ] }
```

`source`: `local` (nhóm tạo trong Chat) hoặc `cms` (CMS quản lý — FE **không** sửa thành viên).
Ở chế độ CMS, mỗi thành viên còn có `sources` (`team`/`assistant`/`manual`/`invite`) và `teamCodes`.

Bề mặt (B) — mỗi dòng `type: "group"` của `bootstrap.groups[]` / `pinnedGroups[]` có thêm (dòng
`thread` có bản gọn trong `group`, loại nhóm ở `group.type`):

| Field | Ý nghĩa |
|---|---|
| `groupType` | `"group"` = nhóm Web thường · `"dm"` = **chat riêng với bot** (xem dưới) |
| `avatarUrl` | avatar nhóm do admin / trợ lý đổi trên CMS (URL tuyệt đối). `""` = chưa có → FE vẽ chữ cái đầu tên nhóm |

Đổi avatar nhóm: FE gọi API của **CMS** (`/workspace/groups/:chatId/avatar/presign` → PUT S3 →
`/confirm`). CMS báo Chat (`PUT /bot/v1/groups/:chatId` hoặc lần poll kế tiếp) → mọi thành viên nhận
`reload` (`reason: "group.updated"`) → gọi lại `bootstrap` là thấy avatar mới.

#### Chat riêng với bot (`groupType: "dm"`)

Mỗi người có thể có một "nhóm" chỉ gồm chính mình, nơi bot CMS gửi nhắc việc (task mới, quá hạn,
xếp hàng, Drive…). Tin đến như mọi nhóm: realtime `message`, đọc bằng `GET …/groups/:id/messages`,
đánh dấu đọc bằng `POST …/groups/:id/read`, card trong đó vẫn bấm nút được (`/messages/:id/actions`).

FE nên: **ẩn ô nhập tin và nút "Tạo yêu cầu"**, hiện nhãn BOT, avatar `BOT` nếu `avatarUrl` rỗng.
Server cũng chặn: gửi tin hoặc gửi form vào nhóm `dm` → `403 BOT_DM_READ_ONLY`
"Chat riêng với bot chỉ nhận thông báo, không gửi tin được". `canMentionAll` luôn `false`.

---

### 5. Tin nhắn, reply và thread

#### Hai quan hệ khác nhau — đừng gộp làm một

| Trường | Ý nghĩa | UI |
|---|---|---|
| `reply_to_id` / `replyToId` | tin được **trích dẫn** | khung quote nhỏ phía trên bong bóng |
| `thread_id` / `threadRootId` | tin **mở thread** (card yêu cầu) | panel thread bên phải |

Một tin có thể có cả hai: trả lời bạn A **trong** thread của yêu cầu X.

#### Đọc tin nhắn

- **(A)** `GET /api/v1/conversations/:id/messages?limit=30&cursor=…`
  - `?only_root=true` — chỉ tin ngoài thread (khung chat chính gọn hơn)
  - `?thread_id=<id>` — tin trong một thread
- **(B)** `GET /api/client/v1/chat/groups/:id/messages?limit=30&threadRootId=…`
  - **mặc định chỉ trả tin gốc** — tin trả lời trong thread **không** nằm trong lịch sử nhóm,
    mà gom vào tin gốc qua `threadCount`
  - `?threadRootId=<id>` — bấm vào tin gốc: trả tin gốc + toàn bộ tin trong thread đó
    (hoặc `GET …/messages/:id/replies?mode=thread`, trả `root` + `replies` cũ → mới)
  - `?includeThread=true` — lấy cả tin trong thread lẫn vào lịch sử (hành vi cũ, để debug)

**Realtime với thread**: event `message` của tin trả lời trong thread có `threadRootId`. FE
**không** chèn tin đó vào khung chat chính — tăng `threadCount` của tin gốc (badge "N trả lời"),
và nếu panel thread đó đang mở thì upsert vào panel.

Một tin nhắn (A):

```json
{ "id": "5f32cf54-…", "conversation_id": "02c255c5-…",
  "sender_id": "416448b2-…", "sender_type": "user", "type": "text",
  "content": "Mau response", "client_msg_id": "doc-sample-1",
  "reply_count": 0, "thread_count": 0,
  "created_at": "2026-11-18T14:05:10Z",
  "sender": { "display_name": "Binh (Design)", "avatar_url": "", "role": "designer" } }
```

| Field | Dùng để |
|---|---|
| `sender_type` | `user` \| `bot` \| `system` — tin `system`/`bot` render dạng dòng thông báo/card, không có bong bóng |
| `type` | `text` \| `image` \| `video` \| `file` \| `gif` \| `system` \| `bot_command` \| `bot_reply` |
| `reply_count` | số tin **trả lời trực tiếp** → badge nhỏ |
| `thread_count` | số tin **trong thread** tin này mở → nút "N phản hồi" trên card |
| `metadata` | dữ liệu có cấu trúc của tin hệ thống (xem mục 6) |
| `attachments` | `[{kind,url,name,mime_type,size_bytes,width,height,duration_ms}]` — bề mặt (B) và `/api/client/v1/chat/ws` trả camelCase `{id, messageId, kind, url, name, mimeType, sizeBytes, width?, height?, durationMs?, createdAt}` |

#### Đọc tin nhóm và thread — tách riêng

Một nhóm có hai lớp tin, **danh sách, mốc đã đọc và số chưa đọc đều riêng**:

| | Nhóm (tin **gốc**) | Thread (tin có `threadRootId`) |
|---|---|---|
| Danh sách | `GET /groups/{id}/messages` — chỉ tin gốc, mới → cũ | `GET /groups/{id}/messages?threadRootId={rootId}` — tin trong thread **kèm tin gốc**, mới → cũ; hoặc `GET /messages/{rootId}/replies?mode=thread` → `{root, replies (cũ → mới)}` |
| Cuộn lên | `?cursor=<pageInfo.nextCursor>` | như nhóm (cùng `threadRootId`) |
| Số chưa đọc | dòng `type: "group"` của `groups`: `unreadCount` / `mentionCount` | dòng `type: "thread"` của `groups`; tổng mọi thread: `threadUnreadCount` / `threadMentionCount` của dòng `group` |
| Đánh dấu đọc | `POST /groups/{id}/read {"messageId": <tin GỐC mới nhất>}` | `POST /groups/{id}/read {"messageId": <tin mới nhất TRONG thread>}` |
| Response đọc | `{unreadCount, mentionCount, threadRootId: null}` | `{unreadCount, mentionCount, threadRootId: "<rootId>"}` |

Cùng một API `read` — server nhìn `messageId`: tin trong thread → chỉ mốc của **thread đó** tiến lên;
tin gốc → chỉ mốc của **nhóm**. Đọc thread không làm nhóm về 0, đọc nhóm không làm thread về 0.

```js
// Mở nhóm
const { messages } = (await api.get(`/groups/${gid}/messages?limit=30`)).element;
if (messages.length) await api.post(`/groups/${gid}/read`, { messageId: messages[0].id }); // mới nhất ở [0]

// Mở thread của tin gốc rootId (panel bên phải)
const t = (await api.get(`/groups/${gid}/messages?threadRootId=${rootId}&limit=50`)).element;
const latest = t.messages.find(m => m.threadRootId === rootId);      // tin mới nhất TRONG thread
if (latest) {
  const r = (await api.post(`/groups/${gid}/read`, { messageId: latest.id })).element;
  setThreadUnread(r.threadRootId, r.unreadCount);                   // chỉ dòng thread này về 0
}
```

WebSocket tương đương: `{"type":"message.read","payload":{"groupId":gid,"messageId":id}}` → `ack`
`{unread_count, mention_count, thread_root_id}`.

**Realtime**

| Event | Payload | FE làm |
|---|---|---|
| `message` **không** có `threadRootId` | tin gốc | chèn vào khung nhóm; không phải tin của mình → dòng `group` +1 |
| `message` **có** `threadRootId` | tin trong thread | **không** chèn vào khung nhóm; tin gốc `threadCount` +1; panel thread đang mở thì chèn vào panel; dòng `thread` +1 và `threadUnreadCount` của dòng `group` +1 (nhóm giữ nguyên) |
| `read` | `{conversationId, messageId, threadRootId, userId, seenAt}` | `threadRootId` null = ai đó đọc nhóm, có giá trị = đọc thread đó → cập nhật "đã xem". `userId` là mình (tab khác) → về 0 ở đây luôn |

Đang mở panel thread mà tin mới tới thread đó → gọi `read` với tin mới đó ngay (giống mở nhóm), để
dòng thread không nhảy số.

#### Lấy phản hồi của một tin nhắn

**(A)** `GET /api/v1/messages/:message_id/replies?mode=direct|thread&limit=30&cursor=…`
**(B)** `GET /api/client/v1/chat/messages/:id/replies?mode=…`

| `mode` | Trả về | Dùng cho |
|---|---|---|
| `direct` *(mặc định)* | tin có `reply_to_id` = tin này | xem ai trả lời một bong bóng |
| `thread` | tin có `thread_id` = tin này | **panel thread** của card/yêu cầu |

```json
{ "data": { "root": { "id": "…", "content": "Lam giup minh bo hinh su kien thang 11", "thread_count": 2 },
            "replies": [ { "content": "Minh nhan nhe", "sender": {"display_name":"Binh (Design)"} },
                         { "content": "OK deadline 12h", "sender": {"display_name":"An (Order)"} } ],
            "reply_count": 1, "thread_count": 2 },
  "meta": { "has_more": false } }
```

`replies` sắp **cũ → mới**; phân trang tiếp bằng `cursor` như bình thường.

#### Thanh bên kiểu Lark — `groups` trong `bootstrap`

Thanh bên là **một danh sách trộn nhóm và thread**, hoạt động gần nhất trước (giống Lark). **Không
có API riêng**: trang đầu nằm sẵn trong `GET /api/client/v1/chat/bootstrap`, cuộn xuống thì lazy load:

```
GET /bootstrap                          → me, pinnedGroups, groups (trang đầu), groupsPageInfo, notifications…
GET /bootstrap?cursor=<nextCursor>      → CHỈ {groups, groupsPageInfo} (không tải lại nhóm ghim / thông báo)
    &limit=20                             mặc định 20, tối đa 100
    &types=group,dm                       lọc dòng: group | dm | thread, ghép bằng dấu phẩy (bỏ trống = tất cả)
    &search=marketing                     tìm theo tên nhóm (không phân biệt hoa thường)
```

> Đổi tên (12/2026): `chats` + `groups` cũ gộp thành **`groups`**; `pinnedChats` → `pinnedGroups`;
> `chatsPageInfo` → `groupsPageInfo`; tham số `chatCursor` → `cursor`, `chatLimit` → `limit`,
> `chatTypes` → `types`, `chatQuery` → `search`. Dòng nhóm giờ mang **đủ** thông tin nhóm (trước nằm ở
> `groups` cũ), loại nhóm `group` / `dm` chuyển sang field **`groupType`** (`type` là loại dòng).

**Lọc loại dòng (`types`)**, ghép được bằng dấu phẩy:

| Giá trị | Lấy |
|---|---|
| `group` | nhóm thường — **không** gồm chat riêng với bot |
| `dm` | chỉ chat riêng với bot (`groupType = "dm"`) |
| `thread` | chỉ dòng thread |
| bỏ trống / `all` | tất cả |

Ví dụ `group,dm` = mọi nhóm, bỏ thread. Dòng DM vẫn có `type: "group"` — phân biệt bằng `groupType`.
Giá trị lạ → `400 INVALID_TYPE`. `group` / `dm` lọc cả **`pinnedGroups`** (chỉ `thread` thì
`pinnedGroups` giữ nguyên).

**Tìm theo tên nhóm (`search`)**: ô tìm kiếm của thanh bên. Lọc **cả `groups` lẫn `pinnedGroups`**
theo tên nhóm chứa chuỗi đã gõ (`ILIKE`, không phân biệt hoa thường, **có phân biệt dấu**; `%`/`_` được
coi là ký tự thường). Dòng `thread` được giữ nếu **nhóm chứa nó** khớp tên. Tối đa 100 ký tự (dài hơn →
`400 SEARCH_TOO_LONG`); bỏ trống = không lọc. Kết hợp được: `?types=group&search=mkt`.

Đang lọc thì **mọi trang `cursor` phải gửi lại đúng `types` / `search`** (cursor không nhớ bộ lọc).
`groupsPageInfo.hasMore = false` → hết, ngừng lazy load. **Vẽ thanh bên bằng `pinnedGroups` + `groups`.**

> `members` / `cms.teams` / `canMentionAll` chỉ có ở dòng `group` **đã tải** (`pinnedGroups` + các trang
> đã cuộn qua). Dòng `thread` chỉ có `group` gọn — mở thread của nhóm chưa tải mà cần danh sách thành
> viên (popup `@`) thì lấy dòng nhóm bằng `bootstrap?types=group,dm&search=<tên nhóm>`.

**Ghim nhóm** (mỗi người tự ghim, người khác không bị ảnh hưởng):

```
POST /api/client/v1/chat/groups/:id/pin        {}                 → ghim (mặc định)
POST /api/client/v1/chat/groups/:id/pin        {"pinned": false}  → bỏ ghim
→ { "groupId": "4075d650-…", "chatId": "wg_…", "pinned": true, "pinnedAt": "2026-11-26T15:15:52Z" }
```

- `pinnedGroups`: các nhóm đã ghim, **ghim gần nhất trên cùng**, trả đủ (không phân trang), chỉ có ở
  `bootstrap` trang đầu. Cùng hình dạng dòng `group` của `groups`, kèm `pinned: true`, `pinnedAt`.
- Nhóm đã ghim **không lặp lại** trong `groups` (kể cả các trang `cursor`). Thread của nhóm đã
  ghim vẫn nằm trong `groups` như thường.
- Ghim lại một nhóm đã ghim = đưa nó lên trên cùng. Không giới hạn số nhóm ghim.
- Ghim / bỏ ghim → các tab / thiết bị khác của **chính người đó** nhận `reload`
  `{reason: "group.pinned", conversationId, chatId, pinned, pinnedAt}` → gọi lại `bootstrap`.
- Nhóm mình không thuộc → `403 NOT_CONVERSATION_MEMBER` / `404 CONVERSATION_NOT_FOUND`.
  CMS đồng bộ lại nhóm (`groups/refresh`, poll, `PUT`) **không** làm mất ghim.

```json
{ "pinnedGroups": [ …cùng dạng dòng "group" bên dưới, pinned: true… ],
  "groups": [
    { "type": "thread",
      "id": "3a0ea6e2-…",                              // = threadRootId
      "title": "WEB-20261123-0001 · Banner Tết",        // card: "code · title"; tin thường: dòng đầu
      "preview": "Designer Bot: 📁 **Google Drive** …",  // "Người gửi: nội dung" của tin mới nhất
      "lastActivityAt": "2026-11-23T08:53:55Z",
      "group": { "id": "4075d650-…", "chatId": "wg_91aeddfc3a825552", "name": "TEAM TEST 222",
                 "avatarUrl": "", "type": "group" },    // gọn; type = group | dm
      "root": { …tin gốc, card đã lọc visibleTo… },
      "lastMessage": { …tin mới nhất trong thread… },
      "threadCount": 2,          // mọi tin trong thread
      "replyCount": 0,           // chỉ tin người dùng → 0 = "Chưa có phản hồi"
      "unreadCount": 1, "mentionCount": 0 },  // RIÊNG thread này (mốc đọc của thread)
    { "type": "group",                                  // PHẲNG: đủ thông tin nhóm ở cấp dòng
      "id": "4075d650-…",
      "chatId": "wg_91aeddfc3a825552",
      "name": "TEAM TEST 222", "title": "TEAM TEST 222",
      "groupType": "group",                             // group | dm (chat riêng với bot)
      "avatarUrl": "", "source": "cms",
      "preview": "Designer Bot: WEB-20261123-0001 · Banner Tết",
      "lastActivityAt": "2026-11-23T08:53:55Z",
      "lastMessage": { …tin GỐC mới nhất của nhóm… },
      "unreadCount": 4, "mentionCount": 0,              // chỉ tin gốc
      "threadUnreadCount": 1, "threadMentionCount": 0,  // tổng mọi thread của nhóm
      "canMentionAll": false,
      "pinned": false, "pinnedAt": null,
      "cms": { "teams": [ … ] },
      "members": [ { "userId": "…", "actorId": "u_6", "name": "…", "username": "…", "avatarUrl": "",
                     "role": "member", "sources": ["team"], "teamCodes": ["DES"],
                     "presence": "online", "title": "Designer" } ] }
  ],
  "groupsPageInfo": { "hasMore": true, "nextCursor": "…" } }
```

| `type` | Là gì | `lastActivityAt` | Bấm vào |
|---|---|---|---|
| `group` | một nhóm mình là thành viên | tin **gốc** mới nhất (tin trong thread **không** đẩy nhóm lên) | `GET /groups/{id}/messages` |
| `thread` | tin gốc có ≥ 1 tin trả lời, hoặc là card (card đơn luôn mở thread) | tin mới nhất trong thread | `GET /groups/{group.id}/messages?threadRootId={id}` |

**Realtime cho thanh bên** (không có event riêng — dùng event `message` sẵn có):

| Event `message` | Thanh bên |
|---|---|
| có `threadRootId` | dòng `thread` có `id = threadRootId` lên đầu, cập nhật `preview`/`lastMessage`, `threadCount` +1 (`replyCount` +1 nếu `senderType = "user"`), `unreadCount` +1 nếu không phải tin của mình (**không** cộng vào `unreadCount` dòng `group`; `threadUnreadCount` của dòng `group` +1). Chưa có trong danh sách → gọi lại `bootstrap` |
| không có `threadRootId`, có `card` | dòng `group` lên đầu **và** thêm dòng `thread` mới (card mở thread) |
| không có `threadRootId` | dòng `group` có `id = conversationId` lên đầu, cập nhật `preview`, `unreadCount` +1 nếu không phải tin của mình |

**Unread nhóm và thread đếm riêng.** `unreadCount` của dòng `group` chỉ tính
tin **gốc**; tin trong thread tính vào `unreadCount` của dòng `thread` tương ứng. Dòng `group` có thêm
`threadUnreadCount` / `threadMentionCount` = tổng của mọi thread trong nhóm. Mở thread →
`POST /groups/{group.id}/read` với `messageId` = **tin mới nhất trong thread** → chỉ thread đó về 0
(nhóm giữ nguyên); mở nhóm thì ngược lại. Response `{unreadCount, mentionCount, threadRootId}` —
`threadRootId` khác null nghĩa là số của thread.

#### Panel chi tiết một đơn theo mã — `GET /api/client/v1/chat/cards/:code`

Khi chỉ có **mã đơn** (`header.code`, vd `WEB-20261123-0001` — từ thông báo, link, ô tìm kiếm)
mà không có `messageId`. Một request trả đủ để vẽ panel: card + khối Drive + thread đã tách sẵn.

```json
{ "statusCode": 200, "code": "SUCCESS", "element": {
    "card":  { "id": "3a0e…", "type": "bot_command", "card": { … }, "cardVersion": 2, "actions": ["accept_task"] },
    "root":  { …cùng tin với card; khác khi :code là card con -P1/-E1 nằm trong thread… },
    "links": [ { "type": "links", "title": "Google Drive", "items": [ { "label": "Folder đơn", "url": "https://drive…" }, … ] } ],
    "activity":   [ { "senderType": "bot", "text": "📁 **Google Drive** (bấm link để mở)\n• …", "threadRootId": "3a0e…" } ],
    "discussion": [],
    "threadCount": 1,
    "pageInfo": { "hasMore": false, "nextCursor": "" } } }
```

| Field | Ý nghĩa |
|---|---|
| `card` | tin chứa card đơn mới nhất có mã này (bỏ qua card ảnh AI cùng mã) — **đã lọc `visibleTo`**, `actions` = nút người xem được bấm |
| `links` | các phần tử `{"type":"links"}` của card (vd "Google Drive"). `[]` = CMS chưa gửi (đang tạo folder / đơn không có Drive) |
| `activity` | dòng diễn biến bot / hệ thống trong thread, cũ → mới (vd "Đã giao…", tin Drive, "SKY · Nhận task") |
| `discussion` | tin **người dùng** trao đổi trong thread, cũ → mới. Rỗng → hiện "Chưa có trao đổi" |
| `threadCount` | tổng số tin trong thread (cả hai loại) |

Phân trang thread bằng `?cursor=&limit=` (tối đa 100) — mỗi trang tách lại `activity` / `discussion`.
Lỗi: mã không tồn tại → `404 CARD_NOT_FOUND`; không thuộc nhóm chứa card → `403 NOT_CONVERSATION_MEMBER`.

#### Gọi thử nhanh bộ (B)

```bash
TOKEN=<token>                     # make seed in ra
GROUP=<chatId hoặc UUID nhóm>

# Lịch sử tin nhắn
curl -s "http://localhost:8080/api/client/v1/chat/groups/$GROUP/messages?limit=20" \
  -H "Authorization: Bearer $TOKEN" | jq

# Gửi tin (kèm trả lời)
curl -s -X POST "http://localhost:8080/api/client/v1/chat/groups/$GROUP/messages" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"text":"Gọi API FE thử","replyToId":"<message id>","clientMsgId":"'$(uuidgen)'"}' | jq
```

Response bộ (B) luôn bọc envelope:

```json
{ "statusCode": 200, "code": "SUCCESS", "message": "Success",
  "element": { "duplicated": false,
               "message": { "id": "a0db773b-…", "conversationId": "0a142c1f-…",
                            "text": "Gọi API FE thử", "replyToId": "302804f0-…",
                            "senderType": "user", "createdAt": "2026-11-18T15:01:56Z",
                            "sender": { "name": "An (Order)", "role": "order" } } } }
```

#### Gửi tin nhắn

Khuyên dùng WebSocket khi socket đang mở (mục 7), REST làm fallback:

**(A)** `POST /api/v1/conversations/:id/messages`

```json
{ "content": "Mình nhận nhé",
  "reply_to_id": "<id tin trích dẫn>",   // tuỳ chọn
  "thread_id":   "<id tin mở thread>",   // tuỳ chọn
  "type": "image",                        // mặc định text
  "attachments": [{ "kind":"image","url":"https://…","name":"v1.png",
                    "mime_type":"image/png","size_bytes":102400,"width":800,"height":600 }],
  "client_msg_id": "<UUID do FE sinh>" }
```

**(B)** `POST /api/client/v1/chat/groups/:id/messages` — cùng ý nghĩa, camelCase:
`{ "text", "replyToId", "threadRootId", "attachments", "clientMsgId", "mentions", "mentionAll" }`.
(A) dùng `mentions` / `mention_all`. Chi tiết nhắc tên: mục [Nhắc tên (@)](#nhắc-tên-) ngay dưới.

> **`client_msg_id` phải duy nhất cho mỗi tin.** Gửi lại đúng giá trị cũ bị coi là retry: server trả
> tin cũ với `duplicated: true` và **không phát cho ai cả**. Sinh `crypto.randomUUID()` mỗi lần bấm
> gửi, chỉ giữ nguyên khi **gửi lại chính tin đó** sau khi mất mạng.

#### Gửi ảnh, video, tệp

Ba bước — chi tiết, lỗi, cách hiển thị: mục [Upload tệp](#upload-tệp).

1. `POST /groups/{id}/uploads/presign {fileName, contentType, size}` → `uploadUrl`, `headers`, `attachment`
2. `PUT uploadUrl` với body = file và **đúng** `headers`
3. Gửi tin, `attachments: [attachment]` — vào nhóm, hoặc vào thread nếu có `threadRootId`

```js
// REST (B)
await api.post(`/groups/${gid}/messages`, {
  text: "Bản nháp banner",                 // tuỳ chọn
  threadRootId: rootId,                    // bỏ đi = gửi vào nhóm
  attachments: [attachment],               // object nguyên vẹn của presign (thêm width/height nếu có)
  clientMsgId: crypto.randomUUID(),
});

// WebSocket (khuyên dùng khi socket mở) — cùng trường
ws.send(JSON.stringify({ id: cid, type: "message.send", payload: {
  groupId: gid, threadRootId: rootId, text: "Bản nháp banner",
  attachments: [attachment], clientMsgId: cid } }));
```

Tối đa 10 tệp / tin; URL phải là tệp đã upload qua Chat — tự dán link ngoài sẽ bị
`400 ATTACHMENT_HOST_NOT_ALLOWED` (trừ domain trong `ATTACHMENT_ALLOWED_HOSTS`).

#### Nhắc tên (@)

Định danh bằng **`actorId`** (`u_<cmsUserId>`), hiển thị bằng họ tên — không bao giờ nhắc theo
chuỗi họ tên/username. User chưa có `actorId` (token dev, nhóm nội bộ) thì dùng `id` (UUID).

```json
POST /api/client/v1/chat/groups/:id/messages
{ "text": "Nhờ @Trần Designer xem giúp", "threadRootId": "<uuid>",
  "mentions": ["u_55"], "mentionAll": false, "clientMsgId": "<uuid>" }
```

Qua WebSocket (khuyên dùng khi socket đang mở) — cùng field, cùng luật:

```json
// ws://…/api/client/v1/chat/ws?token=…   (camelCase)
{"id":"c1","type":"message.send","payload":{
  "groupId":"wg_…","text":"Nhờ @Trần Designer xem giúp","threadRootId":"<uuid>",
  "mentions":["u_55"],"mentionAll":false,"clientMsgId":"<uuid>"}}
// ws://…/ws?token=…   (snake_case): "mentions":[…], "mention_all":false
```

Không được `@all` → frame `error` `{code:"mention_all_forbidden"}` kèm `ref` = `id` request. Thành
công → `ack` cho người gửi, và mọi người trong nhóm (cả người gửi) nhận frame `message` có
`mentions`, `mentionAll`, `mentionedMe` tính theo từng người nhận.

| Trường | Server làm gì |
|---|---|
| `mentions` | `actorId[]`. Chỉ giữ thành viên nhóm, bỏ chính người gửi, bỏ trùng, tối đa 100. Người ngoài nhóm bị bỏ qua, **không** báo lỗi |
| `mentionAll` | `@all` → `mentions` = mọi thành viên (trừ người gửi). Chỉ admin / trợ lý của nhóm; người khác → `403 MENTION_ALL_FORBIDDEN` "Chỉ admin / trợ lý được nhắc @all" (tin **không** được tạo) |

Ai được `@all` (server kiểm, FE chỉ dùng để ẩn/hiện dòng `@all`): `role = "admin"`, hoặc admin bot
sở hữu nhóm (`botAdminOf` chứa `cms.botId`), hoặc trợ lý nhóm (`assistantOf` chứa `chatId`).
`bootstrap` trả sẵn `groups[].canMentionAll`.

**Tin trả về / realtime `message`** có thêm (chỉ khi tin có nhắc):

```json
{ "mentions": ["u_55"], "mentionAll": false, "mentionedMe": true,
  "mentionUsers": [ { "actorId": "u_55", "name": "Trần Designer", "username": "des3",
                      "role": "designer", "avatarUrl": "" } ] }
```

`mentionUsers` = hồ sơ của từng người trong `mentions`, **cùng thứ tự** — dùng thẳng để vẽ chip
`@Họ tên` (tooltip `@username`), không phải tự tra `actorId`. Server đọc mới mỗi lần trả tin nên tên
luôn là bản mới nhất. `role`: `admin` | `assistant` | `designer` | `order`. Người không còn trong Chat
thì vẫn có `actorId`, các field khác rỗng. Có cả ở card CMS gửi kèm `mentions` (người làm, TL, Trợ lý).

`mentionedMe` tính theo người đang xem → tô viền nổi bật. Card của CMS cũng có `mentions` (người
làm, TL, Trợ lý — xem phần tử `{"type":"mentions"}` đầu card); Chat không gửi thêm thông báo cho
card vì CMS đã gửi.

**Danh sách nhóm**: dòng `group` trong `groups` / `pinnedGroups` có `mentionCount` = số tin **gốc chưa đọc**
nhắc tới mình (nhắc trong thread → `mentionCount` của dòng `thread` / `threadMentionCount` của dòng `group`) → hiện dấu "@" cạnh `unreadCount`. Về 0 khi gọi `POST …/groups/:id/read` tới tin mới
nhất. Popup gợi ý lấy từ `groups[].members` (`actorId`, `name`, `username`, `avatarUrl`).

**Thông báo**: mỗi người được nhắc nhận 1 frame `notification`
`"<Người gửi> nhắc đến bạn trong <tên nhóm>: <80 ký tự đầu>"`, `payload.kind = "mention"`, kèm
`messageId` + `threadRootId` (nếu tin trong thread) để mở đúng chỗ.

**Đổi họ tên trên CMS**: Chat kéo hồ sơ mỗi `CMS_USER_SYNC_INTERVAL` (mặc định 30s) và gửi frame
`user` `{userId, actorId, name, username, avatarUrl, role, status}` cho người chung nhóm → FE cập
nhật tên ở chip @ (cả chip trên card cũ, vì chip lấy tên theo `actor`).

#### Các API khác

| Việc | (A) | (B) |
|---|---|---|
| Đánh dấu đã đọc | `POST /api/v1/conversations/:id/read` `{"message_id":"…"}` | `POST …/groups/:id/read` `{"messageId":"…"}` |
| Ai đã xem một tin | `GET /api/v1/messages/:message_id/readers` | — |
| Tìm tin nhắn | `GET /api/v1/messages/search?q=&conversation_id=&sender_id=&from_date=&to_date=` | — |
| Xoá tin (mềm) | `DELETE /api/v1/messages/:message_id` | — |
| Ghim / bỏ ghim | `POST /api/v1/messages/:message_id/pin` (`{"pinned":false}` để bỏ) | — |
| Danh sách ghim | `GET /api/v1/conversations/:id/pinned` | — |
| Thông tin tệp đính kèm | `GET /api/v1/messages/:message_id/attachments/:attachment_id` (`?redirect=true` → 302) | — |
| Thông báo | — | `GET …/chat/notifications?unread=true&cursor=&limit=`, `POST …/chat/notifications/read` — mỗi thông báo cùng hình dạng với frame `notification` (camelCase) |
| Realtime | `ws://…/ws?token=` | `ws://…/api/client/v1/chat/ws?token=` — **cùng access token, field trùng tên với REST** |

---

### 6. Card (yêu cầu / task) — phần quan trọng

Card do backend dựng; **FE chỉ render, không tự suy luận quyền**.

**Chế độ CMS** — tin nhắn có `card` (schema `abc.card/v1`) + `cardVersion` + `actions`:

```json
{ "id": "c38d6afb-…", "senderType": "bot", "cardVersion": 2,
  "card": { "schema": "abc.card/v1",
            "header": { "code": "WEB-20261118-0006", "title": "Banner Tết 2027",
                        "status": { "text": "Đang làm", "tone": "info" } },
            "elements": [ { "type":"button","text":"Nộp bài","action":"submit_work" } ] },
  "actions": ["submit_work"] }
```

- Server **đã lọc** phần tử theo `visibleTo` của chính người đang xem → cứ render hết những gì nhận được.
- `actions` là danh sách action người đó được bấm. Bấm nút:
  `POST /api/client/v1/chat/messages/:id/actions` `{ "action": "submit_work", "values": {…} }`
  → trả `{ ok, toast: {type,text}, closeForm, card, cardVersion }`.
  Hiện `toast`; nếu có `card` mới thì thay card tại chỗ (so `cardVersion` lớn hơn mới thay).
- CMS trả `ok: true` và `toast.type` khác `"error"` → server ghi thêm 1 tin `type: "system"` vào **thread của card**
  (`text` = `"<tên> · <chữ trên nút>"`, `metadata.kind = "card_action"`, kèm `action`, `values`,
  `card_message_id`). Tin này tới qua realtime như tin thường — FE không phải tự thêm.
- Người không được phép → `403 action_not_allowed` (server chặn, không phụ thuộc UI).

**Tạo yêu cầu**: `POST /api/client/v1/chat/forms/create_task/submit`

```json
{ "values": { "kind": "task", "teamId": "27", "normItemId": "74",
              "title": "Banner Tết 2027", "brief": "Tông đỏ vàng, có logo",
              "quantity": "2", "size": "1200x628", "urgencyCode": "normal", "useAI": false,
              "assigneeOpenId": "", "attachmentIds": [812, 813] },
  "context": { "groupId": "<chatId hoặc id nhóm>", "threadRootId": "<tuỳ chọn>" } }
```

| Trường | Bắt buộc | Ghi chú |
|---|---|---|
| `context.groupId` | ✔ | `wg_…` hoặc UUID nhóm; người gửi phải là thành viên (không thì `403`) |
| `context.threadRootId` | | UUID tin gốc — gửi từ trong thread (chuyển nguyên sang CMS) |
| `values.kind` | | `"task"` — nên gửi như spec CMS (6.2) |
| `values.teamId` | ✔ (CMS) | tổ thực hiện, từ `groups[].cms.teams[].id` |
| `values.normItemId` | | hạng mục định mức (id của CMS) |
| `values.title` | ✔ (CMS) | tên yêu cầu |
| `values.brief` | | mô tả |
| `values.quantity` | | số lượng — chuỗi hay số đều được, Chat giữ nguyên kiểu |
| `values.size` | | kích thước, vd `"1200x628"` |
| `values.urgencyCode` | | mức độ gấp, vd `"normal"` (mã do CMS định nghĩa) |
| `values.useAI` | | bật/tắt AI cho yêu cầu (`true`/`false`) — nằm **trong** `values`, không có object `ai` riêng |
| `values.assigneeOpenId` | | ô **Người nhận** (sau Tổ / Hạng mục) — `members[].openId` từ CMS `GET /suggest-assignee`. **Mặc định không chọn** (dòng "Bot tự giao (dự kiến: …)") → gửi `""` hoặc bỏ field = bot tự giao. Chỉ gửi openId khi người order **chủ động chọn** một người → CMS giao thẳng người đó (kể cả đang bận); người không thuộc tổ / nghỉ phép → CMS trả `toast.type: "error"` |
| `values.attachmentIds` | | mảng id (số) tệp đính kèm ở **Nội dung yêu cầu**, theo thứ tự người dùng chọn — xem [Tệp đính kèm](#tệp-đính-kèm-của-form--nút-trên-card-qua-cms). Không có tệp → `[]` / bỏ field |

**Ô Người nhận** (từ 07/12/2026, theo CMS `CHAT_SERVICE_UI_API.md` A12 + `WEB_CHAT_UI_API.md` 2.2):

- Thứ tự form: Tổ → Hạng mục → **Người nhận** → Tiêu đề → Nội dung → Số lượng · Kích thước · Độ gấp → ☐ Sử dụng AI.
- Danh sách: gọi API **CMS** `GET /suggest-assignee?groupId=&teamId=&normItemId=&quantity=&urgencyCode=`
  — gọi lại mỗi khi đổi Tổ / Hạng mục / Số lượng / Độ gấp (để người "dự kiến" khớp lúc tạo đơn).
- Dòng đầu, **chọn sẵn**: `"Bot tự giao (dự kiến: <suggested.name>)"`, giá trị rỗng. `suggested = null`
  → `"Bot tự giao — không ai rảnh / ngoài giờ, xếp hàng"`.
- Bên dưới: toàn bộ `members` (gồm cả người dự kiến) kèm `status` (`suggested` · `available` · `busy` ·
  `near_end` · `off_shift` · `on_leave`); `on_leave` **không** chọn được.
- Chat **không** gọi `/suggest-assignee` hộ và không kiểm `assigneeOpenId` — chỉ chuyển nguyên sang CMS.

Cột "Bắt buộc (CMS)" là CMS kiểm — Chat **không** kiểm `values`, chuyển nguyên từng field (kể
cả field FE thêm sau này) sang `form.submit.values`. Thiếu/sai thì CMS trả `toast.type: "error"`
+ `closeForm: false`.

CMS trả `ok: true` → **Chat không ghi tin nào vào nhóm**: toast lấy từ response của submit, card
đơn tới **sau** bằng frame `message`, khi CMS gọi `POST /bot/v1/messages`. (trước 03/12/2026 còn ghi dòng `"<tên> · Đã gửi yêu cầu WEB-…"` — tin cũ có `type: "system"`, `metadata.kind: "form_submitted"` vẫn nằm trong lịch sử; FE nên ẩn).

`teamId` **phải là tổ thuộc nhóm đang mở** — lấy từ `bootstrap` → `groups[].cms.teams[].id`,
đừng hardcode. Gửi tổ không thuộc nhóm thì CMS từ chối:

```json
{ "statusCode": 200, "element": {
    "ok": true,
    "toast": { "type": "error", "text": "Chọn tổ thực hiện thuộc nhóm này" },
    "closeForm": false } }
```

⚠️ `statusCode: 200` và `ok: true` **không** có nghĩa là tạo được đơn — chúng chỉ nói "Chat
chuyển sang CMS được" và "CMS xử lý được request". Kết quả nghiệp vụ nằm ở `toast.type` và
`closeForm`:

```js
if (el.toast) toast(el.toast.text, el.toast.type);
if (el.closeForm) closeForm();        // closeForm:false = chưa xong, giữ form để sửa
```

Chat **không đọc `values`** nên không chặn lỗi này sớm hơn được — muốn tránh thì FE chỉ cho chọn
trong `groups[].cms.teams`.

Card đơn **không** đến từ response này. Nó xuất hiện khi CMS gọi ngược vào Chat
(`POST /bot/v1/messages`) — xem luồng E bên dưới.

**Chế độ fake** — chưa có CMS nên card là **tin hệ thống có `metadata`**:

```json
{ "sender_type": "system", "type": "system",
  "content": "[T-000028] Bo hinh su kien\nTo: To Design · So luong: 2 · …",
  "metadata": { "kind": "task_card", "task_code": "T-000028", "task_status": "waiting_accept",
                "quantity": 2, "quota": "A4",
                "assignments": [ { "display_name": "Designer 1", "status": "pending",
                                   "role": "primary", "assignment_id": "bc7e8b7a-…" } ] } }
```

**Khối Google Drive** (`{"type":"links","title":…,"items":[{label,url}]}`): mở link ở tab mới.
Card mới tạo **chưa có** khối này — vài giây sau CMS `PATCH` card lên `cardVersion` mới có `links`
và gửi thêm một tin markdown vào thread. Cả hai tới qua realtime `message`; FE chỉ cần upsert theo
`id` (version lớn hơn mới thay) là card tự hiện khối Drive. Chi tiết: [FLOW.md › G1](FLOW.md#g1-link-google-drive-của-đơn).

**Hạn nhận task — `card.acceptDeadline`** (từ 15/12/2026, theo CMS `CHAT_SERVICE_UI_API.md` mục 2):
card đơn **Chưa nhận** đã có người được giao có thêm khoá gốc

```json
"acceptDeadline": { "armed": true, "armedAt": "2026-11-18T04:40:00.000Z",
                    "expiresAt": "2026-11-18T04:55:00.000Z", "timeoutMinutes": 15 }
```

và ô `fields` **"Hạn nhận"** = `{ "datetime": "<ISO>", "countdown": true }` (giờ + đếm ngược
"còn 12:30" / "quá 2′"), hoặc là chuỗi `"Chờ xong task đang làm · 15' khi trống task"` khi
`armed: false` (người được giao đang bận, đồng hồ chưa chạy, `armedAt` / `expiresAt` = `null`).
Trạng thái khác: `acceptDeadline = null` hoặc không có khoá.

- UI hiện "Còn mm:ss để nhận" theo `expiresAt`. Hết giờ **không** tự đổi trạng thái — CMS tự
  chuyển người khác / trả về Xếp hàng rồi `PATCH` card mới (`cardVersion` lớn hơn) tới qua realtime.
- Lúc đồng hồ bắt đầu (`armed: false → true`) CMS cũng gửi lại card, nên FE không cần hỏi lại.
- Chat **không đọc** khối này, chỉ chuyển nguyên (mọi người xem đều thấy, không lọc theo `visibleTo`).

#### Tệp đính kèm của form / nút trên card (qua CMS)

Từ 24/12/2026, theo CMS `WEB_CHAT_UI_API.md` 2.0b. Dùng cho `create_task` và mọi trường form
`type: "attachments"` trên card. **Khác** với [upload tệp của tin nhắn](#upload-tệp): file đi qua API
**CMS**, Chat chỉ chuyển nguyên mảng id, không kiểm và không lưu tệp.

1. CMS `POST /attachments/presign` `{groupId, fileName, size}` → `{id, uploadUrl, method, contentType, expiresIn}`
2. `PUT uploadUrl`, header `Content-Type` **đúng bằng** `contentType`, không kèm `Authorization`
3. CMS `POST /attachments/confirm` `{id}` → `{id, name, url, mime, kind, size, width, height, aiReadable}`
4. Gửi mảng id trong `values`

- Upload ngay khi chọn; chặn nút Gửi khi còn tệp đang tải / lỗi. Bỏ tệp khỏi form = bỏ `id`.
- Form tạo đơn: chỉ hiện khi CMS `GET /forms/create_task` trả `attachments.enabled = true`, giới hạn theo
  `maxFiles` / `maxSize` / `extensions` ở đó. Mỗi `id` chỉ người upload dùng được, cho **1 đơn**.
- Đơn tạo xong: card có thêm khối `links` "Tệp đính kèm (n)" → cũng nằm trong `links` của `GET /chat/cards/:code`.
- Tick **Sử dụng AI**: AI đọc tối đa 3 ảnh đầu có `aiReadable = true` làm ảnh tham chiếu.

#### Card ảnh AI + nút "Yêu cầu sửa ảnh" (`edit_ai_image`)

Card trạng thái AI là tin bot **trong thread** của card đơn: `header.kind = "AI"`, `header.code` **trùng mã đơn**,
có phần tử `progress` / `image` / `links`. Vẽ gọn: không có "Xem yêu cầu" / "Chi tiết đơn hàng".
`GET /chat/cards/:code` luôn trả card **đơn** ở `card`; card AI nằm trong `activity`.

Từ 24/12/2026, card AI mới nhất **đã xong** có nút `edit_ai_image` (người order, người nhận, admin, trợ lý):

```json
{ "action": "edit_ai_image", "label": "Yêu cầu sửa ảnh", "placement": "secondary",
  "form": { "title": "Yêu cầu sửa ảnh · Bản 1", "submitLabel": "Gửi AI sửa", "fields": [
    { "name": "instruction", "type": "textarea", "required": true, "maxLength": 1000 },
    { "name": "attachmentIds", "type": "attachments", "required": false, "maxFiles": 3,
      "mimes": ["image/jpeg", "image/png", "image/webp"] } ] } }
```

Gửi như mọi nút card, `messageId` = id **card AI trong thread** (không phải card đơn):

```bash
curl -s -X POST "http://localhost:8080/api/client/v1/chat/messages/$AI_CARD/actions" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"action":"edit_ai_image","values":{"instruction":"Đổi nền sang xanh đậm","attachmentIds":[812]}}'
```

- Response chỉ có `toast` + `closeForm`, **không** có `card`. Card "Bản 2", "Bản 3"… tới sau qua realtime là
  **tin mới** trong thread; card cũ được cập nhật để gỡ nút, giữ ảnh cũ để so sánh.
- Trường `attachments`: không chọn → `[]`. Chưa vẽ trường này thì vẫn gửi được `instruction`.
- Tối đa 5 lần / đơn, hết lượt nút biến mất. Bị từ chối → `toast.type: "error"`, `closeForm: false`: giữ form mở.

**Tin trong thread là markdown** (`**đậm**`, `[chữ](url)`) và xuống dòng bằng `\n` đơn. Markdown
chuẩn coi `\n` đơn là dấu cách → cả tin dính thành một dòng. Bật chế độ xuống dòng cứng
(vd `remark-breaks`, `marked` với `breaks: true`).

FE kiểm tra `metadata.kind`: `task_card` → vẽ card, `task_event` → vẽ dòng trạng thái trong thread.
Khi chuyển sang CMS, chỗ này đổi thành `card` + `actions` — **nên tách component render card riêng**
để chỉ phải sửa một chỗ.

---

### 7. WebSocket

```js
const ws = new WebSocket(`ws://localhost:8080/api/client/v1/chat/ws?token=${token}`);
```

Nhận `ready` là kết nối thành công — **frame này nói rõ tab đang đăng nhập bằng ai**:

```json
{"type":"ready","payload":{"user_id":"…","display_name":"Binh (Design)","role":"designer","conn_id":"…"}}
```

**Gửi lên** (JSON, mỗi frame `{id, type, payload}`):

| `type` | `payload` |
|---|---|
| `message.send` | `{conversation_id, content, reply_to_id?, thread_id?, attachments?, client_msg_id}` (nhận cả camelCase: `groupId`, `text`, `threadRootId`, `clientMsgId`). `attachments` = object `attachment` của [uploads/presign](#upload-tệp), gửi vào nhóm hoặc thread (`thread_id`) |
| `message.read` | `{conversation_id, message_id}` |
| `message.delete` | `{message_id}` |
| `typing` | `{conversation_id, typing: true}` |
| `template.send` | `{conversation_id, bot_slug, template_code, payload, client_msg_id}` |
| `ping` | — (kiểm tra tab còn sống → nhận `pong`) |

**Nhận về**:

| `type` | Ý nghĩa |
|---|---|
| `ready` | kết nối xong |
| `ack` | request của chính mình xong — `{client_msg_id, message, duplicated}`. Trên `/api/client/v1/chat/ws`, `message` cùng hình dạng frame `message` (camelCase) |
| `error` | `{code, message}` kèm `ref` = `id` của frame đã gửi |
| `message` | tin mới **hoặc** tin được cập nhật (card đổi) → **upsert theo `id`** |
| `message.deleted` | `{conversation_id, message_id}` |
| `read` | ai đó đã đọc tới tin nào |
| `typing` | người khác đang nhập (không gửi lại cho chính mình) |
| `presence` | `{user_id, actor_id, presence: "online"\|"offline"\|"off_duty", reason, online}` — `off_duty` là nghỉ theo lịch (hiện chữ OFF cạnh tên), kèm `reason` |
| `notification` | thông báo riêng cho mình: `{id, text, read, createdAt, messageId, conversationId, groupId, threadRootId}` — có `threadRootId` thì mở thread đó rồi cuộn tới `messageId` (card của một phần khi chia task) |
| `reload` | cần gọi lại `bootstrap`/danh sách nhóm. `reason`: `group.members_changed` (được thêm/gỡ khỏi nhóm), `group.updated` (tên / avatar / loại nhóm đổi), `group.pinned` (mình ghim / bỏ ghim ở tab khác) |

Luồng gửi lạc quan chuẩn:

```js
function send(conversationId, text, { replyToId, threadRootId } = {}) {
  const clientMsgId = crypto.randomUUID();
  addBubble({ clientMsgId, text, status: 'sending' });          // hiện ngay
  ws.send(JSON.stringify({ id: clientMsgId, type: 'message.send',
    payload: { conversation_id: conversationId, content: text,
               reply_to_id: replyToId, thread_id: threadRootId, client_msg_id: clientMsgId } }));
}

ws.onmessage = (e) => {
  const f = JSON.parse(e.data);
  if (f.type === 'ack')     markSent(f.payload.client_msg_id, f.payload.message);
  if (f.type === 'error')   showError(f.payload.code, f.payload.message);
  if (f.type === 'message') upsertMessage(f.payload);           // dedupe theo id + client_msg_id
  if (f.type === 'read')    updateSeen(f.payload);
  if (f.type === 'reload')  reloadGroups();
};

ws.onclose = () => setTimeout(connect, 1000);                   // reconnect + resync
```

**Sau mỗi lần reconnect phải resync**: WebSocket không phát lại tin cũ. Gọi
`GET …/messages?limit=50` cho nhóm đang mở (và `bootstrap` nếu cần) để bù phần bỏ lỡ.

Kết nối im lặng quá `WS_READ_TIMEOUT` (mặc định 90s) mà client không trả pong sẽ bị đóng với close
code `1000` — trình duyệt tự trả pong nên bình thường không gặp; cứ reconnect trong `onclose`.

---

### 8. Checklist khi làm UI

- [ ] Sinh `client_msg_id` mới cho **mỗi** tin; chỉ dùng lại khi retry đúng tin đó.
- [ ] Dedupe tin đến theo `id`, ghép bong bóng lạc quan theo `client_msg_id`.
- [ ] Phân trang bằng `cursor`, không tự tính offset.
- [ ] Reconnect WebSocket + gọi lại API lịch sử để resync.
- [ ] Phân biệt `reply_to_id` (quote) và `thread_id` (thread); panel thread dùng `?mode=thread`.
- [ ] Badge "N phản hồi" lấy `thread_count`, không đếm ở client.
- [ ] Nút trên card chỉ render từ `card` + `actions` server trả; không tự quyết theo `role`.
- [ ] Bắt lỗi theo `code`; `401` → làm mới token rồi mở lại WebSocket.
- [ ] Tách component render card để chuyển fake → CMS chỉ sửa một chỗ.
- [ ] Nhóm `source: "cms"` thì ẩn các nút sửa thành viên.

### 9. Thử nhanh

```bash
make dev-up                                   # service + DB (localhost:8080)
TOKEN=$(make -s token SUB=an NAME="An" ROLE=order)
curl -s localhost:8080/api/v1/me -H "Authorization: Bearer $TOKEN"
make ws SUB=an NAME=An CONV=<conversation_id> # client WebSocket dòng lệnh
```

Import `internal/postman/chat-service.postman_collection.json` + environment để bấm thử toàn bộ API
(xem [Postman](backend.md#postman)).

---

## Giao thức WebSocket

> Frame **`presence.list`** để hỏi *ai đang online* (ảnh chụp hiện tại) — chi tiết ở [FLOW.md](FLOW.md#41-frame-fe-gửi-lên-websocket--7-loại).

Có **hai đường vào**, cùng một hub, cùng một event — chỉ khác hình dạng JSON:

| | `/ws` | `/api/client/v1/chat/ws` |
|---|---|---|
| Dùng cho | công cụ nội bộ (`make ws`, Postman, service khác) | **FE theo hợp đồng CMS** |
| Token | JWT nào service xác thực được | **chính access token của CMS** (giống REST `/api/client/v1/chat/*`) |
| Envelope | `event_id`, `conversation_id` | `eventId`, `conversationId` |
| Nội dung tin | `content` | `text` |
| Thread | `thread_id` | `threadRootId` |
| `sender` | cả `external_id`, `status`, `synced_at`, `is_designer`… | chỉ trường UI cần |
| Frame `ready` | `conn_id`, `display_name`, `external_id` | `connId`, `name`, `actorId` |

```
GET ws://HOST/ws?token=<JWT>                       # bản gốc, snake_case
GET ws://HOST/api/client/v1/chat/ws?token=<JWT>    # hợp đồng CMS, camelCase
```

FE **không có token riêng cho WebSocket**: dùng lại đúng access token đang gọi REST.
Nhờ đường thứ hai, field đọc được từ WebSocket trùng tên với field REST trả về — FE
không phải viết hàm đổi tên khoá.

Hình dạng này do `internal/transport/httpserver/clientview` dựng, và **REST cũng gọi
đúng package đó**, nên hai đường không thể lệch nhau.

Server nhận token theo thứ tự **`?token=` → `Sec-WebSocket-Protocol` → header `Authorization`**
(REST thì ngược lại: header trước). Lý do ưu tiên query ở WebSocket: browser không set được header
khi mở WebSocket, và các tool hay tự gắn header `Authorization` kế thừa (ví dụ request WebSocket
lưu trong Postman collection có Bearer auth) — nếu header thắng thì tab sẽ đăng nhập bằng **người
khác**, vẫn nhận `ready` nhưng không bao giờ nhận tin của room.

Frame `ready` trả về `user_id`, `external_id`, `display_name`, `role` — luôn kiểm tra frame này để
biết tab đang là ai.

```js
const ws = new WebSocket(`wss://host/api/client/v1/chat/ws?token=${jwt}`);
```

Token sai/hết hạn → server trả frame `error` rồi đóng kết nối (close code chuẩn).
Token hợp lệ → user được upsert vào bảng `users` (theo claim `sub`), presence = `online`,
và server gửi ngay frame `ready`.

Claim được dùng: `sub` (bắt buộc, = external user id), `name`, `email`, `avatar`, `role`, `tenant_id`.

### 2. Dạng frame

Mọi frame là một JSON object.

Client → Server:
```json
{ "id": "<id request do FE tự sinh>", "type": "<loại>", "payload": { } }
```

Server → Client:
```json
{ "type": "<loại>", "ref": "<id request nếu là ack/error>", "payload": { }, "ts": "..." }
```

### 3. Frame client gửi lên

#### `message.send` — gửi tin nhắn (text/ảnh/video/file, reply, thread, và cả `@bot`)

> Phân biệt 2 quan hệ: `reply_to_id` = tin được **trích dẫn** (nút Reply), `thread_id` = tin **mở
> thread** (card/yêu cầu). Một tin có thể có cả hai. Lấy phản hồi:
> `GET /api/v1/messages/:id/replies?mode=direct|thread`.
```json
{"id":"c1","type":"message.send","payload":{
  "conversation_id":"uuid",
  "type":"text",                       // text|image|video|file|gif (mặc định text)
  "content":"nội dung hoặc @bot yeu_cau so_luong=3",
  "thread_id":"uuid|null",             // trả lời trong thread của 1 nhiệm vụ
  "reply_to_id":"uuid|null",
  "metadata":{"task_code":"T-100"},    // tuỳ ý, lưu jsonb
  "attachments":[{"kind":"image","url":"https://...","name":"a.png","mime_type":"image/png","size_bytes":1024,"width":800,"height":600}],
  "client_msg_id":"uuid-do-FE-sinh",   // nên luôn gửi: chống trùng khi retry
  "mentions":["u_55"],                 // tuỳ chọn: actorId người được nhắc @
  "mention_all":false                  // tuỳ chọn: @all (chỉ admin / trợ lý) — dialect client: mentionAll
}}
```

> **`client_msg_id` phải DUY NHẤT cho mỗi tin nhắn.** Gửi lại đúng giá trị cũ bị coi là retry:
> server trả `ack` với `"duplicated": true`, **không tạo tin mới và không broadcast** — người gửi
> tưởng đã gửi, còn người khác không nhận được gì. FE phải sinh UUID mới cho mỗi tin
> (`crypto.randomUUID()`), chỉ giữ nguyên khi *gửi lại chính tin đó* sau khi mất kết nối.
> Khi test tay (Postman) thì cách an toàn nhất là **bỏ hẳn trường này** — server sẽ luôn tạo tin mới.
> Server có log: `bo qua tin nhan trung client_msg_id (khong broadcast)`.

**Gửi kèm link ảnh S3** (bề mặt `/api/client/v1/chat/ws`, camelCase) — `attachment` lấy từ
[uploads/presign](#upload-tệp) sau khi PUT xong:

```json
// vào nhóm
{"id":"c7","type":"message.send","payload":{"groupId":"wg_91aeddfc3a825552","clientMsgId":"c7",
  "attachments":[{"kind":"image","url":"https://cdn…/chat/…/banner_tet_2027.png","name":"banner_tet_2027.png",
                  "mimeType":"image/png","sizeBytes":102400,"width":1200,"height":628}]}}
// vào thread của tin c59b57ac-… (vd card đơn)
{"id":"c8","type":"message.send","payload":{"groupId":"wg_91aeddfc3a825552","threadRootId":"c59b57ac-…",
  "text":"Bản sửa lần 2","clientMsgId":"c8","attachments":[{ "…": "như trên" }]}}
```

`ack.payload.message` có `attachments[]` camelCase như frame `message`. URL không phải `http(s)`,
host lạ hoặc > 10 tệp → frame `error` (`invalid_attachment_url` / `attachment_host_not_allowed` /
`too_many_attachments`), **không** tạo tin.

#### `template.send` — gửi mẫu cho bot từ form (không cần gõ `@bot`)
```json
{"id":"c2","type":"template.send","payload":{
  "conversation_id":"uuid",
  "thread_id":"uuid|null",
  "bot_slug":"bot",
  "template_code":"phieu_sua",
  "payload":{"ma_task":"T-100","nguyen_nhan":"sai màu","loai_sua":"màu","so_luong":1},
  "client_msg_id":"uuid"
}}
```

#### `message.read` — đánh dấu đã đọc
```json
{"id":"c3","type":"message.read","payload":{"conversation_id":"uuid","message_id":"uuid"}}
```

#### `message.delete` — xoá mềm (người gửi hoặc admin/owner nhóm)
```json
{"id":"c4","type":"message.delete","payload":{"message_id":"uuid"}}
```

#### `typing` — đang nhập (không lưu DB, không ack)
```json
{"id":"c5","type":"typing","payload":{"conversation_id":"uuid","typing":true}}
```

#### `ping` — giữ kết nối / đo RTT (server cũng tự ping ở tầng protocol mỗi `WS_PING_INTERVAL`)
```json
{"id":"c6","type":"ping"}
```

### 4. Frame server gửi xuống

| type | khi nào | payload |
|---|---|---|
| `ready` | ngay sau khi auth xong | `{user_id, external_id, display_name, role, conn_id, server_now}` — dùng để xác nhận tab đang đăng nhập bằng ai |
| `ack` | request của chính client thành công | tuỳ loại; với `message.send`: `{client_msg_id, message, bot_reply, submission, duplicated}` |
| `error` | request lỗi | `{code, message, details}` + `ref` = id request |
| `pong` | trả `ping` | `{server_now}` |
| `message.new` | có tin nhắn mới trong hội thoại mình là thành viên (kể cả tin của bot) | object message đầy đủ |
| `message.deleted` | tin nhắn bị xoá | `{conversation_id, message_id}` |
| `message.read` | có người đọc tin | `{conversation_id, message_id, thread_root_id, user_id, seen_at}` (`thread_root_id` null = đọc trong nhóm) |
| `typing` | người khác đang nhập (không gửi lại cho chính người đó) | `{conversation_id, user_id, typing}` |
| `user` | hồ sơ người chung nhóm đổi trên CMS (họ tên, username, avatar, vai trò) | `{user_id, actor_id, name, username, avatar_url, role, status}` |
| `presence` | user đổi trạng thái (mở/đóng WebSocket, hoặc CMS báo lịch OFF) | `{user_id, actor_id, presence: "online"\|"offline"\|"off_duty", reason, online}` — chỉ gửi cho người **chung hội thoại** |
| `conversation.created` / `conversation.updated` | được thêm vào nhóm, nhóm đổi thành viên | object conversation |
| `bot.submission.stored` | bot đã lưu 1 mẫu | object submission |
| `task.created` | có yêu cầu/task mới trong hội thoại | `{task}` |
| `task.updated` | task đổi trạng thái, đổi phân công, có phiếu sửa... | `{task, event_type, ...}` — vẽ lại card từ `task` |

Mọi diễn biến task cũng đến dưới dạng `message.new` (tin nhắn hệ thống, `metadata.kind` =
`task_card` \| `task_event`) để hiển thị trong dòng chat.

Mã lỗi hay gặp: `unauthenticated`, `not_conversation_member`, `conversation_not_found`,
`invalid_uuid`, `empty_message`, `bot_template_not_found`, `bot_template_missing_fields`.

### 5. Cách test nhanh (nhiều người cùng lúc)

**Cách 1 — terminal (nhanh nhất, không cần Postman).** Mỗi cửa sổ là một người:

```bash
# cửa sổ 1
make ws SUB=an   NAME=An   CONV=<conversation_id>
# cửa sổ 2
make ws SUB=binh NAME=Binh CONV=<conversation_id>
```

Gõ text rồi Enter là gửi; cửa sổ kia thấy ngay. Lệnh trong client: `/ping`, `/typing`,
`/read <message_id>`, `/json {...}` (gửi frame tuỳ ý), `/quit`.
Client tự ký token bằng `JWT_SECRET` trong `.env` nên không cần `make token`;
muốn dùng token có sẵn thì `go run ./cmd/wsclient -token <JWT> -conv <id>`.

Lấy `conversation_id`: tạo nhóm bằng `POST /api/v1/conversations`, hoặc
`GET /api/v1/conversations` rồi copy `data[0].id`. Lưu ý mỗi `SUB` là một user khác nhau,
và user phải **là thành viên** của hội thoại đó mới gửi/nhận được.

**Cách 2 — Postman.** New → WebSocket → dán `ws://localhost:8080/api/client/v1/chat/ws?token=<JWT>` → **Connect**.
Muốn xem đúng hình dạng FE nhận được thì dùng request *Chat realtime — bề mặt FE (hợp đồng CMS)*
trong collection (URL `{{ws_client_url}}`, token `{{cms_token}}`).
Mỗi người mở một tab riêng (Ctrl/Cmd+N), các tab giữ kết nối song song.
Token phải là JWT thật (chạy `make token SUB=an NAME=An ROLE=order`), không phải chữ `<TOKEN_AN>`.

Thứ tự quan trọng: **Connect hết các tab trước, rồi mới gửi** — WebSocket không phát lại tin cũ,
ai kết nối sau sẽ không thấy tin đã gửi trước đó (muốn xem thì gọi
`GET /api/v1/conversations/:id/messages`).

Ba cách tự kiểm tra khi "không thấy tin nhắn":

1. Nhìn `ack`: nếu có `"duplicated": true` thì tin **không được gửi đi** vì trùng
   `client_msg_id` — đổi giá trị khác hoặc bỏ trường đó đi.
2. Trong từng tab, gửi `{"id":"x","type":"ping"}` → phải nhận `pong`. Không có `pong` nghĩa là
   tab đó đã mất kết nối (bấm Connect lại).
3. Gọi `GET /api/v1/ws/online` → liệt kê các kết nối đang mở trên instance (tên + số kết nối).
   Thiếu ai thì tab người đó chưa sống.
4. Xem log server sau khi gửi:
   `docker compose -f docker-compose.dev.yml logs app --since 2m | grep "deliver event"`
   → `delivered_connections` là số kết nối đã được đẩy, `not_connected_here` là những người
   không có kết nối nào ở instance này.

Kết nối im lặng quá `WS_READ_TIMEOUT` (mặc định 90s) mà không trả pong sẽ bị server đóng
(log: `dong ket noi WS vi khong co tin hieu song`), close code 1000 nên client chỉ thấy
"disconnected" bình thường.

### 6. Client mẫu (JS)

```js
class ChatSocket {
  constructor(token) { this.token = token; this.pending = new Map(); this.connect(); }

  connect() {
    this.ws = new WebSocket(`wss://host/api/client/v1/chat/ws?token=${this.token}`);
    this.ws.onmessage = (e) => this.onFrame(JSON.parse(e.data));
    this.ws.onclose  = () => setTimeout(() => this.connect(), 1000); // reconnect + resync bằng REST
  }

  send(type, payload) {
    const id = crypto.randomUUID();
    this.ws.send(JSON.stringify({ id, type, payload }));
    return id;
  }

  sendMessage(conversationId, content) {
    return this.send('message.send', {
      conversation_id: conversationId,
      content,
      client_msg_id: crypto.randomUUID(),   // gửi lại cùng id khi retry
    });
  }

  onFrame(f) {
    switch (f.type) {
      case 'ready':        break;
      case 'ack':          /* đổi tin nhắn "đang gửi" thành đã gửi theo f.payload.client_msg_id */ break;
      case 'error':        console.warn(f.payload.code, f.payload.message); break;
      case 'message.new':  /* append vào timeline, dedupe theo id + client_msg_id */ break;
      case 'message.read': /* cập nhật tick đã xem */ break;
      case 'typing':       break;
    }
  }
}
```

Sau mỗi lần reconnect, FE nên gọi `GET /api/v1/conversations/:id/messages?limit=50` (và dùng
`meta.next_cursor` để lấy tiếp) để bù những event bị mất trong lúc offline.

---

## Upload tệp

File **không đi qua Chat**: Chat chỉ kiểm quyền + ký URL, FE PUT bytes thẳng lên S3, rồi gửi tin
với URL công khai. `bootstrap.upload = {enabled, maxSize}` — `enabled: false` thì ẩn nút đính kèm.

```
1. FE ──POST /api/client/v1/chat/groups/:id/uploads/presign {fileName, contentType, size}──► Chat
        ◄── {uploadUrl, method:"PUT", headers, expiresAt, maxSize, attachment}
2. FE ──PUT uploadUrl (body = file, headers y nguyên)──► S3        (200 = xong)
3. FE ──POST /api/client/v1/chat/groups/:id/messages {text?, attachments:[attachment]}──► Chat
```

```js
async function sendFile(groupId, file, text = "") {
  const pre = await api.post(`/groups/${groupId}/uploads/presign`,
    { fileName: file.name, contentType: file.type || "application/octet-stream", size: file.size });
  const { uploadUrl, method, headers, attachment } = pre.element;
  const put = await fetch(uploadUrl, { method, headers, body: file });   // KHONG them Authorization
  if (!put.ok) throw new Error("Upload thất bại: " + put.status);
  // ảnh: điền width/height để timeline giữ chỗ trước khi ảnh tải xong (tuỳ chọn)
  return api.post(`/groups/${groupId}/messages`,
    { text, attachments: [attachment], clientMsgId: crypto.randomUUID() });
}
```

| Lỗi presign | Khi nào |
|---|---|
| `400 UPLOAD_DISABLED` | server chưa bật S3 |
| `400 FILE_TOO_LARGE` | `size` > `maxSize` (mặc định 50 MB) — chặn sớm ở FE bằng `bootstrap.upload.maxSize` |
| `400 FILE_TYPE_NOT_ALLOWED` | loại tệp không cho phép (HTML, SVG, JS… luôn bị chặn) |
| `400 SIZE_REQUIRED` / `CONTENT_TYPE_REQUIRED` | thiếu `size` / `contentType` |
| `403 NOT_CONVERSATION_MEMBER` / `BOT_DM_READ_ONLY` | không thuộc nhóm / chat riêng với bot |

- `headers` (ít nhất `Content-Type`) nằm trong chữ ký: gửi **đúng y nguyên**, đổi loại tệp hoặc gửi file
  khác dung lượng đã khai → S3 trả `403 SignatureDoesNotMatch`. `uploadUrl` hết hạn sau `expiresAt` (10 phút).
- Gửi tin: tối đa 10 tệp / tin; URL phải `http(s)` và thuộc domain S3/CDN của Chat (hoặc
  `ATTACHMENT_ALLOWED_HOSTS`) — sai → `400 INVALID_ATTACHMENT_URL` / `ATTACHMENT_HOST_NOT_ALLOWED`.
- `kind`: `image` · `gif` · `video` · `audio` · `file` (presign tự suy từ `contentType`).
- Tin trả về / frame `message`: `attachments[]` **camelCase** `{id, messageId, kind, url, name, mimeType,
  sizeBytes, width?, height?, durationMs?, createdAt}` (trước 01/12/2026 là snake_case).
- `/api/v1`: `POST /api/v1/conversations/:id/uploads/presign` `{file_name, content_type, size}` → snake_case.

### Ảnh, video, âm thanh, tệp — điền gì, hiển thị thế nào

| `kind` | Ví dụ | Nên điền thêm trước khi gửi | Hiển thị |
|---|---|---|---|
| `image` | png, jpg, webp, heic | `width`, `height` (`img.naturalWidth/Height`) | `<img loading="lazy">` giữ chỗ theo tỉ lệ, bấm phóng to |
| `gif` | gif | `width`, `height` | như ảnh |
| `video` | mp4, mov, webm | `width`, `height`, `durationMs` (`video.videoWidth`, `duration*1000`) | `<video controls preload="metadata">` |
| `audio` | mp3, m4a, ogg | `durationMs` | `<audio controls>` |
| `file` | pdf, docx, xlsx, zip, rar, 7z, psd, ai | — | dòng tệp: icon theo đuôi · `name` · `sizeBytes` · nút tải |

```js
// Đọc kích thước ảnh / video trước khi gửi (không bắt buộc — thiếu thì FE hiện khung mặc định)
function mediaMeta(file) {
  const url = URL.createObjectURL(file);
  return new Promise((resolve) => {
    if (file.type.startsWith("image/")) {
      const img = new Image();
      img.onload = () => resolve({ width: img.naturalWidth, height: img.naturalHeight });
      img.onerror = () => resolve({});
      img.src = url;
    } else if (file.type.startsWith("video/") || file.type.startsWith("audio/")) {
      const v = document.createElement(file.type.startsWith("video/") ? "video" : "audio");
      v.preload = "metadata";
      v.onloadedmetadata = () => resolve({ width: v.videoWidth || undefined, height: v.videoHeight || undefined,
                                           durationMs: Math.round(v.duration * 1000) });
      v.onerror = () => resolve({});
      v.src = url;
    } else resolve({});
  }).finally(() => URL.revokeObjectURL(url));
}
```

### Nhiều tệp, thanh tiến độ

- Mỗi tệp **một presign** (gọi song song), PUT song song, rồi **một** tin chứa tất cả (≤ 10).
- `fetch` không báo tiến độ upload — dùng `XMLHttpRequest` để vẽ thanh %:

```js
function putWithProgress({ uploadUrl, method, headers }, file, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(method, uploadUrl);
    Object.entries(headers).forEach(([k, v]) => xhr.setRequestHeader(k, v));  // KHÔNG thêm Authorization
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
    xhr.onload = () => (xhr.status === 200 ? resolve() : reject(new Error("S3 " + xhr.status)));
    xhr.onerror = () => reject(new Error("Mất mạng khi upload"));
    xhr.send(file);
  });
}

async function sendFiles(gid, files, { text = "", threadRootId } = {}) {
  const atts = await Promise.all(files.map(async (file) => {
    const contentType = file.type || "application/octet-stream";
    const pre = (await api.post(`/groups/${gid}/uploads/presign`,
      { fileName: file.name, contentType, size: file.size })).element;
    await putWithProgress(pre, file, (p) => showProgress(file, p));
    return { ...pre.attachment, ...(await mediaMeta(file)) };
  }));
  return api.post(`/groups/${gid}/messages`,
    { text, threadRootId, attachments: atts, clientMsgId: crypto.randomUUID() });
}
```

- Hiển thị lạc quan: hiện bong bóng với `URL.createObjectURL(file)` ngay khi chọn, thay bằng tin thật
  khi `ack` / frame `message` có cùng `clientMsgId`.
- Lỗi S3 ở bước PUT: `403 SignatureDoesNotMatch` = headers khác bản ký / file khác `size` đã khai;
  `403 Request has expired` = quá `expiresAt` → xin presign lại.

### Tab Tệp / Ảnh của nhóm (xem lại tệp đã gửi)

```
GET /api/client/v1/chat/groups/{id}/attachments?kind=media&limit=30&cursor=
```

- **Chỉ tệp ở tin gốc của nhóm.** Tệp gửi trong thread không có ở đây. Tin đã xoá thì tệp cũng biến mất.
- Mới nhất trước, phân trang bằng cursor: trang sau gửi `cursor` = `pageInfo.nextCursor`, dừng khi `hasMore = false`.
- `kind`: `media` = `image`/`gif`/`video` (tab Ảnh & video), `file` = `file`/`audio` (tab Tệp), hoặc liệt kê
  `image,video,...`. Bỏ trống = mọi loại. Giá trị lạ → `400 INVALID_ATTACHMENT_KIND`.
- Chỉ thành viên nhóm (`403 NOT_CONVERSATION_MEMBER`). `{id}` nhận UUID hoặc `chatId` của CMS, như mọi API nhóm.

```json
{
  "attachments": [
    {
      "id": "…", "messageId": "…", "kind": "image", "url": "https://cdn…/banner.png",
      "name": "banner.png", "mimeType": "image/png", "sizeBytes": 102400, "width": 1200, "height": 628,
      "createdAt": "2026-12-06T09:00:00Z", "sentAt": "2026-12-06T09:00:00Z",
      "senderType": "user", "senderId": "…", "sender": { "actorId": "…", "name": "An", "avatarUrl": "…" }
    }
  ],
  "pageInfo": { "nextCursor": "…", "hasMore": true }
}
```

Bấm vào một tệp để nhảy tới tin `messageId` trong lịch sử nhóm. Danh sách không tự cập nhật qua WS: khi nhận
frame `message` có `attachments` (và không có `threadRootId`) mà tab đang mở thì chèn lên đầu hoặc tải lại trang đầu.
Bản `/api/v1`: `GET /api/v1/conversations/:id/attachments` (snake_case, `meta.next_cursor`).

---

## Web Push

Đưa **thông báo** (cùng dữ liệu với frame WS `notification`, gồm cả thông báo CMS gửi lẫn thông báo
nhắc tên `@`) ra thông báo của hệ điều hành — kể cả khi người dùng **đã đóng tab**. Đây là kênh
thứ hai bên cạnh WebSocket, không thay thế nó: tin nhắn thường **không** có push, chỉ có
thông báo (cái chuông).

```
CMS / nhắc tên @ ─► notifications (DB) ─┬─► WS "notification"   (tab đang mở)
                                        └─► Web Push ─► FCM / Mozilla / Apple / WNS ─► service worker ─► thông báo OS
```

Code mẫu chạy được nằm sẵn trong repo, FE copy về dùng:

| File | Là gì |
|---|---|
| [`web/sw.js`](../web/sw.js) | service worker: nhận `push` → hiện thông báo; bấm → mở / focus đúng nhóm, thread |
| [`web/push.js`](../web/push.js) | `window.ChatPush.{sync, enable, disable}` — đăng ký / huỷ với server |
| [`web/push.html`](../web/push.html) | trang thử: dán token → *Bật thông báo* → *Gửi thử* (`/demo/push.html` khi chạy local) |

### 1. Điều kiện

- Trang chạy trên **HTTPS** (hoặc `localhost`). Server bật `WEBPUSH_ENABLED=true` (xem [deploy.md](deploy.md#web-push)).
- **Service worker thuộc origin của web chat**, không phải origin của chat-service: đặt `sw.js` ở
  gốc site của FE (vd `https://chat.example.com/sw.js`) để scope bao cả app.
- Trình duyệt: Chrome, Edge, Firefox, Safari 16+ (macOS). **iPhone/iPad (iOS 16.4+) chỉ nhận push khi
  web được "Thêm vào màn hình chính"** (PWA, cần `manifest.json` có `display: standalone`).
- Hỏi quyền (`Notification.requestPermission()`) **chỉ được gọi trong handler click** — Safari / Firefox
  chặn nếu gọi tự động lúc tải trang. Bị từ chối (`denied`) thì web không tự hỏi lại được nữa,
  người dùng phải bật trong cài đặt trình duyệt.

### 2. API

Đều dưới `/api/client/v1/chat`, cùng token với REST, envelope `{statusCode, code, message, element}`.

| Method | Path | Body | `element` |
|---|---|---|---|
| GET | `/push/config` | — | `{enabled, publicKey}` — cũng có sẵn trong `bootstrap.push` |
| POST | `/push/subscribe` | **nguyên** `PushSubscription.toJSON()`: `{endpoint, expirationTime, keys: {p256dh, auth}}` | `{subscription: {id, host, userAgent, failureCount, lastSuccessAt, createdAt, …}}` |
| POST | `/push/unsubscribe` | `{endpoint}` | `{removed: 0\|1}` — chỉ gỡ được đăng ký của chính mình; không có cũng trả OK |
| GET | `/push/subscriptions` | — | `{subscriptions: [...]}` — các trình duyệt đang nhận push (chỉ trả `host`, không trả `endpoint`) |
| POST | `/push/test` | — | gửi **ngay** 1 push thử tới mọi trình duyệt của mình: `{sent, total, results: [{subscriptionId, host, status, ok, removed, error}]}` |

Lỗi:

| `code` | Khi nào |
|---|---|
| `PUSH_DISABLED` (400) | server chưa bật Web Push — FE ẩn nút bật thông báo khi `bootstrap.push.enabled = false` |
| `INVALID_ENDPOINT` (400) | `endpoint` rỗng / không phải `https` / quá 2048 ký tự |
| `PUSH_HOST_NOT_ALLOWED` (400) | `endpoint` không thuộc push service đã biết (FCM, Mozilla, Apple, WNS) |
| `INVALID_PUSH_KEYS` (400) | `keys.p256dh` / `keys.auth` sai định dạng |

Ghi chú hành vi:

- `POST /push/subscribe` **gọi lặp lại vô hại** (upsert theo `endpoint`) → gọi mỗi lần mở app.
- Cùng một trình duyệt đăng nhập tài khoản khác rồi gọi subscribe → đăng ký **chuyển sang người mới**,
  người cũ không còn nhận push trên máy đó.
- Mỗi người giữ tối đa `WEBPUSH_MAX_PER_USER` (mặc định 10) trình duyệt; vượt thì xoá cái cũ nhất.
- Push service trả 404/410 (người dùng tắt quyền, xoá dữ liệu trình duyệt…) → server tự xoá đăng ký.

### 3. Luồng FE

```
Mở app ── bootstrap ─► element.push = {enabled, publicKey}
   │
   ├─ permission = "granted" ─► ChatPush.sync()      (KHÔNG hỏi quyền; đảm bảo đăng ký còn đúng)
   │                               register(sw.js) → pushManager.subscribe(publicKey) → POST /push/subscribe
   │
   ├─ permission = "default" ─► hiện nút / banner "Bật thông báo"
   │        bấm ─► ChatPush.enable()   = requestPermission() rồi sync()
   │
   └─ permission = "denied"  ─► hướng dẫn bật lại trong cài đặt trình duyệt

Đăng xuất ─► ChatPush.disable()  (POST /push/unsubscribe rồi subscription.unsubscribe())
             gọi TRƯỚC khi xoá token, nếu không máy này vẫn nhận thông báo của tài khoản cũ
```

```js
// sau bootstrap
const el = await api('/api/client/v1/chat/bootstrap');
const pushOpts = { base: CHAT_BASE, token, config: el.push, swUrl: '/sw.js' };
if (el.push.enabled && ChatPush.isSupported()) {
  if (ChatPush.permission() === 'granted') ChatPush.sync(pushOpts).catch(console.warn);
  else if (ChatPush.permission() === 'default') showEnablePushButton(() => ChatPush.enable(pushOpts));
}

// service worker báo về tab (xem web/sw.js)
navigator.serviceWorker.addEventListener('message', ({ data }) => {
  if (data.type === 'chat.push.click') openNotification(data.notification); // mở nhóm / thread / tin
  if (data.type === 'chat.push.resubscribe') ChatPush.sync(pushOpts);      // trình duyệt đổi đăng ký
});

// đăng xuất
await ChatPush.disable(pushOpts);
logout();
```

`ChatPush.sync()` tự xử lý trường hợp server **đổi VAPID key**: đăng ký cũ (ký bằng key cũ) bị huỷ và
tạo lại với key mới.

### 4. Payload service worker nhận

`event.data.json()` trong `push`:

```json
{
  "type": "notification",
  "title": "ABC Workspace",
  "body": "Trần Order nhắc đến bạn trong TEAM TEST 222: @Designer xem giúp file",
  "tag": "notif-0b6d0c38-…",
  "createdAt": "2026-11-30T13:21:47Z",
  "unreadNotifications": 3,
  "notification": {
    "id": "0b6d0c38-…",
    "text": "Trần Order nhắc đến bạn trong TEAM TEST 222: @Designer xem giúp file",
    "read": false,
    "createdAt": "2026-11-30T13:21:47Z",
    "messageId": "3a0ea6e2-…",
    "conversationId": "4075d650-…",
    "groupId": "wg_91aeddfc3a825552",
    "threadRootId": "9c1f…",
    "payload": { "kind": "mention", "mentionAll": false }
  }
}
```

| Field | Dùng |
|---|---|
| `title`, `body` | đưa thẳng vào `showNotification(title, {body})`. `body` đã cắt ≤ 240 ký tự |
| `tag` | `tag` của thông báo OS — cùng thông báo gửi lại thì thay, không chồng |
| `unreadNotifications` | số cho badge (`navigator.setAppBadge`); có thể **thiếu** |
| `notification` | **giống hệt** payload frame WS `notification` → dùng chung code mở nhóm / thread: `groupId` (hoặc `conversationId`) → nhóm, có `threadRootId` thì mở thread đó, cuộn tới `messageId` |

Payload bị giới hạn ~4 KB: thông báo quá dài thì server **bỏ `notification.payload`**, rồi nếu vẫn dài
chỉ giữ `id` + vị trí (`messageId`, `conversationId`, `groupId`, `threadRootId`). Cần đủ dữ liệu thì
gọi `GET /notifications` khi mở app.

Push test (`POST /push/test`) có `notification.payload.kind = "push.test"` và **không** có trong
danh sách thông báo.

### 5. Hành vi của `web/sw.js` mẫu

| Sự kiện | Làm gì |
|---|---|
| `push`, đang có tab của app **được focus** | không hiện thông báo OS (app đã có toast từ WS); chỉ `postMessage({type: 'chat.push'})` |
| `push`, không có tab focus | `showNotification` + cập nhật badge |
| `notificationclick` | có tab của app → `focus()` + `postMessage({type: 'chat.push.click', notification})`; không có → `openWindow(openUrl(n))` |
| `pushsubscriptionchange` | báo tab `chat.push.resubscribe` (SW không có token nên không tự gọi server) |

Sửa `openUrl()` trong `sw.js` cho đúng route của app (mặc định `/?notification=&group=&thread=&message=`).

### 6. Thử trên máy

```bash
make vapid >> .env            # rồi sửa WEBPUSH_SUBJECT, khởi động lại server
make run                      # hoặc make dev-up
make -s token SUB=an          # copy token
open http://localhost:8080/demo/push.html   # dán token → Bật thông báo → Gửi thử
```

Push thật đi qua FCM / Mozilla / Apple nên máy chạy server phải ra được Internet. Không thấy thông báo:
kiểm tra quyền thông báo của trình duyệt **và** của hệ điều hành (macOS: Cài đặt → Thông báo →
Chrome), chế độ Không làm phiền, rồi xem `results[].status` của `POST /push/test`
(`201` = push service đã nhận; `403` = VAPID key không khớp key lúc đăng ký → `ChatPush.sync()` lại).

---

## Thứ tự gọi API theo từng tình huống

Mỗi mục là một kịch bản: **ai gọi gì, theo thứ tự nào, nhận lại gì, và event realtime nào bắn ra**.
Ký hiệu: **FE** = web chat · **CHAT** = service này · **CMS** = Task Engine.

---

### A. Mở app (lần đầu / sau khi mất phiên)

```
FE ──1──► CMS   POST /api/client/v1/workspace/auth/login {identifier, password}
   ◄─────       200 {accessToken, refreshToken, user}

FE ──2──► CHAT  GET /api/client/v1/chat/bootstrap          Bearer <accessToken>
   ◄─────       {me, pinnedGroups[], groups[], groupsPageInfo, notifications[], unreadNotifications}
                  (lần đầu CHAT tự: kiểm token bằng JWKS của CMS → tạo actor
                   → GET /workspace/users?ids= lấy hồ sơ)

FE ──3──► CHAT  WebSocket  ws(s)://…/api/client/v1/chat/ws?token=<accessToken>
   ◄─────       frame {"type":"ready","payload":{userId, actorId, name, role, connId, serverNow}}
```

| # | Gọi | Dùng để |
|---|---|---|
| 1 | CMS `auth/login` | lấy token (Chat **không** có login) |
| 2 | CHAT `bootstrap` | `pinnedGroups` + `groups` (thanh bên nhóm + thread, trang đầu, dòng nhóm kèm `unreadCount` + `members`) + thông báo → vẽ thanh bên. Cuộn: `bootstrap?cursor=` |
| 3 | CHAT `/api/client/v1/chat/ws` | mở realtime, giữ suốt phiên |
| 4 | CHAT `POST /push/subscribe` (qua `ChatPush.sync()`) | chỉ khi `bootstrap.push.enabled` và người dùng đã cho phép thông báo — xem [Web Push](#web-push) |

Token hết hạn (401 ở bất kỳ request nào) → FE gọi CMS `POST /workspace/auth/refresh`, rồi **mở lại WebSocket** bằng token mới.

---

### B. Mở một nhóm

```
FE ──1──► CHAT  GET  /api/client/v1/chat/groups/{id}/messages?limit=30
   ◄─────       {messages[] (mới→cũ, card đã lọc visibleTo), pageInfo}

FE ──2──► CHAT  POST /api/client/v1/chat/groups/{id}/read  {"messageId": "<tin mới nhất>"}
   ◄─────       {unreadCount: 0}
          CHAT ══► realtime "read" cho cả nhóm  (FE khác cập nhật dấu đã xem)

FE ──3──► CHAT  GET  /api/client/v1/chat/groups/{id}/messages?cursor=<pageInfo.nextCursor>   (cuộn lên)
```

`{id}` nhận **cả** `wg_…` (CMS) lẫn UUID nhóm. Mỗi tin có `replyCount`, `threadCount` để vẽ badge.

---

### C. Gửi tin nhắn thường

```
FE ──1──► CHAT  (WebSocket) {"id":"<uuid>","type":"message.send",
                              "payload":{conversation_id, content, client_msg_id}}
   ◄─────       {"type":"ack","ref":"<uuid>","payload":{message, duplicated}}
          CHAT ══► realtime "message" cho mọi thành viên (kể cả người gửi, thiết bị khác)
          CHAT ──► CMS  webhook message.created        (bất đồng bộ, qua outbox, retry backoff)
```

Không có WebSocket thì dùng REST, payload tương đương:
`POST /api/client/v1/chat/groups/{id}/messages {text, clientMsgId}`.

> `client_msg_id` phải **duy nhất mỗi tin**. Gửi lại đúng id cũ → `duplicated: true`, **không**
> broadcast (xem [Hợp đồng FE](#hợp-đồng-fe) §5).

---

### D. Trả lời & thread

```
FE ──1──► CHAT  WS message.send  payload {conversation_id, content,
                                          reply_to_id: <tin trích dẫn>,
                                          thread_id:  <tin mở thread>}
FE ──2──► CHAT  GET /api/client/v1/chat/messages/{id}/replies?mode=thread   (mở panel thread)
   ◄─────       {root, replies[] (cũ→mới), replyCount, threadCount}
FE ──3──► CHAT  GET …/replies?mode=direct                                  (xem ai trả lời 1 bong bóng)
```

---

### E. Tạo yêu cầu (đơn) — vòng tròn đầy đủ

```
FE  ──1──► CMS   GET /forms/create_task?groupId= · GET /suggest-assignee (ô Người nhận)   [API của CMS]
FE  ──2──► CHAT  POST /api/client/v1/chat/forms/create_task/submit
                   {values:{kind,teamId,normItemId,title,brief,quantity,size,urgencyCode,useAI,
                            assigneeOpenId?}, context:{groupId}}
           CHAT ──3──► CMS   webhook form.submit  (ký HMAC, chờ tối đa 5s)
                 CMS tạo đơn WEB-YYYYMMDD-NNNN, chọn người nhận / xếp hàng
                 CMS ──4──► CHAT  POST /bot/v1/users/resolve   {items:[{openId}]} → actorId
                 CMS ──5──► CHAT  POST /bot/v1/messages        {groupId, bot, card} → {messageId, cardVersion:1}
                              CHAT ══► realtime "message" (card đã lọc visibleTo cho TỪNG người)
                 CMS ──6──► CHAT  POST /bot/v1/messages/{id}/thread {text:"Đã giao … · Chờ nhận task."}
                 CMS ──7──► CHAT  POST /bot/v1/notifications  {actorId, text, messageId}
                              CHAT ══► realtime "notification" cho đúng người nhận
           CHAT ◄──8── CMS   200 {ok, toast:{type,text}, closeForm}
FE  ◄──9── CHAT  {statusCode:200, element:{ok, toast, closeForm}}   → hiện toast, đóng form
```

FE chỉ gọi **một** request (bước 2); các bước 3–8 là Chat ↔ CMS.

⚠️ **Ở local, bước 5–7 không xảy ra.** Chat chạy ở `localhost:8080` nên CMS (ở Internet) không
gọi tới được — submit thành công nhưng **card không hiện trong nhóm**. Chiều Chat → CMS chạy
bình thường vì máy bạn gọi ra được.

| Chiều | Local | Vì sao |
|---|---|---|
| Chat → CMS (`form.submit`, `card.action`) | chạy | máy bạn gọi ra Internet được |
| CMS → Chat (`POST /bot/v1/messages`) | **không** | CMS không thấy `localhost` của bạn |

Muốn thông: deploy Chat lên domain công khai rồi đưa CMS `CHAT_API_BASE` + `CHAT_SERVICE_KEY`
(xem [cutover](deploy.md#cutover-bật-tích-hợp-cms)), hoặc tạm mở tunnel
(`cloudflared tunnel --url http://localhost:8080`).

Kiểm CMS có gọi vào chưa:

```bash
make log-grep Q='"path":"/bot/v1/messages"'
```

---

### F. Bấm nút trên card

```
FE ──1──► CHAT  POST /api/client/v1/chat/messages/{messageId}/actions
                  {action:"accept_task", values:{normItemId, quantity}}

          CHAT kiểm: action có trong card? actor ∈ visibleTo?
               không → 403 ACTION_NOT_ALLOWED (dừng, KHÔNG gọi CMS)

          CHAT ──2──► CMS  webhook card.action {messageId, action, values, actor, group, cardVersion}
                CMS cập nhật đơn (khoá lạc quan theo cardVersion)
                CMS ──3──► CHAT  POST /bot/v1/messages/{id}/thread   (dòng hệ thống)
                CMS ──4──► CHAT  POST /bot/v1/notifications          (nếu cần)
          CHAT ◄──5── CMS  200 {ok, toast, closeForm, card, cardVersion:2}

          CHAT thay card nếu cardVersion LỚN HƠN bản đang lưu
               ══► realtime "message" (mỗi người một bản card đã lọc)
FE ◄──6── CHAT  {ok, toast, closeForm, card (đã lọc), cardVersion}
```

Lỗi nghiệp vụ: CMS vẫn trả **200** nhưng `toast.type:"error"`, `closeForm:false`, **không có `card`** →
FE chỉ hiện toast, giữ nguyên card cũ.

---

### G. CMS chủ động (tự giao, đổi định mức, nhắc việc)

Không có FE trong luồng này — FE chỉ nhận realtime:

```
CMS ──► CHAT  PATCH /bot/v1/messages/{id}          ← MỘT request, ba việc
                {card, cardVersion:3,
                 thread: {text:"Tự giao … · Chờ nhận task."},
                 notify: [{actorId:"u_68", text:"Bạn có task mới"}]}
              → {ok, cardVersion:3,
                 thread:{messageId}, notify:[{id, actorId}]}

                 cardVersion ≤ bản đang lưu → {ok, ignored:true}
                 và BỎ QUA cả thread/notify (đang gửi trạng thái cũ)

        CHAT ══► realtime "message" + "notification"
```

---

### H. Thành viên nhóm thay đổi (thêm tay / link mời / đổi tổ)

```
CMS ──► CHAT  PUT /bot/v1/groups/{chatId} {name, members[]}   → {id, memberCount}
        CHAT đặt danh sách thành viên = ĐÚNG danh sách CMS gửi (ai mất khỏi list → mất quyền xem)
        CHAT ══► realtime "reload" cho người vừa vào + người vừa bị gỡ
FE  ──► CHAT  GET /api/client/v1/chat/bootstrap         (nhận "reload" thì tải lại danh sách nhóm)
```

Vào nhóm bằng link mời: FE gọi CMS `POST /workspace/groups/join {token}` trước, rồi
`POST /api/client/v1/chat/groups/refresh` để Chat hỏi lại CMS ngay (không phải chờ chu kỳ 60s).

---

### I. Các luồng phụ

| Việc | FE gọi | Realtime bắn ra |
|---|---|---|
| Đang nhập | WS `{"type":"typing","payload":{conversation_id, typing:true}}` | `typing` (không gửi lại cho chính mình) |
| Online/OFF | tự động khi mở/đóng WS; CMS đẩy lịch OFF qua `PUT /bot/v1/presence` | `presence` cho người **chung nhóm** |
| Ghim tin | `POST /api/v1/messages/{id}/pin` (hoặc CMS `POST /bot/v1/messages/{id}/pin`) | `message` (tin đã cập nhật) |
| Xem tệp | `GET /api/v1/messages/{mid}/attachments/{aid}` (`?redirect=true` → 302) | — |
| Thông báo | `GET …/chat/notifications`, `POST …/chat/notifications/read` | `notification` |

---

### L. Gửi ảnh / video / tệp (vào nhóm hoặc thread)

```
FE ──1──► CHAT  POST /api/client/v1/chat/groups/{id}/uploads/presign {fileName, contentType, size}
   ◄─────       {uploadUrl, method, headers, expiresAt, maxSize, attachment}
FE ──2──► S3    PUT uploadUrl (headers y nguyên)                                  → 200
FE ──3──► CHAT  WS message.send {groupId, threadRootId?, text?, attachments:[attachment], clientMsgId}
                (fallback REST POST /api/client/v1/chat/groups/{id}/messages, cùng trường)
   ◄─────       ack {message (attachments camelCase)}
          CHAT ══► realtime "message" cho cả nhóm (có threadRootId nếu gửi vào thread)
          CHAT ──► CMS  message.created {…, attachments}
```

Chi tiết: [Upload tệp](#upload-tệp).

---

### M. Đọc tin: nhóm và thread

```
Mở nhóm:    GET  /groups/{id}/messages                       → tin gốc (mới → cũ)
            POST /groups/{id}/read {messageId: messages[0].id} → {unreadCount:0, threadRootId:null}
Mở thread:  GET  /groups/{id}/messages?threadRootId={root}   → tin trong thread + tin gốc
            POST /groups/{id}/read {messageId: <mới nhất trong thread>}
                                                              → {unreadCount:0, threadRootId:"<root>"}
          CHAT ══► realtime "read" {threadRootId: null | root} cho cả nhóm (kể cả tab khác của mình)
```

Mốc đọc nhóm và thread độc lập — chi tiết: [Đọc tin nhóm và thread](#đọc-tin-nhóm-và-thread--tách-riêng).

---

### J. Bảng tra nhanh — FE gọi gì, khi nào

| Thời điểm | Request |
|---|---|
| Mở app | CMS `auth/login` → CHAT `GET /chat/bootstrap` → mở `/ws` |
| Mở nhóm | `GET /chat/groups/{id}/messages` → `POST /chat/groups/{id}/read` `{messageId: <tin mới nhất>}` (về 0 `unreadCount` + dấu "@") |
| Cuộn lên | `GET …/messages?cursor=<nextCursor>` |
| Gửi tin | WS `message.send` (fallback `POST /chat/groups/{id}/messages`) |
| Nhắc tên @ | gửi tin kèm `mentions: [actorId]` / `mentionAll: true` (chỉ khi `groups[].canMentionAll`) |
| Ghim / bỏ ghim nhóm | `POST /chat/groups/{id}/pin` `{pinned: true\|false}` → vẽ lại từ `pinnedGroups` |
| Mở thread | `GET /chat/groups/{id}/messages?threadRootId={root}` (hoặc `GET /chat/messages/{root}/replies?mode=thread`) → `POST /chat/groups/{id}/read` `{messageId: <tin mới nhất trong thread>}` (chỉ thread về 0) |
| Gửi ảnh / video / tệp | `POST /chat/groups/{id}/uploads/presign` → PUT S3 → WS `message.send` `{attachments:[attachment], threadRootId?}` ([Upload tệp](#upload-tệp)) |
| Tab Tệp / Ảnh của nhóm | `GET /chat/groups/{id}/attachments?kind=media\|file` → cuộn tiếp `?cursor=<nextCursor>` ([Tab Tệp / Ảnh](#tab-tệp--ảnh-của-nhóm-xem-lại-tệp-đã-gửi)) |
| Thanh bên (nhóm + thread kiểu Lark) | `GET /chat/bootstrap` → `pinnedGroups` (trên cùng) + `groups`; cuộn tiếp `?cursor=`; lọc loại: `types=group|dm|thread`; tìm tên nhóm: `search=` (cả hai gửi lại ở mọi trang) |
| Nhóm `groupType: "dm"` (chat riêng với bot) | chỉ đọc: ẩn ô nhập + "Tạo yêu cầu" (server trả `403 BOT_DM_READ_ONLY`) |
| Mở chi tiết đơn theo mã | `GET /chat/cards/{code}` → card + `links` (Drive) + `activity` + `discussion` |
| Tạo yêu cầu | `POST /chat/forms/create_task/submit` |
| Bấm nút card | `POST /chat/messages/{id}/actions` |
| Nhận `notification` | hiện toast; `payload.kind = "mention"` = bị nhắc tên |
| Bật thông báo ra OS (nút do người dùng bấm) | `ChatPush.enable()` → `POST /chat/push/subscribe` ([Web Push](#web-push)) |
| Mỗi lần mở app (đã cho phép thông báo) | `ChatPush.sync()` → `POST /chat/push/subscribe` (lặp lại vô hại) |
| Bấm vào thông báo OS | SW gửi `chat.push.click` {notification} → mở nhóm / thread như khi bấm thông báo trong chuông |
| Đăng xuất | `ChatPush.disable()` → `POST /chat/push/unsubscribe` **trước** khi xoá token |
| Mở chuông / bấm thông báo | `POST /chat/notifications/read` `{all: true}` hoặc `{ids: [...]}` (không đổi trạng thái đọc của nhóm) |
| Nhận `user` | cập nhật tên / avatar của người đó (chip @, danh sách thành viên) |
| Nhận `reload` | `GET /chat/bootstrap` lại |
| 401 | CMS `auth/refresh` → mở lại `/ws` |

---

### K. Tự test luồng ngay trên máy

```bash
make up                      # Chat + Postgres + Redis
make cms-check               # phải 6/6 OK (4 đường nối CMS)
TOK=$(make token-cms CMS_USER=6 | tail -1)    # token dev đóng vai user CMS id 6

curl -s localhost:8080/api/client/v1/chat/bootstrap -H "Authorization: Bearer $TOK"
curl -s -X POST localhost:8080/api/client/v1/chat/groups/wg_xxx/messages \
  -H "Authorization: Bearer $TOK" -H 'Content-Type: application/json' \
  -d '{"text":"hello","clientMsgId":"'$(uuidgen)'"}'

# event đã sang CMS chưa:
docker compose -f docker-compose.dev.yml exec postgres \
  psql -U chat -d chat -c "SELECT event_type,status,attempts FROM webhook_outbox ORDER BY created_at DESC LIMIT 5;"
```

`status=sent` là CMS đã nhận. `make token-cms` **chỉ chạy được ở local** (`AUTH_ALLOW_DEV_TOKEN=true`);
trên production FE bắt buộc dùng token thật của CMS.

**Đóng vai CMS để thấy card hiện ra** (vì CMS thật không gọi được vào `localhost`):

```bash
KEY=$(grep '^CHAT_SERVICE_KEY=' .env | cut -d= -f2 | tr -d ' ')
curl -s -X POST localhost:8080/bot/v1/messages \
  -H "X-Chat-Service-Key: $KEY" -H "Idempotency-Key: $(uuidgen)" \
  -H 'Content-Type: application/json' \
  -d '{"groupId":"wg_xxx","bot":{"id":1,"name":"Designer Bot"},
       "card":{"schema":"abc.card/v1","header":{"title":"Đơn thử"},
               "elements":[{"type":"button","text":"Nhận việc","action":"accept_task"}]}}'
```

Card hiện ngay trong `/demo/live.html`. ⚠️ Khoá của nút là **`action`**, không phải `actionId` —
sai tên thì bấm nút trả `403 action_not_allowed`.

Giao diện thử tay: `http://localhost:8080/demo/live.html`. Realtime bằng dòng lệnh:
`make ws TOKEN=$TOK`. Chạy cả luồng bằng Postman: `make postman-flow TOKEN=$TOK KEY=$KEY`.

---

Danh sách endpoint đầy đủ: [Danh sách API](backend.md#danh-sách-api) · chi tiết cho FE: [Hợp đồng FE](#hợp-đồng-fe) ·
hợp đồng với CMS: [Tích hợp CMS (Designer Bot)](backend.md#tích-hợp-cms-designer-bot).

---

## Giao diện mẫu chạy thật

Bản chạy thật của `chat-thread-demo.html`: **giữ nguyên toàn bộ CSS và khung HTML của demo**,
nhưng mọi dữ liệu lấy từ API thật thay vì IndexedDB.

```
http://localhost:8080/demo/live.html
```

### Mở lên

```bash
make up                                   # Chat + Postgres + Redis
TOK=$(make token-cms CMS_USER=6 | tail -1)   # token dev đóng vai user CMS
echo "$TOK"                               # dán vào ô token trên trang
open http://localhost:8080/demo/live.html
```

Trang phục vụ **cùng origin** với API nên không vướng CORS và WebSocket nối thẳng được.
Token lưu trong `localStorage` (bỏ tick "Ghi nhớ" nếu không muốn). Ở production tắt bằng
`WEB_DEMO_DIR=""` — `docker-compose.prod.yml` đã đặt sẵn.

Thử **Web Push** riêng ở `http://localhost:8080/demo/push.html` (dán token → *Bật thông báo* →
*Gửi thử*); service worker và helper của trang đó (`web/sw.js`, `web/push.js`) là code mẫu cho FE —
xem [Web Push](#web-push).

### Đã nối những gì

| Thao tác trên giao diện | API gọi |
|---|---|
| Mở trang | `GET /chat/bootstrap` → danh sách nhóm, hồ sơ, thông báo |
| (ngay sau đó) | `WS /api/client/v1/chat/ws?token=…` → realtime |
| Bấm một nhóm | `GET /chat/groups/{id}/messages?limit=40` |
| Cuộn lên đầu | `GET …/messages?cursor=…` (tự động) |
| Nhìn thấy tin mới | `POST /chat/groups/{id}/read` |
| Gõ Enter | WS `message.send` (WS đứt → `POST …/messages`) |
| Đang gõ | WS `typing` → người khác thấy "… đang nhập" ở tiêu đề |
| Bấm "N phản hồi" | `GET /chat/messages/{id}/replies?mode=thread` |
| Trả lời trong thread | WS `message.send` kèm `thread_id` |
| Bấm nút trên card | `POST /chat/messages/{id}/actions` |
| "Tạo yêu cầu" | `POST /chat/forms/create_task/submit` |
| Nút bút chì (sidebar) | `POST /chat/groups/refresh` — hỏi lại CMS ngay |
| Nút thông tin (header) | thành viên + thông báo của nhóm |

Realtime xử lý đủ: `message`, `message.deleted`, `read`, `typing`, `presence`, `notification`,
`reload` (tự `bootstrap` lại). Mất kết nối thì tự nối lại với backoff, và nhãn ở góc trái dưới
chuyển sang **mất kết nối**.

### Hai điểm kỹ thuật đáng nhớ

**REST trả camelCase, WebSocket trả snake_case.** `GET /messages` cho `{text, senderId, createdAt}`
còn event realtime đẩy thẳng `domain.Message` nên là `{content, sender_id, created_at}`.
`normalize()` trong `web/live.js` gom hai dạng về một. FE thật cũng phải làm vậy.

**Card do CMS dựng, Chat không hiểu nội dung.** Bộ render card (`cardElementHTML`) đi theo kiểu
"biết gì vẽ nấy": `text`, `note`, `divider`, `field/fields`, `button`, `actions/row/group/section`,
`list`. Gặp `type` lạ thì vẫn in chữ ra chứ không bỏ im lặng. Khi CMS gửi tài liệu
`CHAT_SERVICE_UI_API.md` mục 2 (từ vựng card đầy đủ) thì bổ sung thêm case vào đúng hàm đó.

### Màn hình của demo bị ẩn

"Đơn hàng", "Tệp", "Work item", "Phiếu sửa", "Tổ" — **CMS sở hữu dữ liệu này**, Chat không có API
cho chúng. Khung HTML vẫn nằm trong trang (đã ẩn bằng `#live-overrides`), nên khi CMS mở API thì
bật lại chỉ là chuyện nối dữ liệu, không phải dựng lại giao diện.

### Đã kiểm chứng trên trình duyệt

Mở Chrome với nhóm thật **TEAM TEST** của CMS:

- đăng nhập bằng token → sidebar 1 nhóm, tiêu đề `4 thành viên · 1 đang online · DEV-TEST`;
- 15 tin nhắn lịch sử render đúng, có nhãn ngày "Hôm qua"/"Hôm nay";
- card thật `WEB-20261118-0006 · Đang làm · Banner Tết 2027` hiện kèm nút `submit_work`;
- gõ Enter → tin xuất hiện, WS ack;
- mở thread → bố cục chuyển sang 3 cột, panel phải hiện card gốc + phản hồi;
- mở tab thứ hai bằng token của `tester1`, gửi một tin → tab thứ nhất nhận **tức thì**, hiển thị
  là tin đến và preview ở sidebar đổi theo.
