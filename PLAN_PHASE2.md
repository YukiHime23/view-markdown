# Kế hoạch Triển khai Giai đoạn 2 (PLAN_PHASE2.md)

- **Hệ thống**: Markdown Visual & Structured UI Editor (`mdui`)
- **Phạm vi**: Giai đoạn 2 — Trình soạn thảo WYSIWYG theo `BlockID`, Embedded Widgets, Multi-Window Dual-Lens Live Sync & App UI Lenses 1–2 (`Properties Form`, `Interactive Data Grid`)
- **Tiền đề**: Giai đoạn 1 (`M1.0`–`M1.7` trong [PLAN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN.md)) đã hoàn thành và đạt nghiệm thu kỹ thuật
- **Tài liệu tham chiếu**: [PRD.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md), [ARCHITECTURE.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/ARCHITECTURE.md), [DESIGN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/DESIGN.md), [PLAN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN.md), [QA.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/QA.md)
- **Module Go**: `github.com/antigravity/mdui` (`go 1.26.0`) | **Shell**: Wails v3 (`v3.0.0`, pin cứng)

---

## 1. Mục tiêu, Phạm vi & Khắc phục Khoảng nối từ Giai đoạn 1

### 1.1. Mục tiêu cốt lõi Giai đoạn 2
Ánh xạ trực tiếp tới [PRD.md §7](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md) (Giai đoạn 2) trên nền Go Lossless Session Engine của Giai đoạn 1:

| Bất biến | Cam kết kiểm chứng mở rộng trong Giai đoạn 2 | Module chịu trách nhiệm |
| :--- | :--- | :--- |
| **I1 — 100% Pure Markdown** | Filter, multi-column sort, ẩn cột trên **Data Grid** và inline lens overrides (`SectionLenses`) chỉ lưu vào SQLite Sidecar (`document_ui_states`), hiển thị rõ bằng `Sidecar-Only Filter Badge`, tuyệt đối không chạm byte file `.md` và không bật cờ `*` dirty. | `internal/sidecar`, `internal/session`, `frontend/src/lenses/datagrid`, `frontend/src/shell/StatusBar.tsx` |
| **I2 — Surgical Source-Range Patching** | Sửa văn bản 1 block trong **WYSIWYG**, đổi loại **GitHub Alert**, cập nhật mã **Mermaid/KaTeX**, sửa trường **YAML Properties**, hoặc sửa 1 ô trên bảng 500 dòng trong **Data Grid** chỉ gửi mutation gắn `BlockID` về Go và chỉ thay đổi đúng `Touched []ByteRange` của khối đó. | `internal/mdpatch`, `internal/wailsapi`, `frontend/src/editor`, `frontend/src/lenses/{properties,datagrid}` |
| **I3 — Bi-directional Structural Mapping & Multi-Window Sync** | Mở cùng 1 file `.md` trên 2 cửa sổ song song (ví dụ Cửa sổ 1: `Document WYSIWYG`, Cửa sổ 2: `Data Grid`), mọi thao tác ở một cửa sổ đồng bộ sang cửa sổ kia trong RAM `< 30 ms` (p95) qua Wails v3 Event Bus trước cả khi bấm `Ctrl+S`. | `cmd/mdui`, `internal/session`, `internal/wailsapi`, `frontend/src/shell` |

### 1.2. Ba khoảng nối kiến trúc từ nghiệm thu Phase 1 phải đóng ngay đầu Phase 2
1. **G1 — Nối `RegisterWorkspaceRoot` cho Local Relative Assets (`US-A4`)**: `session.Manager.RegisterWorkspaceRoot` đã có ở Go nhưng chưa expose qua `wailsapi` và chưa gọi từ `useSessionSync.ts` khi mở/đổi Folder Workspace. Cần nối ở `M2.0` để các ảnh tương đối tham chiếu chéo thư mục con trong cùng workspace (`../shared/diagram.webp`) đi qua được kiểm tra `AllowedRootsForSession` của `/__local_asset__`.
2. **G2 — Mở rộng Typed Structural RPCs trên `internal/wailsapi`**: Phase 1 mới expose `SessionService.ReplaceRawMarkdown`. Cần bổ sung các method RPC tường minh, kiểu mạnh (tránh truyền interface Go đa hình `mdpatch.MutationOp` qua bộ sinh TypeScript bindings của Wails v3) cho `ReplaceBlockMarkdown`, `PatchFrontmatter`, `PatchTable` (kèm `CommitRowOrder`), `ToggleTask`, `ChangeAlertType`, `AppendLensTemplate`, `PasteClipboardImage` và `OpenSplitWindow`.
3. **G3 — Khôi phục `ActiveLens` từ Sidecar & Đồng bộ Tab khi Rename/Delete trên Sidebar**:
   - Thay hành vi tạm của Phase 1 (luôn ép mở ở `LensRaw`) bằng khôi phục đúng `dto.uiState.activeLens` (mặc định `wysiwyg` cho file thường, tự chuyển `raw` kèm gợi ý khi `dto.isLargeFile == true`). Các Lens thuộc Phase 2 (`wysiwyg`, `datagrid`) hoạt động đầy đủ; các Lens thuộc Phase 3 (`kanban`, `cards`, `slides`) giữ màn hình `EmptyLensPlaceholder` tuân thủ `EC-06`.
   - Khi người dùng đổi tên hoặc xóa một file đang mở trên Tab ngay từ Sidebar của ứng dụng, đồng bộ đóng/mở lại phiên tương ứng êm ái thay vì để phiên cũ rơi vào trạng thái `Orphaned` ngoài ý muốn.

