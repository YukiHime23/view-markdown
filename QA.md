# Danh sách Câu hỏi & Quyết định Cần Xác nhận (QA.md)

- **Dự án**: Markdown Visual & Structured UI Editor (`mdui`)
- **Trạng thái kiểm định**: `PLAN.md`, `DESIGN.md` và Bootstrap (`M1.0`) đã vượt qua kiểm định độc lập (chi tiết bên dưới).
- **Tài liệu nguồn**: [brief.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/brief.md), [PRD.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md), [ARCHITECTURE.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/ARCHITECTURE.md), [PLAN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PLAN.md), [DESIGN.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/DESIGN.md)

> **Hướng dẫn phản hồi nhanh (Quick Reply)**
> - Chấp nhận toàn bộ đề xuất mặc định: trả lời **`OK` / `Duyệt mặc định`** để bắt tay ngay vào `M1.1–M1.4`.
> - Ghi đè một số mục cụ thể: trả lời theo mẫu **`Q-08: B, Q-15: C, Q-19: B`** (các mục còn lại giữ mặc định).

---

## 1. Kiến trúc & Phạm vi Giai đoạn 1

### Q-01 — Chính sách Single-Instance khi mở file `.md` thứ 2 từ CLI / Explorer
- **Ngữ cảnh**: Khi ứng dụng đang chạy và người dùng double-click file `.md` khác hoặc chạy `mdui ./other.md`, Wails v3 chuyển đường dẫn về tiến trình chính (`PLAN.md` M1.6).
- **Các phương án**:
  - **A.** Mở thành **Tab mới** trong cửa sổ hiện có đang focus (nếu file đã mở thì focus lại tab đó).
  - **B.** Mở thành **Cửa sổ mới** cho mỗi file mở từ OS.
  - **C.** Mặc định mở Tab mới, kèm biến cấu hình `MDUI_OPEN_MODE=tab|window` trong `.env.example`.
- **Đề xuất mặc định (Recommended)**: **A** — Giữ hành vi gọn, tiết kiệm RAM và nhất quán với PRD §3.1 (`US-A1`); việc tách cửa sổ kép đã có thao tác `Split to New Window`.
- **Ghi chú tác động**: Chọn **C** cần bổ sung biến cấu hình thứ 14 vào `internal/config`, `.env.example` và cập nhật `ARCHITECTURE.md` §2.2.

### Q-02 — Thời điểm triển khai `PatchStructuredSectionOp` & Slide ops (`Reorder`/`Insert`/`Delete`)
- **Ngữ cảnh**: `PLAN.md` M1.2 đã đưa `PatchFrontmatterOp`, `PatchTableOp`, `ToggleTaskOp`, `MoveKanbanTaskOp` vào Giai đoạn 1 nhưng hoãn `PatchStructuredSectionOp` và 3 Slide ops sang Giai đoạn 3.
- **Các phương án**:
  - **A.** Giữ đúng như `PLAN.md`: hoãn sang Giai đoạn 3 để M1.2 gọn, hoàn thành sớm Raw Editor + Core Engine.
  - **B.** Đưa toàn bộ ops của cả 5 Lenses vào M1.2 để khóa invariant `I2`/`I3` trên 100% cấu trúc ngay trong Giai đoạn 1.
- **Đề xuất mặc định (Recommended)**: **A** — Giữ tiến độ MVP Core Giai đoạn 1 sắc gọn; kiến trúc `MutationOp` đã mở sẵn, bổ sung ops mới không phá vỡ interface.
- **Ghi chú tác động**: Chọn **B** tăng khối lượng code và test ở M1.2 khoảng ~30–40% trước khi có UI tiêu thụ.

