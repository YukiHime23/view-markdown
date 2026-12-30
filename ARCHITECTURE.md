# Technical Specification & Architecture Decision Records (ARCHITECTURE.md)

- **Hệ thống**: Markdown Visual & Structured UI Editor (`mdui`)
- **Kiến trúc tổng thể**: Local-First Desktop App — **Wails v3 (Go Backend làm Single Source of Truth + TypeScript WebView Frontend)**
- **Tài liệu liên quan**: [brief.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/brief.md), [PRD.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md)

---

## 1. Tổng quan Kiến trúc & Nguyên lý Thiết kế

Hệ thống được thiết kế xoay quanh **ba nguyên lý kiến trúc**:
1. **Go Owns the Bytes**: Mảng `[]byte` UTF-8 gốc của file `.md`, cây vị trí `ByteRange`, quy ước định dạng cục bộ của từng file (`LF`/`CRLF`, `-`/`*`) và phép ghép byte phẫu thuật (surgical byte splicing) nằm độc quyền ở tầng Go. Frontend tuyệt đối không tính toán byte/char offset trên file gốc mà chỉ làm việc với **Typed Block DTOs** định danh bằng `BlockID`.
2. **Deep Modules at Real Seams**: Mỗi module nội bộ có giao diện (interface) hẹp, che giấu toàn bộ độ phức tạp triển khai bên trong (parsing AST, bảo toàn khoảng trắng, atomic file replace trên Windows, khóa SQLite WAL), đặt tại các điểm nối (seams) có thể hoán đổi adapter thật và adapter in-memory khi kiểm thử.
3. **Zero-Pollution Out-of-Band State**: Tách biệt hoàn toàn **Luồng dữ liệu Tài liệu** (đọc/ghi nguyên tử vào file `.md`) và **Luồng trạng thái Giao diện** (lưu vào SQLite Sidecar ngoài thư mục người dùng).

```mermaid
flowchart TB
    subgraph OS["Hệ điều hành & Hệ thống File"]
        MDFile["File .md gốc & Local Assets"]
        Explorer["CLI Args / File Assoc / Native Drag-Drop"]
        SidecarDB["SQLite Sidecar DB (AppData)"]
    end

    subgraph GoBackend["Go Backend Process (Wails v3 Single-Instance)"]
        Entry["cmd/mdui (Bootstrap & Config Resolver)"]
        SessionMod["internal/session (DocumentSessionManager)"]
        ScanMod["internal/mdscan (goldmark AST & Style Scanner)"]
        PatchMod["internal/mdpatch (Style-Preserving Block Serializer)"]
        AtomicFS["internal/fsatomic (Atomic Writer + Debounced Watcher)"]
        SidecarMod["internal/sidecar (Out-of-Band View State Store)"]
        WorkspaceMod["internal/workspace (Folder Tree & Asset Importer)"]
        AssetHTTP["internal/assetserver (Sandboxed Local Asset HTTP Handler)"]
    end

    subgraph Frontend["WebView Frontend (Multi-Window / Multi-Tab — TypeScript)"]
        Shell["Window/Tab Shell & Wails Event Subscriber"]
        WYSIWYG["Document WYSIWYG + Inline Widgets (Mermaid/KaTeX/Alerts)"]
        Lenses["5 App UI Lenses (Properties | Data Grid | Kanban | Cards | Slides)"]
        RawEd["Raw Markdown Editor (CodeMirror 6)"]
    end

    Explorer -->|"Single-Instance IPC / WindowFilesDropped"| Entry
    Entry --> SessionMod
    MDFile <-->|"Read / Atomic Replace + fsnotify"| AtomicFS
    AtomicFS <--> SessionMod
    SidecarDB <--> SidecarMod
    SidecarMod <--> SessionMod
    SessionMod -->|"[]byte"| ScanMod
    SessionMod -->|"Dirty Block + FileStyle"| PatchMod
    MDFile -->|"Read-only Stream"| AssetHTTP
    AssetHTTP -->|"GET /__local_asset__/*"| Frontend
    WorkspaceMod <--> MDFile
    SessionMod <-->|"Typed Bindings (BlockID Intents) & Event Bus"| Shell
    Shell --> WYSIWYG
    Shell --> Lenses
    Shell --> RawEd
```

---

## 2. Cấu trúc Thư mục, Entrypoint & Cấu hình Runtime

### 2.1. Layout dự án chuẩn

```text
markdown-to-html/
├── Taskfile.yml                 # Build orchestration & pinned wails3 CLI version check
├── go.mod                       # Pin cứng github.com/wailsapp/wails/v3 khớp với Taskfile.yml
├── .env.example                 # Danh mục đầy đủ biến cấu hình runtime & giá trị mặc định
├── .gitignore                   # Bắt buộc chứa .env, .env.local, bin/, dist/
├── PRD.md
├── ARCHITECTURE.md
├── cmd/
│   └── mdui/
│       └── main.go              # Entrypoint duy nhất: nạp config, khởi tạo adapters, chạy Wails app
├── internal/
│   ├── config/                  # Giải quyết cấu hình 4 tầng & chuẩn hóa đường dẫn
│   ├── mdscan/                  # Quét AST goldmark, phát hiện FileStyle, cấp phát BlockID & ByteRange
│   ├── mdpatch/                 # Serialize phẫu thuật từng loại block & ghép mảng []byte
│   ├── fsatomic/                # Đọc/ghi nguyên tử đa nền tảng & fsnotify watcher có chống dội (debounce)
│   ├── sidecar/                 # Lưu trữ trạng thái UI ngoài luồng bằng modernc.org/sqlite
│   ├── workspace/               # Duyệt cây thư mục, lọc file .md, nhập/copy file ảnh kéo-thả
│   ├── assetserver/             # HTTP Middleware phục vụ ảnh tương đối có kiểm soát chống Path Traversal
│   ├── session/                 # DocumentSessionManager điều phối phiên RAM & đồng bộ đa cửa sổ
│   ├── wailsapi/                # Lớp Wails Service mỏng chuyển tiếp Typed Bindings vào session/workspace
│   └── testutil/                # Helper định vị gốc repo cho fixture kiểm thử (không đếm ../ thủ công)
└── frontend/                    # Ứng dụng TypeScript + React + Vite
    ├── bindings/                # Mã TS tự sinh bởi `wails3 generate bindings` (không sửa tay)
    └── src/
        ├── shell/               # Quản lý Tab, Multi-Window sync, View Switcher, Conflict Banner
        ├── editor/              # WYSIWYG block-synced editor + Inline Widgets
        ├── lenses/              # properties/, datagrid/, kanban/, cards/, slides/
        └── raw/                 # CodeMirror 6 wrapper
```

### 2.2. Thiết kế Entrypoint (`cmd/mdui/main.go`) & Cấu hình Runtime (`internal/config`)

