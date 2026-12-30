# Kế hoạch Triển khai Giai đoạn 3 (PLAN_PHASE3.md)

- **Hệ thống**: Markdown Visual & Structured UI Editor (`mdui`)
- **Phạm vi**: Giai đoạn 3 — App UI Lenses nâng cao (**Lens 3: Kanban Board**, **Lens 4: Card / List Dashboard & Detail Drawer**, **Lens 5: Slide Deck `16:9` & Presentation `F5`**), Inline Section Lenses mở rộng, OS Recycle Bin/Trash & Nghiệm thu v1.0 Full 5-Lens E2E
- **Tiền đề**: Giai đoạn 1 (`M1.0`–`M1.7` trong [PLAN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN.md)) và Giai đoạn 2 (`M2.0`–`M2.6` trong [PLAN_PHASE2.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN_PHASE2.md)) đã hoàn thành và vượt qua toàn bộ kiểm định độc lập
- **Tài liệu tham chiếu**: [PRD.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md), [ARCHITECTURE.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/ARCHITECTURE.md), [DESIGN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/DESIGN.md), [PLAN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN.md), [PLAN_PHASE2.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN_PHASE2.md), [QA.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/QA.md)
- **Module Go**: `github.com/antigravity/mdui` (`go 1.26.0`) | **Shell**: Wails v3 (`v3.0.0`, pin cứng)

---

## 1. Mục tiêu, Phạm vi & Điểm nối Kiến trúc từ Nghiệm thu Phase 2

### 1.1. Mục tiêu kỹ thuật cốt lõi Giai đoạn 3
Hoàn thiện mảnh ghép cuối cùng của lộ trình v1.0 ([PRD.md §7](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md) — Giai đoạn 3), kích hoạt đầy đủ cả **5 App UI Lenses** và chế độ nhúng **Inline Section Lenses** trên cùng một nền Go Lossless Session Engine:

| Bất biến | Cam kết kiểm chứng mở rộng trong Giai đoạn 3 | Module chịu trách nhiệm |
| :--- | :--- | :--- |
| **I1 — 100% Pure Markdown** | Cấp Heading cột Kanban (`kanbanHeadingLv`: Tự động / `H1..H4`), ô tìm kiếm & bộ lọc chip thuộc tính của **Card Dashboard** (`cardViews`), và chế độ **Inline Kanban / Inline Cards** (`sectionLenses`) chỉ lưu trong SQLite Sidecar (`document_ui_states`), hiển thị qua `Sidecar-Only Filter Badge`, tuyệt đối không ghi comment/metadata vào file `.md` và không bật cờ `*` dirty. | `internal/sidecar`, `internal/session`, `frontend/src/lenses/{kanban,cards}`, `frontend/src/shell/StatusBar.tsx` |
| **I2 — Surgical Source-Range Patching** | Kéo-thả thẻ **Kanban** (kèm cây con thụt lề), sửa thuộc tính `- Key: Value` hoặc mô tả trong **Card Detail Drawer**, và thêm/xóa/kéo-thả đảo trang **Slide `---`** chỉ cắt/ghép đúng lát cắt `Touched []ByteRange` tại Go; 100% ghi chú đầu/cuối cột Kanban (`EC-01`), Setext Heading H2 / Frontmatter / fenced `---` (`EC-02`), `LF`/`CRLF`, BOM và dấu `-`/`*`/`+` ngoài vùng chạm được giữ nguyên tuyệt đối. | `internal/mdscan`, `internal/mdpatch`, `internal/wailsapi` |
| **I3 — Bi-directional Structural Mapping & 5-Lens Live Sync** | Cùng một tài liệu phức tạp mở song song trên nhiều cửa sổ (ví dụ Cửa sổ 1: `Document WYSIWYG`, Cửa sổ 2: `Kanban Board` hoặc `Slide Deck 16:9`) đồng bộ hai chiều tức thời trong RAM (`< 30 ms` p95) qua Wails v3 Event Bus mà không đè `activeLens` cục bộ của từng cửa sổ. | `cmd/mdui`, `internal/session`, `internal/wailsapi`, `frontend/src/shell`, `frontend/src/lenses/{kanban,cards,slides}` |

### 1.2. Bốn điểm nối kiến trúc phát hiện từ kiểm định mã nguồn Phase 2 cần giải quyết ngay ở `M3.0`
1. **B1 — Hỗ trợ ghi đè `KanbanHeadingLv` (`H1..H4`) trong `mdscan` & `MoveKanbanTaskOp`**:
   - Hiện tại `mdscan.Scan` chỉ dựng `doc.KanbanSections` theo duy nhất cấp Heading tự động phát hiện, và `applyMoveKanbanTask` (`internal/mdpatch/task.go`) từ chối thao tác nếu `TaskBlockID` không nằm trong `doc.KanbanSections` mặc định đó.
   - Khi người dùng chuyển bộ chọn cấp Heading cột trên UI sang `H1..H4` (lưu Sidecar `kanbanHeadingLv`), cần hàm thuần khiết `mdscan.BuildKanbanSectionsForLevel(blocks []Block, level int) []KanbanSection` và mở rộng `MoveKanbanTaskOp` nhận `HeadingLevel int` (`0` = tự động, `1..4` = tường minh), đồng thời bổ sung `AddKanbanTaskOp` và `AddKanbanColumnOp` bảo toàn `HeaderNoteIDs`/`FooterNoteIDs` (`EC-01`).
2. **B2 — Hoàn thiện AST Projections, `mdpatch` Primitives & `SessionService` Typed RPCs cho Lenses 3–5**:
   - Triển khai các primitive đã hoãn có chủ đích từ `Q-02: A` ([QA.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/QA.md)):
     - **Lens 3**: Expose `MoveKanbanTask`, `AddKanbanTask`, `AddKanbanColumn` trên `SessionService` (đổi tên cột Kanban dùng trực tiếp `ReplaceBlockMarkdown` trên `HeadingBlockID`).
     - **Lens 4**: Bổ sung projection `StructuredSection` trong `mdscan` (nhận diện chuỗi tiểu mục lặp lại cùng cấp `H2..H4` có danh sách `- Key: Value` / `- **Key**: Value` + phần thân mô tả) và `PatchStructuredSectionOp` trong `mdpatch` + RPC `SessionService.PatchStructuredSection`.
     - **Lens 5**: Bổ sung projection `SlideSegment` trong `mdscan` (tách phân đoạn theo `BlockKindThematicBreak` cấp root, tuân thủ tuyệt đối `EC-02`) và 3 phép biến đổi `ReorderSlidesOp`, `InsertSlideOp`, `DeleteSlideOp` trong `mdpatch` + các RPC tương ứng trên `SessionService`.
3. **B3 — Mở rộng Sidecar Schema (`002_card_views.sql`) & Drift Reconciliation (`EC-08`) cho Card Filters**:
   - Bổ sung trường `CardViews map[string]CardViewConfig` vào `sidecar.DocumentUIState` / `UIStatePatch` qua migration nhúng `002_card_views.sql` (idempotent, không làm mất dữ liệu `001_init.sql`).
   - Mở rộng `sidecar.ReconcileWithDocument` để tự động cắt bỏ các chip lọc thuộc tính Card trỏ tới cột bảng hoặc khóa `Key: Value` đã bị xóa từ IDE ngoài (`EC-08`), và nối vào `StatusBar` `Sidecar-Only Filter Badge`.
