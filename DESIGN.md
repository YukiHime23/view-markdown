---
name: mdui — Archival Workbench
description: Hệ thống thiết kế desktop local-first cho trình soạn thảo Markdown trực quan và 5 App UI Lenses trên nền giấy lưu trữ sáng rõ, không làm bẩn file gốc.
colors:
  canvas-paper: "#F7F5F0"
  surface-sheet: "#FFFFFF"
  surface-sunken: "#EFECE4"
  surface-rail: "#F2EFE8"
  surface-overlay: "#FFFFFF"
  ink-carbon: "#1C1B18"
  ink-muted: "#57534E"
  ink-subtle: "#6A655C"
  line-hairline: "#E3DFD5"
  line-strong: "#CFC9BC"
  accent-pine: "#1F6B5C"
  accent-pine-deep: "#175247"
  accent-pine-wash: "#E6F2EF"
  accent-pine-line: "#A5CEC5"
  signal-amber: "#8A4B08"
  signal-amber-wash: "#FDF5E6"
  signal-amber-line: "#E4C38B"
  signal-crimson: "#A62626"
  signal-crimson-wash: "#FDEEEE"
  signal-crimson-line: "#E5B4B4"
  alert-note-ink: "#1D568A"
  alert-note-wash: "#EEF4FA"
  alert-note-line: "#A8C6E3"
  alert-tip-ink: "#1B664B"
  alert-tip-wash: "#ECF7F2"
  alert-tip-line: "#A2D4C0"
  alert-important-ink: "#623F8B"
  alert-important-wash: "#F4EFFA"
  alert-important-line: "#CBB6E3"
  alert-warning-ink: "#8A4B08"
  alert-warning-wash: "#FDF5E6"
  alert-warning-line: "#E4C38B"
  alert-caution-ink: "#A62626"
  alert-caution-wash: "#FDEEEE"
  alert-caution-line: "#E5B4B4"
  dark-canvas-obsidian: "#141517"
  dark-surface-slate: "#1B1D20"
  dark-surface-sunken: "#101113"
  dark-surface-raised: "#23262A"
  dark-ink-warm: "#ECEAE4"
  dark-ink-muted: "#A8A49B"
  dark-ink-subtle: "#959187"
  dark-line-hairline: "#2A2D32"
  dark-line-strong: "#3D4249"
  dark-accent-pine-mint: "#4FB39E"
  dark-accent-mint-ink: "#0E241F"
  dark-accent-mint-bright: "#7ED1BF"
  dark-accent-mint-wash: "#1A332E"
  dark-accent-mint-line: "#2E5E54"
  dark-alert-note-ink: "#79B4EC"
  dark-alert-note-wash: "#162330"
  dark-alert-important-ink: "#B997E6"
  dark-alert-important-wash: "#221B2E"
  dark-alert-tip-ink: "#63C99F"
  dark-alert-tip-wash: "#132620"
  dark-alert-warning-ink: "#EBB457"
  dark-alert-warning-wash: "#2A2112"
  dark-alert-caution-ink: "#F0807A"
  dark-alert-caution-wash: "#2E1818"
typography:
  prose-title:
    fontFamily: "Newsreader, Source Serif 4, Georgia, serif"
    fontSize: "2rem"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  prose-heading:
    fontFamily: "Newsreader, Source Serif 4, Georgia, serif"
    fontSize: "1.375rem"
    fontWeight: 600
    lineHeight: 1.32
    letterSpacing: "-0.015em"
  prose-body:
    fontFamily: "Inter, Segoe UI, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.65
    letterSpacing: "0em"
  prose-body-serif:
    fontFamily: "Newsreader, Source Serif 4, Georgia, serif"
    fontSize: "1.0625rem"
    fontWeight: 400
    lineHeight: 1.68
    letterSpacing: "0em"
  ui-title:
    fontFamily: "Inter, Segoe UI, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 600
    lineHeight: 1.35
    letterSpacing: "-0.01em"
  ui-body:
    fontFamily: "Inter, Segoe UI, system-ui, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: 1.45
    letterSpacing: "0em"
  ui-label:
    fontFamily: "Inter, Segoe UI, system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1.3
    letterSpacing: "0.01em"
  ui-caption:
    fontFamily: "Inter, Segoe UI, system-ui, sans-serif"
    fontSize: "0.6875rem"
    fontWeight: 500
    lineHeight: 1.25
    letterSpacing: "0.02em"
  mono-code:
    fontFamily: "JetBrains Mono, Cascadia Code, Consolas, monospace"
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: 1.6
    letterSpacing: "0em"
  mono-tabular:
    fontFamily: "JetBrains Mono, Cascadia Code, Consolas, monospace"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1.35
    letterSpacing: "0em"
    fontFeature: '"tnum" 1, "lnum" 1'
  slide-headline:
    fontFamily: "Newsreader, Source Serif 4, Georgia, serif"
    fontSize: "2.5rem"
    fontWeight: 600
    lineHeight: 1.18
    letterSpacing: "-0.025em"
rounded:
  none: "0px"
  xs: "3px"
  sm: "4px"
  md: "6px"
  lg: "8px"
  xl: "12px"
  pill: "9999px"
spacing:
  2xs: "2px"
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "24px"
  2xl: "32px"
  3xl: "48px"