Entrypoint `cmd/mdui/main.go` tuyệt đối **không** chứa đường dẫn tương đối phụ thuộc `CWD` (như `"state/app.db"` hay `"assets"`) và **không** hard-code tham số vận hành (timeout, debounce, giới hạn dung lượng, kích thước cửa sổ).

#### Thứ tự ưu tiên giải quyết cấu hình (4 tầng nghiêm ngặt)
`internal/config.Load(args []string, environ []string)` hợp nhất cấu hình theo đúng thứ tự:

1. **Tầng 1 — CLI Flags** (cao nhất): ví dụ `-env-file`, `-state-dir`, `-autosave`, `-autosave-debounce`, `-log-level`, `-smoke-check`, cùng các tham số vị trí (positional args) là đường dẫn file/thư mục cần mở.
2. **Tầng 2 — Biến môi trường hệ điều hành (`MDUI_*`)**.
3. **Tầng 3 — File `.env`**: nạp từ đường dẫn chỉ định qua `-env-file` (hoặc `MDUI_ENV_FILE`), hoặc tự động phát hiện `.env` đặt tại thư mục gốc workspace/binary khi chạy dev.
   - **Quy tắc phân giải đường dẫn trong `.env`**: Mọi đường dẫn tương đối khai báo trong `.env` (ví dụ `MDUI_STATE_DIR=./.dev-state`) bắt buộc được phân giải tương đối theo **thư mục chứa chính file `.env` đó (`filepath.Dir(envFilePath)`)**, không bao giờ phân giải theo `os.Getwd()`.
4. **Tầng 4 — Mặc định nhận biết OS / Workspace**:
   - Thư mục Sidecar State mặc định: `filepath.Join(os.UserConfigDir(), "mdui", "state")` (ví dụ `%APPDATA%\mdui\state` trên Windows, `~/Library/Application Support/mdui/state` trên macOS, `~/.config/mdui/state` trên Linux).

#### Đặc tả biến cấu hình chuẩn (`.env.example`)

| Biến môi trường | CLI Flag tương ứng | Mặc định | Ý nghĩa vận hành |
| :--- | :--- | :--- | :--- |
| `MDUI_ENV_FILE` | `-env-file` | *(auto-discover)* | Đường dẫn tường minh tới file `.env`. |
| `MDUI_STATE_DIR` | `-state-dir` | `<UserConfigDir>/mdui/state` | Thư mục chứa SQLite Sidecar DB (`sidecar.sqlite3`) và khóa phiên. |
| `MDUI_ASSET_REL_DIR` | `-asset-rel-dir` | `assets` | Tên thư mục con tương đối cạnh file `.md` khi kéo-thả/dán ảnh mới. |
| `MDUI_AUTOSAVE_ENABLED` | `-autosave` | `false` | Bật/tắt tự động lưu mặc định khi khởi động. |
| `MDUI_AUTOSAVE_DEBOUNCE_MS` | `-autosave-debounce-ms` | `1000` | Thời gian chờ chống dội trước khi tự động ghi đĩa. |
| `MDUI_WATCHER_DEBOUNCE_MS` | `-watcher-debounce-ms` | `150` | Thời gian gom sự kiện `fsnotify` khi công cụ ngoài ghi file. |
| `MDUI_ATOMIC_RETRY_TIMEOUT_MS` | `-atomic-retry-ms` | `800` | Tổng thời gian retry `MoveFileEx` khi Windows tạm khóa file đích. |
| `MDUI_SQLITE_BUSY_TIMEOUT_MS` | `-sqlite-busy-ms` | `5000` | `PRAGMA busy_timeout` cho kết nối SQLite Sidecar. |
| `MDUI_MAX_RICH_FILE_BYTES` | `-max-rich-bytes` | `5242880` (`5 MiB`) | Ngưỡng chuyển sang chế độ ảo hóa / gợi ý Raw Editor để bảo vệ RAM. |
| `MDUI_SINGLE_INSTANCE_ID` | `-instance-id` | `com.antigravity.mdui.v1` | Định danh khóa Single-Instance của Wails v3 (cho phép tách instance khi chạy E2E test). |
| `MDUI_WINDOW_WIDTH` / `HEIGHT` | `-width` / `-height` | `1360` / `860` | Kích thước cửa sổ khởi tạo mặc định. |
| `MDUI_LOG_LEVEL` | `-log-level` | `info` | Mức log có cấu trúc (`debug`, `info`, `warn`, `error`). |

---

## 3. Ranh giới Module, Điểm nối & Giao diện (Deep Modules & Seams)

Theo nguyên lý thiết kế **Deep Modules**, hệ thống gom độ phức tạp vào 6 module sâu ở tầng Go với bề mặt giao diện tối giản:

### 3.1. `internal/mdscan` — Bộ quét AST & Nhận diện Phong cách File
- **Trách nhiệm ẩn bên trong**: Cấu hình `yuin/goldmark` (GFM table, task list, strikethrough, autolink) + parser Frontmatter dòng 1 + nhận diện GitHub Alerts / Mermaid / KaTeX + quét quy ước định dạng gốc của file (`FileStyle`) + tính toán `BlockID` ổn định và bảng tra `ByteRange{Start, End}` chính xác tới từng byte bao gồm cả dấu xuống dòng.
- **Giao diện (Interface)**:
  ```go
  package mdscan

  type ByteRange struct {
      Start int // Byte offset bắt đầu (inclusive) trên rawBytes UTF-8
      End   int // Byte offset kết thúc (exclusive) trên rawBytes UTF-8
  }

  type FileStyle struct {
      HasUTF8BOM         bool
      LineEnding         string // "\n" hoặc "\r\n" (phát hiện theo đa số dòng, mặc định theo gốc file)
      PreferredListMark  byte   // '-', '*', hoặc '+'
      PreferredFenceChar byte   // '`' hoặc '~'
      TrailingNewline    bool
  }

  type ParsedDocument struct {
      Style                   FileStyle
      Frontmatter             *FrontmatterBlock        // nil nếu không có YAML ở dòng 1
      Blocks                  []Block                  // DTO có kiểu mạnh (Heading, Paragraph, Table, List, Alert, Code, ThematicBreak, RawHTML...)
      KanbanSections          []KanbanSection          // Auto-detected Kanban columns + header/footer notes (EC-01)
      KanbanByLevel           map[int][]KanbanSection  // Explicit level overrides (H1..H4) cho Lens 3 & Inline Kanban
      StructuredSectionGroups []StructuredSectionGroup // Sibling heading groups + Key: Value attr list + body (Lens 4)
      Slides                  []SlideSegment           // Root thematic-break partitions (Lens 5, EC-02)
      RangeIndex              map[BlockID]ByteRange    // Chỉ giữ ở Go, KHÔNG serialize xuống JS
  }

  // Scan là hàm thuần khiết (pure function), không có side-effect I/O.
  func Scan(raw []byte, prev *ParsedDocument) (*ParsedDocument, error)
  ```
- **Chiến lược giữ ổn định `BlockID`**:
  - Mỗi block nhận `BlockID` dạng `<kind>:<structural_fingerprint>#<occurrence>` (kết hợp với đối chiếu `prev *ParsedDocument` theo tiền tố/hậu tố không đổi khi có truyền `prev`). Nhờ đó, khi người dùng sửa nội dung 1 block, `BlockID` của block đó và các block lân cận không bị xáo trộn, giữ nguyên focus con trỏ trên các cửa sổ đang mở.