4. **B4 — Nâng cấp Xóa File sang Thùng rác Hệ điều hành (`OS Recycle Bin / Trash`, thuần Go không CGO)**:
   - Hoàn thành hạng mục chuyển từ Phase 2 ([PLAN_PHASE2.md §1.4](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN_PHASE2.md), `US-A3`, `Q-04`): bổ sung seam `workspace.TrashMover` sử dụng `shell32.dll` `SHFileOperationW` (`FOF_ALLOWUNDO`) qua `golang.org/x/sys/windows` trên Windows (0 CGO) và chuẩn FreeDesktop Trash / `~/.Trash` trên Linux/macOS, kèm adapter giả lập trong test để không làm bẩn thùng rác máy host khi chạy `go test`.

### 1.3. Hạng mục trong phạm vi (In-Scope Phase 3)
1. **Backend Projections, Surgical Ops (Kanban / Cards / Slides), Sidecar Migration & OS Trash (`M3.0`)**.
2. **Lens 3 — Kanban / Task Board (`M3.1`)**: Chế độ toàn trang & component Kanban tái sử dụng cho Inline Section; chọn cấp Heading `Auto / H1..H4`; bảo toàn & hiển thị `Column Header Note` / `Footer Note` (`EC-01`); kéo-thả chuột & bàn phím (`Space` + `Arrow`); tick task & sub-tasks; thêm thẻ/cột; ảo hóa danh sách khi cột có `> 150` thẻ (`EC-10`).
3. **Lens 4 — Card / List Dashboard & `400px` Detail Drawer (`M3.2`)**: Hỗ trợ cả 2 nguồn dữ liệu (**Table-backed** & **Heading-backed** `###` + `- Key: Value`); instant search & multi-chip attribute filters lưu Sidecar; lưới thẻ responsive (`>= 640px`); `DetailDrawer` sửa trực tiếp tiêu đề, trường `Key: Value` và thân Markdown (`ActiveSurfaceHandle.flush()`).
4. **Lens 5 — Slide / Deck View `16:9` & Fullscreen Presentation `F5` (`M3.3`)**: Tách trang theo `---` cấp root (`EC-02`); dải `Thumbnail Strip` (`160px` trái trên desktop / `76px` ngang đáy khi `< 900px`) hỗ trợ thêm, xóa, kéo-thả đảo thứ tự Slide; khung `16:9` Stage render đầy đủ GFM + Widgets (Alerts, Mermaid, KaTeX, LocalImage, HTML Passthrough) kèm click sửa block trực tiếp trên slide; chế độ trình chiếu toàn màn hình (`F5` / `Esc`, điều hướng `←` / `→` / `Space`).
5. **Shell Integration, Inline Section Lenses (`Inline Kanban` & `Inline Cards`) & View Indicators (`M3.4`)**: Kích hoạt đủ 6 tab trên `ViewSwitcher` (kèm chấm chỉ báo cấu trúc khả dụng), mở rộng `SectionLensPill` trong `DocumentEditor` cho bảng (`Document | Data Grid | Cards`) và cụm Heading task (`Document | Inline Kanban`), đồng bộ `StatusBar` Sidecar rules và hộp thoại xóa vào Thùng rác OS.
6. **Full 5-Lens E2E Integration, Performance Audit & v1.0 Exit Gate (`M3.5`)**: Nâng cấp `-smoke-check` kiểm chứng trọn vẹn chuỗi patch 5 Lenses, bộ test E2E đa cửa sổ trên tài liệu tổng hợp, benchmark `< 80 ms` (`1 MiB`), kiểm tra kích thước bundle và chạy live `-smoke-check` nghiệm thu v1.0.

### 1.4. Ngoài phạm vi Giai đoạn 3 (Giữ nguyên ranh giới Out-of-Scope v1.0 theo [PRD.md §5](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md))
- Cộng tác mạng thời gian thực (Cloud CRDT/OT), truy vấn SQL xuyên nhiều file toàn Vault, hệ thống plugin chạy mã bên thứ ba, xuất PDF/PPTX/DOCX chế bản nâng cao, và tự động sinh văn bản bằng AI.

---

## 2. Sơ đồ Phụ thuộc & Luồng Song song

Sau khi `M3.0` hoàn tất hợp đồng AST/Patch, migration Sidecar `002` và sinh sạch `frontend/bindings/`, **3 luồng phát triển UI Lenses (`M3.1`, `M3.2`, `M3.3`) chạy song song 100%** vì nằm ở các thư mục độc lập dưới `frontend/src/lenses/` và cùng tuân thủ giao diện `ActiveSurfaceHandle`:
- **Track K (Lens 3)**: `M3.1` (`frontend/src/lenses/kanban/`).
- **Track C (Lens 4)**: `M3.2` (`frontend/src/lenses/cards/`).
- **Track S (Lens 5)**: `M3.3` (`frontend/src/lenses/slides/`).

Sau đó `M3.4` gắn kết cả 3 Lenses vào `AppShell`, `DocumentEditor` (Inline Section Lenses) và `StatusBar`, trước khi chốt cổng nghiệm thu v1.0 tại `M3.5`.

```mermaid
flowchart LR
    M30["M3.0: Backend Ops (Kanban/Cards/Slides), Sidecar 002, OS Trash & Bindings"]
    M31["M3.1: Lens 3 — Kanban Board (Full & Inline Surface)"]
    M32["M3.2: Lens 4 — Card Dashboard & 400px Detail Drawer"]
    M33["M3.3: Lens 5 — Slide Deck 16:9 & F5 Presentation"]
    M34["M3.4: AppShell, Inline Section Pills & Trash UX Wiring"]
    M35["M3.5: Full 5-Lens E2E, Smoke Upgrade & v1.0 Exit Gate"]

    M30 --> M31
    M30 --> M32
    M30 --> M33
    M31 --> M34
    M32 --> M34
    M33 --> M34
    M34 --> M35
```

---

## 3. Kế hoạch Triển khai Chi tiết theo Milestone (`M3.0` → `M3.5`)