### 1.3. Hạng mục trong phạm vi (In-Scope Phase 2)
1. **Backend Structural RPCs, Clipboard Media & Table Row-Order (`M2.0`)**: Mở rộng `mdpatch` (`RowOrder` cho Commit Sort nguyên tử, `PatchAlertType`, `AppendBlockOp`), `workspace.SaveClipboardImage` (`paste-YYYYMMDD-HHmmss.png`), và `wailsapi` typed methods + workspace root registration.
2. **Multi-Window Coordinator & Dual-Lens Live Sync (`M2.1`)**: `WindowService.OpenSplitWindow`, dọn sạch `CloseSubscriber` khi đóng cửa sổ phụ, nút `Split to New Window` trên Titlebar & Tab context menu (`Q-14: C`), hiệu ứng `Live Sync Flash` (`450ms`), chỉ báo `N cửa sổ đồng bộ` trên `StatusBar`.
3. **Document WYSIWYG Surface & Local Asset Pipeline (`M2.2`)**: Trình soạn thảo trực quan đồng bộ theo `BlockID` (không chia sẻ byte/char offset `ADR-0001`), toggle font thân `Inter 15px` ↔ `Newsreader 17px` (`Q-09: A`), rewrite ảnh `/__local_asset__`, khung placeholder ảnh lỗi `404` (`EC-09`), dán ảnh nhị phân `Ctrl+V` (`US-A4`), `Inline Section Lens Pill` (`Q-12: A`).
4. **Embedded Interactive Widgets (`M2.3`)**: 5 GitHub Alerts (`NOTE`, `TIP`, `IMPORTANT`, `WARNING`, `CAUTION`) có menu đổi loại tại chỗ; Mermaid live editor + SVG preview sandboxed; KaTeX math live editor (`$$...$$` & `$...$`); Raw HTML Passthrough Card (`EC-05`) khử độc qua `DOMPurify`.
5. **Lens 1 — Metadata Properties Form (`M2.4`)**: Panel YAML Frontmatter 2 cột trên đỉnh Document, suy luận kiểu (`string`, `date`, `number`, `bool`, `list` tag chips, nested `map` mini YAML editor), `+ Thêm Property` / xóa khóa, giữ nguyên 100% comment `#` và style gốc.
6. **Lens 2 — Interactive Data Grid (`M2.5`)**: Full-page & Inline Section Data Grid, Table Selector, sửa ô inline Markdown, thêm/xóa/di chuyển hàng cột, đổi căn lề, View-only multi-sort/filter lưu Sidecar + `Sidecar-Only Filter Badge`, nút `Áp dụng thứ tự vào file` (`Commit Sort`), row virtualization (`34px`, `Q-13: A`) cho bảng lớn (`EC-10`).
7. **Font Packaging, Bundle Splitting & Exit Gate (`M2.6`)**: Nhúng subset `.woff2` tiếng Việt (`Inter`, `Newsreader`, `JetBrains Mono` — `Q-10: A`), tách chunk Vite (`codemirror`, `mermaid`, `katex`), kiểm thử bảo mật XSS, live `-smoke-check` và nghiệm thu 2 cửa sổ song song.

### 1.4. Ngoài phạm vi Giai đoạn 2 (Giữ cho Giai đoạn 3)
| Hạng mục | Giai đoạn | Ghi chú |
| :--- | :--- | :--- |
| **Lens 3**: Kanban / Task Board (Full-page & Inline Kanban) | Giai đoạn 3 | Engine `MoveKanbanTaskOp` & `KanbanSection` (`EC-01`) đã sẵn sàng ở Go. |
| **Lens 4**: Card / List Dashboard & Detail Drawer (`Table-backed` & `Heading-backed`) | Giai đoạn 3 | Sẽ bổ sung `PatchStructuredSectionOp` + UI Card Grid & `400px` Drawer ở Phase 3. |
| **Lens 5**: Slide / Deck View `16:9` & Fullscreen Presentation (`F5`) | Giai đoạn 3 | Sẽ bổ sung `ReorderSlidesOp`/`InsertSlideOp`/`DeleteSlideOp` + Stage `16:9` ở Phase 3. |
| Xóa file vào Thùng rác OS native (Recycle Bin / macOS Trash) | Giai đoạn 3 | Giữ hộp thoại xác nhận xóa vĩnh viễn rõ ràng (`Q-04: A`) để không thêm CGO/OS wrapper ở Phase 2. |

---

## 2. Sơ đồ Phụ thuộc & Luồng Song song

Sau khi `M2.0` chốt xong hợp đồng RPC và sinh lại `frontend/bindings/`, **3 luồng công việc chạy song song độc lập**:
- **Track W (Shell & Multi-Window)**: `M2.1` (`WindowService` + `AppShell`/`useSessionSync` multi-window & active lens).
- **Track E (Document WYSIWYG & Widgets)**: `M2.2` (Block-synced WYSIWYG + Local Assets + Clipboard Paste) → `M2.3` (Alerts, Mermaid, KaTeX, HTML Passthrough).
- **Track L (Structured Lenses 1 & 2)**: `M2.4` (Lens 1 Properties Form) song song với `M2.5` (Lens 2 Interactive Data Grid).

```mermaid
flowchart LR
    M20["M2.0: Backend RPCs, Clipboard Media & Bindings"]
    M21["M2.1: Multi-Window Coordinator & Live Sync Shell"]
    M22["M2.2: Block-Synced WYSIWYG & Local Assets"]
    M23["M2.3: Alerts, Mermaid, KaTeX & HTML Widgets"]
    M24["M2.4: Lens 1 — Metadata Properties Form"]
    M25["M2.5: Lens 2 — Interactive Data Grid (Full & Inline)"]
    M26["M2.6: Fonts, Code-Splitting & Dual-Window Exit Gate"]

    M20 --> M21
    M20 --> M22
    M20 --> M24
    M20 --> M25
    M22 --> M23
    M21 --> M26
    M23 --> M26
    M24 --> M26
    M25 --> M26
```

---

## 3. Kế hoạch Triển khai Chi tiết theo Milestone (`M2.0` → `M2.6`)