### 3.2. `internal/mdpatch` — Bộ Serialize Phẫu thuật & Ghép Byte
- **Trách nhiệm ẩn bên trong**: Chuyển đổi một lệnh sửa có cấu trúc (`PatchOp`) thành chuỗi `[]byte` Markdown tuân thủ đúng `FileStyle` và phong cách cục bộ của chính block gốc (ví dụ: giữ nguyên comment `#` trong YAML Frontmatter, giữ độ rộng đệm cột của bảng GFM nếu bảng gốc có căn cột, giữ dấu `-` hay `*` của danh sách Kanban, giữ nguyên các dòng thụt lề con của task item khi di chuyển sang Heading khác), sau đó ghép (`splice`) vào `rawBytes` gốc.
- **Giao diện (Interface)**:
  ```go
  package mdpatch

  type PatchResult struct {
      NewBytes []byte
      Touched  []mdscan.ByteRange // Phục vụ kiểm chứng invariant chỉ chạm đúng dải byte mục tiêu
  }

  // Apply nhận rawBytes hiện thời, kết quả Scan tương ứng và một thao tác biến đổi cấp độ cấu trúc,
  // trả về mảng byte mới mà 100% các vùng ngoài phạm vi tác động được copy nguyên xi từ rawBytes.
  func Apply(raw []byte, doc *mdscan.ParsedDocument, op MutationOp) (PatchResult, error)
  ```
- **Các loại `MutationOp` hỗ trợ**:
  1. `ReplaceBlockMarkdownOp{BlockID, RawMarkdown}` (dùng cho WYSIWYG block edit, sửa YAML Frontmatter thô, Mermaid/KaTeX code edit).
  2. `PatchFrontmatterOp{Upserts, Deletions}` (dùng cho Lens 1 — thao tác trên cây `gopkg.in/yaml.v3` `yaml.Node` để bảo toàn 100% comment và thứ tự khóa).
  3. `PatchTableOp{BlockID, CellEdits, RowOps, ColOps, AlignmentOps, CommitRowOrder}` (dùng cho Lens 2 & Lens 4 chế độ bảng, bao gồm cam kết thứ tự hàng `CommitRowOrder` nguyên tử).
  4. `MoveKanbanTaskOp{TaskBlockID, TargetHeadingBlockID, TargetIndex, HeadingLevel}`, `AddKanbanTaskOp{TargetHeadingBlockID, Title, TargetIndex, HeadingLevel}`, `AddKanbanColumnOp{AfterHeadingBlockID, Level, Title}`, và `ToggleTaskOp{TaskBlockID, Checked}` (dùng cho Lens 3 & Inline Kanban — di chuyển nguyên lát cắt byte gốc của task item kèm toàn bộ cây con thụt lề của nó sang dưới danh sách của Heading đích, bảo toàn Header/Footer notes `EC-01`).
  5. `PatchAlertTypeOp{BlockID, AlertType}` (chỉ splice token `[!TYPE]` trên GitHub Alert block) & `AppendMarkdownSnippetOp{SnippetMarkdown}` (chèn snippet chuẩn vào cuối file).
  6. `PatchStructuredSectionOp{HeadingBlockID, Title, KeyValues, BodyMarkdown}` (dùng cho Lens 4 chế độ tiểu mục, bảo toàn `BoldKey` và `ListMark`).
  7. `ReorderSlidesOp{SlideOrder}`, `InsertSlideOp{AfterSlideIndex, ContentMarkdown}`, `DeleteSlideOp{SlideIndex}` (dùng cho Lens 5 — thao tác trên các phân đoạn ngăn cách bởi `ThematicBreak` cấp root, giữ nguyên BOM/YAML Frontmatter và chống biến thành Setext H2 `EC-02`).
  8. `ReplaceFullDocumentOp{RawMarkdown}` (chỉ dùng khi người dùng gõ trực tiếp trong chế độ `Raw Markdown`).

### 3.3. `internal/fsatomic` — Hệ thống File Nguyên tử & Theo dõi Thay đổi Ngoài
- **Điểm nối (Seam) & Adapters**: Đặt giao diện `FileStore` để tầng `session` chạy trên `OSAtomicStore` ở production và `MemoryAtomicStore` (có giả lập khóa file Windows & bắn sự kiện watcher nhân tạo) trong unit test.
- **Trách nhiệm ẩn bên trong `OSAtomicStore`**:
  - Chuẩn hóa đường dẫn thực (`filepath.Abs` + `filepath.EvalSymlinks` khi file tồn tại) để tránh mở trùng một file qua hai symlink/case khác nhau trên Windows/macOS.
  - Ghi nguyên tử: Tạo file tạm bằng `os.CreateTemp(filepath.Dir(target), ".mdui-tmp-*")` trên **cùng ổ đĩa/thư mục** với file đích, bảo toàn quyền file gốc (`os.Stat` mode), ghi toàn bộ `[]byte`, gọi `tmp.Sync()`, đóng descriptor, rồi thực hiện atomic replace (trên Windows dùng `windows.MoveFileEx` với `MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH` kèm vòng lặp retry backoff trong khoảng `AtomicRetryTimeout` nếu gặp `ERROR_SHARING_VIOLATION` / `ERROR_ACCESS_DENIED` tạm thời do Windows Defender hoặc Git index).
  - Theo dõi thư mục cha của file đang mở bằng `fsnotify` (theo dõi thư mục cha thay vì chỉ inode file lẻ để bắt đúng sự kiện khi VS Code / Vim / Git thực hiện atomic rename thay thế inode), kết hợp bộ lọc chống tự kích hoạt (self-write suppression) dựa trên `(WriteGeneration, LastSavedSHA256)`.