### M3.0 — Backend AST Projections, Surgical Patch Ops (Lenses 3–5), Sidecar `002` & Pure-Go OS Trash
- **Phụ thuộc**: `M2.6` (Phase 2 baseline).
- **Files / Packages**:
  - `internal/mdscan/types.go`, `internal/mdscan/kanban.go`, `internal/mdscan/sections.go`, `internal/mdscan/slides.go`, `internal/mdscan/scan.go`:
    - Tách và xuất hàm thuần khiết `BuildKanbanSectionsForLevel(blocks []Block, headingLevel int) []KanbanSection` (`0` = tự động chọn cấp `H1..H4` có nhiều cột/task nhất như hiện tại; `1..4` = chiếu theo đúng cấp Heading người dùng chọn trong phạm vi từng phân đoạn `---`). Bổ sung `KanbanByLevel map[int][]KanbanSection` (hoặc danh sách `KanbanSections` mặc định kèm helper đồng nhất) vào DTO không chứa `ByteRange`.
    - Bổ sung `StructuredSectionGroup`, `StructuredSection`, `SectionKeyValue`:
      - Quét các chuỗi tiểu mục cùng cấp lặp lại (`H2..H4`, tối thiểu `>= 2` tiểu mục cùng cấp dưới cùng một Heading cha hoặc cấp root, hoặc `>= 1` tiểu mục có danh sách bullet `- Key: Value` / `- **Key**: Value`).
      - Mỗi `StructuredSection` giữ `HeadingBlockID BlockID`, `Level int`, `Title string`, `AttrListBlockID BlockID` (nếu có khối list dẫn đầu chứa các dòng `Key: Value`), `KeyValues []SectionKeyValue` (`Key`, `Value`, `BoldKey bool`, `ListMark byte`), `BodyBlockIDs []BlockID`, và `BodyMarkdown string` (ghép sạch từ các block mô tả còn lại của tiểu mục đó; **0 `ByteRange`** lọt ra JSON).
    - Bổ sung `SlideSegment`:
      - Chia `doc.Blocks` thành mảng `Slides []SlideSegment` dựa **độc quyền** trên các block `BlockKindThematicBreak` ở cấp root (`EC-02`: Frontmatter dòng 1 đã tách riêng ở `doc.Frontmatter`; Setext Heading H2 mang `BlockKindHeading{Setext: true}` nên không bao giờ tách nhầm; `---` trong fenced code block nằm gọn trong `BlockKindCodeBlock`).
      - Mỗi `SlideSegment` gồm `Index int`, `Title string` (lấy từ Heading đầu tiên của phân đoạn hoặc dòng mở đầu rút gọn), `BlockIDs []BlockID`, `BreakBeforeID BlockID` (rỗng ở slide 0), `BreakAfterID BlockID` (rỗng ở slide cuối). Xử lý tất định cả trường hợp slide rỗng giữa hai dấu `---` liên tiếp.
  - `internal/mdpatch/ops.go`, `internal/mdpatch/apply.go`, `internal/mdpatch/task.go`, `internal/mdpatch/section.go`, `internal/mdpatch/slides.go`:
    - Mở rộng `MoveKanbanTaskOp` thêm `HeadingLevel int` (`0` = auto, `1..4` = explicit level); bổ sung:
      - `AddKanbanTaskOp{TargetHeadingBlockID mdscan.BlockID, Title string, TargetIndex int, HeadingLevel int}`: chèn `- [ ] <Title>` (dùng `ListMark` của danh sách đích hoặc `doc.Style.PreferredListMark`) vào đúng vị trí trong danh sách task của cột, giữ nguyên `HeaderNoteIDs` và `FooterNoteIDs` (`EC-01`).
      - `AddKanbanColumnOp{AfterHeadingBlockID mdscan.BlockID, Level int, Title string}`: chèn khối Heading cột mới (`## <Title>`) ngay sau phạm vi kết thúc của cột `AfterHeadingBlockID` (hoặc cuối phân đoạn Kanban hiện tại nếu rỗng), chuẩn hóa đúng `doc.Style.LineEnding`.
    - Triển khai `PatchStructuredSectionOp`:
      ```go
      type SectionKeyValueEntry struct {
          Key     string `json:"key"`
          Value   string `json:"value"`
          BoldKey *bool  `json:"boldKey,omitempty"` // nil = bảo toàn kiểu gốc của section
      }

      type PatchStructuredSectionOp struct {
          HeadingBlockID mdscan.BlockID
          Title          *string
          KeyValues      *[]SectionKeyValueEntry // nil = không chạm khối thuộc tính
          BodyMarkdown   *string                 // nil = không chạm phần thân mô tả
      }
      ```
      - Chỉ splice các dải byte thực sự thay đổi: dòng tiêu đề `HeadingBlockID` (bảo toàn ATX `###` vs Setext), khối `AttrListBlockID` (bảo toàn dấu `-`/`*`/`+` và quy ước `- **Key**: Value` hay `- Key: Value` của tiểu mục đó; tự tạo khối list ngay dưới Heading nếu tiểu mục chưa có thuộc tính), và dải byte `[firstBodyBlock.Start .. lastBodyBlock.End)` cho `BodyMarkdown`.
    - Triển khai 3 phép biến đổi Slide (`EC-02`, `I2`):
      - `ReorderSlidesOp{SlideOrder []int}`: kiểm tra hoán vị đầy đủ `0..N-1`; trích xuất nguyên lát cắt `[]byte` của từng phân đoạn Slide (từ sau dòng `BreakBefore` tới trước dòng `BreakAfter`), ghép lại quanh các dấu phân cách `---` gốc với đúng `doc.Style.LineEnding`, giữ nguyên 100% UTF-8 BOM và khối YAML Frontmatter ở đầu file. Hoán vị trùng thứ tự `0..N-1` trả về `noopResult(raw)` (`SHA-256` không đổi).
      - `InsertSlideOp{AfterSlideIndex int, ContentMarkdown string}`: `AfterSlideIndex` thuộc `[-1 .. N-1]` (`-1` chèn slide mới lên đầu sau Frontmatter kèm `---` ngăn cách với slide cũ; `>= 0` chèn `\n\n---\n\n<ContentMarkdown>` ngay sau kết thúc của slide `AfterSlideIndex`).
      - `DeleteSlideOp{SlideIndex int}`: xóa lát cắt byte của slide `SlideIndex` cùng đúng **1** dấu `---` liền kề (`BreakBefore` nếu `SlideIndex > 0`, hoặc `BreakAfter` nếu `SlideIndex == 0` và `N > 1`); trả lỗi typed `ErrCannotDeleteLastSlide` nếu `N <= 1` để người dùng không vô tình xóa trắng toàn bộ tài liệu từ thanh thumbnail.
  - `internal/sidecar/migrations/002_card_views.sql`, `internal/sidecar/types.go`, `internal/sidecar/sqlite_store.go`, `internal/sidecar/memory_store.go`, `internal/sidecar/reconcile.go`:
    - Thêm `002_card_views.sql`: `ALTER TABLE document_ui_states ADD COLUMN card_views_json TEXT NOT NULL DEFAULT '{}';`.
    - Bổ sung `CardViewConfig{SearchQuery string, AttributeFilters map[string][]string}` và `CardViews map[string]CardViewConfig` (key dạng `"table#0"` hoặc `"sections#0"`) vào `DocumentUIState` & `UIStatePatch`.
    - Mở rộng `DocumentSchema{Tables map[string][]string, SectionAttrs map[string][]string, HeadingLevels []int}` và `ReconcileWithDocument` (`EC-08`): khi file bị sửa ngoài làm mất cột bảng hoặc mất khóa thuộc tính `Key`, tự động loại bỏ filter key cũ khỏi `CardViews` mà không chặn mở file hay xóa `SearchQuery` còn hợp lệ.
  - `internal/workspace/trash.go`, `internal/workspace/trash_windows.go`, `internal/workspace/trash_unix.go`, `internal/workspace/tree.go`:
    - Định nghĩa giao diện `TrashMover { MoveToTrash(absPath string) error }` gắn mặc định `OSTrashMover` và cho phép tiêm `MemoryTrashMover` / temp trash dir trong unit test.
    - Trên Windows (`//go:build windows`): gọi `SHFileOperationW` (`FO_DELETE`, `FOF_ALLOWUNDO | FOF_NOCONFIRMATION | FOF_NOERRORUI | FOF_SILENT`, chuỗi double-null-terminated UTF-16) qua `golang.org/x/sys/windows` (không thêm CGO, không thêm thư viện ngoài).
    - Trên Linux/macOS (`//go:build !windows`): hỗ trợ chuẩn FreeDesktop Trash (`XDG_DATA_HOME/Trash/{files,info}`) trên Linux và `~/.Trash` trên macOS.
  - `internal/wailsapi/types.go`, `internal/wailsapi/session_service.go`:
    - Bổ sung các request DTO kiểu mạnh (`KanbanMoveRequest`, `KanbanAddTaskRequest`, `KanbanAddColumnRequest`, `StructuredSectionPatchRequest`, `SlideInsertRequest`) và các method trên `SessionService`:
      - `MoveKanbanTask(ctx, sessionID, baseRev, req KanbanMoveRequest)`
      - `AddKanbanTask(ctx, sessionID, baseRev, req KanbanAddTaskRequest)`
      - `AddKanbanColumn(ctx, sessionID, baseRev, req KanbanAddColumnRequest)`
      - `PatchStructuredSection(ctx, sessionID, baseRev, req StructuredSectionPatchRequest)`
      - `ReorderSlides(ctx, sessionID, baseRev, slideOrder []int)`
      - `InsertSlide(ctx, sessionID, baseRev, req SlideInsertRequest)`
      - `DeleteSlide(ctx, sessionID, baseRev, slideIndex int)`
    - Chạy `wails3 task bindings` cập nhật `frontend/bindings/`.
