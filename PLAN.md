# Kế hoạch Triển khai Giai đoạn 1 (PLAN.md)

- **Hệ thống**: Markdown Visual & Structured UI Editor (`mdui`)
- **Phạm vi**: Giai đoạn 1 — Nền tảng Wails v3 & Go Lossless Session Engine (MVP Core)
- **Tài liệu tham chiếu**: [brief.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/brief.md), [PRD.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md), [ARCHITECTURE.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/ARCHITECTURE.md), [DESIGN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/DESIGN.md)
- **Module Go**: `github.com/antigravity/mdui` (`go 1.26.0`) | **Shell**: Wails v3 (`v3.0.0`, pin cứng)

---

## 1. Mục tiêu & Phạm vi Giai đoạn 1

### 1.1. Mục tiêu kỹ thuật cốt lõi
Ánh xạ trực tiếp tới [PRD.md §7](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md) (Giai đoạn 1) và 3 bất biến sản phẩm:

| Bất biến | Cam kết kiểm chứng được trong Giai đoạn 1 | Module chịu trách nhiệm |
| :--- | :--- | :--- |
| **I1 — 100% Pure Markdown** | Không ghi comment cấu hình (`<!-- ... -->`), HTML ẩn hay metadata UI vào file `.md`. Toàn bộ `ActiveLens`, `KanbanHeadingLv`, `GridViews`, `ScratchNotes`, `RecentWorkspaces` nằm trong SQLite Sidecar ngoài thư mục người dùng. | `internal/sidecar`, `internal/session`, `internal/mdpatch` |
| **I2 — Surgical Source-Range Patching** | `No-op Save` cho `SHA-256` trùng khớp 100% bản gốc. Mọi phép patch cấu trúc chỉ thay đổi byte nằm trong `Touched []ByteRange`; 100% byte ngoài vùng tác động giữ nguyên nguyên bản (`LF`/`CRLF`, BOM, `-`/`*`/`+`, khoảng trắng, dòng trống, căn lề bảng). | `internal/mdscan`, `internal/mdpatch`, `internal/fsatomic` |
| **I3 — Bi-directional Structural Mapping** | Xây dựng sẵn toàn bộ các primitive biến đổi tất định ở tầng Go (`PatchFrontmatterOp`, `PatchTableOp`, `ToggleTaskOp`, `MoveKanbanTaskOp`, `ReplaceBlockMarkdownOp`, `ReplaceFullDocumentOp`) và khóa bằng bộ test bất biến trước khi gắn UI Lenses ở Giai đoạn 2–3. | `internal/mdscan`, `internal/mdpatch` |

### 1.2. Hạng mục trong phạm vi (In-Scope Phase 1)
1. **Bootstrap & Runtime Config (`M1.0`)**: Git repo, `.gitignore`, `.env.example` (13 biến), `go.mod` (`go 1.26.0`), `Taskfile.yml` (pin `wails3 v3.0.0`), `internal/testutil`, `internal/config` (4 tầng ưu tiên), `cmd/mdui` baseline `-smoke-check`.
2. **AST Scanner & Surgical Patch Engine (`M1.1`, `M1.2`)**: `goldmark` GFM + Line-1 YAML Frontmatter + `FileStyle` + `BlockID` ổn định + `ByteRange` + các primitive `mdpatch` (kèm `yaml.Node` bảo toàn comment YAML).
3. **Atomic FS, Watcher & SQLite Sidecar (`M1.3`, `M1.4`)**: `FileStore` seam (`OSAtomicStore` + `MemoryAtomicStore`, Windows `MoveFileEx` retry, parent-dir `fsnotify` debounce + self-write suppression theo `LastSavedSHA256`), `StateStore` seam (`modernc.org/sqlite` WAL + embedded migrations + `busy_timeout` + `MemoryStateStore` + drift metadata).
4. **Core Services (`M1.5`)**: `DocumentSessionManager` (1 phiên RAM / `CanonicalPath`, per-session mutex, monotonic `Revision`, Undo/Redo, Auto-save debounce, conflict state machine `Reload`/`Overwrite`/`Diff`, `EventBroadcaster`), `internal/workspace` (cây thư mục `.md` + import ảnh kéo-thả), `internal/assetserver` (`/__local_asset__` chống Path Traversal + SVG CSP).
5. **Wails v3 Shell & Raw Editor (`M1.6`)**: `internal/wailsapi`, `cmd/mdui` Wails v3 (`SingleInstanceOptions`, `WindowFilesDropped`, `wails3 generate bindings`), React + TS + Vite shell (Folder Sidebar, Tab Bar, View Switcher, Conflict Banner, Status Bar, CodeMirror 6 Raw Markdown editor).
6. **Exit Gate & Live Smoke (`M1.7`)**: Pass `go test ./...`, `-smoke-check` đầy đủ pipeline với `.env.example`, khởi chạy GUI desktop thật, kiểm chứng single-instance handoff, xung đột sửa ngoài và `git diff` locality.

### 1.3. Ngoài phạm vi Giai đoạn 1 (Hoãn sang Giai đoạn 2 / 3)
| Hạng mục | Chuyển sang | Ghi chú |
| :--- | :--- | :--- |
| Trình soạn thảo WYSIWYG đầy đủ (ProseMirror/TipTap/Milkdown) & sync con trỏ theo `BlockID` | Giai đoạn 2 | Phase 1 hoàn thiện contract DTO + `ReplaceBlockMarkdownOp` + `Raw Markdown` (CodeMirror 6). |
| Embedded Widgets: GitHub Alerts render màu, Mermaid live editor, KaTeX live editor, HTML Passthrough preview sandbox | Giai đoạn 2 | Phase 1 vẫn quét/nhận diện và giữ nguyên byte gốc các khối này (`EC-05`). |
| Multi-Window Dual-Lens Live Sync UI (`Split to New Window`) & dán ảnh Clipboard (`Ctrl+V`) | Giai đoạn 2 | Phase 1 đã xây sẵn `EventBroadcaster`, `SessionManager` đa subscriber và `ImportDroppedMedia`. |
| UI **Lens 1** (Properties Form) & UI **Lens 2** (Interactive Data Grid) | Giai đoạn 2 | Engine `PatchFrontmatterOp` và `PatchTableOp` hoàn thiện sớm ở `M1.2`. |
| UI **Lens 3** (Kanban Board), **Lens 4** (Card Dashboard), **Lens 5** (Slide Deck 16:9) | Giai đoạn 3 | Primitive `ToggleTaskOp`/`MoveKanbanTaskOp` hoàn thiện ở `M1.2`; `PatchStructuredSectionOp` & Slide ops hoàn thiện ở Giai đoạn 3. |
| View Switcher cho Lenses chưa triển khai | Phase 1 Stub | Chỉ `Raw Markdown` kích hoạt đầy đủ; các tab Lens khác hiển thị placeholder rõ trạng thái (không tự sửa file, tuân thủ `EC-06`). |

---

## 2. Sơ đồ Phụ thuộc & Luồng Song song