### Q-03 — Giới hạn Undo/Redo Stack trong RAM & hành vi với `IsLargeFile (> 5 MiB)`
- **Ngữ cảnh**: `internal/session/history.go` lưu snapshot `[]byte` cho Undo/Redo (`PLAN.md` M1.5). Nếu không đặt trần, file lớn sửa liên tục sẽ ngốn RAM.
- **Các phương án**:
  - **A.** Giới hạn `50 bước` hoặc tối đa `20 MiB`/phiên (loại bỏ snapshot cũ nhất); khi `IsLargeFile == true` giảm còn `10 bước` (hoặc `32 MiB`).
  - **B.** Giới hạn `100 bước` cố định không phân biệt kích thước file.
  - **C.** Đưa `MDUI_MAX_UNDO_STEPS` / `MDUI_MAX_UNDO_BYTES` ra `.env.example`.
- **Đề xuất mặc định (Recommended)**: **A** — Cân bằng an toàn bộ nhớ cho desktop mà không phình danh sách cấu hình runtime.
- **Ghi chú tác động**: Ảnh hưởng trực tiếp đến mức tiêu thụ RAM khi mở đồng thời nhiều file lớn.

### Q-04 — Cơ chế xóa file từ Folder Sidebar ở Giai đoạn 1
- **Ngữ cảnh**: `PRD.md` §3.1 (`US-A3`) cho phép xóa file từ Sidebar (*"đưa vào thùng rác/xác nhận"*).
- **Các phương án**:
  - **A.** Hộp thoại xác nhận rõ ràng rồi xóa trực tiếp (`os.Remove`) trong Giai đoạn 1, nâng cấp lên Recycle Bin/Trash ở Giai đoạn 2.
  - **B.** Tích hợp ngay Thùng rác OS (Windows Recycle Bin / macOS Trash / Linux FreeDesktop Trash) bằng thư viện bổ sung ở M1.5.
- **Đề xuất mặc định (Recommended)**: **A** — Tránh thêm dependency OS-specific sớm ở Phase 1, kèm cảnh báo rõ không thể hoàn tác nếu file nằm ngoài Git; nâng cấp sang Recycle Bin/Trash ở Giai đoạn 2.
- **Ghi chú tác động**: Chọn **B** cần thêm dependency native/wrapper và kiểm thử cả 3 hệ điều hành.

### Q-05 — Đồng bộ chữ ký `ResolveExternalConflict` giữa `ARCHITECTURE.md` và `PLAN.md` *(Phát hiện kiểm định chéo)*
- **Ngữ cảnh**: `ARCHITECTURE.md` §3.5 khai báo `ResolveExternalConflict(...) (*SessionViewDTO, error)`, trong khi `PLAN.md` M1.5 mở rộng thành `(*SessionViewDTO, *DiffPayload, error)` để phục vụ trực tiếp hành động `InspectDiff`.
- **Các phương án**:
  - **A.** Cập nhật `ARCHITECTURE.md` §3.5 theo `PLAN.md` M1.5 (`(*SessionViewDTO, *DiffPayload, error)` — cũng bổ sung `SetAutoSave`, `AllowedRootsForSession`, `ListRecent`/`TouchRecent`/`Close`).
  - **B.** Giữ chữ ký tối giản trong `ARCHITECTURE.md`, tách riêng method `GetConflictDiff(ctx, sessionID) (*DiffPayload, error)`.
- **Đề xuất mặc định (Recommended)**: **A** — Ít method IPC hơn ở `wailsapi` và trả dữ liệu Diff ngay khi user bấm `InspectDiff`.
- **Ghi chú tác động**: Tránh lệch contract giữa tài liệu kiến trúc và code M1.5/M1.6.

### Q-06 — Hành vi `WindowFilesDropped` với file ảnh khi đang ở chế độ `Raw Markdown`
- **Ngữ cảnh**: Khi kéo-thả ảnh `.png/.webp/.svg` vào cửa sổ ở Giai đoạn 1 (chưa có WYSIWYG), `workspace.ImportDroppedMedia` copy ảnh vào `./assets/` (`PLAN.md` M1.5/M1.6).
- **Các phương án**:
  - **A.** Tự copy vào `./assets/` (chống trùng tên) **và** tự chèn `![alt](./assets/<name>)` ngay tại vị trí con trỏ trong CodeMirror 6.
  - **B.** Chỉ copy vào `./assets/` và hiện toast kèm nút `Copy Markdown link` (không tự động sửa nội dung văn bản).