- **Test Cases (Table-driven + Invariants)**:
  - **Kanban Custom Heading Level (`B1` + `EC-01`)**: File có cả `H2` (nhiều task) và `H3` (nhóm task con) → `MoveKanbanTaskOp` với `HeadingLevel: 3` di chuyển thẻ kèm sub-bullets giữa 2 cột `H3` thành công, giữ nguyên `HeaderNote` & `FooterNote` và 100% byte ngoài `Touched` (`assertOnlyTouchedChanged`).
  - **AddKanbanTask & AddKanbanColumn**: Thêm thẻ vào cột rỗng có sẵn đoạn văn ghi chú đầu cột và blockquote cuối cột → thẻ mới chèn đúng giữa hai ghi chú, dùng đúng `ListMark` gốc (`*` hoặc `-`).
  - **Structured Sections (`Lens 4`)**: Quét và patch 1 tiểu mục `### Dịch vụ Auth` có `- **Owner**: Team Core`, `- **Tier**: P0` và 2 đoạn mô tả + code fence (`CRLF` & `LF`, tiếng Việt NFC/NFD, Emoji ZWJ) → chỉ chạm đúng tiểu mục đó, các tiểu mục `###` kế bên không đổi 1 bit; bảo toàn kiểu in đậm `**Key**`.
  - **Slides (`Lens 5` + `EC-02`)**: File tổng hợp chứa UTF-8 BOM + YAML Frontmatter (`--- ... ---`) + Setext H2 (`Tiêu đề\n---`) + code block ```` ```markdown\n---\n``` ```` + 4 trang Slide ngăn bởi `---` cấp root:
    - `Scan` nhận diện đúng `4` `SlideSegment` (không tách nhầm tại Frontmatter, Setext H2 hay fenced `---`).
    - `ReorderSlidesOp([2, 0, 1, 3])` hoán đổi đúng thân trang, Frontmatter vẫn đứng dòng 1 kèm comment `#`; `ReorderSlidesOp([0, 1, 2, 3])` cho `SHA-256` trùng khớp 100% bản gốc.
    - `InsertSlideOp` (`AfterSlideIndex: -1`, `0`, `3`) và `DeleteSlideOp` (`0`, giữa, cuối, và lỗi `ErrCannotDeleteLastSlide` khi chỉ còn 1 slide).
  - **Sidecar `002` Migration & Drift (`EC-08`)**: Mở DB `001` cũ tự nâng cấp lên `002` không mất `grid_views_json` hay `scratch_notes`; test `ReconcileWithDocument` cắt bỏ filter Card của cột/thuộc tính đã xóa.
  - **Workspace OS Trash**: Unit test `DeleteFile` gọi qua seam `TrashMover` phối hợp `CloseOpenSessionForDelete` (chặn xóa khi `dirty == true` với `ErrDirtySessionActive`, đóng tab êm khi sạch) + integration test thật trên Windows temp file xác nhận `SHFileOperationW` thành công hoặc trả lỗi rõ ràng.
  - **ADR-0001 Bindings Leak Check**: Quét `frontend/bindings/` xác nhận **0** trường/kiểu `ByteRange` hay `ByteOffset`.
- **Exit Criteria**:
  - `go test -count=1 ./...` & `CGO_ENABLED=0 go build ./internal/sidecar/...` PASS 100%; `wails3 task bindings` chạy sạch không sửa tay.

---

### M3.1 — Lens 3: Kanban / Task Board (`Full-Page` & `Inline Section Surface`)
- **Phụ thuộc**: `M3.0`. (Chạy song song với `M3.2`, `M3.3`).
- **Files / Packages**:
  - `frontend/src/lenses/kanban/kanbanModel.ts`:
    - Hàm thuần khiết ánh xạ `ParsedDocument` + `kanbanHeadingLv` (`0` hoặc `1..4`) thành danh sách `KanbanColumnView` (gồm `headingBlock`, `headerNoteBlocks`, `cards` với cây `TaskItem` + `subtaskDoneCount`/`subtaskTotalCount`, và `footerNoteBlocks`).
    - Hỗ trợ chế độ lọc phạm vi cho **Inline Kanban** (chỉ chiếu cụm cột thuộc một phân đoạn hoặc dưới một Heading cha cụ thể trong `DocumentEditor`).
  - `frontend/src/lenses/kanban/KanbanBoardSurface.tsx` (dùng chung cho Full-Page `KanbanLens` và Inline Section trong `DocumentEditor`, triển khai `ActiveSurfaceHandle`):
    - **Board Toolbar**:
      - Bộ chọn cấp Heading cột: `Tự động (H<auto>)` | `H1` | `H2` | `H3` | `H4` → gọi `onUpdateUIState` cập nhật `kanbanHeadingLv` vào Sidecar (không bật cờ `dirty`!).
      - Ô lọc thẻ nhanh trên View + nút `+ Thêm cột`.
    - **Column (`kanban-column`, `280px`, nền `surface-rail`, bo `8px` theo `DESIGN.md` §9)**:
      - Header cột: Tiêu đề cột (double-click hoặc nút sửa để đổi tên trực tiếp qua `ReplaceBlockMarkdown` trên `HeadingBlockID`, giữ nguyên tiền tố `### `), badge đếm số thẻ (`rounded.pill`, `mono-tabular`), nút `+ Thêm thẻ`.
      - **Bảo toàn Ghi chú đầu cột (`EC-01`)**: Nếu `headerNoteBlocks.length > 0`, hiển thị khung `surface-sunken` viền trái `2px line-strong`, nhãn mảnh *"Ghi chú cột"* render qua `InlineMarkdownView` (có thể thu gọn nếu dài), luôn neo cố định trên danh sách thẻ khi kéo-thả.
      - **Danh sách Thẻ & Virtualization (`EC-10`)**: Khi một cột có `> 150` thẻ, tự động kích hoạt cửa sổ ảo hóa dọc để giữ cuộn và kéo-thả mượt 60fps.
      - **Bảo toàn Ghi chú cuối cột (`EC-01`)**: Nếu `footerNoteBlocks.length > 0`, hiển thị khối ghi chú chân cột không bị ghi đè khi chèn thẻ ở cuối danh sách.
    - **Card (`kanban-card`, nền `surface-sheet`, bo `6px`)**:
      - Checkbox hoàn thành tick trực tiếp → gọi `SessionService.ToggleTask` (chỉ đổi 1 byte `x`/` ` ở Go).
      - Tiêu đề thẻ render inline Markdown (`**bold**`, `` `code` ``, link); tiến độ sub-tasks (`2/4`, `mono-tabular`) nếu `TaskItem.Children.length > 0`.
      - Mở rộng/click chi tiết thẻ: cho phép tick từng sub-task con (`ToggleTask` theo `child.ID`) hoặc sửa nội dung Markdown của thẻ (tiêu đề + sub-bullets/code con) qua mini `BlockProseEditor` → commit bằng `ReplaceBlockMarkdown(card.ID, ...)` (`flush()` đầy đủ khi bấm `Ctrl+S` hoặc đổi Lens).
      - **Kéo-thả chuột & Điều hướng Bàn phím (WCAG / `DESIGN.md` §9)**:
        - Hỗ trợ kéo-thả thẻ giữa các cột hoặc đổi vị trí trong cùng cột với bóng `Floating Overlay` (`rotate(1deg) scale(1.01)`) và vạch khe chèn `2px solid accent-pine` → gọi `SessionService.MoveKanbanTask`.
        - Hỗ trợ hoàn toàn bằng bàn phím: focus thẻ → nhấn `Space` để nhấc thẻ (`aria-grabbed` / live announcement) → dùng `ArrowLeft`/`ArrowRight`/`ArrowUp`/`ArrowDown` chọn vị trí đích → nhấn `Enter`/`Space` để thả hoặc `Esc` để hủy.
  - `frontend/src/lenses/kanban/KanbanLens.tsx`:
    - Chế độ toàn trang `LensKind.LensKanban`. Nếu tài liệu chưa có Heading kèm danh sách task hợp lệ (và người dùng chưa tự tạo cột), hiển thị `EmptyLensState` chuẩn `DESIGN.md` §12 (`EC-06`) giải thích cấu trúc `## Todo` + `- [ ] Công việc`, kèm 2 nút **Quay lại Document** và **Chèn mẫu Kanban chuẩn vào cuối file** (`AppendTemplate`).
  - `frontend/src/lenses/kanban/kanban.css` (tuân thủ token Light `Archival Paper` & Dark `Obsidian Slate`, hiệu ứng `Live Sync Flash` `450ms`, tắt hiệu ứng khi `prefers-reduced-motion: reduce`).