### 3.4. `internal/sidecar` — Kho Trạng thái Giao diện Ngoài Luồng
- **Điểm nối (Seam) & Adapters**: Giao diện `StateStore` với `SQLiteStore` (`modernc.org/sqlite`, thuần Go, không CGO) cho production và `MemoryStateStore` cho kiểm thử nhanh.
- **Giao diện (Interface)**:
  ```go
  package sidecar

  type DocumentUIState struct {
      CanonicalPath   string
      LastContentHash string                    // SHA-256 hex để phát hiện drift khi file bị sửa ngoài
      ActiveLens      LensKind                  // wysiwyg | kanban | datagrid | cards | slides | raw
      SectionLenses   map[string]string         // Anchor ("table#0", "kanban#0") -> inline lens override ("datagrid" | "cards" | "kanban")
      KanbanHeadingLv int                       // 0 = auto, hoặc 1..6
      GridViews       map[string]GridViewConfig // Table anchor -> sort/filter/hidden cols (chỉ ở tầng View)
      CardViews       map[string]CardViewConfig // Card source anchor ("table#0" | "sections#0") -> searchQuery + attributeFilters (chỉ ở tầng View)
      ScratchNotes    []ScratchNote             // Ghi chú nháp UI cá nhân không ghi vào .md
      UpdatedAt       time.Time
  }

  type StateStore interface {
      Get(ctx context.Context, canonicalPath string) (*DocumentUIState, error)
      Save(ctx context.Context, state DocumentUIState) error
      Relocate(ctx context.Context, oldCanonicalPath, newCanonicalPath string) error
  }
  ```

### 3.5. `internal/session` — Bộ Điều phối Phiên Tài liệu & Đồng bộ Đa cửa sổ
- **Trách nhiệm ẩn bên trong**:
  - Giữ tối đa **1 `DocumentSession` duy nhất trong RAM** cho mỗi `CanonicalPath` dù file đó đang được mở trên $N$ Tab hay $M$ Cửa sổ Wails v3 khác nhau.
  - Tuần tự hóa mọi thao tác đọc/biến đổi/lưu trên cùng một phiên bằng `sync.Mutex` cấp phiên (không khóa chéo các file khác nhau), quản lý bộ đếm `Revision uint64` tăng đơn điệu, hàng đợi Undo/Redo dựa trên snapshot `[]byte` nhẹ, hẹn giờ Auto-save debounce, và phát sự kiện đồng bộ qua giao diện `EventBroadcaster` (adapter sang `app.Event.Emit` của Wails v3).
- **Giao diện (Interface)**:
  ```go
  package session

  type Manager interface {
      Open(ctx context.Context, path string, subscriberWindowID string) (*SessionViewDTO, error)
      ApplyMutation(ctx context.Context, sessionID string, baseRev uint64, op mdpatch.MutationOp) (*SessionViewDTO, error)
      UpdateUIState(ctx context.Context, sessionID string, patch sidecar.UIStatePatch) (*sidecar.DocumentUIState, error)
      Save(ctx context.Context, sessionID string) (*SaveReceiptDTO, error)
      SetAutoSave(ctx context.Context, sessionID string, enabled bool) error
      ResolveExternalConflict(ctx context.Context, sessionID string, action ConflictAction) (*SessionViewDTO, *DiffPayload, error)
      Undo(ctx context.Context, sessionID string) (*SessionViewDTO, error)
      Redo(ctx context.Context, sessionID string) (*SessionViewDTO, error)
      AllowedRootsForSession(sessionID string) ([]string, bool)
      RegisterWorkspaceRoot(sessionID string, rootDir string) error
      SessionDir(sessionID string) (string, bool)
      CloseSubscriber(ctx context.Context, sessionID string, subscriberWindowID string) error
      CloseAll(ctx context.Context) error
  }
  ```
- **Điều phối đa cửa sổ & vòng đời file trên `*DocumentSessionManager`**:
  - `CloseWindowSubscribers(ctx, windowID)`: Gỡ `windowID` khỏi mọi phiên đang mở khi cửa sổ đóng; các phiên còn subscriber khác phát sự kiện `"session:subscribers"` kèm `SubscriberCount` mới, còn phiên hết subscriber sẽ dừng watcher và đóng sạch.
  - `RelocateOpenSession(ctx, oldPath, renameFn)`: Tạm dừng watcher cũ khi đổi tên file qua Sidebar để tránh race `"session:orphaned"`, cập nhật `canonicalPath` / `byPath` / Sidecar, giữ nguyên bản nháp `dirty` trong RAM và phát `"session:updated"`.
  - `CloseOpenSessionForDelete(ctx, path, deleteFn)`: Chặn xóa bằng `ErrDirtySessionActive` nếu phiên đang `dirty`; nếu sạch, đóng/gỡ phiên trước khi xóa đĩa và phát `"session:closed"`.

### 3.6. `internal/assetserver` & `internal/workspace` — Tài nguyên Cục bộ & Cây Thư mục
- **`internal/assetserver`**: Cung cấp `http.Handler` gắn vào `AssetServer.Middleware` của Wails v3 tại tiền tố `/__local_asset__`.
  - Nhận query `?session=<sessionID>&rel=<urlEncodedRelPath>`.
  - Tra cứu thư mục cha đã xác thực của `sessionID` (và thư mục gốc `WorkspaceRoot` đã đăng ký qua `SessionService.RegisterWorkspaceRoot` nếu đang mở Folder Workspace).
  - Phân giải `target := filepath.Clean(filepath.Join(docDir, relPath))` kết hợp `filepath.EvalSymlinks(target)`. Chỉ cho phép đọc file nếu `target` nằm bên trong `AllowedRoots` của phiên đang mở và có phần mở rộng thuộc danh sách media an toàn (`.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.svg`, `.avif`, `.bmp`). Với `.svg`, gắn header `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` để triệt tiêu vector thực thi script trong ảnh SVG.
- **`internal/workspace`**: Quét cây thư mục có tôn trọng danh sách loại trừ; thực hiện `ImportDroppedMedia(sessionDir, assetRelDir, externalFilePaths)` khi nhận `WindowFilesDropped` và `SaveClipboardImage(sessionDir, assetRelDir, imageBytes, ext, now)` (kiểm tra magic bytes PNG/JPEG/WebP/GIF, giới hạn `MaxClipboardImageBytes = 25 MiB`, chống ghi đè bằng `O_CREATE|O_EXCL`) khi dán ảnh Clipboard, trả về chuỗi đường dẫn POSIX tương đối (`./assets/...`).
  - **OS Recycle Bin / Trash (`TrashMover` seam)**: `DeleteFile(rootDir, relPath)` ủy quyền cho `DeleteFileWithTrash(rootDir, relPath, OSTrashMover{})` sau khi xác thực containment (ngăn chặn xóa ngoài workspace root). Trên Windows, `OSTrashMover` gọi thuần Go `SHFileOperationW` (`shell32.dll` qua `golang.org/x/sys/windows`, `FO_DELETE | FOF_ALLOWUNDO | FOF_NOCONFIRMATION | FOF_SILENT | FOF_NOERRORUI`, `CGO_ENABLED=0`); trên macOS di chuyển an toàn vào `~/.Trash`; trên Linux tuân theo chuẩn FreeDesktop Trash (`$XDG_DATA_HOME/Trash`). Đơn vị kiểm thử có thể inject mock `TrashMover` để tránh làm bẩn Thùng rác của máy chủ.