components:
  titlebar-tab-bar:
    backgroundColor: "{colors.surface-rail}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.ui-label}"
    height: "36px"
    padding: "0 8px"
  tab-item:
    backgroundColor: "{colors.surface-rail}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.md}"
    height: "28px"
    padding: "0 10px"
  tab-item-active:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.md}"
    height: "28px"
    padding: "0 10px"
  sidebar-tree:
    backgroundColor: "{colors.surface-rail}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-body}"
    width: "248px"
    padding: "8px"
  sidebar-filter-input:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    height: "30px"
    padding: "0 8px"
  view-switcher:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.lg}"
    height: "32px"
    padding: "3px"
  view-switcher-tab-active:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.md}"
    height: "26px"
    padding: "0 10px"
  section-lens-pill:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.accent-pine}"
    typography: "{typography.ui-caption}"
    rounded: "{rounded.pill}"
    height: "24px"
    padding: "0 10px"
  button-primary:
    backgroundColor: "{colors.accent-pine}"
    textColor: "{colors.surface-sheet}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.md}"
    height: "30px"
    padding: "0 12px"
  button-primary-hover:
    backgroundColor: "{colors.accent-pine-deep}"
    textColor: "{colors.surface-sheet}"
  button-secondary:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.md}"
    height: "30px"
    padding: "0 12px"
  button-commit-sort:
    backgroundColor: "{colors.accent-pine-wash}"
    textColor: "{colors.accent-pine-deep}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.md}"
    height: "28px"
    padding: "0 10px"
  button-danger:
    backgroundColor: "{colors.signal-crimson}"
    textColor: "{colors.surface-sheet}"
    typography: "{typography.ui-label}"
    rounded: "{rounded.md}"
    height: "30px"
    padding: "0 12px"
  conflict-banner:
    backgroundColor: "{colors.signal-amber-wash}"
    textColor: "{colors.signal-amber}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    padding: "8px 12px"
  status-bar:
    backgroundColor: "{colors.surface-rail}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.mono-tabular}"
    height: "26px"
    padding: "0 12px"
  sidecar-badge:
    backgroundColor: "{colors.accent-pine-wash}"
    textColor: "{colors.accent-pine-deep}"
    typography: "{typography.ui-caption}"
    rounded: "{rounded.pill}"
    height: "20px"
    padding: "0 8px"
  alert-note:
    backgroundColor: "{colors.alert-note-wash}"
    textColor: "{colors.alert-note-ink}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    padding: "12px 14px"
  alert-tip:
    backgroundColor: "{colors.alert-tip-wash}"
    textColor: "{colors.alert-tip-ink}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    padding: "12px 14px"
  alert-important:
    backgroundColor: "{colors.alert-important-wash}"
    textColor: "{colors.alert-important-ink}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    padding: "12px 14px"
  alert-warning:
    backgroundColor: "{colors.alert-warning-wash}"
    textColor: "{colors.alert-warning-ink}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    padding: "12px 14px"
  alert-caution:
    backgroundColor: "{colors.alert-caution-wash}"
    textColor: "{colors.alert-caution-ink}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    padding: "12px 14px"
  widget-code-frame:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.mono-code}"
    rounded: "{rounded.lg}"
    padding: "12px"
  raw-passthrough-card:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.mono-code}"
    rounded: "{rounded.md}"
    padding: "10px 12px"
  properties-panel:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.lg}"
    padding: "12px 16px"
  grid-header-cell:
    backgroundColor: "{colors.surface-rail}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.ui-label}"
    height: "32px"
    padding: "0 10px"
  grid-body-cell:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-body}"
    height: "34px"
    padding: "0 10px"
  kanban-column:
    backgroundColor: "{colors.surface-rail}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-title}"
    rounded: "{rounded.lg}"
    width: "280px"
    padding: "10px"
  kanban-card:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.md}"
    padding: "10px 12px"
  dashboard-card:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.lg}"
    padding: "14px"
  detail-drawer:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.ui-body}"
    width: "400px"
    padding: "20px"
  slide-stage:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.slide-headline}"
    rounded: "{rounded.lg}"
    padding: "48px 56px"
  slide-thumbnail:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.ui-caption}"
    rounded: "{rounded.md}"
    width: "160px"
    height: "90px"
    padding: "6px"
  empty-lens-state:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-muted}"
    typography: "{typography.ui-body}"
    rounded: "{rounded.lg}"
    padding: "32px"
  raw-editor-surface:
    backgroundColor: "{colors.surface-sheet}"
    textColor: "{colors.ink-carbon}"
    typography: "{typography.mono-code}"
    padding: "16px 20px"
---

# Design System: mdui — Archival Workbench

## Overview

**Creative North Star: "The Archival Workbench" (Bàn Biên Tập Lưu Trữ)**

`mdui` là ứng dụng desktop lai giữa hai chế độ **Operate** (thao tác cấu trúc: Kanban, Data Grid, Properties, Tab/Window, Conflict Resolution) và **Read** (đọc và biên tập mạch văn bản dài Markdown). Giao diện vận hành như một bàn làm việc giấy lưu trữ yên tĩnh: bề mặt sáng ấm dịu mắt (`#F7F5F0`) nâng đỡ tờ tài liệu trắng sắc nét (`#FFFFFF`), mực carbon có độ tương phản cao (`#1C1B18`), và duy nhất một màu nhấn chính xanh thông-mòng két (`#1F6B5C`) để dẫn dắt tiêu điểm, trạng thái chọn và thao tác ghi xuống file gốc.

Mọi thành phần chrome giữ đúng ngữ pháp desktop quen thuộc (titlebar tab, cây thư mục collapsible, segmented view switcher, bảng có tiêu đề sắp xếp được, thanh trạng thái đáy). Ngôn ngữ thị giác từ chối hoàn toàn thẩm mỹ "trang trí thừa": không glassmorphism, không gradient neon, không đổ bóng dày, không biến trình soạn thảo thành mô phỏng thiết bị hay bảng điều khiển giả lập.

**Dấu ấn đặc trưng (Signature Move): The Lens Rail & Surgical Status Seam** — Hai đường dẫn thị giác liên kết trực tiếp với hai bất biến lõi của sản phẩm ([PRD.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/PRD.md) **I1: Pure Markdown** và **I2: Surgical Diff**):
1. **Lens Rail**: Thanh chuyển đổi góc nhìn thống nhất ở đỉnh vùng làm việc (`Document | Kanban | Data Grid | Cards | Slides | Raw`), kết hợp **Section Lens Pill** mảnh nằm nhẹ trên góc khối bảng/danh sách task để chuyển ngữ cảnh tại chỗ mà không chèn bất kỳ đánh dấu nào vào file `.md`.
2. **Surgical Status Seam**: Thanh trạng thái đáy luôn hiển thị song song trạng thái byte thực (`UTF-8`, `LF`/`CRLF`, cờ `●` / `*` chưa lưu) và **Sidecar-Only Filter Badge** tách biệt rõ ràng giữa thay đổi chỉ nằm ở lớp View (lưu SQLite ngoài luồng) với thao tác thật sự ghi đè xuống file `.md`.

**Key Characteristics:**
- **Light-first archival paper, low-glare dark counterpart**: Ưu tiên bản sáng giống giấy lưu trữ không chói, đi kèm bảng màu tối obsidian slate giữ nguyên tỷ lệ tương phản và vai trò ngữ nghĩa.
- **Tonal surface separation + 1px hairline**: Tách lớp bằng độ ấm/sáng của bề mặt và đường viền `1px` sắc mảnh thay vì bóng đổ nặng.
- **Vietnamese-first typographic precision**: Mọi họ chữ bắt buộc phủ đủ dấu tiếng Việt (Latin Extended-A/B) và giữ đường dẫn, chỉ số dòng/cột ở dạng số đơn độ rộng (`tabular-nums`).
- **Explicit truth boundary (View vs File)**: Phân biệt bằng thị giác ngay lập tức giữa sắp xếp/lọc tạm trên Sidecar và lệnh ghi phẫu thuật thật sự vào file `.md`.

---

## Colors

Bảng màu tiết chế, ít độ bão hòa cho bề mặt làm việc kéo dài nhiều giờ, dồn độ tương phản và tín hiệu màu vào nội dung, trạng thái dữ liệu và ranh giới View/File. Tất cả cặp chữ–nền cốt lõi đạt chuẩn tương phản **WCAG AA (`>= 4.5:1`)** (đã kiểm chứng toán học).