- **Test Cases (Vitest)**:
  - `kanbanModel.test.ts`: tự động nhận diện cấp `H2`, chuyển đổi sang `H3` khi `kanbanHeadingLv = 3`, tách đúng `headerNoteBlocks` và `footerNoteBlocks` (`EC-01`), không gộp nhầm Heading nằm sau dấu ngắt trang `---` không có task.
  - `KanbanLens.test.tsx`:
    - File văn xuôi không có task → hiển thị `EmptyLensState` (`EC-06`), không tự sửa file; bấm *Chèn mẫu chuẩn* gọi `AppendTemplate`.
    - Đổi cấp Heading cột sang `H3` → chỉ gọi `UpdateUIState({ kanbanHeadingLv: 3 })`, không làm file `dirty`.
    - Tick checkbox thẻ cha và sub-task con → gọi `ToggleTask` đúng `TaskItem.ID`.
    - Di chuyển thẻ sang cột khác (cả sự kiện drag-drop lẫn tổ hợp bàn phím `Space` + `ArrowRight` + `Enter`) → gọi `MoveKanbanTask` với đúng `targetHeadingBlockId`, `targetIndex` và `headingLevel`; khối *Ghi chú cột* vẫn hiển thị nguyên vẹn.
    - Đang sửa dở tiêu đề thẻ rồi gọi `ref.current.flush()` (mô phỏng `Ctrl+S`) → commit `ReplaceBlockMarkdown` trước khi lưu.
    - Cột có `500` thẻ → virtualization kích hoạt, số node thẻ mount thực tế trong DOM `< 60` (`EC-10`).
- **Exit Criteria**:
  - Toàn bộ Vitest suite `frontend/src/lenses/kanban/` PASS; `tsc --noEmit` sạch lỗi kiểu.

---

### M3.2 — Lens 4: Card / List Dashboard & `400px` Detail Drawer (`Table-backed` & `Heading-backed`)
- **Phụ thuộc**: `M3.0`. (Chạy song song với `M3.1`, `M3.3`).
- **Files / Packages**:
  - `frontend/src/lenses/cards/cardViewEngine.ts`:
    - Chuẩn hóa cả 2 nguồn dữ liệu trong `ParsedDocument` về mô hình thống nhất `DashboardCardSource` & `DashboardCardItem`:
      1. **Table-backed (`table#<idx>`)**: Cột `0` làm tiêu đề Card (`title`), các cột `1..M-1` làm danh sách thuộc tính `{ key: header, value: cell }`; giữ `originalRowIndex` để mọi chỉnh sửa luôn ghi đúng dòng gốc trong bảng GFM bất kể đang lọc hay tìm kiếm!
      2. **Heading-backed (`sections#<idx>`)**: Chiếu từ `StructuredSectionGroup` (`### Tên mục` + `- Key: Value` / `- **Key**: Value` + `BodyMarkdown`); giữ `headingBlockId` và metadata `boldKey` gốc.
    - Thực thi **Instant Search** (khớp không phân biệt hoa/thường có chuẩn hóa dấu tiếng Việt trên tiêu đề, giá trị thuộc tính, thân mô tả) và **Multi-Attribute Chip Filters** dựa trên `CardViewConfig` từ Sidecar.
  - `frontend/src/lenses/cards/CardDashboardSurface.tsx` (dùng cho cả `CardDashboardLens` toàn trang và Inline Table/Section Cards trong `DocumentEditor`):
    - **Toolbar**: Bộ chọn nguồn dữ liệu (khi tài liệu có nhiều bảng và/hoặc nhóm tiểu mục `###`), ô tìm kiếm tức thời, thanh chip lọc nhanh theo các thuộc tính có tập giá trị rời rạc (ví dụ `Status`, `Owner`, `Priority`, `Tag`), chỉ báo **`Sidecar-Only Filter Badge`** (kèm nút `×` xóa bộ lọc Sidecar), và nút `+ Thêm mục` (thêm hàng bảng mới qua `PatchTable` hoặc chèn tiểu mục mẫu mới).
    - **Card Grid (`dashboard-card`, `DESIGN.md` §10)**:
      - Lưới CSS chuẩn `grid-template-columns: repeat(auto-fill, minmax(260px, 1fr))` (`gap: 16px`), tự động thu về `minmax(220px, 1fr)` (1–2 cột) khi cửa sổ hẹp `< 900px` (`Narrow Dual-Window Split`).
      - Mỗi thẻ hiển thị tiêu đề (`ui-title`), tối đa `4` cặp `Key: Value` nổi bật (render inline Markdown gọn), và `2` dòng tóm tắt `BodyMarkdown` (`line-clamp: 2`).
      - Khi danh sách sau lọc `> 200` thẻ (`EC-10`), bật ảo hóa theo hàng lưới (row-batched virtualization) để tránh nghẽn DOM.
  - `frontend/src/lenses/cards/CardDetailDrawer.tsx` (`detail-drawer`, `DESIGN.md` §10):
    - Ngăn trượt cạnh phải rộng `400px` trên màn hình rộng (`>= 900px`) và tự chuyển sang phủ `100%` (`max-width: 480px`) trên cửa sổ chia đôi `< 900px`; đóng bằng `Esc` hoặc nút `×` (tự động `flush()` thay đổi đang sửa trước khi đóng hoặc chuyển thẻ).
    - **Chế độ Table-backed**: Form sửa Tiêu đề (cột `0`) và toàn bộ các trường cột `1..M-1` → commit qua `SessionService.PatchTable` với `CellEdits` gắn đúng `originalRowIndex`.
    - **Chế độ Heading-backed**: Form sửa Tiêu đề tiểu mục, danh sách cặp `Key: Value` (sửa giá trị, thêm/xóa cặp thuộc tính, giữ nguyên `BoldKey`), và khung `BlockProseEditor` cho phần thân mô tả Markdown → commit nguyên tử qua `SessionService.PatchStructuredSection`.
  - `frontend/src/lenses/cards/CardDashboardLens.tsx` & `frontend/src/lenses/cards/cards.css`:
    - Khi tài liệu không có cả bảng GFM lẫn nhóm tiểu mục có cấu trúc, render `EmptyLensState` (`EC-06`) với lựa chọn chèn mẫu tiểu mục `###` + `- **Thuộc tính**: Giá trị` hoặc quay lại `Document`.