### 3.7. `internal/wailsapi` — Lớp Dịch vụ Typed RPC & Event Bus (Wails v3)
- **`SessionService`**:
  - Vòng đời & đồng bộ phiên: `OpenFile(ctx, path, windowID)`, `CloseTab(ctx, sessionID, windowID)`, `RegisterWorkspaceRoot(ctx, sessionID, rootDir)`, `UpdateUIState(ctx, sessionID, patch)`, `Save(ctx, sessionID)`, `SetAutoSave(ctx, sessionID, enabled)`, `ResolveExternalConflict(ctx, sessionID, action)`, `Undo(ctx, sessionID)`, `Redo(ctx, sessionID)`.
  - Biến đổi toàn văn & phẫu thuật theo `BlockID`:
    - `ReplaceRawMarkdown(ctx, sessionID, baseRev, rawMarkdown)`
    - `ReplaceBlockMarkdown(ctx, sessionID, baseRev, blockID, rawMarkdown)`
    - `PatchFrontmatter(ctx, sessionID, baseRev, req FrontmatterPatchRequest)` (hỗ trợ `string`, `number`, `bool`, `date`, `list`, `raw_yaml`, `null`)
    - `PatchTable(ctx, sessionID, baseRev, req TablePatchRequest)` (`cellEdits`, `rowOps`, `colOps`, `alignmentOps`, `commitRowOrder`)
    - `ToggleTask(ctx, sessionID, baseRev, taskBlockID, checked)`
    - `MoveKanbanTask(ctx, sessionID, baseRev, req KanbanMoveRequest)`
    - `AddKanbanTask(ctx, sessionID, baseRev, req KanbanAddTaskRequest)`
    - `AddKanbanColumn(ctx, sessionID, baseRev, req KanbanAddColumnRequest)`
    - `PatchStructuredSection(ctx, sessionID, baseRev, req StructuredSectionPatchRequest)`
    - `ReorderSlides(ctx, sessionID, baseRev, slideOrder)`
    - `InsertSlide(ctx, sessionID, baseRev, req SlideInsertRequest)`
    - `DeleteSlide(ctx, sessionID, baseRev, slideIndex)`
    - `ChangeAlertType(ctx, sessionID, baseRev, blockID, alertType)` (`NOTE` | `TIP` | `IMPORTANT` | `WARNING` | `CAUTION`)
    - `AppendTemplate(ctx, sessionID, baseRev, snippetMarkdown)`
- **`WorkspaceService`**:
  - `GetStartupPaths(ctx)`, `OpenWorkspace(ctx, dirPath)`, `GetTree(ctx, rootDir, filter)`, `CreateFile(ctx, rootDir, relPath)`, `RenameFile(ctx, rootDir, oldRelPath, newRelPath)` (phối hợp `SessionPathRelocator` + `sidecar.Relocate`), `DeleteFile(ctx, rootDir, relPath)` (phối hợp `SessionDeleteCoordinator` + `workspace.DeleteFileWithTrash` chuyển vào OS Trash), `ImportDroppedMedia(ctx, sessionID, externalPaths)`, `PasteClipboardImage(ctx, sessionID, base64Data, mimeType)`, `ListRecent(ctx, limit)`, `PickMarkdownFile(ctx)`, `PickWorkspaceFolder(ctx)`.
- **`WindowService`**:
  - `OpenSplitWindow(ctx, req SplitWindowRequest) (string, error)`: Lưu payload khởi tạo idempotent theo `windowID` và mở cửa sổ Wails phụ tại `/?windowId=<id>` với listener `WindowFilesDropped` gắn `TargetWindowID` và `WindowClosing` dọn dẹp qua `WindowSubscriberCleaner`.
  - `GetWindowBootstrap(ctx, windowID) (*WindowBootstrapDTO, error)`: Đọc idempotent cấu hình `CanonicalPath`, `InitialLens`, `WorkspaceRoot` cho cửa sổ phụ (trả `nil` với `"win-main"` hoặc ID không tồn tại).
- **Hợp đồng Sự kiện Runtime (`WailsBroadcaster` / `Events.On`)**:
  - Sự kiện phiên (`SessionEvent`): `"session:updated"` (đồng bộ mutation, đổi tên hoặc subscriber tăng/giảm qua `Open`/`CloseSubscriber`), `"session:subscribers"` (cập nhật `SubscriberCount` khi một cửa sổ đóng qua `CloseWindowSubscribers`), `"session:closed"` (đóng tab sạch trên mọi cửa sổ khi file sạch bị xóa từ Workspace), `"session:saved"`, `"session:reloaded"`, `"session:conflict"`, `"session:orphaned"`.
  - Sự kiện cửa sổ (`PathsEvent{Paths, TargetWindowID}`): `"app:open-paths"` và `"window:files-dropped"` định tuyến theo `TargetWindowID` (`"win-main"` hoặc `"win-<hex>"`) để không kích hoạt nhầm các cửa sổ khác.

---

## 4. Luồng Dữ liệu Chi tiết (End-to-End Data Flows)

### 4.1. Luồng Khởi động & Single-Instance Routing
1. Người dùng mở ứng dụng (hoặc double-click `roadmap.md` trong Explorer).
2. `cmd/mdui/main.go` gọi `config.Load(os.Args[1:], os.Environ())`.
3. Khởi tạo `application.New` của Wails v3 với `SingleInstanceOptions{UniqueID: cfg.SingleInstanceID, OnSecondInstanceLaunch: ...}`.
4. **Nếu đã có instance chính đang chạy**: Wails v3 tự động gửi `SecondInstanceData{Args, WorkingDirectory}` sang instance chính rồi kết thúc tiến trình thứ hai ngay lập tức (không chạm tới SQLite Sidecar). Instance chính phân giải đường dẫn file từ `SecondInstanceData`, gọi `sessionMgr.Open(...)` và focus tab hiện có hoặc mở tab/cửa sổ mới.
5. **Nếu là instance đầu tiên**: Mở kết nối `SQLiteStore` (bật `PRAGMA journal_mode=WAL; PRAGMA busy_timeout=...; PRAGMA foreign_keys=ON;`), khởi tạo `DocumentSessionManager`, đăng ký `AssetServer` middleware, gắn listener `events.Common.WindowFilesDropped` trên cửa sổ, và mở tài liệu ban đầu (nếu có truyền qua CLI).

### 4.2. Luồng Nạp File, Biên tập Đa Cửa sổ & Ghép Byte Phẫu thuật