### Primary (Archival Pine-Teal / Pine-Mint)
- **Accent Pine** (`#1F6B5C` light / `#4FB39E` dark `dark-accent-pine-mint`): Màu nhấn chính cho tab/pill tiêu điểm, nút xác nhận lưu, viền `focus-visible`, icon View đang hoạt động và vùng drop target hợp lệ khi kéo thẻ Kanban/Slide. Tương phản light: `#1F6B5C` trên `#FFFFFF` = `6.33:1`; trên `#F7F5F0` = `5.81:1`. Dark: `#4FB39E` trên `#1B1D20` = `6.66:1`; chữ `#0E241F` trên `#4FB39E` = `6.41:1`.
- **Accent Pine Deep** (`#175247` light / `#7ED1BF` dark `dark-accent-mint-bright`): Trạng thái `hover` nút chính và chữ bên trong chip/badge nền wash (`7.84:1` trên `#E6F2EF`; dark `7.55:1` trên `#1A332E`).
- **Accent Pine Wash** (`#E6F2EF` light / `#1A332E` dark `dark-accent-mint-wash`): Nền nhấn dịu cho **Sidecar-Only Filter Badge**, nút `Commit Sort`, hàng/thẻ đang chọn và highlight dòng bảng được đồng bộ từ cửa sổ song song.
- **Accent Pine Line** (`#A5CEC5` light / `#2E5E54` dark `dark-accent-mint-line`): Viền `1px` cho badge, pill đang bật và khung highlight thả thẻ.

### Neutral (Light Mode — Archival Paper)
- **Canvas Paper** (`#F7F5F0`): Nền bao quanh vùng biên tập chính, khe hở giữa các cột Kanban, nền vùng stage Slide.
- **Surface Sheet** (`#FFFFFF`): Tờ giấy nội dung chính (WYSIWYG sheet, Raw Editor, ô dữ liệu Data Grid, thẻ Kanban/Card, slide 16:9, tab đang active).
- **Surface Rail** (`#F2EFE8`): Khung điều hướng vỏ ứng dụng (titlebar/tab strip, sidebar cây thư mục, header Data Grid, cột Kanban, bottom status bar).
- **Surface Sunken** (`#EFECE4`): Rãnh lún (track của View Switcher, khung mã nguồn code/Mermaid/KaTeX, Raw HTML Passthrough, vùng Properties Form).
- **Ink Carbon** (`#1C1B18`): Mực văn bản chính (`17.22:1` trên `#FFFFFF`, `15.81:1` trên `#F7F5F0`).
- **Ink Muted** (`#57534E`): Mực nhãn phụ, tab chưa chọn, tiêu đề cột bảng, text metadata trong Status Bar (`7.63:1` trên `#FFFFFF`, `7.00:1` trên `#F7F5F0`).
- **Ink Subtle** (`#6A655C`): Placeholder, icon tĩnh, gợi ý phím tắt (`5.79:1` trên `#FFFFFF`, `4.90:1` trên `#EFECE4`).
- **Line Hairline** (`#E3DFD5`) / **Line Strong** (`#CFC9BC`): Đường kẻ `1px` phân tách panel, ô bảng và viền control khi hover/focus.

### Neutral (Dark Mode — Low-Glare Obsidian Slate)
Chế độ tối không dùng nền đen tuyệt đối `#000000` hay chữ trắng gắt `#FFFFFF` để tránh hiện tượng quầng sáng (halation) khi đọc tài liệu dài ban đêm.
- **Dark Canvas Obsidian** (`#141517`): Nền khung chính và nền ngoài sheet/stage.
- **Dark Surface Slate** (`#1B1D20`): Tờ nội dung, sidebar, tab active, ô bảng, thẻ Kanban.
- **Dark Surface Sunken** (`#101113`): Track View Switcher, khung code/Mermaid/KaTeX, vùng Raw Passthrough.
- **Dark Surface Raised** (`#23262A`): Menu popover, Drawer chi tiết, tooltip, hover trên dòng bảng/cây thư mục.
- **Dark Ink Warm** (`#ECEAE4`): Chữ chính (`15.19:1` trên `#141517`, `14.04:1` trên `#1B1D20`).
- **Dark Ink Muted** (`#A8A49B`): Nhãn phụ (`6.80:1` trên `#1B1D20`).
- **Dark Ink Subtle** (`#959187`): Placeholder & icon phụ (`5.37:1` trên `#1B1D20`, `4.83:1` trên `#23262A`).
- **Dark Line Hairline** (`#2A2D32`) / **Dark Line Strong** (`#3D4249`): Viền mảnh phân lớp và focus biên.

### Semantic State & GitHub Alerts
- **Dirty / Unsaved & Warning** (`#8A4B08` trên `#FDF5E6`, `6.27:1` / dark `#EBB457` trên `#2A2112`, `8.45:1`): Cảnh báo xung đột file ngoài (External Conflict Banner), chỉ báo `Orphaned/Dirty`, và dấu `*` / chấm trạng thái chưa lưu.
- **Error / Caution / Destructive** (`#A62626` trên `#FDEEEE`, `6.37:1` / dark `#F0807A` trên `#2E1818`, `6.41:1`): Lỗi cú pháp Mermaid/KaTeX, ảnh local 404, đường dẫn bị chặn, nút `Overwrite Disk` hoặc `Xóa`.
- **5 GitHub Alerts (Callouts)**: Dùng thanh vạch dọc trái `3px` + nền tint dịu + nhãn in hoa gọn (không dùng viền 4 cạnh màu đậm):
  - `NOTE`: `#1D568A` / `#EEF4FA` (`6.89:1`) · dark `#79B4EC` / `#162330` (`7.25:1`)
  - `TIP`: `#1B664B` / `#ECF7F2` (`6.28:1`) · dark `#63C99F` / `#132620` (`7.83:1`)
  - `IMPORTANT`: `#623F8B` / `#F4EFFA` (`7.14:1`) · dark `#B997E6` / `#221B2E` (`6.83:1`)
  - `WARNING`: `#8A4B08` / `#FDF5E6` (`6.27:1`) · dark `#EBB457` / `#2A2112` (`8.45:1`)
  - `CAUTION`: `#A62626` / `#FDEEEE` (`6.37:1`) · dark `#F0807A` / `#2E1818` (`6.41:1`)

### Named Rules
**The Truth-Boundary Color Rule.** Màu nhấn Pine-Teal (`#1F6B5C` / `#4FB39E`) báo hiệu hành động hoặc lựa chọn có ý nghĩa; riêng mọi trạng thái chỉ tác động lớp View (filter, sort tạm lưu Sidecar) luôn dùng nền `wash` kèm biểu tượng khóa/mắt tách biệt, không bao giờ dùng nút solid giống nút ghi đĩa `Save`/`Commit Sort`.

