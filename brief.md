# Project Brief: Markdown Visual & Structured UI Editor

## 1. Tổng quan sản phẩm
Ứng dụng **Desktop (Wails v3 — Go Backend + WebView Frontend)** cho phép mở trực tiếp file `.md` (đơn lẻ hoặc theo thư mục, hỗ trợ nhiều tab/cửa sổ), hiển thị và chỉnh sửa hai chiều trên **giao diện kết hợp giữa Soạn thảo trực quan (WYSIWYG)** và **các giao diện ứng dụng chuyên biệt (App UI Lenses)**, sau đó ghi đè chính xác lại vào file `.md` gốc mà không làm bẩn định dạng hay thêm rác cấu hình vào file.

### Nguyên tắc cốt lõi (Core Invariants)
1. **100% Pure Markdown (Zero File Pollution)**: Tuyệt đối không chèn comment cấu hình (`<!-- ... -->`), directive lạ hay metadata giao diện vào file `.md` gốc. Mọi trạng thái hiển thị (chế độ view đang chọn, cấu hình filter/sort tạm, ghi chú nháp UI) được lưu tách biệt ở vùng lưu trữ tạm/sidecar riêng của ứng dụng.
2. **Surgical Source-Range Patching (`Git-diff friendly`)**: Chỉ serialize và ghi đè đúng vùng byte (`start_offset..end_offset`) của các khối dữ liệu thực sự bị chỉnh sửa; giữ nguyên 100% chuỗi ký tự gốc (dấu `-`/`*`, khoảng trắng, dòng trống, `LF`/`CRLF`) ở các vùng không đụng tới.
3. **Bi-directional Structural Mapping**: Mọi thao tác trên UI chuyên biệt (kéo thẻ Kanban, sửa ô Data Grid, đổi trường Properties, sửa trang Slide, cập nhật Card) đều ánh xạ trực tiếp thành phép biến đổi trên cây cú pháp Markdown chuẩn (CommonMark + GFM).

---

## 2. Phạm vi tính năng & Mô hình giao diện

### 2.1. Quản lý File, Workspace & Tích hợp OS Native (Wails v3)
- **Chế độ File đơn lẻ & Single-Instance Lock**: Mở nhanh file `.md` từ hộp thoại OS, tham số CLI hoặc double-click ngoài Explorer (`.md` file association). Sử dụng **Single-Instance Lock** của Wails v3 để gom mọi lần mở file mới về chung 1 tiến trình đang chạy (mở thêm Tab hoặc Window mới, tránh bật nhiều process Go gây tốn RAM hoặc khóa SQLite).
- **Native Drag & Drop (`WindowFilesDropped`)**: Nhận trực tiếp đường dẫn tuyệt đối từ OS khi kéo-thả file `.md` / thư mục vào cửa sổ để mở ngay, hoặc kéo-thả file ảnh từ ngoài vào tài liệu để tự động copy/tạo đường dẫn tương đối (`./assets/...`).
- **Chế độ Thư mục (Folder Workspace)**: Mở một thư mục dự án kèm Sidebar cây thư mục (lọc file `.md`, tìm kiếm nhanh theo tên file).
- **Tài nguyên cục bộ (Local Assets)**: Tự động phân giải và hiển thị ảnh theo đường dẫn tương đối (`./img/diagram.png`, `../assets/pic.webp`) tính từ thư mục chứa file `.md` đang mở; hỗ trợ dán/chèn ảnh lưu theo đường dẫn tương đối.
- **Multi-Window Dual-Lens Live Sync**: Cho phép tách 1 file `.md` ra 2 cửa sổ song song (ví dụ: Cửa sổ 1 mở `Document WYSIWYG`, Cửa sổ 2 mở `Kanban Board` hoặc `Slide Deck`); chỉnh sửa ở bất kỳ cửa sổ nào cũng đồng bộ tức thời sang cửa sổ kia thông qua bộ quản lý phiên trung tâm ở Go.
- **Lưu & Đồng bộ ngoài**:
  - Mặc định **Lưu thủ công (`Ctrl+S`)** có chỉ báo trạng thái chưa lưu (`*`), ghi file nguyên tử (atomic write), kèm tùy chọn bật **Auto-save** (debounce).
  - **File Watcher**: Theo dõi thay đổi từ bên ngoài (VS Code, Git checkout/pull). Tự động reload nếu file đang sạch; hiển thị cảnh báo xung đột (Reload / Overwrite / Xem diff) nếu đang có thay đổi chưa lưu.