- **Đề xuất mặc định (Recommended)**: **A** — Đúng theo tiêu chí nghiệm thu `US-A2` trong `PRD.md` §3.1; thao tác vẫn qua `Undo` nên an toàn.
- **Ghi chú tác động**: Nếu chọn **B**, người dùng mất thêm 1 bước dán thủ công.

### Q-07 — Hành vi `-smoke-check` mặc định trên Windows với `%APPDATA%\mdui\state`
- **Ngữ cảnh**: `cmd/mdui/main.go -smoke-check` khi không truyền `-state-dir` hoặc `.env` sẽ tạo và ghi file probe trực tiếp vào `%APPDATA%\mdui\state` (thất bại nếu chạy trong môi trường sandbox hạn chế quyền ghi `%APPDATA%`).
- **Các phương án**:
  - **A.** Giữ nguyên hành vi thật (ghi vào `<UserConfigDir>/mdui/state` để kiểm chứng đúng default path); khi chạy trong sandbox/CI truyền `-state-dir` tạm hoặc `-env-file`.
  - **B.** Khi chạy `-smoke-check` mặc định tự dùng thư mục tạm thay vì `<UserConfigDir>`.
- **Đề xuất mặc định (Recommended)**: **A** — Bảo đảm Live Entrypoint Verification kiểm tra đúng đường dẫn mặc định thật của người dùng; `wails3 task smoke` có thể truyền `-state-dir` tạm khi cần chạy trong CI hạn chế quyền.
- **Ghi chú tác động**: Chọn **B** làm giảm độ trung thực của kiểm chứng entrypoint mặc định.

---

## 2. Hệ thống Giao diện & UX (`DESIGN.md`)

### Q-08 — Chủ đề màu mặc định khi mở ứng dụng lần đầu
- **Ngữ cảnh**: `DESIGN.md` định nghĩa cả bảng màu sáng **Archival Paper** (`#F7F5F0`) và tối **Obsidian Slate** (`#141517`), với định hướng *light-first*.
- **Các phương án**:
  - **A.** Mặc định **Light (Archival Paper)**, có nút chuyển `Light / Dark / System` lưu trong Sidecar/config.
  - **B.** Mặc định theo **hệ điều hành (`prefers-color-scheme`)**, có nút ghi đè thủ công.
- **Đề xuất mặc định (Recommended)**: **A** — Bám sát tinh thần bàn giấy lưu trữ của `DESIGN.md` (hoặc **B** nếu người dùng chủ yếu dùng Dark Mode).
- **Ghi chú tác động**: Không đổi token màu; chỉ đổi giá trị khởi tạo theme trên Frontend.

### Q-09 — Font chữ thân văn bản trong chế độ `Document (WYSIWYG)`
- **Ngữ cảnh**: `DESIGN.md` dùng `Newsreader` cho tiêu đề H1–H3/Slide và `Inter` (`15px`) cho đoạn văn thân, kèm biến thể `prose-body-serif` (`Newsreader 17px`).
- **Các phương án**:
  - **A.** Mặc định thân văn bản **`Inter` (`15px`)** rõ nét, có công tắc chuyển nhanh sang **`Newsreader` (`17px` serif)** khi đọc dài.
  - **B.** Mặc định **`Newsreader` (`17px`)** cho toàn bộ tài liệu WYSIWYG.
  - **C.** Chỉ dùng duy nhất `Inter` cho thân văn bản (không cần toggle).
- **Đề xuất mặc định (Recommended)**: **A** — `Inter` trung tính, dễ quét khi xen kẽ bảng/task/code; toggle serif chiều lòng nhóm *Rich-Document-first*.
- **Ghi chú tác động**: Ảnh hưởng mật độ dòng và kích thước cảm nhận trên màn hình `640px` khi chia đôi cửa sổ.