**The Zero-Neon Rule.** Không sử dụng màu bão hòa cao hay nền gradient để phân biệt cột Kanban, thẻ Card hay nhóm tab. Tối đa 1 tín hiệu cảnh báo (amber hoặc crimson) cùng xuất hiện nổi bật trong một vùng nhìn để mắt đọc được trạng thái file ngay lập tức.

---

## Typography

**Bộ họ chữ (bắt buộc hỗ trợ đầy đủ tiếng Việt — Latin Extended-A & Latin Extended-B, dấu chồng như `ệ`, `ổ`, `ữ`, `ắ`):**
- **UI & Operate Chrome**: `Inter`, fallback `Segoe UI, system-ui, sans-serif` — hình học sạch, chiều cao x-height lớn giúp nhãn tiếng Việt `11px–13px` trên tab, Data Grid, Kanban không dính dấu.
- **Read & Editorial Headings / Slide Titles**: `Newsreader`, fallback `Source Serif 4, Georgia, serif` — tạo nhịp thở văn bản ấm áp, phân tách trực giác giữa vùng **nội dung tác giả viết** (Document & Slides) với **khung công cụ điều khiển** (Inter). Tùy chọn người dùng có thể chuyển đoạn văn thân WYSIWYG giữa `Inter` (mặc định rõ ràng) và `Newsreader` (`prose-body-serif` khi đọc sâu).
- **Raw Markdown, Code & Tabular Numbers**: `JetBrains Mono`, fallback `Cascadia Code, Consolas, monospace` — bắt buộc bật `font-variant-numeric: tabular-nums lining-nums` cho cột số trong Data Grid, chỉ số dòng/cột ở CodeMirror 6, byte size và status bar.

### Hierarchy
- **Slide Headline** (`Newsreader`, 600, `2.5rem / 40px`, line-height `1.18`, tracking `-0.025em`): Tiêu đề chính trên khung trình chiếu Slide 16:9 (tự co tỷ lệ `clamp(1.5rem, 3.2vw, 2.5rem)` khi thu nhỏ cửa sổ).
- **Prose Title (H1)** (`Newsreader`, 600, `2rem / 32px`, line-height `1.25`, tracking `-0.02em`): Tiêu đề đầu tài liệu WYSIWYG; khoảng đệm trên đủ rộng để chứa dấu mũ + dấu sắc tiếng Việt (`Ắ`, `Ổ`, `Ệ`) không bị cắt.
- **Prose Heading (H2–H3)** (`Newsreader`, 600, `1.375rem / 22px` cho H2 và `1.125rem / 18px` cho H3, line-height `1.32`, tracking `-0.015em`): Cấp đề mục tài liệu và nhãn neo cột Kanban.
- **Prose Body** (`Inter`, 400, `0.9375rem / 15px`, line-height `1.65`, measure tối đa `72ch`): Văn bản biên tập chính; tùy chọn `prose-body-serif` (`17px`, line-height `1.68`) cho chế độ đọc dài.
- **UI Title** (`Inter`, 600, `0.875rem / 14px`, line-height `1.35`, tracking `-0.01em`): Tên cột Kanban, tiêu đề Card/Drawer, tên tài liệu trong Empty State.
- **UI Body** (`Inter`, 400, `0.8125rem / 13px`, line-height `1.45`): Nội dung ô Data Grid, thẻ Kanban, mục cây thư mục, form Properties.
- **UI Label** (`Inter`, 500, `0.75rem / 12px`, line-height `1.3`, tracking `0.01em`): Tab, View Switcher, header cột bảng, nhãn nút hành động.
- **UI Caption** (`Inter`, 500, `0.6875rem / 11px`, line-height `1.25`, tracking `0.02em`): Section Lens Pill, badge Sidecar, counter số thẻ Kanban.
- **Mono Code & Tabular** (`JetBrains Mono`, 400/500, `0.75rem–0.8125rem`, line-height `1.6` cho code / `1.35` cho status bar & ô số): Raw Markdown, CodeMirror, inline code, Mermaid/KaTeX source editor, và các cột số Data Grid.

### Named Rules
**The Vietnamese Diacritic Headroom Rule.** Không bao giờ dùng `line-height < 1.25` trên bất kỳ nhãn hoặc tiêu đề chữ hoa tiếng Việt nào, và không đặt `overflow: hidden` quá sát mép trên/dưới của ô nhập liệu hay tab để tránh cắt mất dấu mũ/dấu nặng (`Ệ`, `Ộ`, `Ỵ`).

**The Font-Role Boundary Rule.** `Newsreader` chỉ dùng cho văn bản nội dung thuộc file `.md` (tiêu đề bài, đoạn đọc serif tùy chọn, slide), tuyệt đối không dùng cho nút bấm, menu, status bar hay ô Data Grid.

---

## Layout

Bố cục vỏ desktop cố định theo lưới 4 vùng chuẩn, tối ưu cho màn hình rộng mặc định `1360 × 860` và co giãn sạch sẽ khi tách đôi 2 cửa sổ song song (**Multi-Window Dual-Lens**) xuống tới `640px`.

```text
+-----------------------------------------------------------------------+
| Titlebar & Tab Strip (36px)   [+][file.md *] [Split]  [-][□][×]       |
+-----------------------------------------------------------------------+
| Lens Toolbar (44px): [≡] [Document|Kanban|Data Grid|Cards|Slides|Raw] |
+--------------------+--------------------------------------------------+
| [External Conflict Banner — chỉ hiện khi dirty & disk thay đổi]       |
+--------------------+--------------------------------------------------+
| Collapsible        |                                                  |
| Folder Sidebar     |   Active Surface Canvas                          |
| (248px, resizable  |   - WYSIWYG: centered sheet max-width 780px      |
|  180–360px,        |   - Data Grid / Kanban / Cards: full-bleed fluid |
|  auto-collapse     |   - Slides: 160px thumbnail rail + 16:9 stage    |
|  < 900px)          |   - Raw: full-bleed CodeMirror 6                 |
+--------------------+--------------------------------------------------+
| Status Bar (26px): [UTF-8] [LF] [Saved / * Unsaved] [Sidecar Filter]  |
+-----------------------------------------------------------------------+
```