### 2.2. Kiến trúc giao diện Hybrid (2 Tầng hiển thị)

#### Tầng A — Trình soạn thảo WYSIWYG nhúng Widget (Chế độ mặc định)
Hiển thị toàn bộ tài liệu theo mạch văn bản trực quan, trong đó các cấu trúc đặc biệt tự động nâng cấp thành widget tương tác ngay tại chỗ:
- **Văn bản & Cú pháp chuẩn**: Heading, danh sách, trích dẫn, inline code, fenced code block (syntax highlighting), task list checkbox bấm trực tiếp.
- **GitHub Alerts**: Khung callout trực quan cho `> [!NOTE]`, `> [!TIP]`, `> [!IMPORTANT]`, `> [!WARNING]`, `> [!CAUTION]` kèm menu đổi loại nhanh.
- **Mermaid & KaTeX/LaTeX**: Render trực tiếp sơ đồ (` ```mermaid `) và công thức toán (`$...$`, `$$...$$`); click vào khối để mở khung sửa mã nguồn kèm live preview.
- **Section Lens Toggle**: Ngay trên đầu một bảng lớn hoặc một cụm Heading + Task list trong bài viết, có nút chuyển nhanh khối đó sang chế độ **Data Grid / Card Grid** hoặc **Inline Kanban**.

#### Tầng B — Thanh chuyển đổi Chế độ toàn trang (Document View Switcher)
Thanh công cụ góc trên cho phép chuyển đổi góc nhìn của cùng một file `.md`:
`[Document (WYSIWYG)]` | `[Kanban Board]` | `[Data Grid / Cards]` | `[Slide Deck]` | `[Raw Markdown]`

### 2.3. Quy tắc ánh xạ 5 Giao diện ứng dụng chuyên biệt (UI Lenses)

| UI Lens | Cấu trúc Markdown nhận diện (100% chuẩn) | Thao tác trên UI $\rightarrow$ Biến đổi trên AST Markdown |
| :--- | :--- | :--- |
| **1. Metadata Properties Form** | Khối YAML Frontmatter (`--- ... ---`) ở đầu file | Render các trường thành Text, Number, Date picker, Checkbox, Tags list. Sửa giá trị trên Form $\rightarrow$ chỉ cập nhật đúng cặp `key: value` trong khối YAML gốc. |
| **2. Interactive Data Grid** | Bảng GFM (`\| Col A \| Col B \|`) | Sửa trực tiếp từng ô, thêm/xóa/sắp xếp hàng cột. Thao tác Sort/Filter chỉ áp dụng trên tầng View (lưu ở cache riêng), trừ khi người dùng bấm *"Áp dụng thứ tự này vào file"*. |
| **3. Kanban / Task Board** | Các Heading cùng cấp (ví dụ `## Todo`, `## Doing`, `## Done`) chứa danh sách `- [ ]` / `- [x]` (kèm sub-bullets làm mô tả chi tiết) | Mỗi Heading là 1 cột; mỗi task item gốc là 1 Card. Kéo thả Card giữa các cột $\rightarrow$ cắt và chèn nguyên khối dòng của task item đó sang dưới Heading đích; tích hoàn thành $\rightarrow$ đổi `[ ]` thành `[x]`. |
| **4. Card / List Dashboard** | Bảng GFM nhiều cột **hoặc** danh sách các tiểu mục lặp lại cùng cấp (`### Tên mục` + danh sách thuộc tính `- Key: Value`) | Hiển thị dạng lưới thẻ (Cards) có tìm kiếm/lọc nhanh. Bấm vào thẻ mở panel sửa chi tiết từng trường $\rightarrow$ cập nhật lại dòng tương ứng trong bảng hoặc tiểu mục. |
| **5. Slide / Deck View** | Các phân đoạn văn bản ngăn cách bởi thước ngang `---` (Horizontal Rule, không tính khối YAML đầu file) | Mỗi phân đoạn là 1 trang Slide tỷ lệ 16:9. Hỗ trợ duyệt trang, sửa tiêu đề/nội dung trực tiếp trên khung Slide, thêm/xóa/đảo thứ tự trang Slide $\rightarrow$ hoán đổi vị trí phân đoạn quanh dấu `---`. |

---

## 3. Kiến trúc kỹ thuật đề xuất

```mermaid
flowchart LR
    Disk["File .md gốc trên ổ cứng"] <-->|"Atomic Write + fsnotify Watcher"| SessionMgr["Go DocumentSessionManager"]
    TempStore["Sidecar/Tmp Store (SQLite/JSON)"] <-->|"View state, Filter, UI Temp Comments"| SessionMgr
    SessionMgr <-->|"UTF-8 []byte + ByteRange"| ASTEngine["Go AST Scanner (goldmark) + Block Serializer (mdpatch)"]
    ASTEngine <-->|"Typed Block DTOs (BlockID) + Wails v3 Event Bus"| ViewRouter["Frontend Multi-Window / Tabs (TS)"]
    ViewRouter --> WYSIWYG["WYSIWYG Editor + Inline Widgets"]
    ViewRouter --> Kanban["Kanban Board Lens"]
    ViewRouter --> GridCards["Data Grid & Card Dashboard Lens"]
    ViewRouter --> Slides["Slide Deck Lens"]
    ViewRouter --> Raw["Raw Markdown Editor (CodeMirror)"]
```

### 3.1. Stack công nghệ chốt
- **Shell & Native Backend**: **Wails v3 (`github.com/wailsapp/wails/v3` — Go)**
  - **Kiến trúc Services & `DocumentSessionManager`**: Tổ chức theo các Go Services độc lập (`SessionService`, `WorkspaceService`, `SidecarStateService`). `DocumentSessionManager` giữ trạng thái tài liệu đang mở trong RAM và phát sự kiện qua **Wails v3 Event Bus (`app.Event.Emit`)** để đồng bộ realtime giữa nhiều Tab và nhiều Cửa sổ (`app.Window.NewWithOptions`).
  - **Native OS Integration**: Kích hoạt **Single-Instance Lock**, Native Application Menu, File Dialogs và sự kiện **`WindowFilesDropped`** để lấy full OS path khi kéo-thả file/ảnh.
  - **File I/O & Watcher**: Ghi file nguyên tử (`os.CreateTemp` cùng thư mục + atomic replace dùng `MoveFileEx` trên Windows kèm retry chống file-lock), theo dõi thay đổi ngoài bằng `fsnotify` + goroutine debounce.
  - **Local Asset Middleware**: Gắn `http.Handler` vào AssetServer của Wails v3 để stream trực tiếp ảnh/tài nguyên theo đường dẫn tương đối (`./assets/...`) từ ổ cứng (có kiểm tra chống path traversal, không cần encode Base64 qua IPC).
  - **Sidecar / Tmp Store**: `modernc.org/sqlite` (thuần Go, không cần CGO) hoặc file JSON theo hash trong thư mục cache/tmp.
  - **Cấu hình Runtime**: Tuân thủ nghiêm ngặt thứ tự ưu tiên `CLI flag > Biến môi trường OS > .env (auto-discovered hoặc -env-file) > Mặc định theo hệ điều hành/workspace`, kèm file `.env.example`.
- **Markdown AST & Byte-Patching Engine (Go làm Single Source of Truth)**:
  - **Không chia sẻ tọa độ offset giữa Go và JS** để loại bỏ hoàn toàn lỗi lệch byte giữa UTF-8 (Go) và UTF-16 (JS) đối với tiếng Việt có dấu và Emoji.
  - **`goldmark` AST Scanner (`internal/mdscan`)**: Dùng `yuin/goldmark` (kèm GFM, Frontmatter parser) chỉ để định vị chính xác cây cấu trúc và ranh giới `ByteRange{Start, End}` / `LineRange` trên mảng `[]byte` gốc, sinh ra các **Typed Block DTOs** gắn `BlockID` ổn định gửi xuống Frontend.
  - **Custom Block Serializer (`internal/mdpatch`)**: Vì `goldmark` là parser một chiều (chỉ render HTML, không in ngược ra Markdown), xây dựng package Go chuyên biệt để serialize riêng các khối bị sửa (YAML key-value, GFM Table, Kanban Task item, Markdown block) theo đúng style gốc của file trước khi ghép lại vào mảng `[]byte`.
- **Frontend & Editor Core**: **TypeScript + React (hoặc Solid/Svelte) + Vite**
  - Giao tiếp với Go hoàn toàn qua **Typed Bindings** do `wails3 generate bindings` tự sinh; gửi các lệnh chỉnh sửa theo `BlockID` (ví dụ: `UpdateBlockMarkdown`, `MoveKanbanTask`, `PatchTableCell`, `PatchFrontmatterField`).
  - **WYSIWYG Core**: ProseMirror / TipTap hoặc Milkdown (biên tập ở cấp độ từng block/document và gửi khối `dirty` theo `BlockID` về Go).
  - **Raw Editor**: CodeMirror 6 (cho chế độ xem/sửa mã nguồn `.md` và sửa code block Mermaid/LaTeX).
- **Build & Tooling Convention (Wails v3)**:
  - Sử dụng `Taskfile.yml` (`go-task`) chuẩn của Wails v3 kết hợp layout chuẩn Go (`cmd/`, `internal/`).
  - **Version Pinning**: Pin cứng cùng một phiên bản giữa module `github.com/wailsapp/wails/v3` trong `go.mod` và công cụ CLI `wails3` trong script build để đảm bảo mã TypeScript bindings tự sinh luôn tương thích 100%.

### 3.2. Cơ chế Sidecar / Tmp Storage (Bảo vệ độ thuần khiết của file `.md`)
- Lưu tại thư mục dữ liệu riêng của ứng dụng (ví dụ `%APPDATA%/md-ui-editor/state/` hoặc thư mục tmp cấu hình được), ánh xạ qua `canonical_file_path` + `content_hash`.
- Dữ liệu lưu ngoài bao gồm:
  - Chế độ View mặc định lần cuối mở file/section (`wysiwyg`, `kanban`, `cards`, `slides`, `raw`).
  - Cấu hình UI tạm thời: cột đang sort/filter trên Data Grid, cấp Heading đang dùng làm cột Kanban (ví dụ `H2` hay `H3`).
  - Các comment/ghi chú nháp của riêng người dùng trên giao diện (nếu không muốn ghi vào file `.md`).

### 3.3. Luồng bảo toàn định dạng gốc (UTF-8 Lossless Byte Splicing tại Go)
1. **Nạp & Quét (`Load`)**: Go đọc file thành `rawBytes []byte`, tự động phát hiện quy ước cục bộ của file (`LF` hay `CRLF`, dấu list `-` hay `*`, kiểu căn lề bảng) và lập bảng ánh xạ `BlockID -> ByteRange{Start, End}`.
2. **Biên tập & Đồng bộ (`Mutate`)**: Khi người dùng thao tác trên bất kỳ View/Cửa sổ nào, Frontend gửi intent kèm `BlockID` về `DocumentSessionManager`. Go cập nhật trạng thái phiên, đánh dấu `dirty` cho `BlockID` đó và phát sự kiện đồng bộ tới các cửa sổ khác đang mở cùng file.
3. **Ghép byte & Ghi đĩa (`Save`)**:
   - Các block **không `dirty`**: giữ nguyên lát cắt byte gốc `rawBytes[Start:End]`.
   - Các block **`dirty`**: `internal/mdpatch` serialize theo đúng quy ước ký tự (`-`/`*`, `LF`/`CRLF`) đã phát hiện của file đó, sau đó ghép (`bytes.Buffer`) với các lát cắt gốc và ghi nguyên tử xuống ổ cứng.

---

## 4. Các trường hợp biên (Edge Cases) cần xử lý
- **Cấu trúc không đồng nhất trong Kanban / Cards**: Nếu dưới một Heading `## Doing` vừa có đoạn văn mô tả, vừa có danh sách `- [ ] Task`, đoạn văn mô tả phải được giữ nguyên dưới dạng "Ghi chú cột" (Column Header Note) và không bị mất khi kéo thả các thẻ Task bên dưới.
- **Xung đột `---` giữa YAML Frontmatter và Slide Deck**: Chỉ khối `--- ... ---` ở dòng đầu tiên của file mới được parse là YAML Frontmatter; các dấu `---` đứng độc lập ở phần thân mới được tính là ranh giới ngắt Slide.
- **HTML nhúng hoặc cú pháp lạ**: Những khối HTML thô hoặc cú pháp không nhận diện được trong file `.md` được bọc thành **Raw Passthrough Block** trong WYSIWYG (hiển thị preview an toàn hoặc khung mã nguồn giữ nguyên byte gốc khi lưu).

---

## 5. Lộ trình triển khai đề xuất (Phased Roadmap)

- **Giai đoạn 1 — Nền tảng Wails v3 & Go Lossless Session Engine (MVP Core)**
  - Khởi tạo project **Wails v3 (Go)** kèm `Taskfile.yml`, version pinning (`wails3` CLI + `go.mod`), cấu trúc chuẩn (`cmd/`, `internal/config`, `internal/session`, `internal/mdscan`, `internal/mdpatch`, `internal/sidecar`, `.env.example`).
  - Tích hợp Single-Instance Lock, Native File Drop (`WindowFilesDropped`), mở file lẻ & thư mục, `fsnotify` File Watcher, lưu nguyên tử `Ctrl+S` + Auto-save, Sidecar/Tmp state store.
  - Xây dựng `goldmark` AST Scanner + `mdpatch` Block Serializer ở tầng Go (kèm table-driven unit tests cho tiếng Việt UTF-8 / Emoji / `CRLF`, đảm bảo sửa 1 block chỉ tạo `git diff` đúng block đó) + chế độ Raw Markdown (CodeMirror 6).
- **Giai đoạn 2 — Trình soạn thảo WYSIWYG, Embedded Widgets & Multi-Window Sync**
  - Soạn thảo trực quan CommonMark + GFM giao tiếp theo `BlockID`, load ảnh local tương đối qua Go Asset Middleware, GitHub Alerts, Mermaid, KaTeX.
  - Đồng bộ realtime qua Wails v3 Event Bus khi mở cùng 1 file trên nhiều Tab / Cửa sổ.
  - **Lens 1**: Metadata Properties Form (YAML Frontmatter).
  - **Lens 2**: Interactive Data Grid cho bảng Markdown.
- **Giai đoạn 3 — App UI Lenses nâng cao**
  - **Lens 3**: Kanban / Task Board (kéo thả task giữa các Heading, hỗ trợ cả chế độ toàn trang và inline section).
  - **Lens 4**: Card / List Dashboard (chiếu từ bảng hoặc danh sách tiểu mục có cấu trúc).
  - **Lens 5**: Slide / Deck View (trình chiếu & chỉnh sửa trực tiếp theo phân đoạn `---`).