Sau khi `M1.0` hoàn tất (khung `go.mod`, `internal/config`, `internal/testutil`), hai luồng cốt lõi chạy **hoàn toàn song song** vì không chia sẻ phụ thuộc:
- **Track A (AST & Patch Engine)**: `M1.1` (`internal/mdscan`) → `M1.2` (`internal/mdpatch`).
- **Track B (Persistence & OS I/O)**: `M1.3` (`internal/fsatomic`) song song với `M1.4` (`internal/sidecar`).

```mermaid
flowchart LR
    M10["M1.0: Bootstrap & Runtime Config"]
    M11["M1.1: internal/mdscan (AST & FileStyle)"]
    M12["M1.2: internal/mdpatch (Surgical Patch)"]
    M13["M1.3: internal/fsatomic (Atomic IO & Watcher)"]
    M14["M1.4: internal/sidecar (SQLite WAL Store)"]
    M15["M1.5: session, workspace & assetserver"]
    M16["M1.6: wailsapi, cmd/mdui & frontend/ (Raw)"]
    M17["M1.7: Exit Gate & Live Smoke Verification"]

    M10 --> M11
    M10 --> M13
    M10 --> M14
    M11 --> M12
    M12 --> M15
    M13 --> M15
    M14 --> M15
    M15 --> M16
    M16 --> M17
```

---

## 3. Kế hoạch Triển khai Chi tiết theo Milestone (M1.0 → M1.7)

### M1.0 — Bootstrap & Runtime Config
- **Phụ thuộc**: Không (bước khởi đầu).
- **Files / Packages**:
  - `.git/` (`git init -b main`), `.gitignore`, `.env.example` (đủ 13 biến từ [ARCHITECTURE.md §2.2](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/ARCHITECTURE.md)).
  - `go.mod` (`module github.com/antigravity/mdui`, `go 1.26.0`, **0 external deps** ở baseline).
  - `Taskfile.yml` (Taskfile v3, pin `WAILS_VERSION: 'v3.0.0'`, các task: `check:wails-version`, `test`, `test:race`, `build`, `smoke`, `bindings`, `dev`, `clean`; gọi qua `wails3 task <name>`).
  - `internal/testutil/root.go`.
  - `internal/config/config.go`, `internal/config/dotenv.go`, `internal/config/config_test.go`.
  - `cmd/mdui/main.go` (baseline hỗ trợ `-smoke-check`).
  - `testdata/fixtures/sample-smoke.md` (frontmatter + tiếng Việt có dấu + Emoji ZWJ `👨‍👩‍👧‍👦` + bảng GFM + `## Todo` task list + ngắt `---`).
- **Exported Interfaces / Types**:
  - `testutil.RepoRoot(t testing.TB) string`: dò ngược từ `runtime.Caller(0)` tìm `go.mod` (không đếm `../`).
  - `config.Source` (`flag`, `env`, `dotenv`, `default`), `config.Config` (đủ 13 trường + `SmokeCheck bool`, `OpenPaths []string`, `Sources map[string]Source`, `EnvFileUsed string`), `config.LoadOption`, `config.Load(args []string, environ []string, opts ...LoadOption) (*Config, error)`.
- **Quy tắc kỹ thuật bắt buộc**:
  - Thứ tự ưu tiên 4 tầng: `CLI flag > OS env > .env (explicit -env-file / MDUI_ENV_FILE hoặc auto-discover) > OS/workspace default (<UserConfigDir>/mdui/state)`.
  - Dùng `flag.FlagSet.Visit` để chỉ ghi nhận flag được truyền tường minh (tránh default flag đè lên OS env / `.env`).
  - Đường dẫn tương đối `MDUI_STATE_DIR` trong `.env` phân giải theo `filepath.Dir(envFilePath)` (cấm dùng `CWD`); từ CLI/env phân giải theo `WorkDir`.
  - `MDUI_ASSET_REL_DIR` phải non-empty, relative, không chứa `..` escape.
  - `-env-file` hoặc `MDUI_ENV_FILE` trỏ tới file không tồn tại → trả lỗi; `.env` auto-discover không tồn tại → bỏ qua êm.
- **Test Cases (Table-driven)**:
  - Mặc định OS config khi không có flag/env/`.env`.
  - Parse `.env`: comment `#`, dấu nháy đơn/kép, tiền tố `export`, kết thúc dòng `CRLF`.
  - Phân giải `MDUI_STATE_DIR=./.dev-state` theo thư mục chứa `.env` khi `WorkDir` ở thư mục khác (`EC-03` đường dẫn / CWD independence).
  - Chuỗi ưu tiên 4 tầng; trường hợp `-autosave=false` đè `MDUI_AUTOSAVE_ENABLED=true`.
  - Thiếu `-env-file` tường minh trả lỗi; path traversal trên `MDUI_ASSET_REL_DIR` (`../x`, đường dẫn tuyệt đối) bị từ chối.
  - Validate toàn bộ các trường (`LogLevel`, thời gian dương, `WindowWidth >= 320`, `WindowHeight >= 240`, `MaxRichFileBytes >= 1024`, `SingleInstanceID` non-empty).
  - Đọc và xác thực trực tiếp `.env.example` qua `testutil.RepoRoot(t)`.
- **Exit Criteria**:
  - `git status` sạch khỏi artifact `.env` / binary; `go test -v ./...` PASS 100%; `go build -o bin/mdui.exe ./cmd/mdui` thành công; live smoke #1 (mặc định) và #2 (copy `.env.example` sang `$env:TEMP` với `MDUI_STATE_DIR=./.smoke-state`, chạy từ `$env:TEMP`) đều thoát mã `0` và trỏ đúng `StateDir` cạnh file `.env`.

---

### M1.1 — `internal/mdscan`: AST Scanner, `FileStyle` & Stable `BlockID`
- **Phụ thuộc**: `M1.0`. (Chạy song song với `M1.3`, `M1.4`).
- **Thư viện mới**: `github.com/yuin/goldmark` (kèm `extension.GFM`: table, tasklist, strikethrough, autolink), `gopkg.in/yaml.v3` (chỉ để đọc kiểm tra frontmatter; dùng lại ở `M1.2`).
- **Files / Packages**:
  - `internal/mdscan/types.go` (`ByteRange`, `LineRange`, `FileStyle`, `BlockKind`, `BlockID`, `Block`, `FrontmatterBlock`, `TableBlock`, `ListBlock`, `TaskItem`, `AlertBlock`, `CodeBlock`, `KanbanSection`, `ParsedDocument`).
  - `internal/mdscan/style.go` (phát hiện `HasUTF8BOM`, `LineEnding`, `PreferredListMark`, `PreferredFenceChar`, `TrailingNewline`).
  - `internal/mdscan/frontmatter.go` (bóc tách YAML Frontmatter dòng 1 hoặc sau UTF-8 BOM, đóng bằng `---` hoặc `...`).
  - `internal/mdscan/scan.go` (`Scan(raw []byte, prev *ParsedDocument) (*ParsedDocument, error)` + cấu hình `goldmark` + nhận diện GitHub Alerts `[!NOTE|TIP|IMPORTANT|WARNING|CAUTION]`, Mermaid, KaTeX `$...$`/`$$...$$`, Raw HTML).
  - `internal/mdscan/blockid.go` (gán `BlockID` ổn định `<kind>:<structural_fingerprint>#<occurrence>` có đối chiếu prefix/suffix từ `prev`).
  - `internal/mdscan/scan_test.go`, `testdata/fixtures/mdscan/` (complex mix, vietnamese NFC/NFD, emoji ZWJ, CRLF/LF, setext vs hr, uneven tables, raw HTML).