### Density & Spacing Rhythm
Hệ thống dùng nhịp nền `4px` (`2xs: 2px`, `xs: 4px`, `sm: 8px`, `md: 12px`, `lg: 16px`, `xl: 24px`, `2xl: 32px`, `3xl: 48px`).
- **Operate Surfaces (Sidebar, Data Grid, Kanban, Properties, Status Bar)**: Mật độ chặt gọn có kiểm soát — padding dọc `6–10px`, gap giữa thẻ Kanban `8px`, giữa các cột Kanban `12px`, chiều cao hàng bảng `34px` (tùy chọn `Compact 28px` / `Comfortable 40px` trong tương lai).
- **Read Surfaces (Document WYSIWYG, Slide Stage, Detail Drawer)**: Nhịp thoáng — padding tờ giấy `32px 48px` (thu về `20px 20px` dưới `760px`), khoảng cách giữa block lớn `16–20px`, measure văn xuôi khóa tối đa `72ch` (`~720px–780px` cả padding).

### Responsive Breakpoints & Multi-Window Narrow Split (`>= 640px`)
- **`>= 1200px` (Wide Workstation)**: Hiển thị đầy đủ Sidebar (`248px`), vùng làm việc chính, và Detail Drawer (`400px`) mở song song mà không che vùng nội dung.
- **`900px – 1199px` (Standard Laptop)**: Sidebar có thể thu gọn thủ công (`220px`); Detail Drawer dạng push/overlay nhẹ; thanh View Switcher giữ nguyên đầy đủ 6 nhãn.
- **`640px – 899px` (Narrow Dual-Window Split)**:
  - Sidebar cây thư mục tự động thu gọn thành ngăn trượt tạm (overlay drawer) mở bằng nút `[≡]` hoặc phím tắt.
  - View Switcher giữ biểu tượng + nhãn ngắn gọn hoặc cho phép cuộn ngang gọn không xuống dòng (zero wrap).
  - Bố cục **Card Dashboard** tự giảm từ 3–4 cột xuống 1–2 cột (`grid-template-columns: repeat(auto-fill, minmax(220px, 1fr))`).
  - **Slide Deck**: dải Thumbnail Strip bên trái (`160px`) chuyển sang dải ngang gọn phía dưới (`height: 76px`) để bảo toàn không gian cho khung 16:9.
  - **Data Grid**: cuộn ngang với cột đầu tiên ghim cố định (`position: sticky; left: 0`), giữ thanh công cụ lọc & nút `Commit Sort` trên 1 hàng gọn (ẩn nhãn phụ vào menu `...`).
  - **Detail Drawer**: mở phủ toàn chiều rộng vùng làm việc (`100%` max `480px`) để không bóp méo nội dung.
  - **Status Bar**: ưu tiên giữ `LF/CRLF`, cờ `* / Saved` và `Sidecar-Only Badge` (rút gọn chữ `UTF-8` thành tooltip nếu `< 680px`).

---

## Elevation & Depth

Hệ thống theo đuổi **Flat Tonal Layering** (phân lớp bằng độ ấm bề mặt + viền `1px`), tuyệt đối không dùng đổ bóng trang trí. Bóng đổ chỉ được phép xuất hiện khi một phần tử **tách khỏi mặt phẳng nền** (popover, dropdown, drawer, thẻ đang kéo thả, và tờ slide 16:9 nổi trên nền bàn làm việc).

### Shadow Vocabulary
- **None (Mặc định)**: Shell, sidebar, status bar, bảng GFM, inline widget, cột Kanban — phân tách bằng `1px solid` (`line-hairline` / `dark-line-hairline`).
- **Card Resting (Light only subtle)** (`0 1px 2px rgba(28, 27, 24, 0.05)` / dark: `none`, dùng viền `dark-line-hairline`): Thẻ Kanban và Dashboard Card nghỉ trên nền rail để tạo cảm giác mảnh giấy đặt nhẹ.
- **Stage Paper** (`0 2px 10px rgba(28, 27, 24, 0.06), 0 0 0 1px #E3DFD5` / dark: `0 0 0 1px #2A2D32`): Khung Slide 16:9 và khung Detail Drawer.
- **Floating Overlay & Dragged Item** (`0 8px 24px rgba(28, 27, 24, 0.12), 0 0 0 1px #CFC9BC` / dark: `0 10px 28px rgba(0, 0, 0, 0.45), 0 0 0 1px #3D4249`): Menu đổi loại GitHub Alert, popover filter Data Grid, menu ngữ cảnh, và thẻ Kanban/Slide khi đang kéo-thả (`transform: rotate(1deg) scale(1.01)`).

### Motion Grammar
Chuyển động chỉ phục vụ phản hồi vật lý tức thì và duy trì ngữ cảnh không gian — **tắt hoàn toàn nếu OS bật `prefers-reduced-motion: reduce`**:
- **Micro-interaction** (`120ms cubic-bezier(0.2, 0, 0, 1)`): Hover, active tab pill, tick checkbox task, hiện/ẩn Section Lens Pill.
- **Panel & Drawer Transition** (`180ms cubic-bezier(0.16, 1, 0.3, 1)`): Đóng/mở Sidebar, Properties Form, Detail Drawer, Conflict Banner (slide-down nhẹ).
- **Live Sync Flash** (`450ms ease-out`): Khi cửa sổ B nhận bản cập nhật `session:updated` từ cửa sổ A (Multi-Window Dual-Lens Sync), block/card/row bị tác động lóe viền `accent-pine-wash` rồi dịu về bình thường để mắt nhận ra điểm thay đổi mà không giật layout.
- **Drag & Drop Slot**: Khe chèn mục tiêu (insertion indicator) hiển thị đường `2px solid accent-pine` sắc nét, không rung lắc hay phóng đại cột.

### Named Rules
**The Paper-on-Desk Rule.** Bề mặt chứa chữ của file `.md` (Sheet, Grid Cell, Kanban Card, Slide) luôn **sáng hơn** (hoặc phẳng nổi hơn ở dark mode) bề mặt khung chứa nó (`surface-rail` / `canvas-paper`). Không đặt thẻ màu tối hơn nền rail trừ khung code lún `surface-sunken`.

---

## Shapes

Ngôn ngữ hình khối sắc sảo, kỷ luật như hồ sơ lưu trữ và bảng biểu chuyên nghiệp — không bo tròn quá đà kiểu ứng dụng mạng xã hội:
- **Góc vuông (`0px`, `rounded.none`)**: Cửa sổ ngoài, Sidebar, Status Bar, đường phân chia panel và khung CodeMirror 6 tràn biên.
- **Bo cực nhỏ (`3px–4px`, `rounded.xs` / `rounded.sm`)**: Checkbox task list, phím tắt `<kbd>`, inline code span, thanh vạch trái GitHub Alert (`border-radius` cạnh trong phẳng).
- **Bo chuẩn thao tác (`6px`, `rounded.md`)**: Nút bấm, ô input, Tab item, thẻ Kanban, Conflict Banner, menu popover, Thumbnail Slide, Raw HTML Passthrough card.
- **Bo khối chứa (`8px`, `rounded.lg`)**: Cột Kanban, View Switcher track, Properties Form container, khung Mermaid/KaTeX, Dashboard Card, Slide 16:9 stage, Empty Lens State.
- **Viên thuốc (`9999px`, `rounded.pill`)**: **Chỉ** dành cho Section Lens Pill, Sidecar-Only Filter Badge, Tag chips trong YAML Frontmatter và bộ đếm số lượng thẻ trên cột Kanban.