### Q-10 — Chiến lược đóng gói Font chữ tiếng Việt (`Inter`, `Newsreader`, `JetBrains Mono`)
- **Ngữ cảnh**: Cả 3 họ chữ cần phủ đủ Latin Extended-A/B để dấu tiếng Việt chồng (`Ệ`, `Ổ`, `Ắ`) hiển thị nhất quán trên Windows/macOS/Linux.
- **Các phương án**:
  - **A.** Nhúng sẵn bộ subset `.woff2` (Vietnamese + Latin) vào asset Wails (tăng binary khoảng ~400–800 KB, chạy offline 100% đồng nhất).
  - **B.** Dùng font hệ thống (`Segoe UI` / `Georgia` / `Cascadia Code` hoặc `Consolas`) để giữ binary siêu nhẹ.
  - **C.** Nhúng riêng `Inter` + `JetBrains Mono`, để `Newsreader` dùng fallback OS.
- **Đề xuất mặc định (Recommended)**: **A** — Đảm bảo chất lượng hiển thị tiếng Việt giống hệt nhau trên mọi máy tính offline, chi phí dung lượng rất nhỏ so với WebView app.
- **Ghi chú tác động**: Chọn **A** cần lưu file `.woff2` kèm license OFL trong `frontend/public/fonts/`.

### Q-11 — Hiển thị `Sidecar-Only Filter Badge` trên Status Bar
- **Ngữ cảnh**: Badge này thể hiện bất biến **I1** (phân biệt bộ lọc/sort tạm trên View với nội dung thật trong file `.md`).
- **Các phương án**:
  - **A.** **Chỉ hiển thị khi đang có** filter/sort tạm hoặc override cấp Heading Kanban (giữ Status Bar thoáng khi không dùng).
  - **B.** Hiển thị **thường trực** (`Sidecar: Sạch` / `Sidecar: Đang lọc`).
- **Đề xuất mặc định (Recommended)**: **A** — Giảm nhiễu thị giác (đúng tinh thần `mode-operate`), vẫn bật nổi bật ngay khi trạng thái View lệch với file gốc.
- **Ghi chú tác động**: Khớp sẵn với đặc tả `## Components` §5 trong `DESIGN.md`.

### Q-12 — Hiển thị `Inline Section Lens Pill` trên bảng / cụm task trong WYSIWYG
- **Ngữ cảnh**: Thanh pill nhỏ (`Document ▾ | Data Grid | Inline Kanban`) đặt góc phải phía trên khối cấu trúc (`DESIGN.md` §3).
- **Các phương án**:
  - **A.** Mặc định ẩn (`opacity: 0`), hiện rõ khi `hover` hoặc `focus-within` vào khối (màn hình cảm ứng/hẹp giữ `0.55`).
  - **B.** Luôn hiện mờ (`opacity: 0.45`) kể cả khi không hover để tăng khả năng khám phá tính năng (discoverability).
- **Đề xuất mặc định (Recommended)**: **A** — Giữ mạch đọc văn bản thuần khiết như trang giấy in.
- **Ghi chú tác động**: Nếu người dùng mới hay bỏ lỡ tính năng inline lens, có thể cân nhắc **B** ở bản beta.

### Q-13 — Mức mật độ hiển thị (Density Preset) cho Data Grid / Kanban
- **Ngữ cảnh**: `DESIGN.md` định nghĩa mức chuẩn chiều cao hàng bảng `34px`.
- **Các phương án**:
  - **A.** Giữ **1 mức chuẩn duy nhất (`34px`)** trong v1.0.
  - **B.** Thêm công tắc **`Compact (28px)` / `Comfortable (40px)`** ngay ở Giai đoạn 2.