### M2.0 — Backend Structural RPCs, Clipboard Media & Workspace Root Wiring
- **Phụ thuộc**: `M1.7` (Phase 1 baseline).
- **Files / Packages**:
  - `internal/mdpatch/ops.go`, `internal/mdpatch/table.go`, `internal/mdpatch/alert.go`, `internal/mdpatch/append.go`:
    - Mở rộng `PatchTableOp` thêm trường `CommitRowOrder []int` (hoán vị đầy đủ `0..N-1` của các dòng body hiện tại để thực hiện **Commit Sort to File** trong đúng 1 bước splice nguyên tử, giữ nguyên padding cột cục bộ).
    - Thêm `PatchAlertTypeOp{BlockID mdscan.BlockID, AlertType string}`: chỉ thay thế chính xác token `[!NOTE|TIP|IMPORTANT|WARNING|CAUTION]` ở dòng mở đầu khối `AlertBlock`, giữ nguyên 100% các dòng thân blockquote và `LineEnding`.
    - Thêm `AppendMarkdownSnippetOp{SnippetMarkdown string}`: nối mẫu cấu trúc chuẩn vào cuối tài liệu (phục vụ nút *"Chèn mẫu chuẩn vào cuối file"* của `EmptyLensState` `EC-06`), tự chuẩn hóa khoảng cách dòng trống dẫn đầu và `doc.Style.LineEnding` mà không chạm byte nào của nội dung phía trên.
  - `internal/workspace/media.go`:
    - Thêm `SaveClipboardImage(sessionDir, assetRelDir string, imageBytes []byte, ext string, now time.Time) (string, error)`: kiểm tra magic bytes ảnh hợp lệ (`PNG`/`JPEG`/`WEBP`/`GIF`), tạo thư mục asset nếu chưa có, đặt tên `paste-YYYYMMDD-HHmmss.<ext>` (nếu trùng thêm `-2`, `-3`...), ghi nguyên tử và trả đường dẫn tương đối POSIX `./assets/paste-...`.
  - `internal/wailsapi/types.go`, `internal/wailsapi/session_service.go`, `internal/wailsapi/workspace_service.go`:
    - Định nghĩa các request struct thuần JSON/TS-friendly cho Wails v3 bindings (`FrontmatterPatchRequest`, `TablePatchRequest`).
    - Bổ sung trên `SessionService`:
      - `ReplaceBlockMarkdown(ctx, sessionID, baseRev, blockID, rawMarkdown)`
      - `PatchFrontmatter(ctx, sessionID, baseRev, req FrontmatterPatchRequest)`
      - `PatchTable(ctx, sessionID, baseRev, req TablePatchRequest)`
      - `ToggleTask(ctx, sessionID, baseRev, taskBlockID, checked)`
      - `ChangeAlertType(ctx, sessionID, baseRev, blockID, alertType)`
      - `AppendTemplate(ctx, sessionID, baseRev, snippetMarkdown)`
      - `RegisterWorkspaceRoot(ctx, sessionID, rootDir)` (đóng Gap **G1**)
    - Bổ sung trên `WorkspaceService`:
      - `PasteClipboardImage(ctx, sessionID, base64Data, mimeType)` → trả `string` đường dẫn Markdown tương đối.
  - Chạy `wails3 task bindings` cập nhật sạch `frontend/bindings/`.
- **Exported Interfaces / Types**:
  ```go
  package wailsapi

  type FrontmatterEntryDTO struct {
      Key           string `json:"key"`
      Kind          string `json:"kind"` // "string" | "number" | "bool" | "date" | "list" | "raw_yaml"
      Value         any    `json:"value"`
      PreserveStyle bool   `json:"preserveStyle"`
  }

  type FrontmatterPatchRequest struct {
      Upserts   []FrontmatterEntryDTO `json:"upserts"`
      Deletions []string              `json:"deletions"`
  }

  type TablePatchRequest struct {
      BlockID        mdscan.BlockID         `json:"blockId"`
      CellEdits      []mdpatch.TableCellEdit  `json:"cellEdits,omitempty"`
      RowOps         []mdpatch.TableRowOp     `json:"rowOps,omitempty"`
      ColOps         []mdpatch.TableColOp     `json:"colOps,omitempty"`
      AlignmentOps   []mdpatch.TableAlignOp   `json:"alignmentOps,omitempty"`
      CommitRowOrder []int                  `json:"commitRowOrder,omitempty"`
  }
  ```
- **Test Cases (Table-driven + Invariants)**:
  - `PatchTableOp` với `CommitRowOrder`: hoán vị bảng 200 dòng (`LF` & `CRLF`) → header/delimiter và các block ngoài bảng giữ nguyên 100% byte (`assertOnlyTouchedChanged`); mảng hoán vị thiếu phần tử / trùng chỉ số / lệch kích thước trả lỗi typed, không panic.
  - `PatchAlertTypeOp`: đổi `[!NOTE]` → `[!WARNING]` trên blockquote nhiều dòng có code & tiếng Việt → `Touched` chỉ bao phủ đúng token `[!NOTE]` (7 bytes), thân blockquote không đổi 1 bit.
  - `AppendMarkdownSnippetOp`: chèn mẫu bảng GFM vào file rỗng, file không có trailing newline, file `CRLF` có BOM → byte gốc phía trước không đổi 100%.
  - `SaveClipboardImage`: kiểm tra sinh tên `paste-20261229-221500.png`, chống đè `paste-20261229-221500-2.png`, từ chối payload rỗng hoặc magic header giả mạo không phải ảnh, chặn `assetRelDir` vượt biên.
  - `wailsapi_test.go`: kiểm chứng toàn bộ RPC mới chuyển tiếp đúng `Revision`, lỗi `ErrRevisionMismatch`/`ErrConflictActive`, và `RegisterWorkspaceRoot` mở quyền đọc `../shared/pic.webp` trên `assetserver`.
  - Binding check: xác nhận `frontend/bindings/` sau khi regenerate vẫn **0 byte offset** (`ByteRange` không xuất hiện).
- **Exit Criteria**:
  - `go test -count=1 ./internal/mdpatch/... ./internal/workspace/... ./internal/wailsapi/...` PASS; `wails3 task bindings` chạy sạch không sửa tay.

---