- **Test Cases (Vitest)**:
  - `cardViewEngine.test.ts`: chiếu chính xác cả Table-backed và Heading-backed; tìm kiếm tiếng Việt & lọc kết hợp nhiều chip thuộc tính; bảo toàn `originalRowIndex` và `headingBlockId` sau khi lọc.
  - `CardDashboardLens.test.tsx`:
    - File trống / thuần văn xuôi → hiển thị `EmptyLensState` (`EC-06`).
    - Gõ tìm kiếm & bấm chip lọc thuộc tính → chỉ gọi `UpdateUIState` lưu `cardViews`, không gọi `PatchTable`/`PatchStructuredSection`.
    - Mở `CardDetailDrawer` trên một thẻ Table-backed khi đang bật bộ lọc → sửa trường thuộc tính → `PatchTable` nhận đúng `originalRowIndex` của file gốc.
    - Mở `CardDetailDrawer` trên một thẻ Heading-backed → sửa tiêu đề, thêm 1 thuộc tính `Key: Value` và sửa thân mô tả, sau đó gọi `flush()` → gửi đúng 1 lệnh `PatchStructuredSection` đầy đủ.
- **Exit Criteria**:
  - Toàn bộ Vitest suite `frontend/src/lenses/cards/` PASS; kiểm tra responsive `< 900px` cho Grid & Drawer đúng đặc tả `DESIGN.md`.

---

### M3.3 — Lens 5: Slide / Deck View `16:9` & Fullscreen Presentation (`F5`)
- **Phụ thuộc**: `M3.0`. (Chạy song song với `M3.1`, `M3.2`).
- **Files / Packages**:
  - `frontend/src/lenses/slides/slideModel.ts`:
    - Dựng danh sách `SlideViewItem` từ `document.Slides` + `document.Blocks` (ánh xạ `BlockIDs` của từng slide sang mảng `Block` thực tế, tính số thứ tự `01`, `02` dạng 2 chữ số, trích xuất preview tóm tắt cho Thumbnail).
    - Nếu tài liệu chưa có dấu `---` cấp root nào (chỉ có 1 phân đoạn duy nhất), vẫn hiển thị phân đoạn đó thành **Slide `01`** kèm gợi ý nhẹ trên thanh công cụ *"+ Thêm Slide (`---`)"* (nếu file hoàn toàn rỗng `0` block mới hiển thị `EmptyLensState` `EC-06`).
  - `frontend/src/lenses/slides/SlideThumbnailRail.tsx` (`slide-thumbnail`, `DESIGN.md` §11):
    - Dải dọc bên trái rộng `160px` trên desktop (`>= 900px`); tự động xoay thành dải cuộn ngang ở đáy cao `76px` khi cửa sổ hẹp `< 900px` (`Narrow Dual-Window Split`).
    - Mỗi thumbnail tỷ lệ `16:9` (`160×90px`) hiển thị số thứ tự `01`, `02` (`mono-tabular`, màu `accent-pine` khi active), tiêu đề rút gọn và chỉ báo loại nội dung (bảng / code / ảnh / Mermaid).
    - Hỗ trợ nút `+ Thêm Slide` (chèn sau slide đang chọn qua `SessionService.InsertSlide`), nút xóa slide (vô hiệu hóa khi chỉ còn `1` slide, có xác nhận gọn trước khi gọi `SessionService.DeleteSlide`), và kéo-thả chuột + phím tắt (`Alt+ArrowUp`/`Alt+ArrowDown`) để đảo thứ tự trang → gọi `SessionService.ReorderSlides`.
  - `frontend/src/lenses/slides/SlideStage.tsx` (`slide-stage`, `DESIGN.md` §11):
    - Khung tỷ lệ cố định `aspect-ratio: 16 / 9` căn giữa trên nền `canvas-paper` (`max-width: 1120px`, `padding: 48px 56px`, bóng `Stage Paper`, co chữ mượt bằng `clamp(1.5rem, 3.2vw, 2.5rem)` cho `slide-headline` `Newsreader`).
    - Render đầy đủ mọi loại block bên trong phân đoạn Slide bằng chính các primitive đã kiểm định bảo mật ở Phase 2: Heading, Paragraph, List/Task (`ToggleTask` trực tiếp), GFM Table, `LocalImage` (`/__local_asset__` + `EC-09` 404 placeholder), `AlertWidget`, `MermaidWidget` (lazy + DOMPurify), `MathWidget` (lazy KaTeX), và `RawHtmlPassthroughWidget` (`DOMPurify`).
    - **Biên tập trực tiếp trên Slide (`stage-editing`)**: Khi không ở chế độ Fullscreen Presentation và `readOnly == false`, click vào bất kỳ block nào trên khung `16:9` mở khung sửa cục bộ viền mảnh `accent-pine-line` (`BlockProseEditor` hoặc chế độ edit của widget tương ứng) và commit phẫu thuật đúng `BlockID` đó qua `SessionService.ReplaceBlockMarkdown` (tuân thủ `ActiveSurfaceHandle.flush()`).
  - `frontend/src/lenses/slides/SlideDeckLens.tsx` & `frontend/src/lenses/slides/slides.css`:
    - Điều phối chọn trang, điều hướng bàn phím (`ArrowLeft` / `ArrowRight` / `PageUp` / `PageDown` khi không focus trong ô soạn thảo), bộ đếm `02 / 08` (`mono-tabular`).
    - **Chế độ Trình chiếu Toàn màn hình (`F5` / nút `Trình chiếu F5`)**:
      - Gọi `await flush()` trước khi vào trình chiếu; sử dụng Fullscreen API của trình duyệt/WebView (kèm fallback phủ kín viewport `position: fixed; inset: 0; z-index: 9999` nếu WebView chặn Fullscreen API trong môi trường test/embedded), ẩn toàn bộ chrome soạn thảo, hỗ trợ chuyển trang bằng `←` / `→` / `Space` / `Home` / `End` và thoát bằng `Esc`.
- **Test Cases (Vitest)**:
  - `slideModel.test.ts`: ánh xạ đúng các `SlideSegment` từ tài liệu có YAML Frontmatter + Setext H2 + fenced `---` (`EC-02`); giữ nguyên slide đang chọn khi nhận `session:updated` từ cửa sổ khác.
  - `SlideDeckLens.test.tsx`:
    - Hiển thị đúng số lượng thumbnail `01..0N`, chuyển trang bằng click thumbnail và phím `ArrowRight`/`ArrowLeft`.
    - Bấm `+ Thêm Slide` → gọi `InsertSlide`; kéo-thả / đảo thứ tự slide → gọi `ReorderSlides` với mảng hoán vị chính xác; nút xóa bị khóa khi chỉ có `1` slide.
    - Click vào tiêu đề hoặc đoạn văn ngay trên khung `16:9` Stage → sửa nội dung → gọi `ReplaceBlockMarkdown` đúng `BlockID` của block bên trong slide đó; gọi `flush()` lưu sạch bản nháp đang gõ.
    - Bấm `Trình chiếu (F5)` → mở lớp trình chiếu toàn màn hình chỉ đọc, nhấn `ArrowRight` qua slide kế và `Esc` thoát về trang vừa xem.
- **Exit Criteria**:
  - Toàn bộ Vitest suite `frontend/src/lenses/slides/` PASS; không làm tăng main shell bundle quá ngưỡng (tái sử dụng dynamic chunk `mermaid` & `katex` sẵn có).

---