- **Đề xuất mặc định (Recommended)**: **A** — Đủ cân đối cho tiếng Việt có dấu trên Windows/macOS; tránh phình phạm vi CSS & Sidecar schema ở v1.0.
- **Ghi chú tác động**: Chọn **B** cần lưu thêm `density` vào Sidecar UI preferences.

### Q-14 — Vị trí nút `Split to New Window`
- **Ngữ cảnh**: Nút mở cùng 1 file `.md` sang cửa sổ thứ 2 để dùng Multi-Window Dual-Lens Live Sync (`US-A6`).
- **Các phương án**:
  - **A.** Đặt cố định ở cụm hành động **bên phải Titlebar** (luôn tác động lên Tab đang active).
  - **B.** Đặt icon nhỏ ngay trên **từng Tab** (khi hover hoặc active).
  - **C.** Có ở cả Tab context menu và cụm phải Titlebar.
- **Đề xuất mặc định (Recommended)**: **C** (icon cố định bên phải Titlebar + mục trong chuột phải Tab) — Không làm chật các Tab `max-width: 220px` khi mở nhiều file hoặc thu hẹp cửa sổ về `640px`.
- **Ghi chú tác động**: Đồng bộ nhẹ mô tả `## Components` §1 của `DESIGN.md` khi triển khai M1.6 / Phase 2.

---

## 3. Chính sách Biên tập & Toolchain

### Q-15 — Kiến trúc Undo/Redo khi soạn trong `Raw Markdown` (CodeMirror 6)
- **Ngữ cảnh**: Trong `M1.6`, CodeMirror 6 đồng bộ với Go qua `ReplaceFullDocumentOp` (`PLAN.md` §6).
- **Các phương án**:
  - **A.** **Kết hợp 2 tầng**: CodeMirror 6 giữ lịch sử Undo mượt theo từng phím gõ nội bộ khi đang focus Raw Editor, đồng thời đẩy `ReplaceFullDocumentOp` về Go theo debounce (`~300ms` hoặc khi chuyển Lens/Save).
  - **B.** Giao **100% Undo/Redo** cho Go session stack (mỗi nhịp sửa đều tạo snapshot Go).
  - **C.** Chỉ dùng lịch sử Undo của Go khi chuyển từ Lens khác sang; trong phiên Raw xóa lịch sử local khi reload ngoài.
- **Đề xuất mặc định (Recommended)**: **A** — Giữ cảm giác gõ tự nhiên của CodeMirror 6 (gom nhóm từ, giữ con trỏ mượt) và không spam IPC/snapshot lên Go trên mỗi ký tự.
- **Ghi chú tác động**: Cần quy định rõ khi file bị `session:reloaded` từ bên ngoài hoặc người dùng bấm Undo sau khi chuyển qua lại giữa Lenses, stack Go và CodeMirror phải đồng bộ lại sạch sẽ.

### Q-16 — Cảnh báo khi file `.md` pha trộn `CRLF` và `LF`
- **Ngữ cảnh**: `mdscan` chọn `FileStyle.LineEnding` theo đa số dòng nhưng vẫn giữ nguyên byte của các dòng không sửa (`EC-03`).
- **Các phương án**:
  - **A.** Hiển thị nhãn **`Mixed (LF/CRLF)`** nhẹ trên Status Bar (click xem số dòng mỗi loại; **không** tự động chuẩn hóa file).
  - **B.** Chỉ hiển thị kiểu đa số (`LF` hoặc `CRLF`), không cảnh báo pha trộn.
- **Đề xuất mặc định (Recommended)**: **A** — Giúp kỹ sư Git-first biết ngay tình trạng file mà vẫn tuyệt đối giữ bất biến **I2**.
- **Ghi chú tác động**: Thêm bộ đếm `LFCount`/`CRLFCount` rất nhẹ trong `internal/mdscan/style.go`.