### M2.1 — Multi-Window Coordinator & Dual-Lens Live Sync Shell
- **Phụ thuộc**: `M2.0`. (Chạy song song với `M2.2`, `M2.4`, `M2.5`).
- **Files / Packages**:
  - `internal/wailsapi/window_service.go`, `cmd/mdui/main.go`:
    - Thêm `WindowService` với `OpenSplitWindow(ctx context.Context, req SplitWindowRequest) (string, error)` (`CanonicalPath`, `InitialLens`, `WorkspaceRoot`).
    - Cửa sổ mới tạo qua `app.Window.NewWithOptions` trong cùng tiến trình Go (`ADR-0004`) với URL khởi tạo `/?windowId=<winID>` và bảng bootstrap context lưu theo `windowID` (`GetWindowBootstrap(ctx, windowID)`), dùng đúng kích thước mặc định từ `config.Config` (`cfg.WindowWidth`, `cfg.WindowHeight`, `MinWidth: 640`, `MinHeight: 420`, `EnableFileDrop: true`).
    - Gắn sự kiện đóng cửa sổ (`events.Common.WindowClosing` / `WindowUnloaded`): tự động gỡ toàn bộ subscriber thuộc `windowID` khỏi `session.Manager` để không rò rỉ watcher hoặc giữ phiên mồ côi trong RAM.
    - Cập nhật `runSmokeCheck` trong `cmd/mdui/main.go`: bổ sung bước kiểm chứng **Dual-Subscriber In-RAM Live Sync** (`smoke-win-1` + `smoke-win-2` cùng mở fixture, mutate qua `PatchTableOp`, xác nhận `SubscriberCount == 2`, `EventBroadcaster` phát `session:updated` dưới ngưỡng, và `RegisterWorkspaceRoot` + `/__local_asset__` cho ảnh `../shared/`).
  - `frontend/src/shell/useSessionSync.ts`, `frontend/src/shell/AppShell.tsx`, `frontend/src/shell/TabBar.tsx`, `frontend/src/shell/StatusBar.tsx`:
    - Đọc `windowId` & bootstrap payload khi khởi tạo cửa sổ phụ (mở thẳng file + đặt `activeLens` được yêu cầu cho riêng cửa sổ đó mà không ép cửa sổ 1 đổi Lens!).
    - **Lưu ý thiết kế quan trọng cho Dual-Lens**: khi 2 cửa sổ mở cùng 1 file với 2 Lens khác nhau (Cửa sổ 1: `Document`, Cửa sổ 2: `Data Grid`), `OpenTab.activeLens` là trạng thái cục bộ của từng cửa sổ/tab; chỉ cửa sổ đang được người dùng chủ động chuyển `ViewSwitcher` mới ghi nhận `ActiveLens` ưa thích lần mở sau vào Sidecar, còn sự kiện `session:updated` từ cửa sổ B **không được** cưỡng bức đổi `activeLens` đang mở trên cửa sổ A.
    - Tự động gọi `SessionService.RegisterWorkspaceRoot(dto.sessionId, workspaceRoot)` khi mở file trong một workspace hoặc khi đổi `workspaceRoot` cho tất cả các tab đang mở thuộc thư mục con của workspace đó (Gap **G1**).
    - Khôi phục `dto.uiState.activeLens` khi mở file lần đầu trên cửa sổ chính (Gap **G3**), kèm fallback an toàn về `raw` khi `dto.isLargeFile == true`.
    - Kích hoạt nút **Split to New Window** ở cụm phải Titlebar + menu chuột phải trên từng Tab (`Q-14: C`).
    - Thêm chỉ báo `N cửa sổ đồng bộ` (`dto.subscriberCount > 1`) ở góc phải `StatusBar` và cơ chế đánh dấu `lastSyncedBlockId` / `lastSyncedRevision` kích hoạt hiệu ứng CSS **Live Sync Flash** (`450ms ease-out`, nền/viền `accent-pine-wash`, tự tắt khi `prefers-reduced-motion: reduce`).
    - Đồng bộ Rename/Delete file từ Sidebar với danh sách `tabs` đang mở (Gap **G3**).
- **Test Cases**:
  - Go unit test `WindowService`: tạo bootstrap cho `win-2`, đóng cửa sổ phụ tự động thu hồi `SubscriberCount` từ `2 → 1`.
  - Frontend Vitest:
    - Hai hook/view mô phỏng `win-1` (`wysiwyg`) và `win-2` (`datagrid`) nhận chung `session:updated` → nội dung cập nhật tức thời, `win-1` giữ nguyên Lens `wysiwyg` (không bị nhảy sang `datagrid`), `StatusBar` hiện `2 cửa sổ đồng bộ`.
    - Mở file khi đã mở Workspace tự gọi `RegisterWorkspaceRoot`.
    - Đổi tên / xóa file đang mở từ Sidebar cập nhật/đóng tab sạch sẽ.
- **Exit Criteria**:
  - `go test ./cmd/mdui/... ./internal/wailsapi/...` & Vitest shell tests PASS; `-smoke-check` mới PASS exit `0`.

---

### M2.2 — Block-Synced Document WYSIWYG Surface & Local Relative Assets
- **Phụ thuộc**: `M2.0`. (Chạy song song với `M2.1`, `M2.4`, `M2.5`).
- **Chiến lược kỹ thuật WYSIWYG tuân thủ `ADR-0001` & `I2`**:
  - Thay vì dùng một trình soạn thảo monolithic biến toàn bộ tài liệu thành cây DOM duy nhất rồi serialize lại cả file từ đầu (nguyên nhân làm hỏng khoảng trắng, đổi `*` thành `-` và phá hủy `git diff` ở các khối không chạm tới), tầng `frontend/src/editor/` triển khai kiến trúc **Block-Addressed Document Surface**:
    1. Tài liệu render thành danh sách tuần tự các `DocumentBlockRow` theo đúng `dto.document.Blocks` (đặt dưới slot `PropertiesForm` ở đầu tờ giấy `Surface Sheet` rộng tối đa `780px`, measure `72ch`).
    2. Mỗi block chuẩn (`heading`, `paragraph`, `blockquote`, `list`, `code_block`, `thematic_break`) hiển thị bề mặt đọc/sửa trực quan đúng hệ typography `DESIGN.md` (`Newsreader` cho H1–H3, `Inter 15px` hoặc toggle `Newsreader 17px` `Q-09: A` cho thân bài, `JetBrains Mono` cho code).
    3. Khi một block đang ở trạng thái đọc/tương tác nhẹ:
       - Checkbox task item tick trực tiếp gọi `SessionService.ToggleTask(sessionId, rev, taskId, checked)` (chỉ đổi đúng 1 byte `x`/` ` ở Go!).
       - Nút Copy trên `CodeBlock` sao chép `Code.Content` vào clipboard.
       - Bảng GFM hiển thị bảng đọc rõ nét kèm **`Inline Section Lens Pill`** (`Document ▾ | Data Grid`) ở góc phải trên khi hover/`focus-within` (`Q-12: A`); chọn `Data Grid` chuyển riêng bảng đó sang component Data Grid inline ngay trong mạch bài viết và lưu `sectionLenses[blockAnchor] = "datagrid"` vào Sidecar.
    4. Khi người dùng click hoặc nhấn `Enter` vào một block văn bản để biên tập nội dung: block chuyển mượt tại chỗ sang bộ soạn thảo cấp block (Prose-styled inline block editor / micro CodeMirror 6 với formatting toolbar nhẹ `Bold`, `Italic`, `Strikethrough`, `Code`, `Link`, phím tắt `Ctrl+B`, `Ctrl+I`, `Ctrl+K`, `Esc`/blur/chuyển block để commit, `Enter` hai lần ở cuối để tách/thêm block nối tiếp). Khi commit, chỉ gọi **`SessionService.ReplaceBlockMarkdown(sessionId, baseRev, block.ID, nextBlockMarkdown)`** — 100% các block còn lại trên file `.md` không bị serialize lại dù chỉ 1 byte!