- **Exported Interfaces / Types**:
  ```go
  package mdscan

  type BlockID string

  type ByteRange struct {
      Start int // inclusive, UTF-8 byte offset trên raw
      End   int // exclusive, UTF-8 byte offset trên raw
  }

  type FileStyle struct {
      HasUTF8BOM         bool
      LineEnding         string // "\n" hoặc "\r\n"
      PreferredListMark  byte   // '-', '*', '+'
      PreferredFenceChar byte   // '`', '~'
      TrailingNewline    bool
  }

  type ParsedDocument struct {
      Style       FileStyle
      Frontmatter *FrontmatterBlock
      Blocks      []Block            // Typed DTOs (không chứa ByteRange)
      RangeIndex  map[BlockID]ByteRange // Chỉ giữ ở Go, cấm JSON-serialize xuống JS
      Warnings    []ScanWarning      // Ví dụ: bảng lệch cột, YAML lỗi cú pháp
  }

  func Scan(raw []byte, prev *ParsedDocument) (*ParsedDocument, error)
  ```
- **Lưu ý triển khai quan trọng**:
  - `RangeIndex` mang tag `json:"-"` để đảm bảo **không bao giờ rò rỉ byte offset xuống Frontend** (ADR-0001).
  - Bổ sung bộ chuẩn hóa ranh giới node (boundary adjuster) sau `goldmark` parse vì `goldmark` không luôn lưu `Lines()` trên container node (`Table`, `Blockquote`, `List`, `ListItem`, `ThematicBreak`); cần quét mở rộng chính xác tới dấu mở/đóng fence, delimiter row của bảng, dấu `>` dẫn đầu blockquote, và byte kết thúc dòng (`\n` / `\r\n`).
  - Đảm bảo **invariant phủ khít (non-overlapping, monotonic)**: mọi `ByteRange` thỏa `0 <= Start <= End <= len(raw)` và không cắt giữa multi-byte UTF-8 rune (`utf8.Valid(raw[r.Start:r.End])` nếu file đầu vào hợp lệ UTF-8).
  - Nhận diện `KanbanSection` sơ bộ (các Heading cùng cấp chứa `ListBlock` có task items) và đánh dấu rõ vùng `HeaderNotes` (trước task list) và `FooterNotes` (sau task list) để phục vụ `EC-01`.
- **Test Cases (Table-driven + Edge Cases)**:
  - `EC-01`: Heading `## Doing` chứa đoạn văn mô tả trước task list và blockquote/bảng sau task list → `HeaderNotes` & `FooterNotes` được bảo toàn đúng `ByteRange`, không bị gộp nhầm vào `TaskItem`.
  - `EC-02`: 4 biến thể `---`: (a) Frontmatter dòng 1 (có/không BOM UTF-8, đóng `---` hoặc `...`); (b) Setext Heading H2 (`Tiêu đề\n---` không dòng trống phía trên) → `Heading`, **không** phải `ThematicBreak`; (c) `---` trong fenced code block (```` ``` ```` và `~~~`) → bỏ qua; (d) `---` độc lập cấp root → `ThematicBreak` (ranh giới Slide).
  - `EC-03`: Tiếng Việt NFC & NFD (`ệ` 3 bytes vs `e` + tổ hợp dấu), Emoji ZWJ (`👨‍👩‍👧‍👦`), file thuần `CRLF`, file thuần `LF`, file pha trộn `CRLF`/`LF`, file không có trailing newline, file rỗng `0 byte`, file chỉ chứa BOM.
  - `EC-04`: Bảng GFM thiếu ô, thừa ô, ô chứa escaped pipe `\|`, pipe trong code span `` `a | b` ``, `<br>`, căn lề `:---`, `:---:`, `---:` → `TableBlock` chuẩn hóa số cột hiển thị theo Header, phát `ScanWarning` khi thừa ô.
  - `EC-05`: HTML thô (`<details><summary>`, `<kbd>`, `<div align="center">`), footnotes, directive lạ → bọc thành `BlockKindRawHTML` / `BlockKindUnknown`, giữ nguyên `ByteRange` chính xác.
  - `BlockID` stability: truyền `prev` sau khi sửa 1 dòng ở block giữa → các block không đụng tới giữ nguyên `BlockID`.
  - Range validity: với mọi fixture, kiểm tra không cắt giữa rune UTF-8 và `RangeIndex` không bao giờ xuất hiện trong `json.Marshal(doc)`.
  - Benchmark sơ bộ: `Scan` trên file tổng hợp `1 MiB` (`~15.000` dòng) → ghi nhận thời gian `< 80 ms` (NFR PRD §6).
- **Exit Criteria**:
  - `go test -race ./internal/mdscan/...` PASS; benchmark `1 MiB` đạt mục tiêu `< 80 ms`; JSON DTO test xác nhận không có `ByteRange`/`Start`/`End` lọt ra Frontend.

---

### M1.2 — `internal/mdpatch`: Surgical Source-Range Patching Engine
- **Phụ thuộc**: `M1.1`. (Chạy song song với `M1.3`, `M1.4`).
- **Thư viện**: Tái dùng `gopkg.in/yaml.v3` (`yaml.Node` AST giữ nguyên comment, style sequence inline/block và thứ tự khóa).
- **Files / Packages**:
  - `internal/mdpatch/ops.go` (`MutationOp` interface, `PatchResult`, `ReplaceBlockMarkdownOp`, `ReplaceFullDocumentOp`, `PatchFrontmatterOp`, `PatchTableOp`, `ToggleTaskOp`, `MoveKanbanTaskOp`).
  - `internal/mdpatch/apply.go` (`Apply(raw []byte, doc *mdscan.ParsedDocument, op MutationOp) (PatchResult, error)`, hàm ghép byte `splice` kiểm tra không chồng lấn).
  - `internal/mdpatch/frontmatter.go` (chỉnh sửa `yaml.Node`: upsert/delete key, tạo mới frontmatter dòng 1 khi chưa có, giữ nguyên BOM & `LineEnding` & comment `#`).
  - `internal/mdpatch/table.go` (patch ô, thêm/xóa/sắp xếp hàng cột, đổi alignment, giữ style padding cục bộ của bảng gốc, tự escape `|` ngoài inline code span).
  - `internal/mdpatch/task.go` (`ToggleTaskOp` chỉ đổi đúng 1 byte `[ ]` ↔ `[x]`; `MoveKanbanTaskOp` cắt nguyên lát cắt byte của task item kèm toàn bộ sub-bullets/subtree thụt lề và chèn vào danh sách đích, điều chỉnh list marker theo danh sách đích nếu khác).
  - `internal/mdpatch/patch_test.go` (invariant & fuzz-like table-driven tests trên fixture từ `testutil.RepoRoot(t)`).
- **Exported Interfaces / Types**:
  ```go
  package mdpatch

  type MutationOp interface {
      opKind() string
  }

  type PatchResult struct {
      NewBytes []byte
      Touched  []mdscan.ByteRange // Các dải byte trên raw gốc bị thay thế/cắt
  }

  type ReplaceBlockMarkdownOp struct {
      BlockID     mdscan.BlockID
      RawMarkdown string
  }

  type ReplaceFullDocumentOp struct {
      RawMarkdown string
  }

  type PatchFrontmatterOp struct {
      Upserts   []FrontmatterEntry // Key, Value (string/int/float/bool/[]string/yaml node), PreserveStyle bool
      Deletions []string
  }

  type PatchTableOp struct {
      BlockID      mdscan.BlockID
      CellEdits    []TableCellEdit
      RowOps       []TableRowOp
      ColOps       []TableColOp
      AlignmentOps []TableAlignOp
  }

  type ToggleTaskOp struct {
      TaskBlockID mdscan.BlockID
      Checked     bool
  }

  type MoveKanbanTaskOp struct {
      TaskBlockID          mdscan.BlockID
      TargetHeadingBlockID mdscan.BlockID
      TargetIndex          int
  }

  func Apply(raw []byte, doc *mdscan.ParsedDocument, op MutationOp) (PatchResult, error)
  ```
- **Lưu ý triển khai**:
  - `PatchStructuredSectionOp`, `ReorderSlidesOp`, `InsertSlideOp`, `DeleteSlideOp` được giữ chỗ thiết kế (defer implementation sang Giai đoạn 3) để tránh code thừa sớm trong Phase 1, nhưng kiến trúc `MutationOp` đã mở sẵn cho mở rộng không phá vỡ interface.
  - Khi `ReplaceBlockMarkdownOp` nhận text với `LF` từ WebView trên file gốc `CRLF`, chuẩn hóa line ending **chỉ bên trong vùng `Touched`** theo `doc.Style.LineEnding`.
  - `ToggleTaskOp` chỉ được chạm đúng 3 byte `[ ]`/`[x]` (hoặc `[X]` → `[x]`) — không re-serialize cả list.
  - `MoveKanbanTaskOp` xử lý trường hợp cột đích chưa có danh sách task (chèn sau `HeaderNotes` và trước `FooterNotes`, giữ nguyên cả hai).
- **Test Cases (Invariant + Table-driven + Edge Cases)**:
  - **No-op Identity (`I2`)**: mở/quét mọi fixture và gọi `ReplaceFullDocumentOp` bằng chính nội dung gốc hoặc `PatchTableOp`/`PatchFrontmatterOp` rỗng → `SHA-256(NewBytes) == SHA-256(raw)` và `bytes.Equal(NewBytes, raw) == true`.
  - **Byte-Range Locality (`I2`)**: hàm helper `assertOnlyTouchedChanged(t, raw, res)` xác minh mọi byte ngoài `Touched` khớp 100% trước và sau splice (kể cả khi độ dài block mới khác block cũ).
  - `PatchFrontmatterOp`: sửa 1 khóa trên file có comment `#`, inline array `tags: [a, b]`, block list `- x`, nested map, `CRLF`, UTF-8 BOM → giữ nguyên comment, thứ tự khóa, kiểu list, và 0 byte thay đổi ở phần thân Markdown.
  - `PatchFrontmatterOp` trên file chưa có frontmatter → chèn khối `---\nkey: val\n---\n\n` đầu file (sau BOM nếu có).
  - `PatchTableOp` (`EC-04`): sửa 1 ô trên bảng 500 dòng → 499 dòng còn lại giống hệt byte gốc; tự escape `a | b` thành `a \| b`, KHÔNG escape `` `a | b` ``, bảo toàn `<br>`, xử lý hàng thiếu ô.
  - `ToggleTaskOp` & `MoveKanbanTaskOp` (`EC-01`, `EC-03`): di chuyển task có sub-bullets 2 cấp + code block thụt lề + tiếng Việt + Emoji ZWJ từ `## Todo` (marker `-`) sang `## Doing` (marker `*`) có `HeaderNote` và `FooterNote` → ghi chú cột không mất, byte ngoài vùng cắt/chèn giữ nguyên 100%.
  - `ReplaceBlockMarkdownOp` (`EC-05`): sửa 1 paragraph cạnh khối `<details>` HTML thô → byte của khối HTML thô không đổi 1 bit.
  - Invalid ops: `BlockID` không tồn tại, `TargetIndex` âm hoặc vượt biên → trả lỗi typed, không panic.
- **Exit Criteria**:
  - `go test -race ./internal/mdpatch/...` PASS; 100% fixture thỏa `No-op SHA-256` & `Byte-Range Locality`.

---

### M1.3 — `internal/fsatomic`: Atomic File I/O & Debounced Parent-Dir Watcher
- **Phụ thuộc**: `M1.0`. (Chạy song song với `M1.1`, `M1.2`, `M1.4`).
- **Thư viện mới**: `github.com/fsnotify/fsnotify`, `golang.org/x/sys` (gọi `windows.MoveFileEx` trong file `_windows.go` với build tag).
- **Files / Packages**:
  - `internal/fsatomic/store.go` (`FileStore` interface, `WriteReceipt`, `WatchEvent`, `CanonicalizePath`, lỗi typed `ErrFileLocked`, `ErrNotFound`).
  - `internal/fsatomic/os_store.go` (`OSAtomicStore`: read, write temp cùng thư mục + `Sync()` + `Close()` + preserve file mode + atomic replace).
  - `internal/fsatomic/replace_windows.go` (`//go:build windows` — `windows.MoveFileEx` với `MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH` + retry backoff trong `AtomicRetryTimeout`).
  - `internal/fsatomic/replace_unix.go` (`//go:build !windows` — `os.Rename` + dir fsync best-effort).
  - `internal/fsatomic/watcher.go` (theo dõi **thư mục cha** qua `fsnotify`, lọc đúng `CanonicalPath` đã đăng ký, gom sự kiện bằng timer `WatcherDebounceMs`, tự loại bỏ self-write khi `diskSHA256 == lastSavedSHA256`).
  - `internal/fsatomic/memory_store.go` (`MemoryAtomicStore` — giả lập Windows sharing violation `N` lần trước khi thành công, giả lập external write/delete/rename sự kiện watcher).
  - `internal/fsatomic/fsatomic_test.go`.
- **Exported Interfaces / Types**:
  ```go
  package fsatomic

  type WriteReceipt struct {
      CanonicalPath string
      SHA256        string
      Size          int64
      ModTime       time.Time
  }

  type WatchEventKind string // "modified", "deleted", "renamed"

  type WatchEvent struct {
      CanonicalPath string
      Kind          WatchEventKind
      DiskSHA256    string // rỗng nếu deleted
      Timestamp     time.Time
  }

  type FileStore interface {
      Canonicalize(path string) (string, error)
      Read(ctx context.Context, canonicalPath string) ([]byte, WriteReceipt, error)
      WriteAtomic(ctx context.Context, canonicalPath string, data []byte) (WriteReceipt, error)
      Watch(ctx context.Context, canonicalPath string, onEvent func(WatchEvent)) (stop func(), err error)
      RecordSavedHash(canonicalPath, sha256Hex string)
  }
  ```
- **Test Cases (Table-driven + Edge Cases)**:
  - Atomic write round-trip trên `OSAtomicStore`: file đích không bao giờ bị để lại file `.mdui-tmp-*` sau khi thành công hoặc lỗi; giữ nguyên file permissions.
  - `EC-07` Windows lock retry: dùng `MemoryAtomicStore` giả lập lỗi khóa file 3 lần liên tiếp rồi thành công trong `AtomicRetryTimeout` → ghi thành công; giả lập khóa quá timeout → trả `ErrFileLocked`, file cũ nguyên vẹn.
  - Parent-dir `fsnotify` test: công cụ ngoài thực hiện atomic rename (ghi file tmp rồi rename đè file đích, giống VS Code / Git) → vẫn nhận đúng 1 sự kiện `modified` sau `WatcherDebounceMs`.
  - Debounce burst: ghi 10 lần liên tiếp trong `50ms` với `WatcherDebounceMs=150ms` → chỉ phát 1 sự kiện tổng hợp.
  - Self-write suppression: gọi `WriteAtomic` rồi nhận event OS cho chính ghi đó (`diskSHA256 == LastSavedSHA256`) → **0** false-positive conflict events.
  - External delete / rename (`EC-07`): xóa file đang theo dõi → nhận sự kiện `deleted`.
  - `Canonicalize`: chuẩn hóa symlink / đường dẫn tương đối / casing trên Windows.
- **Exit Criteria**:
  - `go test -race ./internal/fsatomic/...` PASS không flaky; kiểm chứng rename atomic & retry backoff thật trên Windows.

---

### M1.4 — `internal/sidecar`: SQLite Sidecar Out-of-Band State Store
- **Phụ thuộc**: `M1.0`. (Chạy song song với `M1.1`, `M1.2`, `M1.3`).
- **Thư viện mới**: `modernc.org/sqlite` (thuần Go, không CGO — ADR-0003).
- **Files / Packages**:
  - `internal/sidecar/types.go` (`LensKind`, `GridViewConfig`, `ScratchNote`, `DocumentUIState`, `UIStatePatch`, `RecentWorkspace`, `StateStore` interface).
  - `internal/sidecar/migrations/001_init.sql` (nhúng qua `//go:embed`, lược đồ 3 bảng đúng [ARCHITECTURE.md §5](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/ARCHITECTURE.md): `document_ui_states`, `document_scratch_notes`, `recent_workspaces`).
  - `internal/sidecar/sqlite_store.go` (`OpenSQLite(ctx, stateDir, busyTimeoutMs)`, `PRAGMA journal_mode=WAL`, `PRAGMA busy_timeout`, `PRAGMA foreign_keys=ON`, bảng `schema_migrations` versioned).
  - `internal/sidecar/memory_store.go` (`MemoryStateStore` thread-safe phục vụ unit test tầng `session`).
  - `internal/sidecar/reconcile.go` (`ReconcileWithDocument(state *DocumentUIState, doc *mdscan.ParsedDocument, currentHash string) (cleaned *DocumentUIState, drifted bool)` — hoặc đặt hook interface nhẹ không tạo vòng lặp import, nhận danh sách table anchors/columns hợp lệ).
  - `internal/sidecar/sidecar_test.go`.
- **Exported Interfaces / Types**:
  ```go
  package sidecar

  type StateStore interface {
      Get(ctx context.Context, canonicalPath string) (*DocumentUIState, error)
      Save(ctx context.Context, state DocumentUIState) error
      Relocate(ctx context.Context, oldCanonicalPath, newCanonicalPath string) error
      ListRecent(ctx context.Context, limit int) ([]RecentWorkspace, error)
      TouchRecent(ctx context.Context, entry RecentWorkspace) error
      Close() error
  }
  ```
- **Quyết định tránh import cycle**: `internal/sidecar` chỉ nhận struct mô tả schema bảng tối giản (`DocumentSchema{Tables map[string][]string, HeadingLevels []int}`) thay vì import trực tiếp `internal/mdscan`. Tầng `internal/session` chuyển đổi `mdscan.ParsedDocument` → `sidecar.DocumentSchema`.
- **Test Cases (Table-driven + Edge Cases)**:
  - Migration idempotent: mở DB mới tạo đủ 3 bảng + WAL mode + `foreign_keys=ON` + `busy_timeout`; mở lại DB cũ không lỗi và không mất dữ liệu.
  - CRUD đầy đủ (`Get`, `Save`, `Relocate`, `ListRecent`, `TouchRecent`, `ON DELETE CASCADE` cho `document_scratch_notes`).
  - Đồng bộ hóa truy cập song song (`-race`) giữa nhiều goroutines đọc/ghi `SQLiteStore`.
  - `EC-08` Drift reconciliation: `LastContentHash` khác hash hiện tại → vẫn giữ `ActiveLens`, `KanbanHeadingLv`, `ScratchNotes`, nhưng tự động loại bỏ rule `sort`/`filter` trỏ tới tên cột đã bị xóa ngoài IDE mà không báo lỗi chặn mở file.
  - Parity test: chạy cùng suite test hợp đồng cho cả `SQLiteStore` và `MemoryStateStore`.
- **Exit Criteria**:
  - `go test -race ./internal/sidecar/...` PASS thuần Go (`CGO_ENABLED=0` build được); tạo được `sidecar.sqlite3` thực tế trong temp dir.

---

### M1.5 — `internal/session`, `internal/workspace`, `internal/assetserver`
- **Phụ thuộc**: `M1.2`, `M1.3`, `M1.4`.
- **Files / Packages**:
  - `internal/session/types.go` (`SessionViewDTO`, `SaveReceiptDTO`, `ConflictState`, `ConflictAction` (`ReloadFromDisk`/`OverwriteDisk`/`InspectDiff`), `DiffPayload`, `EventBroadcaster` interface, `SessionEvent`).
  - `internal/session/manager.go` (`DocumentSessionManager`: map `canonicalPath -> *docSession`, `sessionID -> *docSession`, ref-count theo `subscriberWindowID`, per-session `sync.Mutex`, monotonic `Revision uint64`).
  - `internal/session/history.go` (Undo/Redo stack theo snapshot `[]byte` có giới hạn bộ nhớ/bước cấu hình).
  - `internal/session/autosave.go` (debounce timer theo `AutoSaveDebounceMs`, reset mỗi mutation, hủy khi lưu thủ công hoặc đóng phiên).
  - `internal/session/session_test.go` (sử dụng `MemoryAtomicStore` + `MemoryStateStore` + fake `EventBroadcaster`).
  - `internal/workspace/tree.go` (quét cây thư mục lọc `.md`/`.markdown`, bỏ qua `.git`, `node_modules`, `.venv`, fuzzy/substring filter, tạo/đổi tên/xóa file an toàn).
  - `internal/workspace/media.go` (`ImportDroppedMedia(sessionDir, assetRelDir string, externalPaths []string) ([]string, error)` — chống ghi đè bằng hậu tố tên file, trả về đường dẫn POSIX tương đối `./assets/...`, chỉ nhận đuôi ảnh an toàn).
  - `internal/workspace/workspace_test.go`.
  - `internal/assetserver/handler.go` (`http.Handler` mount tại `/__local_asset__?session=<id>&rel=<encoded>`, kiểm tra canonical path + `filepath.EvalSymlinks` thuộc `AllowedRoots`, whitelist extension `.png/.jpg/.jpeg/.webp/.gif/.svg/.avif/.bmp`, gắn header `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` cho `.svg`, `X-Content-Type-Options: nosniff`).
  - `internal/assetserver/handler_test.go`.
- **Exported Interfaces / Types**:
  ```go
  package session

  type EventBroadcaster interface {
      Emit(eventName string, payload any)
  }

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
      CloseSubscriber(ctx context.Context, sessionID string, subscriberWindowID string) error
  }
  ```
- **Lưu ý triển khai**:
  - **Single RAM session per `CanonicalPath`**: hai `subscriberWindowID` mở cùng đường dẫn (kể cả khác casing/symlink) dùng chung 1 `sessionID`, `Revision`, Undo/Redo stack và `dirty` state.
  - **Optimistic concurrency**: `ApplyMutation` kiểm tra `baseRev` (trả lỗi `ErrRevisionMismatch` nếu lệch để Frontend re-sync thay vì ghi đè mù).
  - **External Conflict State Machine (`EC-07`)**:
    - `dirty == false` + `modified` → tự động reload, `mdscan.Scan`, `sidecar.ReconcileWithDocument`, tăng `Revision`, emit `"session:reloaded"`.
    - `dirty == true` + `modified` → giữ RAM, lưu `externalBytes`, emit `"session:conflict"`; hỗ trợ `ReloadFromDisk`, `OverwriteDisk`, `InspectDiff`.
    - `deleted` khi đang mở → chuyển cờ `Orphaned = true`, `Dirty = true`, emit `"session:orphaned"` để người dùng bấm `Ctrl+S` khôi phục file hoặc `Save As`.
  - **Large File Guard (`EC-10`)**: nếu `len(rawBytes) > cfg.MaxRichFileBytes` (`5 MiB`), đánh dấu `SessionViewDTO.IsLargeFile = true`, khuyến nghị mặc định mở `raw` và hạn chế Undo snapshot đầy đủ để bảo vệ RAM.
  - **Raw HTML (`EC-05`)**: truyền `BlockKindRawHTML` an toàn qua DTO kèm cờ `IsPassthrough: true`.
  - **Local Asset Security (`EC-09`)**: chặn tuyệt đối `../`, đường dẫn tuyệt đối ngoài root, null byte, symlink thoát khỏi `AllowedRoots`; file thiếu trả `404 Not Found` sạch sẽ.
- **Test Cases**:
  - Multi-subscriber: WinA và WinB cùng mở 1 file → WinA mutate tăng `Revision`, WinB nhận event `"session:updated"`, WinB save xóa cờ `dirty` cho cả hai; đóng WinA không hủy phiên khi WinB còn mở.
  - Undo/Redo đa bước; mutate mới xóa nhánh Redo.
  - Auto-save debounce gom nhiều thao tác thành 1 lần `WriteAtomic`; manual `Save` hủy timer đang chờ.
  - Conflict state machine: đủ 4 nhánh (`clean + external modify`, `dirty + external modify -> Reload / Overwrite / Diff`, `external delete -> Orphaned -> Save khôi phục`).
  - `EC-08` Drift reconciliation tích hợp khi mở lại hoặc auto-reload file bị đổi cột bảng.
  - `EC-09` Asset HTTP handler: `200 OK` cho ảnh hợp lệ (kể cả tên tiếng Việt & khoảng trắng URL-encoded), `200 OK` + CSP header cho `.svg`, `403 Forbidden` cho `../../../../etc/passwd` và symlink thoát biên, `404 Not Found` cho file thiếu, `400 Bad Request` cho thiếu param, `415`/`403` cho extension không nằm whitelist (`.exe`, `.md`, `.html`).
  - `workspace`: bỏ qua `.git`/`node_modules`, lọc fuzzy, `ImportDroppedMedia` xử lý trùng tên (`photo.png` → `photo-2.png`) và từ chối file không phải ảnh.
- **Exit Criteria**:
  - `go test -race ./internal/session/... ./internal/workspace/... ./internal/assetserver/...` PASS; 100% kịch bản conflict & path traversal đều có unit test tự động.

---

### M1.6 — `internal/wailsapi`, `cmd/mdui`, `frontend/` (Wails v3 Shell & CodeMirror 6 Raw)
- **Phụ thuộc**: `M1.5`.
- **Thư viện / Toolchain**:
  - Go: `github.com/wailsapp/wails/v3 v3.0.0` (pin cứng khớp `Taskfile.yml`).
  - Frontend (`frontend/`): React + TypeScript + Vite, CodeMirror 6 (`@codemirror/state`, `@codemirror/view`, `@codemirror/lang-markdown`, `@codemirror/commands`).
- **Files / Packages**:
  - `internal/wailsapi/session_service.go` (Wails Service mỏng bao quanh `session.Manager` — nhận/trả DTO chuẩn, không chứa business logic).
  - `internal/wailsapi/workspace_service.go` (mở thư mục, cây file, tạo/đổi tên/xóa file, import dropped media, native Open/Save dialogs).
  - `internal/wailsapi/events.go` (adapter `WailsBroadcaster` triển khai `session.EventBroadcaster` qua `app.Event.Emit`).
  - `cmd/mdui/main.go` (nâng cấp từ baseline `M1.0`:
    - Giữ nguyên cờ `-smoke-check` chạy **toàn bộ** pipeline thật: `config.Load` → `sidecar.OpenSQLite` → `fsatomic.OSAtomicStore` + watcher → `session.Manager` → `assetserver` (`httptest` loopback check `200 OK` ảnh hợp lệ & `403 Forbidden` `../`).
    - Khi chạy GUI bình thường: khởi tạo `application.New` với `SingleInstanceOptions{UniqueID: cfg.SingleInstanceID, OnSecondInstanceLaunch: ...}`, gắn `AssetServer` middleware `/__local_asset__`, gắn `events.Common.WindowFilesDropped`, tạo cửa sổ kích thước `cfg.WindowWidth x cfg.WindowHeight`, mở file CLI ban đầu nếu có).
  - `frontend/bindings/` (tự sinh qua `wails3 generate bindings` — **không sửa tay**).
  - `frontend/src/shell/`:
    - `AppShell.tsx` (bố cục đồng bộ [DESIGN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/DESIGN.md): light archival paper default + dark counterpart token).
    - `Sidebar.tsx` (Folder Tree collapsible, ô lọc nhanh tên file `.md`, tạo/đổi tên/xóa file).
    - `TabBar.tsx` (danh sách tab mở, chỉ báo `*` dirty, đóng tab kèm cảnh báo nếu chưa lưu).
    - `ViewSwitcher.tsx` (`Document | Kanban | Data Grid | Cards | Slides | Raw` — Phase 1 kích hoạt `Raw`, các Lens khác hiển thị Empty/Coming-Soon Lens state tuân thủ `EC-06`, tuyệt đối không sửa file).
    - `ConflictBanner.tsx` (3 nút: `Nạp lại từ đĩa`, `Ghi đè lên đĩa`, `Xem Diff` — modal/split diff read-only).
    - `StatusBar.tsx` (hiển thị `LF`/`CRLF`, `UTF-8`/`UTF-8 BOM`, badge `Sidecar-only`, trạng thái lưu / `Auto-save`, cảnh báo `Orphaned` hoặc `Large File > 5 MiB`).
    - `useSessionSync.ts` (đăng ký Wails events `session:updated`, `session:saved`, `session:reloaded`, `session:conflict`, `session:orphaned`, `window:files-dropped`).
  - `frontend/src/raw/RawMarkdownEditor.tsx` (CodeMirror 6 editor: hiển thị chính xác chuỗi Markdown hiện thời của phiên, hotkey `Ctrl+S` gọi `Save`, `Ctrl+Z`/`Ctrl+Y` gọi `Undo`/`Redo` phiên Go hoặc local, xử lý sync `Revision` mà không làm nhảy con trỏ khi không cần thiết).
  - `frontend/package.json`, `frontend/vite.config.ts`, `frontend/tsconfig.json`, `frontend/index.html`.
- **Test Cases**:
  - Go: unit test `internal/wailsapi` kiểm tra forwarding đúng error/DTO và `WailsBroadcaster` emit đúng tên event.
  - Frontend: `npm run build` (`tsc --noEmit` + `vite build`) pass không lỗi type; component/unit test cơ bản cho `ConflictBanner`, `ViewSwitcher` (`EC-06` placeholder), `StatusBar` (`LF/CRLF`, `*` dirty, `LargeFile`).
  - Kiểm tra **0 offset cross-boundary** (`EC-03`): CodeMirror 6 chỉ trao đổi `RawMarkdown` chuỗi toàn văn trong `ReplaceFullDocumentOp` ở Phase 1, không gửi byte offset nào về Go.
- **Exit Criteria**:
  - `wails3 task check:wails-version` PASS; `wails3 task bindings` sinh sạch `frontend/bindings/`; `frontend` build sạch; `wails3 task build` tạo binary desktop `mdui.exe` chạy được trên Windows.

---

### M1.7 — Exit Gate & Live Smoke Verification
- **Phụ thuộc**: `M1.6`.
- **Các bước nghiệm thu bắt buộc**:
  1. **Automated Suite**: `go test -race ./...` (toàn bộ `config`, `mdscan`, `mdpatch`, `fsatomic`, `sidecar`, `session`, `workspace`, `assetserver`, `wailsapi`) và frontend build `tsc --noEmit && vite build` đều PASS.
  2. **Toolchain Check**: `wails3 task check:wails-version` xác nhận khớp cứng `v3.0.0` giữa `go.mod` và `wails3` CLI.
  3. **Live `-smoke-check` (Default & `.env.example`)**:
     - Chạy `.\bin\mdui.exe -smoke-check .\testdata\fixtures\sample-smoke.md` từ gốc module → exit `0`, xác nhận tạo/migrate `sidecar.sqlite3`, nạp AST + asset check (`200 OK` ảnh mẫu, `403 Forbidden` `../`).
     - Copy `.env.example` sang thư mục tạm, bỏ comment đặt `MDUI_STATE_DIR=./.smoke-state`, chạy từ `$env:TEMP` với `-env-file <tmp>\.env -smoke-check <repo>\testdata\fixtures\sample-smoke.md` → xác nhận `StateDir` phân giải theo thư mục chứa `.env`, exit `0`, dọn sạch thư mục tạm.
  4. **Real Desktop GUI Verification (Windows)**:
     - Mở GUI thật từ gốc module (`wails3 task dev` hoặc `.\bin\mdui.exe`).
     - Truyền file thứ 2 qua CLI (`.\bin\mdui.exe .\testdata\fixtures\second.md`) khi cửa sổ đầu đang mở → xác nhận **không** tạo tiến trình mới, tab mới xuất hiện ngay trong cửa sổ hiện có (Single-Instance Lock).
     - Kéo-thả 1 file `.md` và 1 file `.png` từ Explorer vào cửa sổ (`WindowFilesDropped`) → mở tab mới / copy vào `./assets/` và chèn link tương đối.
     - Sửa file từ bên ngoài khi đang `dirty` → kiểm chứng `ConflictBanner` xuất hiện với đủ 3 lựa chọn (`Reload`, `Overwrite`, `Diff`); sửa khi đang sạch → tự động reload êm.
     - Chỉnh 1 dòng trong file tracked bằng Git, bấm `Ctrl+S`, chạy `git diff` → xác nhận **chỉ đúng dòng đã sửa thay đổi**, không bẩn `LF`/`CRLF` hay khối không chạm tới, không rò rỉ comment UI vào file `.md`.
- **Exit Criteria**:
  - Tất cả 4 nhóm kiểm tra đạt 100%; ghi lại kết quả test counts, smoke output, và `git diff` sạch. Sẵn sàng mở Giai đoạn 2.

---

## 4. Chiến lược Kiểm thử & Quản trị Toolchain

1. **Quản trị phiên bản Wails v3 (`wails3 v3.0.0`)**:
   - Môi trường chuẩn: Go `1.26.3`, `wails3` CLI `v3.0.0`. Vì `task` độc lập có thể không nằm trong `PATH`, mọi hướng dẫn và CI gọi qua **`wails3 task <name>`**.
   - Pin cứng `WAILS_VERSION: 'v3.0.0'` trong `Taskfile.yml` khớp tuyệt đối với `require github.com/wailsapp/wails/v3 v3.0.0` trong `go.mod`. Task `check:wails-version` chạy tiền kiểm trước `bindings` và `build`.
2. **Fixture & Đường dẫn Test (`internal/testutil.RepoRoot`)**:
   - Tuyệt đối không dùng `../../../` đếm cấp thư mục trong bất kỳ file `*_test.go` nào. Mọi test nạp `.env.example` hoặc `testdata/fixtures/*` đều gọi `testutil.RepoRoot(t)`.
3. **Kim tự tháp kiểm thử & Seams**:
   - Unit + Invariant tests (nhanh, deterministic): `internal/config`, `internal/mdscan`, `internal/mdpatch` (Round-trip `SHA-256` & Byte-Range Locality).
   - Seam Adapter Contract tests: `MemoryAtomicStore` + `MemoryStateStore` cho concurrency/conflict tests; `OSAtomicStore` + `SQLiteStore` test thật trên `t.TempDir()`.
   - Security tests: `internal/assetserver` (Path Traversal, symlink escape, SVG CSP, extension allowlist).
   - **Live Entrypoint Verification (Bắt buộc)**: không coi `go test` / `go build` xanh là đủ khi đụng `cmd/mdui`, `internal/config`, `internal/sidecar`, hoặc `internal/fsatomic`. Luôn chạy binary thực tế với `-smoke-check` (default + `.env.example` từ CWD khác) và mở GUI thật ở `M1.7`.
4. **Cô lập Single-Instance khi chạy E2E**:
   - Truyền `-instance-id` riêng (`com.antigravity.mdui.test.<pid>`) trong kịch bản test song song để tránh va chạm khóa OS.

---

## 5. Bảng Rủi ro & Biện pháp Giảm thiểu

| Rủi ro | Mức độ | Dấu hiệu / Tác động | Biện pháp giảm thiểu |
| :--- | :--- | :--- | :--- |
| **Windows Defender / Git index khóa file khi atomic rename** | Cao | `MoveFileEx` lỗi `ERROR_SHARING_VIOLATION` / `ERROR_ACCESS_DENIED`, lưu thất bại tạm thời. | Tạo temp file cùng thư mục, `Sync()` + `Close()` trước rename, retry backoff trong `MDUI_ATOMIC_RETRY_TIMEOUT_MS` (`800ms`); nếu vẫn lỗi trả `ErrFileLocked`, giữ nguyên dữ liệu RAM (không mất bài). |
| **Lệch biên UTF-8 (Go) vs UTF-16 (JS)** | Cao | Cắt giữa multi-byte rune tiếng Việt có dấu / Emoji ZWJ, hỏng file `.md`. | ADR-0001: cấm truyền byte offset qua IPC (`RangeIndex` gắn `json:"-"`). Toàn bộ splice thực hiện bằng `[]byte` ở Go; Phase 1 chỉ gửi chuỗi toàn văn trong `Raw Markdown`. |
| **Thiếu / lệch segment offset của `goldmark` trên Table / Blockquote / List** | Cao | `mdscan` tính thiếu dòng header/delimiter của bảng, ký tự `>` hoặc newline cuối block → `mdpatch` cắt sai byte. | Viết bộ boundary adjuster riêng trong `internal/mdscan` + invariant tests kiểm chứng phủ khít, không chồng lấn, không cắt giữa rune trên bộ fixture `EC-01..EC-05`. |
| **Lệch phiên bản giữa `wails3` CLI và `go.mod`** | Trung bình | `wails3 generate bindings` sinh DTO TypeScript sai chữ ký hoặc lỗi compile. | Pin cứng `v3.0.0` ở cả `go.mod` và `Taskfile.yml`; chạy `wails3 task check:wails-version` bắt buộc trước `bindings`/`build`. |
| **File rất lớn (`> 5 MiB`, bảng `> 5.000` dòng)** | Trung bình | Treo WebView, ngốn RAM khi giữ nhiều Undo snapshots. | Áp dụng ngưỡng `MDUI_MAX_RICH_FILE_BYTES`: gắn cờ `IsLargeFile`, giới hạn dung lượng/bước Undo snapshot, cảnh báo rõ trên `StatusBar` và giữ chế độ `Raw Markdown` mượt mà. |
| **Rủi ro bảo mật SVG / Path Traversal qua local assets** | Cao | Stored XSS từ SVG hoặc đọc file hệ thống ngoài workspace. | `internal/assetserver` canonicalize + `EvalSymlinks` + kiểm tra `AllowedRoots` + whitelist đuôi ảnh + `CSP: default-src 'none'; style-src 'unsafe-inline'; sandbox` cho `.svg`. |
| **Auto-save / Watcher race gây false conflict** | Trung bình | Lưu file xong lại bật banner cảnh báo xung đột giả. | Ghi nhận `LastSavedSHA256` trước khi hoàn tất `WriteAtomic`; watcher debounce `150ms` và so sánh nội dung `diskSHA256` thay vì chỉ dựa vào `mtime`. |

---

## 6. Tham chiếu các Quyết định cần Xác nhận (`QA.md`)

Các câu hỏi mở về phạm vi, hành vi biên và kỹ thuật Giai đoạn 1 được tổng hợp tập trung tại [QA.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/QA.md). Những điểm chính cần chốt trước khi bắt tay vào code `M1.1–M1.6`:
- **Phạm vi Raw Editor Phase 1**: Khi gõ trong CodeMirror 6 (`ReplaceFullDocumentOp`), lưu snapshot Undo ở Go hay để CodeMirror 6 quản lý Undo nội bộ (hoặc kết hợp)?
- **Chiến lược Single-Instance mở file thứ 2**: Mặc định mở thành **Tab mới** trong cửa sổ hiện có hay **Cửa sổ mới** (và có cấu hình trong `.env` không)?
- **Giới hạn Undo/Redo Stack**: Tối đa bao nhiêu bước / bao nhiêu MiB trên RAM cho mỗi phiên tài liệu (và chính sách riêng khi `IsLargeFile == true`)?
- **Chính sách line-ending hỗn hợp (Mixed `CRLF` + `LF`)**: Khi `doc.Style.LineEnding` suy ra theo đa số dòng, có cảnh báo người dùng trên Status Bar khi file chứa lẫn lộn cả hai loại newline không?
- **Hành vi `WindowFilesDropped` với file ảnh khi kéo-thả vào `Raw Markdown`**: Tự chèn `![alt](./assets/<name>)` tại con trỏ hay chỉ copy vào `./assets/` và trả đường dẫn?
- **Chiến lược xử lý `Tab` xóa file trên Sidebar**: Xóa vào Thùng rác OS (Recycle Bin/Trash) hay xác nhận dialog rồi xóa trực tiếp (`os.Remove`) trong Phase 1?
- **Đồng bộ vị trí `PatchStructuredSectionOp` / Slide ops**: Giữ ngoài Phase 1 (chờ Phase 3) hay đưa sớm vào `M1.2` để khóa test suite ngay?
- **Kiến trúc `bindings` & CI build**: Chấp nhận yêu cầu Go `1.26.0` + `wails3 v3.0.0` (Node/npm cho `frontend/`) hay cần đóng gói `frontend/dist` prebuilt?