### Q-17 — Quy tắc validate `MDUI_ASSET_REL_DIR` có segment `..` nội bộ
- **Ngữ cảnh**: `internal/config/config.go` hiện chặn **mọi** segment `..` trong `MDUI_ASSET_REL_DIR` (kể cả `assets/../other` dù `filepath.Clean` không thoát khỏi thư mục file `.md`).
- **Các phương án**:
  - **A.** Giữ quy tắc **chặn nghiêm ngặt mọi `..`** để tránh nhầm lẫn cấu hình và bịt mọi biến thể traversal.
  - **B.** Cho phép `..` nội bộ miễn là `filepath.Clean` vẫn là thư mục con tương đối không bắt đầu bằng `..`.
- **Đề xuất mặc định (Recommended)**: **A** — Tường minh, an toàn và không có lý do thực tế nào để viết `assets/../other` trong `.env`.
- **Ghi chú tác động**: Không cần sửa code `internal/config` đã đạt kiểm thử.

### Q-18 — Cờ tắt auto-discovery `.env` (`-no-dotenv`) cho test/CI
- **Ngữ cảnh**: `internal/config.Load` tự động tìm ngược `.env` tới `go.mod`/`.git` (rồi fallback `execDir`). Nếu trên máy dev có `.env` sẵn, test tích hợp hoặc smoke CLI có thể vô tình nạp nhầm.
- **Các phương án**:
  - **A.** Giữ nguyên hiện tại (test cô lập qua `WithWorkDir`/`WithExecDir` hoặc chỉ định `-env-file` rõ ràng).
  - **B.** Bổ sung cờ `-no-dotenv` (hoặc `MDUI_NO_DOTENV=true`) để bỏ qua hoàn toàn auto-discovery.
- **Đề xuất mặc định (Recommended)**: **A** — Unit test đã tiêm thư mục sạch; chỉ bổ sung **B** nếu thực tế CI phát sinh va chạm với file `.env` của dev.
- **Ghi chú tác động**: Chọn **B** cần thêm flag/validation vào `internal/config`.

### Q-19 — Chạy `go test -race` trên Windows cục bộ
- **Ngữ cảnh**: `Taskfile.yml` có task `test:race` (`go test -race ./...`), nhưng trên Windows cờ `-race` yêu cầu CGO + trình biên dịch C (MinGW/gcc).
- **Các phương án**:
  - **A.** Giữ `test:race` trong `Taskfile.yml`: bắt buộc chạy xanh trên Linux/macOS CI; trên Windows cài MinGW/gcc tùy chọn nếu dev muốn chạy cục bộ.
  - **B.** Bắt buộc cài đặt MinGW/gcc (TDM-GCC / MSYS2) vào hướng dẫn setup Windows để chạy `-race` cục bộ ở `M1.7`.
- **Đề xuất mặc định (Recommended)**: **A** — Không làm nặng môi trường Windows dev khi `modernc.org/sqlite` vốn đã thuần Go (`CGO_ENABLED=0`).
- **Ghi chú tác động**: Xác định rõ điều kiện nghiệm thu `M1.7` trên máy Windows không có gcc (chạy `go test ./...` trên Windows + `-race` trên CI Linux nếu chưa cài gcc).

### Q-20 — Yêu cầu Node.js/npm khi build bằng `wails3 task build`
- **Ngữ cảnh**: Từ `M1.6` trở đi, dự án có thư mục `frontend/` (React + TypeScript + Vite + CodeMirror 6).
- **Các phương án**:
  - **A.** Yêu cầu chuẩn **Go `1.26.0` + `wails3 v3.0.0` + Node.js LTS/npm** khi build từ source (không commit `frontend/dist/` vào Git — đúng với `.gitignore` hiện tại).
  - **B.** Commit sẵn `frontend/dist/` đã build vào repo để người chỉ cài Go cũng compile được binary.
- **Đề xuất mặc định (Recommended)**: **A** — Giữ repo Git sạch (không tạo diff rác ở file bundle minified), chuẩn mực với Wails v3.
- **Ghi chú tác động**: Nếu chọn **B**, cần bỏ `frontend/dist/` khỏi `.gitignore`.