- **Files / Packages**:
  - `frontend/src/editor/DocumentEditor.tsx` (bề mặt tờ giấy `Surface Sheet`, quản lý `focusedBlockId`, phím điều hướng ↑/↓ giữa các block, toggle `Inter` / `Newsreader` serif, banner gợi ý chuyển `Raw` khi `isLargeFile`).
  - `frontend/src/editor/BlockRenderer.tsx` (điều phối hiển thị từng `BlockKind` + viền `Live Sync Flash` khi block vừa được cập nhật từ cửa sổ khác).
  - `frontend/src/editor/InlineMarkdownView.tsx` (parser & renderer inline GFM an toàn không dùng `dangerouslySetInnerHTML`: bold, italic, strikethrough, inline code, autolink/link mở trình duyệt ngoài an toàn, inline image qua `/__local_asset__`, `<br>`, và hook cho inline KaTeX `$...$`).
  - `frontend/src/editor/BlockProseEditor.tsx` (biên tập cục bộ từng block với toolbar định dạng, `flush()` trước `Ctrl+S`/chuyển tab/chuyển Lens giống hợp đồng `EditorSurfaceHandle` của `RawMarkdownEditor`).
  - `frontend/src/editor/SectionLensPill.tsx` (`section-lens-pill` theo `DESIGN.md` §3).
  - `frontend/src/editor/LocalImage.tsx` (phân giải đường dẫn tương đối sang `/__local_asset__?session=<id>&rel=<encoded>`, bỏ qua URL `https://`/`data:` ngoài; khi lỗi `onError` hiển thị khung placeholder `signal-crimson-wash` ghi rõ đường dẫn tương đối bị thiếu mà không xóa cú pháp gốc — `EC-09`).
  - `frontend/src/editor/useClipboardImagePaste.ts` (dùng chung cho cả `DocumentEditor` và `RawMarkdownEditor`: bắt `ClipboardEvent` chứa file `image/*` → đọc bytes → gọi `WorkspaceService.PasteClipboardImage` → chèn `![paste-...](./assets/...)` tại block/con trỏ đang focus).
- **Test Cases**:
  - Sửa 1 đoạn văn giữa bài có Frontmatter + Bảng + HTML thô → chỉ gọi `ReplaceBlockMarkdown` với đúng `BlockID` của đoạn văn đó; chuyển sang `Ctrl+S` gọi `flush()` trước khi `Save`.
  - Tick task item trong chế độ `Document` → gọi `ToggleTask` với đúng `TaskItem.ID`.
  - `LocalImage`: render đúng URL `/__local_asset__` cho `./assets/ảnh chụp 1.png` và `<./my pic.png>`; giả lập sự kiện `error` (404) → hiển thị placeholder `EC-09` kèm đường dẫn gốc.
  - Dán ảnh `image/png` từ Clipboard (`Ctrl+V`) → gọi `PasteClipboardImage` và chèn đúng cú pháp Markdown tương đối.
  - Toggle `Inline Section Lens Pill` trên bảng → lưu `sectionLenses` vào Sidecar qua `UpdateUIState`, không đánh dấu file `dirty`.
- **Exit Criteria**:
  - Vitest suite cho `frontend/src/editor/` PASS; `tsc --noEmit` sạch lỗi kiểu.

---

### M2.3 — Embedded Interactive Widgets (Alerts, Mermaid, KaTeX, Raw HTML Passthrough)
- **Phụ thuộc**: `M2.2`.
- **Thư viện Frontend bổ sung** (`frontend/package.json`):
  - `dompurify` + `@types/dompurify` (khử độc HTML passthrough & SVG output chống Stored XSS — NFR Bảo mật PRD §6).
  - `mermaid` (lazy-loaded qua `import("mermaid")`, cấu hình `startOnLoad: false`, `securityLevel: "strict"`).
  - `katex` + `@types/katex` (lazy-loaded qua `import("katex")` kèm CSS `katex.min.css`, `throwOnError: false`).