Mọi đường viền chuẩn có độ dày `1px` sắc nét; trạng thái `focus-visible` dùng `outline: 2px solid #1F6B5C` (dark `#4FB39E`) với `outline-offset: 2px` để đảm bảo luôn rõ ràng trên bàn phím mà không làm dịch chuyển bố cục (`layout shift`).

---

## Components

Mọi component hỗ trợ đầy đủ cả bảng màu Light & Dark theo ánh xạ token tương ứng ở `## Colors`, cùng đầy đủ các trạng thái tương tác bàn phím (`Tab`, `Arrow`, `Enter`, `Esc`, `Space`) và ARIA semantics.

### 1. Window Titlebar & Tab Strip (`titlebar-tab-bar`, `tab-item`)
Thanh vỏ trên cùng tích hợp vùng kéo cửa sổ OS (Wails frameless/native drag region) và danh sách file đang mở.
- **Anatomy**: Biểu tượng app/menu gọn, danh sách Tab (giới hạn `max-width: 220px`, truncate ellipsis giữa/cuối tên file), nút `+` mở tab mới, cụm nút hành động phải (**Split to New Window** icon tách cửa sổ kép cho Multi-Window Live Sync, theme toggle).
- **Dirty indicator (`*`)**: Dấu chấm tròn `6px` màu `signal-amber` (hoặc ký tự `*` cho screen reader/title cửa sổ OS: `roadmap.md *`) xuất hiện thay thế hoặc sát cạnh nút đóng `×` khi `dirty == true`.
- **States**: `default` (nền `surface-rail`, chữ `ink-muted`) · `hover` (nền `surface-sunken`, hiện nút `×` và icon Split) · `active` (nền `surface-sheet`, viền trên/dưới liền mạch xuống toolbar, chữ `ink-carbon`) · `focus-visible` (outline `2px accent-pine`) · `orphaned/error` (gạch dưới đứt nét `signal-crimson` kèm tooltip khi file bị xóa ngoài đĩa).

### 2. Collapsible Folder Tree Sidebar (`sidebar-tree`, `sidebar-filter-input`)
Cây thư mục duyệt file `.md` trong Folder Workspace; tự động ẩn ở chế độ file đơn lẻ cho đến khi người dùng bật.
- **Anatomy**: Thanh tiêu đề workspace (tên thư mục gốc + nút Tạo file `.md`, Thu gọn tất cả), ô lọc nhanh (`sidebar-filter-input`, phím tắt `Ctrl+P` / lọc substring), cây thư mục phân cấp thụt lề `16px/cấp` với icon file Markdown mảnh (`14px`).
- **States**: `default` (trong suốt trên `surface-rail`) · `hover` (nền `surface-sunken`) · `active` (nền `accent-pine-wash`, vạch trái `2px accent-pine`, chữ `accent-pine-deep` semi-bold) · `focus-visible` (outline nội tại `2px accent-pine`) · `empty` (thông báo *"Không khớp file `.md` nào"* + nút Xóa bộ lọc) · `drag-over` (nhận kéo file OS `WindowFilesDropped` với viền nét đứt `accent-pine`).

### 3. Document View Switcher & Inline Section Lens Pill (`view-switcher`, `section-lens-pill`)
**Signature Move #1**: Hai điểm điều khiển Lens dùng chung ngôn ngữ thị giác.
- **Document View Switcher**: Segmented control 6 mục cố định (`Document | Kanban | Data Grid | Cards | Slides | Raw`) đặt trên rãnh `surface-sunken` (`height: 32px`, `padding: 3px`). Mục đang active nổi thành chip `surface-sheet` + bóng mảnh `0 1px 2px rgba(28,27,24,0.08)` + chữ `ink-carbon`. Nếu file không có cấu trúc phù hợp với 1 Lens (ví dụ không có bảng GFM), tab vẫn bấm được (để vào Empty Lens State giải thích rõ) kèm dấu chấm mờ nhỏ báo hiệu chưa có dữ liệu khớp.
- **Inline Section Lens Pill**: Nằm neo góc phải phía trên một bảng GFM hoặc cụm Heading chứa task list trong chế độ Document (`Document ▾ | Data Grid | Inline Kanban`). Mặc định `opacity: 0` (hoặc `0.55` trên màn hình hẹp không có hover), hiện rõ `opacity: 1` khi hover hoặc `focus-within` vào khối đó để giữ mạch đọc sạch sẽ.
- **States**: `hover` (`background: accent-pine-wash`) · `focus-visible` (outline `2px accent-pine`) · `active` (nền `accent-pine`, chữ `surface-sheet`).

### 4. External Conflict Resolution Banner (`conflict-banner`)
Thanh cảnh báo dính ngay dưới Lens Toolbar khi `fsnotify` phát hiện file trên đĩa thay đổi trong lúc phiên RAM đang có `dirty == true` (không tự ghi đè, không chặn bằng modal khóa cứng).
- **Anatomy**: Biểu tượng cảnh báo (`signal-amber`), thông điệp ngắn nêu rõ lý do (*"File đã thay đổi từ bên ngoài. Bản nháp trong ứng dụng chưa lưu."*), và 3 nút hành động rõ rệt theo đúng thứ tự an toàn: **Xem Diff** (`button-secondary`), **Nạp lại từ đĩa** (`button-secondary` — xác nhận ngắn trước khi bỏ sửa RAM), và **Ghi đè lên đĩa** (`button-danger` hoặc viền `signal-crimson`).
- **States**: `default` (nền `signal-amber-wash`, viền dưới `1px signal-amber-line`) · `diff-open` (mở panel so sánh 2 cột Read-only bên dưới) · `error` (nếu atomic write retry thất bại do khóa file Windows, chuyển nền sang `signal-crimson-wash` kèm mã lỗi và nút *Thử lại*).

### 5. Bottom Status Bar (`status-bar`, `sidecar-badge`)
**Signature Move #2**: Bề mặt xác minh trực tiếp bất biến **I1 (Pure Markdown)** và **I2 (Surgical Diff)**.
- **Anatomy** (trái sang phải):
  - Trạng thái lưu: `● Đã lưu` (`ink-muted`), `* Chưa lưu` (`signal-amber`), `Đang lưu…`, hoặc `Mất file gốc` (`signal-crimson`).
  - Thông số file thực: `UTF-8` (hoặc `UTF-8 BOM`), nút indicator `LF` / `CRLF` (click xem chi tiết, không tự chuyển đổi ngầm), đếm khối/từ.
  - **Sidecar-Only Badge** (khi đang có sort/filter tạm trên Data Grid/Cards hoặc override cấp Heading Kanban): chip `sidecar-badge` có icon mắt/lớp riêng *"Lọc chỉ trên View (Sidecar)"* kèm nút `×` xóa nhanh về thứ tự gốc file.
  - Góc phải: chỉ báo đồng bộ đa cửa sổ (ví dụ `2 cửa sổ đồng bộ` nếu phiên có `> 1` subscriber).