### Q-21 — Chính sách pin phiên bản Go dependencies đầu tiên (M1.1–M1.4)
- **Ngữ cảnh**: Bootstrap cố ý giữ `go.mod` **0 external dependencies** để chạy offline hoàn toàn. Từ M1.1–M1.4 sẽ thêm `github.com/yuin/goldmark`, `gopkg.in/yaml.v3`, `github.com/fsnotify/fsnotify`, `modernc.org/sqlite`, `golang.org/x/sys` (và `github.com/wailsapp/wails/v3 v3.0.0` ở M1.6).
- **Các phương án**:
  - **A.** Pin bản stable mới nhất tương thích `go 1.26.0` (chạy `go get` có kiểm soát ở đầu từng milestone, khóa cứng bằng `go.sum`, giữ `wails3 v3.0.0`).
  - **B.** Khóa danh sách version tường minh trước khi mở mạng / dùng private Go proxy (`GOPROXY`) nội bộ.
- **Đề xuất mặc định (Recommended)**: **A** — Chuẩn thực hành Go module (`go.mod` + `go.sum`), đảm bảo kiểm soát đúng thời điểm tải và reproducible build.
- **Ghi chú tác động**: Cần cấp quyền mạng/proxy khi bước vào `M1.1` (nếu môi trường dev offline cần mirror/vendor).

---

## Phụ lục: Tóm tắt Kết quả Kiểm định Độc lập

| Hạng mục | Kết quả | Chi tiết xác minh |
| :--- | :---: | :--- |
| `PLAN.md` | **PASS** | Đủ 8 milestones `M1.0–M1.7`, sơ đồ Mermaid `flowchart LR` (2 luồng song song), ánh xạ `PRD.md` §7 & I1–I3, bao phủ `EC-01..EC-10`, live smoke exit gate & rủi ro. |
| `DESIGN.md` | **PASS** | Đúng 7 top-level YAML keys (`name`, `description`, `colors`, `typography`, `rounded`, `spacing`, `components`), 59 colors (0 generic names), 11 typography roles (tiếng Việt + `tabular-nums`), 7 rounded, 8 spacing, 34 components (chỉ 8 props hợp lệ, 0 broken refs), đúng 8 H2 canonical theo thứ tự, min WCAG contrast `4.83:1` (Light/Dark/5 Alerts). Đã đồng bộ 2 mốc responsive `< 900px` (`Detail Drawer` & `Thumbnail Strip`). |
| Bootstrap (`M1.0`) | **PASS** | `git init -b main` (0 commits), `.gitignore` chặn `.env`/`.env.local`/`bin/`/`*.sqlite3*` (giữ `.env.example`), `.env.example` đủ 13 biến, `go.mod` (`go 1.26.0`, 0 deps), `internal/testutil.RepoRoot` không dùng `../`, `go test -v ./...` PASS (7 test functions / 18 subtests), `go build -o bin/mdui.exe ./cmd/mdui` exit `0`, `wails3 task --list` đủ 8 tasks, `wails3 task check:wails-version` khớp `v3.0.0`. |
| Live Smoke #1 (mặc định) | **PASS** | `.\bin\mdui.exe -smoke-check .\testdata\fixtures\sample-smoke.md` → `STATUS: OK`, `StateDir: C:\Users\Admin\AppData\Roaming\mdui\state`, `1053` bytes, SHA-256 `9694583cfd5b28dc58ef01470204ed36c395b260159bb386151cc00abd23e878`, exit `0` (đã dọn `%APPDATA%\mdui`). |
| Live Smoke #2 (`.env` từ `$env:TEMP`) | **PASS** | Copy `.env.example` sang temp dir với `MDUI_STATE_DIR=./.smoke-state`, chạy từ `$env:TEMP` → `STATUS: OK`, `StateDir` trỏ đúng `<tmp>\.smoke-state` (`EXPECTED_EXISTS=True`, `WRONG_TEMP_EXISTS=False`), exit `0` (đã dọn temp dir). |