```mermaid
sequenceDiagram
    participant WinA as Window 1 (WYSIWYG)
    participant WinB as Window 2 (Kanban Lens)
    participant Sess as Go DocumentSessionManager
    participant Patch as internal/mdpatch + mdscan
    participant Disk as internal/fsatomic (Disk)

    WinB->>Sess: ApplyMutation(sessionID, rev=4, MoveKanbanTaskOp{TaskID, TargetH2, Idx})
    Sess->>Patch: mdpatch.Apply(currentBytes, parsedDoc, op)
    Note over Patch: Giữ nguyên 100% lát cắt []byte ngoài vùng Task & Heading đích.<br/>Dùng đúng LF/CRLF và dấu '-'/'*' của file gốc.
    Patch-->>Sess: newBytes []byte (dirty = true)
    Sess->>Patch: mdscan.Scan(newBytes, prevParsedDoc)
    Patch-->>Sess: newParsedDoc (với BlockID ổn định, rev = 5)
    Sess-->>WinB: Return SessionViewDTO (rev=5, dirty=true)
    Sess-->>WinA: app.Event.Emit("session:updated", {sessionID, rev=5, dirty=true, blocks...})
    Note over WinA,WinB: Cả 2 cửa sổ đồng bộ tức thời trong RAM trước khi lưu đĩa.
    WinA->>Sess: Save(sessionID) [Ctrl+S]
    Sess->>Disk: AtomicWrite(canonicalPath, currentBytes)
    Note over Disk: Write .mdui-tmp-* -> fsync -> MoveFileEx retry<br/>Ghi nhận LastSavedSHA256 để bỏ qua sự kiện fsnotify tự sinh.
    Disk-->>Sess: WriteReceipt (SHA-256, mtime)
    Sess-->>WinA: Emit("session:saved", {sessionID, rev=5, dirty=false})
    Sess-->>WinB: Emit("session:saved", {sessionID, rev=5, dirty=false})
```

### 4.3. Luồng Phát hiện Thay đổi Ngoài & Giải quyết Xung đột
1. Công cụ ngoài (`git pull` hoặc VS Code) ghi đè file `.md` trên đĩa.
2. `fsatomic.Watcher` gom các sự kiện `fsnotify` trong khoảng `WatcherDebounceMs` (`150ms`), đọc lại mảng `diskBytes` và tính `diskSHA256`.
3. Nếu `diskSHA256 == session.LastSavedSHA256`: đây là sự kiện dội lại từ chính lần lưu của ứng dụng (hoặc thao tác `touch` không đổi nội dung) $\rightarrow$ bỏ qua.
4. Nếu `diskSHA256 != session.LastSavedSHA256`:
   - **Trường hợp `session.Dirty == false`**: Tự động thay `currentBytes = diskBytes`, chạy `mdscan.Scan`, đối chiếu `sidecar.DocumentUIState` (loại bỏ filter/sort cũ nếu cột không còn tồn tại), tăng `Revision` và phát sự kiện `"session:reloaded"` tới mọi cửa sổ.
   - **Trường hợp `session.Dirty == true`**: Giữ nguyên `currentBytes` trong RAM, lưu bản chụp `externalBytes = diskBytes` vào trạng thái xung đột của phiên và phát sự kiện `"session:conflict"` để UI hiển thị 3 hành động:
     - `ReloadFromDisk`: nhận `externalBytes`, xóa cờ `dirty`.
     - `OverwriteDisk`: ghi nguyên tử `currentBytes` đè lên đĩa, cập nhật `LastSavedSHA256`.
     - `InspectDiff`: gửi cặp `(string(externalBytes), string(currentBytes))` xuống trình xem Diff trên Frontend trước khi người dùng chốt phương án.

---

## 5. Thiết kế Lưu trữ & Lược đồ Sidecar SQLite

File cơ sở dữ liệu đặt tại `<MDUI_STATE_DIR>/sidecar.sqlite3`, khởi tạo tự động bằng migration nhúng sẵn (`embed.FS`), chạy ở chế độ `WAL` (`Write-Ahead Logging`):

```sql
-- 001_init.sql + 002_card_views.sql
CREATE TABLE IF NOT EXISTS document_ui_states (
    canonical_path      TEXT PRIMARY KEY,
    last_content_hash   TEXT NOT NULL,
    active_lens         TEXT NOT NULL DEFAULT 'wysiwyg',
    kanban_heading_lv   INTEGER NOT NULL DEFAULT 0,
    section_lenses_json TEXT NOT NULL DEFAULT '{}',
    grid_views_json     TEXT NOT NULL DEFAULT '{}',
    card_views_json     TEXT NOT NULL DEFAULT '{}', -- Bổ sung ở migration 002_card_views.sql
    updated_at_unix_ms  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS document_scratch_notes (
    note_id           TEXT PRIMARY KEY,
    canonical_path    TEXT NOT NULL REFERENCES document_ui_states(canonical_path) ON DELETE CASCADE,
    block_anchor      TEXT NOT NULL DEFAULT '',
    note_text         TEXT NOT NULL,
    created_at_unix_ms INTEGER NOT NULL,
    updated_at_unix_ms INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_scratch_notes_path
    ON document_scratch_notes(canonical_path);

CREATE TABLE IF NOT EXISTS recent_workspaces (
    canonical_path     TEXT PRIMARY KEY,
    entry_kind         TEXT NOT NULL CHECK (entry_kind IN ('file', 'folder')),
    last_opened_unix_ms INTEGER NOT NULL
);
```

- **Cơ chế đối phó lệch dữ liệu (Drift Reconciliation)**: Khi mở file mà `SHA-256(rawBytes) != last_content_hash`, tầng `session` vẫn khôi phục `active_lens` và `kanban_heading_lv`, nhưng chạy `sidecar.ReconcileWithDocument` trên `grid_views_json`, `card_views_json` (`002_card_views.sql`), và `section_lenses_json` với `DocumentSchema` mới (`Tables` và `SectionAttrs`): mọi quy tắc filter/sort/attribute-filter tham chiếu đến bảng, tiểu mục, hoặc tên cột/thuộc tính đã bị xóa ngoài IDE sẽ được cắt bỏ an toàn (trong khi giữ nguyên `searchQuery` nếu nguồn dữ liệu vẫn còn) trước khi trả DTO xuống Frontend.

---

## 6. Architecture Decision Records (ADRs) & Phân tích Đánh đổi

Chỉ ghi nhận các quyết định kiến trúc có chi phí đảo ngược cao, dễ gây thắc mắc nếu thiếu ngữ cảnh và là kết quả của sự đánh đổi kỹ thuật thực tế.