- **States**: `default` · `hover` (item có thể bấm chuyển nền `surface-sunken`) · `focus-visible` (outline nội bộ `1px accent-pine`).

### 6. WYSIWYG Inline Widgets (`alert-*`, `widget-code-frame`, `raw-passthrough-card`)
- **5 GitHub Alerts**: Khung callout bo `6px` với vạch trái `3px` và nền wash đúng từng loại (`NOTE`, `TIP`, `IMPORTANT`, `WARNING`, `CAUTION`). Header chứa icon `14px`, nhãn loại Alert và nút caret nhỏ mở menu đổi loại nhanh (chỉ patch token `[!TYPE]`). `hover`: hiện menu caret; `focus-visible`: viền `2px` cùng màu semantic của alert đó.
- **Mermaid & KaTeX Live-Edit Frame**:
  - *Preview mode*: Render SVG/công thức sạch trên nền `surface-sheet`, viền `1px line-hairline` mảnh hiện ra khi hover kèm nút `Sửa mã`.
  - *Edit mode*: Tách đôi (hoặc xếp dọc dưới `760px`) giữa ô CodeMirror 6 nền `surface-sunken` (`mono-code`) và khung live preview cạnh bên.
  - *Error state*: Không làm vỡ tài liệu; hiển thị thanh lỗi nhỏ nền `signal-crimson-wash` kèm dòng/cột lỗi cú pháp ngay dưới preview cũ (hoặc mã nguồn).
- **Raw HTML Passthrough Card**: Bọc các khối HTML thô/cú pháp lạ không thuộc AST chuẩn trong khung viền nét đứt `1px dashed line-strong`, nền `surface-sunken`, header nhỏ gắn nhãn `HTML gốc (giữ nguyên byte)` + công tắc chuyển *Xem an toàn (sanitized)* / *Sửa mã thô*.

### 7. Lens 1 — Metadata Properties Form (`properties-panel`)
Khối thu gọn nằm ở đỉnh tài liệu (chế độ Document) hoặc bảng riêng cho YAML Frontmatter (`--- ... ---`).
- **Anatomy**: Danh sách cặp `Key | Value` theo lưới 2 cột (`140px 1fr`), nút `+ Thêm Property`, và menu đổi kiểu (Text, Number, Date, Boolean toggle, Tag chips). Các khóa nested map phức tạp render trong mini code editor YAML nền `surface-sheet` (không ép phẳng).
- **States**: `default` · `hover` (hiện tay nắm thứ tự và nút xóa khóa `×`) · `focus-visible` (viền input chuyển `accent-pine`) · `error` (viền `signal-crimson` kèm thông báo lỗi YAML nếu cú pháp ở chế độ sửa thô không hợp lệ) · `empty` (một thanh mảnh *"Chưa có YAML Frontmatter — + Thêm Property"*).

### 8. Lens 2 — Interactive Data Grid (`grid-header-cell`, `grid-body-cell`, `button-commit-sort`)
Giao diện bảng GFM toàn trang hoặc inline section.
- **Anatomy**: Thanh công cụ trên bảng gồm: **Table Selector** (nếu tài liệu có `> 1` bảng), ô tìm kiếm, bộ lọc điều kiện, chỉ báo **Sidecar-Only Filter Badge** khi sort/filter đang bật, và nút **`Áp dụng thứ tự vào file` (`button-commit-sort`)** tách biệt hoàn toàn khỏi nút Sort ở tiêu đề cột (chỉ bấm mới thực hiện ghi lại thứ tự hàng trong file `.md`).
- **Cột & Ô**: Cột số tự căn phải + `tabular-nums`; header hỗ trợ icon căn lề (`Trái / Giữa / Phải`), mũi tên Sort *View-only* (màu `ink-muted` khi tĩnh, `accent-pine` khi đang sort), tay nắm resize độ rộng cột.
- **States**: `default` · `hover` (nền `surface-rail` rất nhẹ trên hàng) · `selected/editing` (ô viền kép `2px accent-pine` nội tại, cho phép sửa inline markdown như `**bold**`, `` `code` ``, link) · `disabled` (nút `Commit Sort` bị mờ `opacity: 0.45` khi bảng đang ở đúng thứ tự file gốc) · `error` (cảnh báo hàng lệch số cột theo EC-04).

### 9. Lens 3 — Kanban Board (`kanban-column`, `kanban-card`)
Chiếu trực tiếp các Heading cùng cấp chứa task list (`- [ ]` / `- [x]`) thành cột và thẻ.
- **Anatomy**:
  - Thanh đầu board: Bộ chọn cấp Heading cột (`Tự động / H1 / H2 / H3 / H4` — lưu Sidecar), nút `+ Thêm cột`.
  - **Column Header Note preservation (EC-01)**: Ngay dưới tiêu đề cột và bộ đếm số lượng thẻ, nếu file gốc có đoạn văn/blockquote/bảng phi-task, hiển thị khối ghi chú nền `surface-sunken`, viền trái `2px line-strong`, chữ `ink-muted` có nhãn mảnh *"Ghi chú cột"*. Khối này luôn giữ nguyên vị trí khi kéo thẻ.
  - **Kanban Card**: Checkbox tick trực tiếp (`[ ]` ↔ `[x]`), tiêu đề thẻ, dải tóm tắt số sub-task (`2/4`) bằng `mono-tabular`, và dấu kéo tinh tế.
- **States**: `default` · `hover` (viền `line-strong`) · `checked/done` (tiêu đề thẻ giảm độ đậm `ink-muted` + gạch ngang nhẹ) · `dragging` (bóng nổi Floating Overlay + góc nghiêng `1deg`) · `drop-target` (đường chèn `2px accent-pine` và nền cột chuyển `accent-pine-wash` nhạt) · `focus-visible` (hỗ trợ chọn & di chuyển thẻ bằng bàn phím `Space` + `Arrow`).

