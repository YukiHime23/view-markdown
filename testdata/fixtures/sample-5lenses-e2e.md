---
# Metadata chung cho E2E 5 Lenses
title: "Tài liệu E2E 5 Lenses (mdui)"
author: Antigravity # keep-yaml-comment
tags:
  - markdown
  - kanban
  - vietnamese
version: 1
---

# Kiểm thử 5 Lenses E2E

Văn bản NFC: **Tiếng Việt có dấu** (Đà Nẵng, phở bò), NFD: Tiếng Việt, và Emoji ZWJ 👨‍👩‍👧‍👦.

> [!NOTE]
> Ghi chú GitHub Alert để kiểm tra passthrough & preservation.

```mermaid
flowchart LR
  A[Markdown] --> B[5 Lenses]
```

$$
E = mc^2
$$

<details>
<summary>Chi tiết HTML thô</summary>
Nội dung HTML `<details>` được bảo toàn nguyên vẹn.
</details>

| Task | Owner | Status |
| :--- | :--- | :---: |
| Core Parser | Backend | Ready |
| Shell UI | Frontend | Pending |

## Todo

Ghi chú đầu cột Todo (EC-01).

- [ ] Chuẩn hóa dữ liệu NFC/NFD và 👨‍👩‍👧‍👦
  - [ ] Kiểm tra sub-task cấp 2
- [x] Khởi tạo schema SQLite 002

Ghi chú chân cột Todo (EC-01).

## Doing

Ghi chú đầu cột Doing (EC-01).

- [ ] Tích hợp 5 Lenses đồng bộ RAM

Ghi chú chân cột Doing (EC-01).

---

## Modules

### Backend Core

- **Owner**: Backend
- **Status**: Active

Xử lý `mdscan` và `mdpatch` thuần Go.

### Frontend Shell

- **Owner**: Frontend
- **Status**: Ready

Giao diện Wails v3 & React 19 không chứa ByteRange.

---

Slide Setext H2
---

Kiểm tra `EC-02` với fenced `---` bên dưới:

```markdown
---
fenced_dash: true
---
```