### M3.4 — Shell Wiring, Inline Section Lenses (`Inline Kanban` & `Inline Cards`), View Indicators & OS Trash UX
- **Phụ thuộc**: `M3.1`, `M3.2`, `M3.3`.
- **Files / Packages**:
  - `frontend/src/shell/AppShell.tsx`, `frontend/src/shell/ViewSwitcher.tsx`, `frontend/src/shell/surfaceContracts.ts`:
    - Thay thế nhánh fallback `EmptyLensPlaceholder` cuối cùng trong `AppShell.tsx` bằng `KanbanLens`, `CardDashboardLens`, và `SlideDeckLens` (cả 6 chế độ trên `ViewSwitcher`: `Document | Kanban | Data Grid | Cards | Slides | Raw` đều hoạt động thật 100%, đồng bộ `activeSurfaceRef` để `flush()` trước `Save`, `Undo`, `Redo`, `Split Window`, đổi Tab/Lens).
    - Nâng cấp `ViewSwitcher.tsx`: nhận tóm tắt cấu trúc tài liệu hiện thời (`hasTables`, `hasKanbanTasks`, `hasCardSources`, `slideCount`) để hiển thị dấu chấm chỉ báo tinh tế trên các Lens khi tài liệu chưa có cấu trúc khớp (`DESIGN.md` §3), trong khi vẫn cho phép click vào để xem `EmptyLensState` (`EC-06`).
  - `frontend/src/editor/SectionLensPill.tsx`, `frontend/src/editor/BlockRenderer.tsx`, `frontend/src/editor/DocumentEditor.tsx`:
    - Mở rộng **Inline Section Lens Toggle** (`US-B1`, `DESIGN.md` §3, `Q-12: A`):
      1. Trên mỗi khối **Bảng GFM (`table#<idx>`)**: pill cho phép chọn `Document ▾ | Data Grid | Cards` → render bảng GFM gốc, `DataGridSurface` inline, hoặc `CardDashboardSurface` (chế độ Table-backed inline, kèm mở `CardDetailDrawer` ngay trong `DocumentEditor`), lưu `sectionLenses["table#<idx>"] = "" | "datagrid" | "cards"` vào Sidecar.
      2. Trên Heading mở đầu của mỗi cụm **Kanban Section (`kanban#<headingIdx>`)**: pill hiện khi hover/`focus-within` cho phép chọn `Document ▾ | Inline Kanban` → gom nhóm các cột cùng cấp liên tiếp trong phân đoạn đó thành một `KanbanBoardSurface` nhúng ngay giữa mạch văn bản `Document WYSIWYG`, lưu `sectionLenses["kanban#<anchor>"] = "" | "kanban"` vào Sidecar mà không sửa 1 byte nào của file `.md`.
  - `frontend/src/shell/StatusBar.tsx` & `frontend/src/shell/useSessionSync.ts`:
    - Cập nhật `summarizeSidecarViewRules` và `resetSidecarViewRules` để bao phủ thêm các bộ lọc/tìm kiếm `cardViews` của Lens 4 (bên cạnh `gridViews`, `sectionLenses` và `kanbanHeadingLv`), hiển thị chính xác trên `Sidecar-Only Filter Badge` và xóa sạch chỉ với 1 cú click `×`.
    - Cập nhật hộp thoại xác nhận xóa file từ Sidebar trong `AppShell.tsx` & thông báo toast trong `useSessionSync.ts` sang ngữ nghĩa **Chuyển vào Thùng rác hệ thống (Recycle Bin / Trash)** đồng bộ với `M3.0` (`B4`).
  - `ARCHITECTURE.md`:
    - Đồng bộ tài liệu kiến trúc với các RPC mới của `SessionService`, lược đồ migration `002_card_views.sql` và cơ chế `TrashMover`.
- **Test Cases (Vitest)**:
  - `ViewSwitcher.test.tsx` & `AppShell.test.tsx`: chuyển đổi liên tục qua cả 6 chế độ (`Document` → `Kanban` → `Data Grid` → `Cards` → `Slides` → `Raw`) trên cùng một phiên `dirty == true` không làm mất bản nháp chưa lưu và lưu đúng `activeLens` vào Sidecar.
  - `DocumentEditor.test.tsx`: bật `Inline Kanban` trên cụm Heading task và `Inline Cards` trên bảng GFM → lưu `sectionLenses` vào Sidecar (file vẫn `dirty == false`), kéo thẻ ngay trong Inline Kanban gọi đúng `MoveKanbanTask`.
  - `StatusBar.test.tsx`: bật filter trên `CardDashboard` + `Kanban H3` → `Sidecar-Only Filter Badge` hiển thị tổng hợp đúng số lượng rule và bấm `×` reset toàn bộ về mặc định.
- **Exit Criteria**:
  - Toàn bộ Vitest tests cho `shell/` và `editor/` PASS; `EmptyLensPlaceholder.tsx` cũ được dọn sạch hoặc chỉ giữ lại `EmptyLensState` chuẩn `EC-06`.

---

### M3.5 — Full 5-Lens E2E Integration, Smoke Upgrade & v1.0 Exit Gate
- **Phụ thuộc**: `M3.4`.
- **Files / Packages**:
  - `cmd/mdui/main.go`, `cmd/mdui/main_test.go`, `testdata/fixtures/sample-smoke.md`:
    - Mở rộng `testdata/fixtures/sample-smoke.md` (hoặc bổ sung fixture chuẩn `testdata/fixtures/sample-5lenses-e2e.md` qua `testutil.RepoRoot(t)`) bao phủ đầy đủ: UTF-8 BOM tùy chọn, YAML Frontmatter có comment `#`, tiếng Việt NFC/NFD + Emoji ZWJ `👨‍👩‍👧‍👦`, GitHub Alert, Mermaid, KaTeX, HTML `<details>`, Bảng GFM, cụm cột Kanban `## Todo` / `## Doing` có cả `HeaderNote` & `FooterNote` (`EC-01`), chuỗi tiểu mục `###` có `- **Key**: Value` (Lens 4), Setext H2 + fenced `---` + các dấu ngắt trang `---` cấp root (Lens 5 `EC-02`).
    - Nâng cấp `runSmokeCheck` trong `cmd/mdui/main.go`: kiểm chứng thêm chuỗi biến đổi không phá hủy qua cả 5 nhóm primitive (`PatchFrontmatterOp`, `PatchTableOp`, `MoveKanbanTaskOp`, `PatchStructuredSectionOp`, `ReorderSlidesOp`) giữa 2 subscriber đồng bộ trực tiếp trong RAM trên bản sao tạm trong memory/temp dir, xác nhận migration SQLite `002` hoạt động sạch và in báo cáo `FiveLensPipelineCheck: PASS`.
  - `internal/wailsapi/e2e_five_lenses_test.go`:
    - Kịch bản kiểm thử tích hợp đầu-cuối (E2E Go) mở cùng 1 tài liệu phức tạp trên 2 cửa sổ (`win-1`, `win-2`), lần lượt thực hiện:
      1. Sửa trường YAML Frontmatter (**Lens 1**) → kiểm tra comment `#` còn nguyên.
      2. Lọc/Sort trên Sidecar rồi sửa 1 ô bảng + Commit Sort (**Lens 2**).
      3. Đổi `KanbanHeadingLv`, kéo 1 thẻ có sub-tasks từ `## Todo` sang `## Doing` có Header/Footer notes và tick hoàn thành (**Lens 3**, `EC-01`).
      4. Sửa thuộc tính `- **Owner**: ...` và mô tả của 1 tiểu mục `###` (**Lens 4**).
      5. Đảo thứ tự 2 trang Slide quanh dấu `---` cấp root trong khi tài liệu có Setext H2 và fenced `---` (**Lens 5**, `EC-02`).
      6. Bấm `Save` → kiểm chứng: (a) **0** comment/metadata UI rò rỉ vào file `.md` (`I1`); (b) mọi vùng không chạm (khối `<details>` HTML thô, Mermaid, KaTeX, ghi chú cột Kanban, line-ending gốc) khớp byte 100% (`I2`); (c) mở lại file khôi phục đầy đủ trạng thái Sidecar (`ActiveLens`, `KanbanHeadingLv`, `GridViews`, `CardViews`, `SectionLenses`).
  - `frontend/src/shell/__tests__/FiveLensesE2E.test.tsx`:
    - Kịch bản tích hợp Frontend kiểm chứng luồng người dùng đi qua đủ 5 Lenses + Raw Markdown + Dual-Window `session:updated` sync flash mà không clobber `activeLens` giữa 2 cửa sổ.