### ADR-0001: Đặt Nguồn Sự thật `[]byte` ở Go và Giao tiếp qua `BlockID` (Cấm Chia sẻ Offset Go $\leftrightarrow$ JS)
- **Ngữ cảnh & Quyết định**: Go xử lý chuỗi theo mảng byte **UTF-8** (1 ký tự tiếng Việt có dấu như `ệ` chiếm 3 byte; Emoji tổ hợp ZWJ có thể chiếm 11–25 byte), trong khi chuỗi JavaScript/ProseMirror/CodeMirror đánh chỉ mục theo code unit **UTF-16**. Chúng tôi quyết định giữ toàn bộ mảng `rawBytes []byte` cùng bảng `ByteRange` độc quyền trong tiến trình Go; giao diện IPC giữa Go và TypeScript chỉ trao đổi các lệnh biến đổi gắn với `BlockID` định danh logic và nội dung chuỗi của riêng block đó.
- **Phương án đã cân nhắc & Loại bỏ**:
  - *Chia sẻ byte/character offset giữa Go và Frontend*: Đòi hỏi bảng quy đổi UTF-8 $\leftrightarrow$ UTF-16 liên tục sau mỗi lần gõ phím; chỉ một lỗi lệch `CRLF` hoặc surrogate pair sẽ cắt vỡ ký tự tiếng Việt/Emoji và làm hỏng dữ liệu file gốc.
  - *Đặt toàn bộ AST & Serializer trên JavaScript*: Phải truyền toàn bộ file lớn qua cầu IPC mỗi lần đọc/lưu và mất lợi thế kiểm soát I/O nguyên tử, luồng quét song song tốc độ cao của Go.
- **Hệ quả**: Không bao giờ xảy ra lỗi cắt giữa rune UTF-8. Đổi lại, Go phải duy trì thuật toán gán `BlockID` ổn định giữa các lần `Scan` liên tiếp để UI không mất trạng thái focus.

### ADR-0002: Kiến trúc Kép `goldmark` AST Scanner + Custom `mdpatch` Block Serializer Thay vì Pretty-Print Toàn Cây AST
- **Ngữ cảnh & Quyết định**: Các thư viện format Markdown toàn cục (như Remark stringify hay Prettier) parse toàn bộ tài liệu thành AST rồi in lại từ đầu, vô tình chuẩn hóa mọi dấu `*` thành `-`, đổi khoảng cách cột ở các bảng không sửa, xóa dòng trống thừa và tạo `git diff` trên hàng trăm dòng không liên quan. Vì `yuin/goldmark` là parser chuẩn CommonMark/GFM cực nhanh nhưng chỉ thiết kế một chiều (Markdown $\rightarrow$ AST/HTML) và lưu chính xác tọa độ byte (`segment.Start`, `segment.Stop`) của từng node, chúng tôi kết hợp `goldmark` làm **bộ định vị chỉ đọc (`internal/mdscan`)** với một **bộ serialize cục bộ (`internal/mdpatch`)** chỉ viết lại đúng các block bị đánh dấu sửa rồi ghép với các lát cắt `rawBytes[Start:End]` nguyên bản.
- **Phương án đã cân nhắc & Loại bỏ**:
  - *Viết lại toàn bộ file từ AST mỗi khi lưu*: Dễ lập trình hơn nhưng vi phạm trực tiếp bất biến **Surgical Source-Range Patching (`Git-diff friendly`)** và làm mất các cú pháp HTML/mở rộng mà AST chuẩn không mô hình hóa hết.
- **Hệ quả**: Bảo toàn 100% byte của mọi vùng không chỉnh sửa. Đổi lại, `internal/mdpatch` phải được kiểm thử kỹ lưỡng cho từng phép biến đổi (bảng GFM, YAML `yaml.Node`, di chuyển cây con Kanban, hoán đổi phân đoạn Slide) bằng bộ test round-trip đa dạng.

### ADR-0003: Lưu Trạng thái UI Ngoài Luồng bằng `modernc.org/sqlite` (Thuần Go, Không CGO)
- **Ngữ cảnh & Quyết định**: Để thực thi bất biến **100% Pure Markdown** mà vẫn nhớ được Lens đang mở, cấu hình sort/filter của từng bảng và ghi chú nháp UI qua nhiều phiên làm việc, chúng tôi lưu toàn bộ trạng thái này trong SQLite tại thư mục cấu hình ứng dụng, sử dụng driver thuần Go `modernc.org/sqlite`.
- **Phương án đã cân nhắc & Loại bỏ**:
  - *Chèn HTML comment `<!-- mdui:... -->` vào cuối file `.md`*: Dễ đi theo file nhưng làm bẩn tài liệu và gây xung đột khi làm việc nhóm trên Git.
  - *Đặt file `.mdui.json` cạnh file `.md` trong thư mục dự án của người dùng*: Làm bẩn `git status` của người dùng nếu họ chưa cấu hình `.gitignore`.
  - *Dùng `mattn/go-sqlite3` (CGO)*: Phức tạp hóa toolchain cross-compile C compiler trên Windows/macOS/Linux khi đóng gói binary Wails v3.
- **Hệ quả**: Build thuần Go (`CGO_ENABLED=0` cho phần lưu trữ), triển khai gọn nhẹ một file thực thi. Nhược điểm duy nhất là nếu người dùng đổi tên/di chuyển file `.md` bằng Explorer bên ngoài khi ứng dụng đang tắt, cấu hình filter tạm của file đó sẽ khởi tạo lại về mặc định (chấp nhận được vì dữ liệu thật nằm hoàn toàn trong file `.md`).

### ADR-0004: Tiến trình Đơn (`Single-Instance`) Kèm Đồng bộ Đa Cửa sổ qua Wails v3 Event Bus
- **Ngữ cảnh & Quyết định**: Kích hoạt `SingleInstanceOptions` của Wails v3 để mọi thao tác mở file từ CLI/Explorer đều quy về một tiến trình Go duy nhất; hỗ trợ mở nhiều cửa sổ (`app.Window.NewWithOptions`) cùng tham chiếu tới một `DocumentSession` trong RAM và đồng bộ qua `app.Event.Emit`.
- **Phương án đã cân nhắc & Loại bỏ**:
  - *Mỗi cửa sổ là một tiến trình OS độc lập*: Tốn gấp bội bộ nhớ runtime, tranh chấp ghi trên cùng SQLite Sidecar và không thể đồng bộ Dual-Lens (ví dụ cửa sổ WYSIWYG + cửa sổ Kanban) ngay trong RAM trước khi bấm Lưu xuống đĩa.
- **Hệ quả**: Hỗ trợ **Multi-Window Dual-Lens Live Sync** với độ trễ dưới một khung hình mà không cần ghi file tạm trung gian xuống ổ cứng. Khi chạy kiểm thử tích hợp song song, test harness truyền `-instance-id` riêng biệt để cô lập từng tiến trình test.

