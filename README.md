# mdui — Markdown Visual & Structured UI Editor

Ứng dụng desktop đa nền tảng (**Wails v3 — Go + React/TypeScript**) giúp đọc, soạn thảo và tương tác trực tiếp trên file `.md` cục bộ dưới dạng **WYSIWYG nhúng Widget** và **5 Giao diện ứng dụng chuyên biệt (App UI Lenses)** mà vẫn giữ nguyên 100% file Markdown thuần, sạch `git diff`.

[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

---

## 1. Tổng quan dự án

`mdui` giải quyết khoảng trống giữa trình soạn thảo Markdown thuần (sạch Git nhưng thiếu UI tương tác cho bảng, Kanban, slide) và các nền tảng all-in-one (giàu UI nhưng khóa dữ liệu hoặc bơm comment/directive lạ vào file `.md`).

### Ba bất biến cốt lõi

| Bất biến | Cam kết kỹ thuật |
| :--- | :--- |
| **100% Pure Markdown (Zero File Pollution)** | Không bao giờ ghi comment cấu hình (`<!-- ... -->`), HTML wrapper ẩn hay metadata UI vào file `.md`. Toàn bộ trạng thái hiển thị (Lens đang chọn, bộ lọc/sắp xếp tạm, cấp Heading Kanban, lịch sử workspace) được lưu tách biệt trong **SQLite Sidecar DB**. |
| **Surgical Source-Range Patching (`Git-diff friendly`)** | Khi chỉnh sửa một khối dữ liệu, backend Go chỉ thay thế đúng dải byte `[start..end)` của khối đó. Toàn bộ phần không chỉnh sửa giữ nguyên tuyệt đối từng byte (`LF`/`CRLF`, dấu danh sách `-`/`*`/`+`, khoảng trắng, comment YAML). |
| **Bi-directional Structural Mapping** | Mọi thao tác trên 5 UI Lenses (kéo thẻ Kanban, sửa ô Data Grid, chỉnh trường Properties, thêm Card, chỉnh Slide) đều ánh xạ tất định hai chiều với chuẩn **CommonMark + GFM + YAML Frontmatter**. |

---

## 2. Hình chụp màn hình thực tế

Toàn bộ ảnh chụp dưới đây được ghi nhận trực tiếp từ bản build `mdui` chạy trên Windows với tệp mẫu [`testdata/fixtures/sample-5lenses-e2e.md`](testdata/fixtures/sample-5lenses-e2e.md).

### Document (WYSIWYG + Properties Form + Inline Widgets)
Hiển thị trực tiếp YAML Frontmatter dưới dạng form thuộc tính (hỗ trợ tag chips, giữ nguyên comment YAML), GitHub Alerts có menu đổi loại, sơ đồ **Mermaid**, công thức toán **KaTeX**, cùng thanh chuyển nhanh giữa 6 góc nhìn.

![Document WYSIWYG & Properties](docs/screenshots/01-document.png)

### Kanban Board
Ánh xạ trực tiếp Heading cùng cấp (mặc định tự phát hiện cấp chứa task, ví dụ `H2`) thành các cột và task list (`- [ ]` / `- [x]`) thành thẻ kéo-thả; bảo toàn nguyên vẹn sub-task và ghi chú đầu/cuối cột.

![Kanban Board](docs/screenshots/02-kanban.png)

### Interactive Data Grid
Biến bảng GFM thành bảng dữ liệu hỗ trợ tìm kiếm, lọc, ẩn/hiện cột, sắp xếp ở tầng view (lưu Sidecar, không làm bẩn file) và chỉ ghi thứ tự mới xuống file khi bấm **Áp dụng thứ tự vào file**.

![Interactive Data Grid](docs/screenshots/03-datagrid.png)

### Card / List Dashboard
Trình bày dữ liệu bảng GFM hoặc chuỗi Heading lặp (`### Tên mục` kèm `- **Key**: Value`) dưới dạng lưới thẻ có bộ lọc facet và bảng xem chi tiết.

![Card Dashboard](docs/screenshots/04-cards.png)

### Slide Deck 16:9
Tự động chia tài liệu theo dấu phân tách `---` thành bài trình chiếu có thanh thumbnail, hỗ trợ Mermaid/KaTeX ngay trên slide và chế độ trình chiếu toàn màn hình (`F5`).

![Slide Deck](docs/screenshots/05-slides.png)

### Raw Markdown Editor
Trình soạn thảo mã nguồn **CodeMirror 6** đồng bộ thời gian thực trong RAM với toàn bộ các Lens khác, cho phép kiểm soát toàn văn mà không mất trạng thái chưa lưu.

![Raw Markdown Editor](docs/screenshots/06-raw.png)

---

## 3. Tính năng chính

- **Giao diện Hybrid 2 tầng**:
  - **Tầng A (Document WYSIWYG)**: Hỗ trợ CommonMark + GFM, tick task list trực tiếp, **GitHub Alerts**, **Mermaid**, **KaTeX**, bảo toàn HTML thô (`<details>`...), và **Inline Section Lens** chuyển riêng từng bảng hoặc cụm Kanban ngay trong bài viết.
  - **Tầng B (Document View Switcher)**: Chuyển tức thì giữa `Document`, `Kanban`, `Data Grid`, `Cards`, `Slides`, và `Raw`.
- **Tích hợp Desktop Native (Wails v3)**:
  - **Single-Instance Routing**: Mở file từ CLI/Explorer tự chuyển tiếp vào tiến trình đang chạy.
  - **Kéo-thả & Dán ảnh cục bộ**: Kéo-thả file `.md`, thư mục workspace, hoặc kéo-thả/dán (`Ctrl+V`) ảnh từ Clipboard — tự động lưu vào `./assets/` (cạnh file `.md`) và chèn link tương đối.
  - **Lưu nguyên tử & Theo dõi thay đổi ngoài**: Ghi đĩa bằng cơ chế Atomic Replace; phát hiện chỉnh sửa ngoài từ Git/IDE (tự reload nếu chưa sửa, hoặc hiện banner xung đột kèm **View Diff** nếu đang có thay đổi chưa lưu).
  - **Đa cửa sổ đồng bộ RAM (Split Window)**: Mở cùng một file trên nhiều cửa sổ với 2 Lens khác nhau (ví dụ `Document` + `Kanban`) và đồng bộ tức thời trước khi lưu.
  - **Chuyển đổi giao diện Light / Dark** và **Undo / Redo** cấp phiên ở backend Go.

---

## 4. Kiến trúc hệ thống

```text
markdown-to-html/
├── cmd/mdui/           # Entrypoint duy nhất: nạp config 4 tầng, smoke-check, khởi chạy Wails v3
├── internal/
│   ├── config/         # Giải quyết cấu hình (CLI > ENV > .env > OS default)
│   ├── mdscan/         # Quét AST goldmark, phát hiện FileStyle, gán BlockID & ByteRange
│   ├── mdpatch/        # Serialize phẫu thuật từng khối & ghép []byte bảo toàn định dạng gốc
│   ├── fsatomic/       # Ghi file nguyên tử đa nền tảng & fsnotify watcher có debounce
│   ├── sidecar/        # SQLite Sidecar DB (modernc.org/sqlite) lưu trạng thái UI ngoài luồng
│   ├── workspace/      # Duyệt cây thư mục, lọc .md, nhập ảnh cục bộ, xóa an toàn vào thùng rác OS
│   ├── assetserver/    # HTTP handler phục vụ ảnh tương đối có kiểm soát chống Path Traversal
│   ├── session/        # Quản lý DocumentSession trong RAM, Undo/Redo & đồng bộ đa cửa sổ
│   └── wailsapi/       # Lớp Wails v3 Service bindings giữa Go và Frontend
├── frontend/           # React + TypeScript + Vite + CodeMirror 6 + Mermaid + KaTeX
├── testdata/fixtures/  # Bộ file Markdown mẫu phục vụ smoke-check và E2E
├── Taskfile.yml        # Quy trình build, test, sinh bindings và smoke-check
└── .env.example        # Mẫu đầy đủ các biến cấu hình runtime
```

Chi tiết thiết kế xem thêm tại [`PRD.md`](PRD.md) và [`ARCHITECTURE.md`](ARCHITECTURE.md).

---

## 5. Cài đặt & Build từ mã nguồn

### Yêu cầu môi trường

- **Go**: `1.26.0` trở lên
- **Node.js**: `20+` (kèm `npm`)
- **Wails v3 CLI**: phiên bản `v3.0.0` (khớp với `go.mod` và `Taskfile.yml`)
- **WebView hệ điều hành**: WebView2 (Windows), WebKit (macOS), WebKitGTK (Linux)

### Các lệnh build và kiểm thử

```bash
# 1. Cài đặt dependencies cho frontend
cd frontend && npm install && cd ..

# 2. Build frontend và đóng gói binary desktop (bin/mdui hoặc bin/mdui.exe)
wails3 task build

# 3. Chạy smoke-check xác minh toàn bộ chuỗi runtime (config, SQLite, mdscan/mdpatch, asset server)
wails3 task smoke

# 4. Chạy chế độ phát triển (hot-reload)
wails3 task dev

# 5. Chạy toàn bộ unit test (Go + Frontend)
wails3 task test
cd frontend && npm test
```

---

## 6. Hướng dẫn sử dụng

### Khởi chạy từ dòng lệnh (CLI)

```bash
# Mở ứng dụng trống (chọn file/thư mục từ giao diện hoặc kéo-thả vào cửa sổ)
./bin/mdui

# Mở trực tiếp một file Markdown
./bin/mdui ./testdata/fixtures/sample-5lenses-e2e.md

# Mở cả một thư mục làm Folder Workspace
./bin/mdui ./docs

# Bật sẵn chế độ tự động lưu và chỉ định thư mục lưu Sidecar riêng
./bin/mdui -autosave -state-dir ./.dev-state ./notes.md
```

> Trên Windows, thay `./bin/mdui` bằng `.\bin\mdui.exe`.

### Quy ước Markdown cho 5 UI Lenses

| Lens | Cấu trúc Markdown chuẩn được nhận diện |
| :--- | :--- |
| **Properties** | Khối YAML Frontmatter nằm giữa cặp `---` ở đầu file. |
| **Kanban** | Các Heading cùng cấp (`## Todo`, `## Doing`, ...) chứa danh sách task `- [ ]` / `- [x]`. |
| **Data Grid** | Mọi bảng GFM hợp lệ (`\| Col 1 \| Col 2 \|` + dòng phân cách `\| --- \| --- \|`). |
| **Cards** | Bảng GFM (cột đầu làm tiêu đề thẻ) hoặc chuỗi Heading lặp (`### Tên mục` + bullet `- **Key**: Value`). |
| **Slides** | Các phần tài liệu ngăn cách bởi thước ngang `---` (tự động bỏ qua `---` nằm trong code fence). |

### Phím tắt chính

| Phím tắt | Chức năng |
| :--- | :--- |
| `Ctrl + O` / `Cmd + O` | Mở file Markdown |
| `Ctrl + S` / `Cmd + S` | Lưu file nguyên tử xuống đĩa |
| `Ctrl + W` / `Cmd + W` | Đóng tab hiện tại |
| `Ctrl + B` / `Cmd + B` | Ẩn / hiện Sidebar cây thư mục |
| `Ctrl + Z` / `Cmd + Z` | Hoàn tác (Undo) cấp phiên Go |
| `Ctrl + Y` / `Ctrl + Shift + Z` | Làm lại (Redo) cấp phiên Go |
| `Ctrl + V` / `Cmd + V` | Dán ảnh từ Clipboard thành file cục bộ `./assets/paste-*.png` |
| `F5` (trong Slide Deck) | Bật chế độ trình chiếu toàn màn hình |

---

## 7. Cấu hình Runtime

`mdui` giải quyết cấu hình theo thứ tự ưu tiên 4 tầng:

**`CLI flag > Biến môi trường OS (MDUI_*) > File .env > Mặc định theo OS/Workspace`**

Sao chép [`.env.example`](.env.example) thành `.env` để tùy chỉnh khi phát triển cục bộ. Mọi đường dẫn tương đối khai báo trong `.env` được phân giải theo thư mục chứa file `.env` đó (không phụ thuộc `CWD`).

| Biến môi trường | CLI Flag | Mặc định | Mô tả |
| :--- | :--- | :--- | :--- |
| `MDUI_ENV_FILE` | `-env-file` | *(tự dò)* | Đường dẫn tường minh tới file `.env` |
| `MDUI_STATE_DIR` | `-state-dir` | `<UserConfigDir>/mdui/state` | Thư mục chứa SQLite Sidecar DB (`sidecar.sqlite3`) |
| `MDUI_ASSET_REL_DIR` | `-asset-rel-dir` | `assets` | Thư mục con tương đối cạnh file `.md` để lưu ảnh kéo-thả/dán |
| `MDUI_AUTOSAVE_ENABLED` | `-autosave` | `false` | Bật/tắt tự động lưu khi khởi động |
| `MDUI_AUTOSAVE_DEBOUNCE_MS` | `-autosave-debounce-ms` | `1000` | Độ trễ gom thay đổi trước khi tự động lưu (ms) |
| `MDUI_WATCHER_DEBOUNCE_MS` | `-watcher-debounce-ms` | `150` | Độ trễ gom sự kiện theo dõi file ngoài (ms) |
| `MDUI_WINDOW_WIDTH` / `HEIGHT` | `-width` / `-height` | `1360` / `860` | Kích thước cửa sổ khởi tạo (px) |
| `MDUI_SINGLE_INSTANCE_ID` | `-instance-id` | `com.antigravity.mdui.v1` | Định danh khóa Single-Instance của Wails v3 |
| `MDUI_LOG_LEVEL` | `-log-level` | `info` | Mức log (`debug`, `info`, `warn`, `error`) |

---

## 8. Giấy phép (License)

Dự án được phát hành theo giấy phép **MIT** — xem chi tiết tại file [`LICENSE`](LICENSE).