### 10. Lens 4 — Card Dashboard & Detail Drawer (`dashboard-card`, `detail-drawer`)
Chiếu từ bảng GFM (Table-backed) hoặc chuỗi tiểu mục lặp lại `###` kèm `- Key: Value` (Heading-backed).
- **Anatomy**: Thanh công cụ trên gồm nhãn nguồn dữ liệu (`Bảng #1` hoặc `Tiểu mục H3`), tìm kiếm tức thời và bộ lọc chip theo giá trị thuộc tính (lưu Sidecar). Lưới thẻ `auto-fill, minmax(260px, 1fr)`, gap `16px`. Mỗi thẻ hiển thị tiêu đề `ui-title`, tối đa 4 cặp `Key: Value` gọn và 2 dòng mô tả rút gọn (`line-clamp: 2`).
- **Detail Drawer**: Trượt từ cạnh phải (`width: 400px`; mở phủ `100%` tối đa `480px` dưới `900px`), có header tên mục + nút đóng `Esc`, form sửa từng trường `Key: Value`, và khung biên tập phần thân mô tả Markdown.
- **States**: `card-default` · `card-hover` (viền `accent-pine-line`) · `card-active` (viền `2px accent-pine`, nền `accent-pine-wash` nhạt) · `empty-filter` (nút *Xóa bộ lọc Sidecar*).

### 11. Lens 5 — Slide Deck 16:9 Stage & Thumbnail Strip (`slide-stage`, `slide-thumbnail`)
Phân tách các phân đoạn theo `---` cấp root thành bộ trình chiếu.
- **Anatomy**: Dải **Thumbnail Strip** (`160px` trái trên desktop; chuyển ngang đáy `76px` dưới `900px`) hiển thị số thứ tự slide (`01`, `02` dạng `mono-tabular`), khung tỷ lệ 16:9 thu nhỏ, nút `+ Thêm Slide`, kéo-thả sắp xếp, nút xóa. Vùng chính là **Stage** nền `canvas-paper` căn giữa tờ slide `aspect-ratio: 16 / 9` (`max-width: 1120px`, `padding: 48px 56px`), hỗ trợ nút `Trình chiếu toàn màn hình (F5)` và điều hướng `← / →`.
- **States**: `thumbnail-default` (viền `1px line-hairline`) · `thumbnail-active` (viền `2px accent-pine`, nhãn số màu `accent-pine`) · `thumbnail-dragging` (đường chèn ngang `2px accent-pine`) · `stage-editing` (click vào heading/đoạn trên slide bật khung sửa trực tiếp viền mảnh `accent-pine-line`).

### 12. Empty Lens State (`empty-lens-state`)
Hiển thị khi tài liệu hiện tại chưa khớp cấu trúc Markdown chuẩn của Lens đang mở (EC-06 — không bao giờ tự ý sửa file).
- **Anatomy**: Khối căn giữa tối đa `460px` trong vùng làm việc, gồm biểu tượng nét mảnh `28px` (`ink-subtle`), tiêu đề ngắn giải thích điều kiện cấu trúc (*"Chưa tìm thấy bảng GFM để hiển thị Data Grid"*), đoạn mẫu cú pháp Markdown gọn trong khung `surface-sunken`, và đúng 2 nút: **Quay lại Document** (`button-primary`) và **Chèn mẫu chuẩn vào cuối file** (`button-secondary`).

### 13. Raw Markdown CodeMirror 6 Surface (`raw-editor-surface`)
Trình soạn thảo mã nguồn toàn văn đồng bộ trực tiếp với phiên `DocumentSession` trong RAM.
- **Anatomy**: Gutter số dòng (`mono-tabular`, màu `ink-subtle`, nền `surface-rail`), hiển thị ký tự trắng/tab ẩn khi người dùng bật toggle, highlight cú pháp Markdown + YAML Frontmatter + code block nhúng bằng bảng màu đồng điệu Archival Pine / Amber / Plum / Note (tất cả đạt `>= 4.5:1` trên cả Light và Dark).
- **States**: `active-line` (nền `surface-sunken` rất nhẹ) · `selection` (nền `accent-pine-wash` / `dark-accent-mint-wash`) · `read-only/conflict` (viền trên mảnh `signal-amber`).

---

## Do's and Don'ts

### Do:
- **Do** giữ nguyên cặp bảng màu chuẩn **Archival Paper** (`#F7F5F0` / `#FFFFFF` / `#1C1B18` / `#1F6B5C`) ở Light mode và **Obsidian Slate** (`#141517` / `#1B1D20` / `#ECEAE4` / `#4FB39E`) ở Dark mode trên mọi cửa sổ để Multi-Window Dual-Lens luôn đồng nhất.
- **Do** hiển thị rõ ranh giới giữa thao tác tạm trên Sidecar (`sidecar-badge` nền `#E6F2EF`) và thao tác ghi xuống file `.md` (nút `Commit Sort`, `Save Ctrl+S`), bảo đảm người dùng không bao giờ nhầm View-only sort với sửa đổi `git diff`.
- **Do** dùng `JetBrains Mono` kèm `tabular-nums` cho mọi số liệu cột bảng, số thứ tự dòng, bộ đếm slide và thông số byte/line-ending ở Status Bar.
- **Do** giữ `line-height >= 1.25` trên mọi nhãn/tiêu đề tiếng Việt và chừa đủ đệm trên cho dấu chồng (`Ệ`, `Ổ`, `Ắ`).
- **Do** cung cấp đầy đủ `focus-visible` ring `2px` (`#1F6B5C` / `#4FB39E`), điều hướng bàn phím cho View Switcher, Data Grid, Kanban, Slide Deck và tôn trọng `prefers-reduced-motion: reduce`.
- **Do** giữ nguyên Column Header Note (EC-01) và Raw HTML Passthrough card (EC-05) trong bố cục hiển thị mà không ép người dùng chuyển đổi sang cú pháp khác.

### Don't:
- **Don't** dùng màu đen tuyệt đối `#000000` hay trắng gắt `#FFFFFF` làm cặp chữ–nền trong Dark mode; giữ cặp `#141517` / `#ECEAE4` để chống chói khi làm việc lâu.
- **Don't** chèn bóng đổ dày, glassmorphism (`backdrop-filter`), viền neon hay màu gradient trang trí vào cột Kanban, thẻ Card, ô Data Grid hoặc thanh công cụ.
- **Don't** tự động ghi hoặc chèn mẫu cấu trúc vào file `.md` khi mở Empty Lens State hoặc khi người dùng chỉ đổi bộ lọc/cấp Heading trên UI.
- **Don't** dùng `Newsreader` (serif) cho chrome điều khiển (tab, nút, input, sidebar, header bảng, status bar); chỉ giới hạn cho nội dung bài viết và tiêu đề slide.
- **Don't** dùng modal khóa màn hình cho thông báo xung đột sửa file ngoài; luôn dùng **External Conflict Resolution Banner** không chặn luồng để người dùng vẫn đọc được bản nháp hoặc mở Diff.
- **Don't** để các thanh công cụ bị vỡ dòng hoặc mất nút chức năng thiết yếu (`Commit Sort`, `Reload/Overwrite`, `Sidecar Badge`, `Split Window`) khi cửa sổ thu hẹp về `640px`.