### ADR-0005: Stream Tài nguyên Ảnh Tương đối qua Sandboxed HTTP Middleware Thay vì Base64 IPC
- **Ngữ cảnh & Quyết định**: Tài liệu kỹ thuật thường nhúng hàng chục ảnh độ phân giải cao theo đường dẫn tương đối (`./assets/arch.png`). Thay vì đọc ảnh sang chuỗi Base64 gửi qua cầu RPC JSON tới WebView, chúng tôi gắn `internal/assetserver` trực tiếp vào HTTP `AssetServer` nội bộ của Wails v3 (`/__local_asset__?session=<id>&rel=<path>`).
- **Phương án đã cân nhắc & Loại bỏ**:
  - *Encode Base64 qua Wails Binding*: Tăng kích thước payload thêm ~33%, ngốn RAM heap ở cả Go lẫn V8/WebKit và gây giật khung hình khi cuộn tài liệu dài.
  - *Mở quyền truy cập `file://` tự do cho toàn ổ đĩa trên WebView*: Rủi ro bảo mật nghiêm trọng nếu người dùng mở một file `.md` tải từ ngoài có gài mã độc đọc file nhạy cảm trên máy.
- **Hệ quả**: Trình duyệt WebView tận dụng được streaming nhị phân, HTTP caching và lazy-loading ảnh tự nhiên, trong khi Go kiểm soát chặt chẽ danh sách thư mục gốc được phép đọc (`AllowedRoots`) của các phiên đang mở.

### ADR-0006: Ghi Nguyên tử Cùng Thư mục Kèm Vòng lặp Retry Windows `MoveFileEx` & Khử Dội Watcher theo SHA-256
- **Ngữ cảnh & Quyết định**: Trên Windows, các trình quét virus (Windows Defender), dịch vụ đánh chỉ mục tìm kiếm hoặc Git background status thường giữ handle đọc ngắn hạn trên file `.md`, khiến lệnh rename tức thời đôi khi thất bại với lỗi `Access Denied` / `Sharing Violation`. Đồng thời, việc ghi file sẽ kích hoạt ngược lại `fsnotify` của chính ứng dụng. Chúng tôi quyết định: (1) luôn tạo file tạm ngay trong cùng thư mục với file đích để đảm bảo cùng volume filesystem, `fsync` đầy đủ rồi gọi `MoveFileEx` kèm retry ngắn có backoff (tổng tối đa `MDUI_ATOMIC_RETRY_TIMEOUT_MS`); (2) lưu `LastSavedSHA256` ngay trước khi hoàn tất thao tác lưu để `Watcher` đối chiếu nội dung thực tế thay vì dựa vào cờ thời gian mù quáng.
- **Hệ quả**: Loại bỏ hoàn toàn nguy cơ mất dữ liệu (file 0-byte) khi sập nguồn và loại bỏ cảnh báo xung đột giả (false-positive conflict dialog) khi lưu file trên Windows.

---

## 7. Chiến lược Kiểm thử, Quản trị Build & Xác minh Thực thi Sống

### 7.1. Quản trị Phiên bản Wails v3 (`Taskfile.yml` & Version Pinning)
- Wails v3 yêu cầu sự tương thích chặt chẽ giữa thư viện runtime `github.com/wailsapp/wails/v3` trong `go.mod` và công cụ CLI `wails3` dùng để sinh mã TypeScript bindings (`wails3 generate bindings`).
- `Taskfile.yml` định nghĩa biến `WAILS_VERSION` cố định và một task tiền kiểm (`task check:wails-version`) đối chiếu phiên bản trong `go.mod` với `wails3 version` (hoặc gọi trực tiếp `go run github.com/wailsapp/wails/v3/cmd/wails3@${WAILS_VERSION}`) trước khi build và sinh bindings.

### 7.2. Kiểm thử Đơn vị & Điểm nối (Seam & Table-Driven Testing)
- **Không dùng đường dẫn `../` dễ gãy trong test**: Package `internal/testutil` cung cấp hàm `RepoRoot(t testing.TB) string` (định vị thư mục chứa `go.mod` từ lên trên) để nạp các bộ fixture Markdown thực tế tại `testdata/fixtures/`.
- **Bộ kiểm thử bất biến `mdscan` + `mdpatch`**:
  1. *Identity Round-Trip*: Quét file phức tạp và lưu không biến đổi $\rightarrow$ `bytes.Equal(out, in) == true`.
  2. *Byte-Range Locality*: Thực hiện từng phép sửa trên 5 Lenses $\rightarrow$ mọi byte nằm ngoài `Touched` range phải khớp từng vị trí với mảng byte ban đầu; kiểm chứng trên tiếng Việt NFC & NFD, Emoji ZWJ, bảng GFM lệch cột, hỗn hợp `CRLF`/`LF` và danh sách trộn `-`/`*`.
  3. *Concurrency & Conflict State Machine*: Dùng `MemoryAtomicStore` + `MemoryStateStore` kiểm thử kịch bản 2 cửa sổ sửa liên tiếp kết hợp sự kiện sửa file từ bên ngoài mà không cần phụ thuộc tốc độ ổ cứng thật.

### 7.3. Kiểm chứng Entrypoint Sống (Live Entrypoint Smoke Verification — Bắt buộc)
Vượt qua `go test ./...` và `go build` chưa đủ điều kiện nghiệm thu khi thay đổi `cmd/mdui`, `internal/config`, `internal/sidecar`, hoặc `internal/fsatomic`. Quy trình nghiệm thu bắt buộc chạy thực tế binary từ thư mục gốc dự án:
1. **Kiểm tra cấu hình mặc định & `.env.example`**:
   - Copy `.env.example` sang file môi trường kiểm thử tạm, chạy `mdui -env-file <path> -smoke-check ./testdata/fixtures/sample-full.md`.
   - Cờ `-smoke-check` đi qua **đúng toàn bộ đường dẫn khởi tạo thật của `cmd/mdui/main.go`**: phân giải `config.Config`, tạo thư mục state, mở và migrate `sidecar.sqlite3` thực tế, khởi tạo `OSAtomicStore` + `fsnotify` watcher, nạp file mẫu qua `DocumentSessionManager`, kiểm tra Asset Middleware phản hồi `200 OK` cho ảnh hợp lệ và `403 Forbidden` cho đường dẫn `../` vượt biên, sau đó đóng sạch tài nguyên với mã thoát `0`.
2. **Kiểm tra GUI thực tế trên hệ điều hành**:
   - Khởi chạy ứng dụng thật từ gốc module (`task run` hoặc `./bin/mdui`), mở file `.md` mẫu, kiểm chứng mở lần 2 qua CLI gộp đúng vào cửa sổ đang chạy (Single-Instance), bấm `Ctrl+S` và chạy `git diff` xác nhận chỉ đúng dòng vừa sửa thay đổi.