- **Files / Packages**:
  - `frontend/src/editor/widgets/AlertWidget.tsx`:
    - Render `BlockKindAlert` với đúng 5 cặp màu wash/ink/line từ `DESIGN.md` (`NOTE`, `TIP`, `IMPORTANT`, `WARNING`, `CAUTION`, vạch trái `3px`).
    - Menu dropdown nhỏ trên nhãn loại Alert → gọi `SessionService.ChangeAlertType(sessionId, baseRev, block.ID, nextType)`.
    - Click phần thân callout cho phép sửa nội dung Alert và commit qua `ReplaceBlockMarkdown` (giữ nguyên tiền tố `> ` cho mọi dòng).
  - `frontend/src/editor/widgets/MermaidWidget.tsx`:
    - Nhận diện `BlockKindCodeBlock` có `Code.IsMermaid == true`.
    - *Preview mode*: Render sơ đồ SVG bất đồng bộ theo theme hiện hành (`light` / `dark`), đưa chuỗi SVG qua `DOMPurify.sanitize(..., { USE_PROFILES: { svg: true, svgFilters: true } })` trước khi mount.
    - *Edit mode*: Click nút `Sửa mã` (hoặc click sơ đồ) mở khung split `widget-code-frame` (CodeMirror 6 bên trái, live SVG preview bên phải; tự xếp dọc khi cửa sổ `< 760px`), nút `Áp dụng` / `Esc` đẩy `ReplaceBlockMarkdown` giữ nguyên loại dấu fence gốc (```` ``` ```` hoặc `~~~` từ `Code.FenceChar`).
    - *Error state*: Nếu cú pháp Mermaid đang gõ bị lỗi, giữ preview hợp lệ gần nhất và hiển thị thanh lỗi gọn nền `signal-crimson-wash` nêu dòng/thông điệp lỗi — tuyệt đối không văng uncaught exception hay chèn error SVG rác của Mermaid ra ngoài body.
  - `frontend/src/editor/widgets/MathWidget.tsx`:
    - Render `BlockKindMathBlock` (`$$...$$`) và hỗ trợ span `$...$` trong `InlineMarkdownView`.
    - Click vào khối `$$...$$` mở khung sửa LaTeX (CodeMirror 6 + live KaTeX preview); nếu cú pháp LaTeX lỗi, hiển thị thông báo lỗi rõ trong banner `signal-crimson-wash` mà không crash trang; commit qua `ReplaceBlockMarkdown` bảo toàn `Math.RawDelimiter`.
  - `frontend/src/editor/widgets/RawHtmlPassthroughWidget.tsx`:
    - Bọc `BlockKindRawHTML` / `BlockKindUnknown` (`block.IsPassthrough == true`) trong `raw-passthrough-card` (viền `1px dashed line-strong`, nhãn `HTML gốc — giữ nguyên byte`).
    - *Preview an toàn*: Khử độc qua `DOMPurify.sanitize` (cho phép các thẻ tài liệu phổ biến như `<details>`, `<summary>`, `<kbd>`, `<sub>`, `<sup>`, `<div align="...">`, `<img>` đã viết lại qua `/__local_asset__`; loại bỏ hoàn toàn `<script>`, `<iframe>`, `<object>`, `<embed>`, `<form>`, mọi thuộc tính `on*` và URI `javascript:`/`vbscript:`).
    - *Chế độ sửa thô*: Chỉ khi người dùng chủ động bật nút `Sửa HTML thô` và bấm `Áp dụng` mới gọi `ReplaceBlockMarkdown`; nếu không chạm tới, byte gốc trên đĩa giữ nguyên 100% (`EC-05`).
  - `frontend/src/security/sanitize.ts` (tập trung cấu hình `DOMPurify` + URL rewriter cho `src`/`href` trong HTML passthrough để dễ kiểm định bảo mật).
- **Test Cases (Unit + Security XSS Corpus)**:
  - **XSS Regression Corpus**: Kiểm thử `sanitize.ts` và `RawHtmlPassthroughWidget` với bộ payload độc hại: `<img src=x onerror=alert(1)>`, `<svg onload=alert(1)>`, `<a href="javascript:alert(1)">`, `<details ontoggle=alert(1)>`, `<iframe src="file:///C:/Windows/win.ini">`, `<img src="../../../../etc/passwd">` → 100% vector thực thi script bị tước bỏ, ảnh tương đối bị buộc đi qua `/__local_asset__`.
  - `AlertWidget`: đổi `NOTE` → `CAUTION` gọi đúng `ChangeAlertType`; kiểm tra đủ 5 biến thể class màu semantic.
  - `MermaidWidget` & `MathWidget`: nhập cú pháp hợp lệ render preview; nhập cú pháp sai hiển thị error banner `signal-crimson-wash` và không throw lỗi làm đổ React tree.
- **Exit Criteria**:
  - 100% test widgets & XSS corpus PASS; xác nhận `mermaid` và `katex` được tách dynamic chunk.

---

### M2.4 — Lens 1: Metadata Properties Form (YAML Frontmatter)
- **Phụ thuộc**: `M2.0`. (Chạy song song với `M2.1`, `M2.2`/`M2.3`, `M2.5`).
- **Files / Packages**:
  - `frontend/src/lenses/properties/PropertiesPanel.tsx` (`properties-panel` theo `DESIGN.md` §7: lưới 2 cột `140px 1fr`, thu gọn/mở rộng mượt `180ms`, hiển thị ở đỉnh chế độ `Document WYSIWYG`).
  - `frontend/src/lenses/properties/PropertyFieldControl.tsx`:
    - Ánh xạ `FrontmatterField.Kind` từ `dto.document.Frontmatter`:
      - `"string"` → Text input (`Inter 13px`).
      - `"date"` (`YYYY-MM-DD` / RFC3339) → Date input + fallback giữ nguyên chuỗi timezone nếu là RFC3339 đầy đủ.
      - `"number"` → Number input (`JetBrains Mono`, `tabular-nums`).
      - `"bool"` → Accessible switch/checkbox (`role="switch"`).
      - `"list"` → Multi-tag chips editor (`rounded.pill`, Enter/dấu phẩy để thêm chip, Backspace/`×` để xóa chip, truyền `preserveStyle: true` để Go giữ nguyên `[a, b]` inline hay `- a` block list).
      - `"map"` / cấu trúc lồng phức tạp → Khung YAML thu gọn mở mini CodeMirror 6 sửa YAML cục bộ cho khóa đó (không ép phẳng mất cấu trúc).
  - `frontend/src/lenses/properties/AddPropertyRow.tsx` (thêm khóa mới với bộ chọn kiểu: `Text`, `Number`, `Date`, `Boolean`, `Tags`; nếu tài liệu chưa có Frontmatter, hiển thị thanh mảnh *"Chưa có YAML Frontmatter — + Thêm Property"* tạo mới khối `---` đầu file).
- **Quy tắc biến đổi & Xử lý lỗi**:
  - Mọi cập nhật trường gọi `SessionService.PatchFrontmatter` (`PreserveStyle: true` mặc định khi sửa khóa đã có).
  - Nếu `Frontmatter.Valid == false` (người dùng viết sai cú pháp YAML từ IDE ngoài), hiển thị banner lỗi `signal-crimson` kèm `Frontmatter.ParseError` và khung sửa `RawYAML` trực tiếp qua `ReplaceBlockMarkdown(frontmatter.ID, ...)` để người dùng sửa lỗi mà không khóa file.
- **Test Cases**:
  - Render đầy đủ 6 kiểu dữ liệu (`string`, `date`, `number`, `bool`, `list`, `map`); sửa giá trị từng kiểu gửi đúng payload `FrontmatterPatchRequest`.
  - Thêm/xóa tag chip; xóa một trường `×` gửi `Deletions: [key]`.
  - Tài liệu chưa có Frontmatter → hiển thị trạng thái thu gọn `+ Thêm Property` → bấm thêm gọi `PatchFrontmatter` tạo khối mới.
  - Tài liệu có YAML lỗi cú pháp (`Valid: false`) → khóa form trường, hiển thị thông báo lỗi và cho phép sửa thô.
- **Exit Criteria**:
  - Vitest suite `frontend/src/lenses/properties/` + test tích hợp Go `PatchFrontmatter` bảo toàn comment `#` PASS 100%.

---

### M2.5 — Lens 2: Interactive Data Grid (Full-Page & Inline Section)
- **Phụ thuộc**: `M2.0`. (Chạy song song với `M2.1`, `M2.2`/`M2.3`, `M2.4`).
- **Files / Packages**:
  - `frontend/src/lenses/datagrid/DataGridLens.tsx` (chế độ toàn trang `LensKind.LensDataGrid`: chứa **Table Selector** khi có `> 1` bảng, hoặc render `EmptyLensState` `EC-06` khi file có `0` bảng với 2 nút *Quay lại Document* và *Chèn mẫu bảng chuẩn vào cuối file*).
  - `frontend/src/lenses/datagrid/DataGridSurface.tsx` (lõi bảng dùng chung cho cả Full-Page `DataGridLens` và Inline Section trong `DocumentEditor`):
    - **Toolbar**: Ô tìm kiếm nhanh, popover Filter nhiều điều kiện (`contains`, `equals`, `not_contains`, `gt`, `lt`, `is_empty`), menu Ẩn/hiện cột, nút `+ Hàng`, `+ Cột`, **`Sidecar-Only Filter Badge`** (hiện khi có bất kỳ sort/filter/hidden column nào đang bật — `Q-11: A`, kèm nút `×` xóa nhanh về gốc), và nút **`Áp dụng thứ tự vào file` (`Commit Sort`, `button-commit-sort`)**.
    - **Header (`grid-header-cell`, `32px`)**: Click sắp xếp *View-only* (`asc` → `desc` → `none`, hỗ trợ `Shift+Click` multi-column sort), menu cột (Căn lề `Trái / Giữa / Phải`, Chèn cột trái/phải, Di chuyển cột trái/phải, Đổi tên tiêu đề cột, Xóa cột), tay nắm kéo độ rộng cột; cột đầu tiên `position: sticky; left: 0` trên màn hình hẹp `< 900px`.
    - **Body & Virtualization (`grid-body-cell`, `34px` cố định theo `Q-13: A`)**:
      - Tự động phát hiện cột thuần số để căn phải + bật `mono-tabular` (`tabular-nums`).
      - Chế độ xem ô: render inline Markdown (`**bold**`, `*italic*`, `` `code` ``, link, `<br>` xuống dòng gọn).
      - Chế độ sửa ô (`Double-click` hoặc `Enter` / `F2`, điều hướng `Tab` / `Shift+Tab` / `Enter` / `Esc`): input biên tập trực tiếp, commit qua `SessionService.PatchTable` với `CellEdits: [{ row: originalRowIndex, col: originalColIndex, value }]` (luôn ánh xạ về **`originalRowIndex` và `originalColIndex` thực tế trong file `.md`** ngay cả khi đang bật View-only filter/sort/hidden columns!).
      - Cảnh báo trực quan trên các dòng nằm trong `Table.ExtraCells` (`EC-04`).
      - **Row Virtualization (`EC-10`)**: Khi số dòng sau lọc `> 200`, chỉ mount vào DOM các dòng nằm trong cửa sổ nhìn thấy (`viewport + overscan 12 dòng`, chiều cao hàng chuẩn `34px`), giữ 60fps trên bảng `5.000+` dòng mà không cần thêm thư viện nặng.
  - `frontend/src/lenses/datagrid/gridViewEngine.ts` (hàm thuần khiết tính toán projection từ `TableBlock.Rows` + `GridViewConfig` → `{ projectedRows: Array<{ originalRowIndex: number; cells: string[] }>, visibleCols: Array<{ originalColIndex: number; header: string }>, isReordered: boolean }`).
- **Quy tắc bất biến Ranh giới View vs File**:
  1. Bấm tiêu đề cột để Sort, nhập Filter, hoặc Ẩn cột → **chỉ** gọi `SessionService.UpdateUIState` lưu `gridViews["table#<idx>"]` vào SQLite Sidecar. File `.md` trên RAM không đổi (`dirty` không bật, `Revision` không tăng).
  2. Sửa ô khi đang Filter/Sort → dùng `projectedRow.originalRowIndex` gửi `PatchTable` về Go để sửa đúng dòng thật trong file `.md`.
  3. Bấm **`Áp dụng thứ tự vào file` (`Commit Sort`)** → lấy mảng hoán vị đầy đủ `commitRowOrder` (các dòng thỏa filter/sort theo thứ tự mới; nếu đang có filter ẩn bớt một số dòng, nút `Commit Sort` yêu cầu áp dụng thứ tự Sort trên toàn bộ dòng của bảng để không làm mất dòng nào!) → gọi `SessionService.PatchTable(..., { blockId, commitRowOrder })` → xóa quy tắc `sort` tạm khỏi `GridViewConfig` trong Sidecar.
- **Test Cases**:
  - `gridViewEngine.test.ts`: kiểm tra multi-column sort (số học vs chuỗi tiếng Việt `Intl.Collator('vi')`), multi-filter predicates, hidden columns, và tính toán `commitRowOrder` bảo toàn đủ `N` chỉ số dòng `0..N-1` (0 dòng nào bị rơi mất kể cả khi đang bật filter!).
  - `DataGridLens.test.tsx`:
    - File không có bảng → hiển thị `EmptyLensState` (`EC-06`), không tự sửa file; bấm *Chèn mẫu chuẩn* mới gọi `AppendTemplate`.
    - Bật Sort cột → gọi `UpdateUIState` (không gọi `PatchTable`), hiện `Sidecar-Only Filter Badge`, bật sáng nút `Áp dụng thứ tự vào file`.
    - Sửa 1 ô khi đang Sort ngược → `PatchTable` nhận đúng `originalRowIndex` gốc trong file `.md` (không sửa nhầm dòng theo vị trí hiển thị).
    - Bấm `Áp dụng thứ tự vào file` → gọi `PatchTable` với `commitRowOrder` và xóa sort tạm khỏi Sidecar.
    - Render bảng `5.000` dòng với virtualization → số lượng `<tr>` thực tế trong DOM `< 80`, không treo jsdom/WebView (`EC-10`).
- **Exit Criteria**:
  - Toàn bộ unit & component tests cho `gridViewEngine` và `DataGridLens` PASS; kiểm chứng sửa 1 ô trên bảng lớn giữ nguyên 100% các dòng không chạm tới.

---

### M2.6 — Font Packaging, Bundle Code-Splitting & Phase 2 Exit Gate
- **Phụ thuộc**: `M2.1`, `M2.3`, `M2.4`, `M2.5`.
- **Files / Packages**:
  - `frontend/public/fonts/` & `frontend/src/styles/fonts.css`:
    - Nhúng các file `.woff2` subset (`latin` + `vietnamese`) cho `Inter` (400, 500, 600), `Newsreader` (400, 600, italic), và `JetBrains Mono` (400, 500) kèm file `OFL-LICENSES.txt` (`Q-10: A`, `font-display: swap`), đảm bảo 100% hiển thị tiếng Việt có dấu chồng (`Ệ`, `Ổ`, `Ắ`) offline không phụ thuộc máy người dùng.
  - `frontend/vite.config.ts`:
    - Cấu hình `build.rollupOptions.output.manualChunks` tách riêng `vendor-codemirror`, `vendor-mermaid`, `vendor-katex` khỏi main shell chunk để giữ main JS bundle `< 350 kB` (loại bỏ cảnh báo chunk `> 500 kB` ở cuối Phase 1) và tăng tốc mở cửa sổ thứ 2 (`Split Window`).
  - `ARCHITECTURE.md`:
    - Đồng bộ chữ ký các service methods mới của `M2.0`/`M2.1` (`Q-05: A`).
- **Các bước nghiệm thu bắt buộc (Phase 2 Exit Gate)**:
  1. **Go Test & Benchmark Suite**:
     - `go test -count=1 ./...` PASS 100% (kèm `CGO_ENABLED=0 go build ./internal/sidecar/...`).
     - `go test -bench=BenchmarkScan1MiB -benchmem -run=^$ -count=3 ./internal/mdscan/...` giữ vững `< 80 ms/op`.
  2. **Frontend Test, XSS Audit & Production Bundle**:
     - `npm test` (Vitest) PASS toàn bộ suites (`shell`, `raw`, `editor`, `widgets` + XSS corpus, `properties`, `datagrid` + 5.000-row virtualization).
     - `npm run build` (`tsc --noEmit && vite build`) PASS, không còn chunk main shell vượt trần, xác nhận `mermaid` & `katex` tách thành lazy chunks riêng.
     - `wails3 task check:wails-version` (`v3.0.0`) & `wails3 task build` tạo `bin/mdui.exe` sạch.
  3. **Live Entrypoint `-smoke-check` (Rule 2 — Mandatory)**:
     - Chạy `.\bin\mdui.exe -state-dir <tmp> -smoke-check .\testdata\fixtures\sample-smoke.md` từ gốc module → exit `0`.
     - Copy `.env.example` sang thư mục tạm, đặt `MDUI_STATE_DIR=./.smoke-state`, chạy từ một `CWD` khác → xác nhận `StateDir` phân giải theo thư mục chứa `.env`, kiểm chứng Dual-Subscriber In-RAM Live Sync, `RegisterWorkspaceRoot` + `/__local_asset__` (`200 OK` / `403 Forbidden`), và `noopSHA256Match=true`, exit `0`.
  4. **Real Dual-Window Desktop GUI Verification (Windows)**:
     - Mở tài liệu phức tạp (có YAML Frontmatter comment `#` + GitHub Alerts + Mermaid + KaTeX + HTML `<details>` + Bảng GFM + ảnh tương đối) trên **Cửa sổ 1 (`Document WYSIWYG`)**.
     - Bấm **`Split Window`** mở cùng tài liệu trên **Cửa sổ 2 (`Data Grid`)**.
     - Thử Sort/Filter trên Cửa sổ 2 → xác nhận `Sidecar-Only Filter Badge` bật sáng, file **không** bị đánh dấu `*` dirty.
     - Sửa 1 ô bảng trên Cửa sổ 2 → Cửa sổ 1 lóe `Live Sync Flash` và cập nhật giá trị ô tức thời trong RAM (`< 30 ms`), cả 2 cửa sổ hiện cờ `*` dirty và `2 cửa sổ đồng bộ`.
     - Sửa 1 trường Properties & đổi loại 1 GitHub Alert trên Cửa sổ 1, dán 1 ảnh từ Clipboard (`Ctrl+V`), bấm `Ctrl+S` → chạy `git diff` xác nhận **chỉ đúng các khối vừa sửa thay đổi**, comment `#` trong YAML, khối `<details>` HTML thô và các dòng bảng không đụng tới giữ nguyên 100% byte gốc.

---

## 4. Bảng Rủi ro Kỹ thuật Giai đoạn 2 & Biện pháp Giảm thiểu

| Rủi ro | Mức độ | Dấu hiệu / Tác động | Biện pháp giảm thiểu |
| :--- | :--- | :--- | :--- |
| **Stored XSS qua khối Raw HTML Passthrough hoặc SVG của Mermaid** | Cao | File `.md` tải từ ngoài gài `<img onerror=...>` hoặc `<script>` trong SVG thực thi mã trong WebView có quyền gọi Wails bindings. | Khử độc 100% HTML passthrough và Mermaid SVG output qua `DOMPurify` với allowlist chặt; cấu hình Mermaid `securityLevel: 'strict'`; viết lại mọi `img[src]` tương đối đi qua `/__local_asset__` đã có CSP sandbox cho `.svg`. |
| **Sửa nhầm dòng/cột bảng khi đang bật View-only Filter / Sort / Hidden Columns** | Cao | Người dùng lọc bảng còn 5 dòng, sửa dòng hiển thị thứ 2 nhưng ghi đè nhầm vào dòng thứ 2 của bảng gốc trên đĩa. | `gridViewEngine` luôn đính kèm `originalRowIndex` và `originalColIndex` gốc từ `TableBlock` trên mọi ô được chiếu; `Commit Sort` luôn tính hoán vị đầy đủ `0..N-1` cho toàn bộ dòng của bảng (cấm ghi cắt mất dòng đang bị filter ẩn). |
| **Xung đột trạng thái Lens giữa 2 cửa sổ mở cùng file (Dual-Lens Clobbering)** | Cao | Cửa sổ 1 đang mở `Document`, Cửa sổ 2 chuyển sang `Data Grid` phát event làm Cửa sổ 1 bị nhảy theo sang `Data Grid`. | Tách rõ `OpenTab.activeLens` (trạng thái view cục bộ của từng cửa sổ/tab) khỏi `SessionViewDTO` payload đồng bộ nội dung; `session:updated` chỉ đồng bộ dữ liệu tài liệu, `Revision` và `dirty`, không ép cửa sổ khác đổi Lens đang xem. |
| **Rò rỉ Subscriber / Watcher khi đóng cửa sổ phụ (`Split Window`)** | Trung bình | Đóng cửa sổ thứ 2 rồi đóng cửa sổ chính nhưng `SubscriberCount` không về `0`, giữ file watcher mở. | Đăng ký hook `WindowClosing` trên mỗi cửa sổ phụ tại Go để gọi `CloseSubscriber` theo `windowID` (idempotent với `SessionService.CloseTab` từ Frontend). |
| **Phình kích thước JS Bundle và chậm mở cửa sổ thứ 2 do `mermaid` + `katex`** | Trung bình | `mermaid` (~1.5 MB minified) làm chậm thời gian khởi tạo cửa sổ mới nếu nạp đồng bộ ở entrypoint. | Dùng `dynamic import()` trong `MermaidWidget` và `MathWidget` kết hợp `manualChunks` trong Vite; cửa sổ không chứa Mermaid hoặc đang ở chế độ `Data Grid`/`Raw` không phải tải chunk `mermaid`. |
| **Mất dữ liệu đang gõ dở ở Block Editor khi bấm `Ctrl+S` hoặc chuyển Lens** | Trung bình | Người dùng gõ trong block WYSIWYG/Properties/Grid cell rồi bấm ngay `Ctrl+S` trước khi blur/debounce chạy xong. | Chuẩn hóa giao diện `ActiveSurfaceHandle { flush(): Promise<void> }` cho tất cả bề mặt (`DocumentEditor`, `PropertiesPanel`, `DataGridLens`, `RawMarkdownEditor`), buộc `AppShell` gọi `await flush()` trước mọi thao tác `Save`, `Undo`, `Redo`, đổi Tab hoặc đổi Lens. |
