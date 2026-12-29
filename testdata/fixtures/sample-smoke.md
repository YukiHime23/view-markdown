---
title: Tài liệu Kiểm thử Smoke (mdui)
author: Antigravity
tags:
  - markdown
  - gfm
  - vietnamese
version: 1
---

# Kiểm thử định dạng Tiếng Việt có dấu

Đây là đoạn văn bản mẫu chứa **Tiếng Việt có dấu** (NFC: Việt Nam, Đà Nẵng, phở bò), ký tự biểu tượng gia đình ZWJ 👨‍👩‍👧‍👦 và mã nội tuyến `internal/config`.

| Module | Vai trò | Trạng thái |
| :--- | :--- | :---: |
| `internal/config` | Cấu hình 4 tầng & `.env` | Ready |
| `internal/testutil` | Định vị gốc repo | Ready |
| `cmd/mdui` | Entrypoint `-smoke-check` | Ready |

## Todo

- [ ] Kiểm tra round-trip byte-range cho Tiếng Việt có dấu và 👨‍👩‍👧‍👦
- [ ] Xác minh `MoveFileEx` retry backoff trên Windows
- [x] Khởi tạo bootstrap tối thiểu không phụ thuộc ngoài

---

## Slide 2: Tóm tắt Kiến trúc

Mọi dữ liệu gốc nằm độc quyền ở tầng Go (`[]byte` UTF-8) để đảm bảo **Pure Markdown** và **Surgical Diff**.