- **Các bước nghiệm thu bắt buộc (Phase 3 / v1.0 Exit Gate)**:
  1. **Go Full Suite & Pure-Go Storage Check**:
     - `go test -count=1 ./...` PASS 100%.
     - `$env:CGO_ENABLED='0'; go build ./internal/sidecar/...` PASS.
     - `go test -bench=BenchmarkScan1MiB -benchmem -run='^$' -count=3 ./internal/mdscan/...` giữ vững `< 80 ms/op` sau khi bổ sung projections cho `StructuredSection` và `SlideSegment`.
  2. **ADR-0001 & Path Hygiene Audit**:
     - Quét `frontend/bindings/` xác nhận `0` field/type `ByteRange` hoặc `ByteOffset`.
     - Quét `*_test.go` xác nhận 100% fixture nạp qua `testutil.RepoRoot(t)` (không đếm `../`).
  3. **Frontend Suite, XSS Regression & Bundle Budget**:
     - `cd frontend && npm test` PASS 100% tất cả suites (`shell`, `raw`, `editor`, `widgets`, `sanitize`, `properties`, `datagrid`, `kanban`, `cards`, `slides`, `FiveLensesE2E`).
     - `cd frontend && npm run build` (`tsc --noEmit && vite build`) PASS; main shell JS chunk giữ `< 350 kB`, `vendor-mermaid` & `vendor-katex` giữ nguyên dynamic lazy chunks (không bị kéo vào `<link rel="modulepreload">` của `dist/index.html`), đủ 18 file `.woff2` tiếng Việt + `OFL-LICENSES.txt`.
  4. **Wails Toolchain & Desktop Binary**:
     - `wails3 task check:wails-version` (`v3.0.0`) & `wails3 task build` sinh `bin/mdui.exe` sạch.
  5. **Live Entrypoint `-smoke-check` (Rule 2 — Mandatory)**:
     - **Invocation 1 (Repo root + `-state-dir`)**: `.\bin\mdui.exe -state-dir <tmp1> -smoke-check .\testdata\fixtures\sample-smoke.md` → exit `0`, xác nhận `FiveLensPipelineCheck: PASS`, `DualSubscriberLiveSync: PASS`, `AssetLoopbackCheck: 200/403`, `WorkspaceRootAssetCheck: 200/403`, `noopSHA256Match=true`.
     - **Invocation 2 (External CWD `$env:TEMP` + `.env.example` override `MDUI_STATE_DIR=./.smoke-state`)**: chạy từ `$env:TEMP` với `-env-file <tmp2>\.env -smoke-check <repo>\testdata\fixtures\sample-smoke.md` → exit `0`, xác nhận `sidecar.sqlite3` tạo đúng tại `<tmp2>\.smoke-state\sidecar.sqlite3` (tuyệt đối không tạo tại `$env:TEMP\.smoke-state`), dọn sạch thư mục tạm.

---

## 4. Bảng Rủi ro Kỹ thuật Giai đoạn 3 & Biện pháp Giảm thiểu

| Rủi ro | Mức độ | Dấu hiệu / Tác động | Biện pháp giảm thiểu |
| :--- | :--- | :--- | :--- |
| **Tách nhầm trang Slide tại YAML Frontmatter, Setext H2 hoặc `---` trong code block (`EC-02`)** | Cao | Đảo thứ tự Slide làm bay mất YAML Frontmatter đầu file hoặc cắt đôi tiêu đề Setext H2 (`Tiêu đề\n---`). | Chỉ tách `SlideSegment` trên các node `BlockKindThematicBreak` cấp root sau khi `parseFrontmatter` đã tách riêng khối dòng 1 và `goldmark` đã phân loại Setext H2 vào `BlockKindHeading{Setext: true}`; khóa cứng bằng bộ test invariant `ReorderSlidesOp` trên fixture hỗn hợp `EC-02`. |
| **Ghi đè hoặc làm mất nội dung phi-task dưới cột Kanban (`EC-01`)** | Cao | Kéo thẻ vào cột `## Doing` có sẵn đoạn mô tả mở đầu hoặc bảng tổng kết cuối cột làm xóa mất đoạn văn đó. | `KanbanSection` phân tách tường minh 3 vùng `HeaderNoteIDs` → `TaskIDs` → `FooterNoteIDs`; `MoveKanbanTaskOp` và `AddKanbanTaskOp` luôn tính điểm chèn sau `HeaderNoteIDs` cuối cùng và trước `FooterNoteIDs` đầu tiên, chỉ cắt đúng `RangeIndex[TaskBlockID]` (bao gồm cây con thụt lề). |
| **Lệch cấp Heading Kanban khi người dùng đổi `KanbanHeadingLv` (`H1..H4`)** | Cao | UI hiển thị cột `H3` nhưng backend `MoveKanbanTaskOp` chỉ tra cứu trên mảng `doc.KanbanSections` mặc định (`H2`), gây lỗi `not a top-level Kanban task`. | Đưa `HeadingLevel` vào `MoveKanbanTaskOp`/`AddKanbanTaskOp` và dùng chung hàm `mdscan.BuildKanbanSectionsForLevel(doc.Blocks, level)` ở cả tầng đọc lẫn tầng patch (`M3.0` điểm nối **B1**). |
| **Phình thời gian quét AST `1 MiB` khi thêm projection cho Cards & Slides** | Trung bình | `BenchmarkScan1MiB` vượt ngưỡng `< 80 ms/op` nếu parse lại Markdown nhiều lần cho từng Lens. | Tuyệt đối **không** gọi lại `goldmark` hay regex nặng trên toàn văn: cả `StructuredSection` và `SlideSegment` đều được suy dẫn trong `O(B)` (`B = len(doc.Blocks)`) bằng một lượt duyệt tuyến tính ngay trên mảng `Blocks` đã quét sẵn (~vài micro-giây). |
| **Làm mất định dạng `- **Key**: Value` hoặc comment/khoảng trắng khi sửa Card Heading-backed** | Trung bình | Sửa 1 thuộc tính trong `CardDetailDrawer` làm đổi `- **Owner**: A` thành `- Owner: A` hoặc làm bẩn tiểu mục kế bên. | `SectionKeyValue` ghi nhận cờ `BoldKey` và `ListMark` gốc của từng tiểu mục; `PatchStructuredSectionOp` chỉ splice riêng khối `AttrListBlockID` / `HeadingBlockID` / dải `BodyBlockIDs` được chỉ định (`nil` field = không chạm byte gốc). |
| **Xóa nhầm file thật vào Recycle Bin của máy dev/CI khi chạy `go test`** | Trung bình | Unit test của `WorkspaceService.DeleteFile` đẩy hàng loạt file test tạm vào Windows Recycle Bin thật của người dùng. | Đặt giao diện `workspace.TrashMover` làm seam rõ ràng: production gắn `OSTrashMover` (`SHFileOperationW` với `FOF_ALLOWUNDO`), còn toàn bộ unit test của `session`/`workspace`/`wailsapi` dùng `MemoryTrashMover` (chỉ chạy 1 test tích hợp cô lập có kiểm soát cho `OSTrashMover`). |
