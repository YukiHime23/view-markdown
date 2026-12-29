# Product Requirements Document (PRD): Markdown Visual & Structured UI Editor

- **Trạng thái**: Draft v1.0
- **Nền tảng mục tiêu**: Desktop Native (Windows, macOS, Linux — ưu tiên Windows/macOS) trên nền Wails v3 (Go + WebView)
- **Tài liệu tham chiếu**: [brief.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/brief.md), [ARCHITECTURE.md](file:///c:/Users/Admin/Desktop/Documents/Antigravity/markdown-to-html/ARCHITECTURE.md)

---

## 1. Tầm nhìn & Bất biến cốt lõi (Product Vision & Core Invariants)

### 1.1. Bài toán cần giải quyết
Người dùng kỹ thuật và tri thức lưu trữ tài liệu, kế hoạch, bảng biểu và ghi chú bằng file `.md` thuần trong Git repository hoặc thư mục cục bộ. Hiện tại tồn tại khoảng trống giữa hai nhóm công cụ:
1. **Trình soạn thảo mã nguồn / Markdown truyền thống (VS Code, Obsidian, Typora)**: Giữ file sạch nhưng thiếu trải nghiệm tương tác cấu trúc chuyên biệt (kéo-thả Kanban, lọc/sắp xếp bảng lớn như Airtable, sửa metadata bằng Form, trình chiếu Slide trực tiếp).
2. **Nền tảng All-in-one / Plugin nâng cao (Notion, plugin Kanban tùy biến)**: Mang lại UI giàu tương tác nhưng hoặc khóa dữ liệu vào cloud DB độc quyền, hoặc bơm comment cấu hình (`<!-- kanban:settings ... -->`), directive lạ vào file `.md`, hoặc format lại toàn bộ file khi lưu gây nhiễu loạn `git diff`.

**Markdown Visual & Structured UI Editor** giải quyết triệt để mâu thuẫn này: cung cấp đồng thời trình soạn thảo **WYSIWYG nhúng Widget** và **5 Giao diện ứng dụng chuyên biệt (App UI Lenses)** trực tiếp trên file `.md` cục bộ mà vẫn giữ file gốc thuần khiết 100%.

### 1.2. Ba bất biến sản phẩm (Non-Negotiable Invariants)

| # | Bất biến | Định nghĩa nghiệm thu |
| :- | :--- | :--- |
| **I1** | **100% Pure Markdown (Zero File Pollution)** | Tuyệt đối không ghi comment cấu hình (`<!-- ... -->`), HTML wrapper ẩn, directive riêng hay metadata trạng thái UI vào file `.md`. Toàn bộ trạng thái hiển thị (chế độ Lens, bộ lọc/sắp xếp tạm, cấp Heading Kanban, ghi chú nháp UI) phải lưu tách biệt tại Sidecar/Tmp Store của ứng dụng. |
| **I2** | **Surgical Source-Range Patching (`Git-diff friendly`)** | Khi người dùng sửa khối dữ liệu $B_i$, ứng dụng chỉ serialize và thay thế đúng dải byte `[start_offset..end_offset)` của $B_i$. 100% byte thuộc các khối không chỉnh sửa phải giữ nguyên tuyệt đối: ký tự xuống dòng (`LF`/`CRLF`), dấu danh sách (`-`/`*`/`+`), khoảng trắng thừa, dòng trống và kiểu căn lề bảng gốc. Mở file và bấm Lưu khi chưa sửa phải tạo ra chuỗi byte giống hệt bản gốc (`SHA-256` không đổi). |
| **I3** | **Bi-directional Structural Mapping** | Mọi thao tác tương tác trên 5 UI Lenses (kéo thẻ Kanban, sửa ô Data Grid, đổi trường Properties, cập nhật Card, thêm/đảo trang Slide) đều ánh xạ tất định (deterministic) hai chiều với cấu trúc CommonMark + GitHub Flavored Markdown (GFM) + YAML Frontmatter chuẩn. |

---

## 2. Chân dung người dùng mục tiêu (Target Personas)

1. **Software Engineer / Tech Lead (`Git-first`)**
   - Lưu `README.md`, `PRD.md`, `TODO.md`, `ADR` trong cùng Git repo với mã nguồn; mở file song song bằng cả ứng dụng này lẫn VS Code / Git CLI.
   - **Yêu cầu cốt lõi**: `git diff` phải sạch tuyệt đối từng dòng; tự động phát hiện khi `git checkout`/`git pull` thay đổi file trên đĩa; mở nhanh từ CLI hoặc Explorer không bật chồng chéo nhiều tiến trình.
2. **Product Manager / Operations Lead (`Structure-first`)**
   - Quản lý backlog sản phẩm, bảng so sánh tính năng, danh mục tài nguyên và bài trình bày review tuần trong các file `.md`.
   - **Yêu cầu cốt lõi**: Chuyển tức thì cùng một file `.md` sang bảng Kanban để kéo-thả task, sang Data Grid để lọc/sắp xếp dữ liệu, hoặc sang Slide Deck 16:9 để họp mà không cần copy-paste sang Trello/Excel/PowerPoint.
3. **Technical Writer / Researcher (`Rich-Document-first`)**
   - Soạn thảo tài liệu dài chứa sơ đồ kiến trúc Mermaid, công thức toán KaTeX, khối cảnh báo GitHub Alerts và nhiều ảnh chụp màn hình lưu cục bộ (`./assets/...`).
   - **Yêu cầu cốt lõi**: Trải nghiệm đọc/sửa trực quan ngay tại chỗ, kéo-thả hoặc dán ảnh tự động lưu đường dẫn tương đối.

---

## 3. Phạm vi tính năng & User Stories (In-Scope Functional Requirements)

### 3.1. Nhóm A — Quản lý File, Workspace & Tích hợp Hệ điều hành (OS Native)

#### US-A1: Mở file đơn lẻ & Gom tiến trình (Single-Instance Routing)
- **Là** người dùng mở file `.md` từ dòng lệnh (`mdui ./notes.md`), hộp thoại Open File, hoặc double-click trong File Explorer, **tôi muốn** file mở ngay trong tiến trình ứng dụng đang chạy (dưới dạng Tab mới hoặc Cửa sổ mới tùy cấu hình) **để** khởi động tức thì, tiết kiệm RAM và không gây xung đột khóa cơ sở dữ liệu Sidecar.
- **Tiêu chí nghiệm thu (AC)**:
  - Khi chưa có tiến trình nào chạy: khởi tạo ứng dụng và mở đúng file được truyền qua tham số CLI / sự kiện OS file-open.
  - Khi đã có tiến trình chạy: tiến trình mới chuyển tiếp danh sách đường dẫn tuyệt đối sang tiến trình chính qua Single-Instance Lock của Wails v3 rồi tự thoát ngay; tiến trình chính focus cửa sổ và mở tab/cửa sổ tương ứng (nếu file đã mở sẵn, focus thẳng vào tab đang mở file đó).

#### US-A2: Kéo-thả Native từ Hệ điều hành (`WindowFilesDropped`)
- **Là** người dùng thao tác chuột từ Explorer/Finder, **tôi muốn** kéo-thả file/thư mục trực tiếp vào cửa sổ ứng dụng **để** mở nhanh tài liệu hoặc chèn ảnh vào bài viết.
- **Tiêu chí nghiệm thu (AC)**:
  - Kéo-thả file `.md` hoặc `.markdown`: mở file trong tab mới.
  - Kéo-thả thư mục: chuyển sang hoặc mở cửa sổ Folder Workspace tại thư mục đó.
  - Kéo-thả file ảnh (`.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.svg`) vào vùng soạn thảo của một file `.md` đã lưu trên đĩa: copy file ảnh vào thư mục tài nguyên tương đối (mặc định `./assets/` cạnh file `.md`, xử lý chống ghi đè bằng hậu tố tên file nếu trùng) và chèn cú pháp `![alt](./assets/<filename>)` tại vị trí con trỏ.
  - Nếu tài liệu đang là bản nháp chưa lưu lần nào (`Untitled`), nhắc người dùng lưu file `.md` trước hoặc hỏi nơi lưu để xác định gốc đường dẫn tương đối.

#### US-A3: Folder Workspace & Cây thư mục
- **Là** người dùng làm việc trên dự án nhiều tài liệu, **tôi muốn** mở cả thư mục kèm Sidebar cây thư mục **để** duyệt, lọc và chuyển đổi nhanh giữa các file `.md`.
- **Tiêu chí nghiệm thu (AC)**:
  - Hiển thị cây thư mục phân cấp, mặc định chỉ hiển thị thư mục và các file Markdown (`.md`, `.markdown`), bỏ qua các thư mục ẩn/build phổ biến (`.git`, `node_modules`, `.venv` — có thể cấu hình).
  - Hỗ trợ ô lọc nhanh (fuzzy/substring filter) theo tên file và đường dẫn tương đối trong workspace.
  - Tạo file `.md` mới, đổi tên, hoặc xóa file (đưa vào thùng rác/xác nhận) ngay từ Sidebar.

#### US-A4: Hiển thị & Dán tài nguyên cục bộ (Local Relative Assets)
- **Là** người viết tài liệu có hình ảnh đi kèm trong repo, **tôi muốn** mọi đường dẫn ảnh tương đối (`./img/a.png`, `../shared/b.webp`, `assets/c.svg`) hiển thị chính xác trong mọi chế độ xem, và dán ảnh từ Clipboard trực tiếp thành file ảnh tương đối.
- **Tiêu chí nghiệm thu (AC)**:
  - Phân giải đường dẫn tương đối dựa trên thư mục cha của chính file `.md` đang hiển thị (không phụ thuộc thư mục làm việc hiện hành `CWD` của tiến trình).
  - Hỗ trợ đường dẫn chứa khoảng trắng (URL-encoded `my%20pic.png` hoặc angle-bracket `![](<./my pic.png>)`) và tên file tiếng Việt Unicode.
  - Dán ảnh nhị phân từ Clipboard (`Ctrl+V`): tự sinh file `.png` theo mẫu tên `paste-YYYYMMDD-HHmmss.png` trong thư mục asset tương đối và chèn link Markdown.

#### US-A5: Lưu nguyên tử & Đồng bộ thay đổi ngoài (Save & External Watcher)
- **Là** kỹ sư dùng song song trình soạn thảo này với Git và IDE khác, **tôi muốn** kiểm soát việc lưu file an toàn và được cảnh báo rõ ràng khi file bị thay đổi từ bên ngoài.
- **Tiêu chí nghiệm thu (AC)**:
  - Mặc định ở chế độ **Manual Save (`Ctrl+S` / `Cmd+S`)** với chỉ báo trạng thái chưa lưu (`*`) trên tiêu đề Tab/Window; hỗ trợ bật **Auto-save** (có debounce cấu hình được, mặc định `1000ms`).
  - Mọi thao tác ghi đĩa thực hiện **Atomic Write** (ghi file tạm cùng thư mục rồi atomic rename/replace) để không bao giờ tạo file rỗng hoặc hỏng nửa chừng khi sự cố xảy ra.
  - Khi tiến trình bên ngoài sửa file trên đĩa:
    - Nếu phiên đang **sạch (`dirty == false`)**: tự động nạp lại nội dung mới, giữ nguyên vị trí cuộn và Lens đang chọn trong khả năng cho phép, hiển thị toast thông báo nhẹ.
    - Nếu phiên đang **có thay đổi chưa lưu (`dirty == true`)**: không tự ghi đè; hiển thị thanh cảnh báo xung đột với 3 lựa chọn: **Nạp lại từ đĩa (Reload — bỏ thay đổi RAM)**, **Ghi đè lên đĩa (Overwrite)**, hoặc **Xem so sánh (View Diff)**.

#### US-A6: Đa cửa sổ đồng bộ thời gian thực (Multi-Window Dual-Lens Live Sync)
- **Là** người dùng màn hình rộng hoặc hai màn hình, **tôi muốn** mở cùng một file `.md` trên 2 cửa sổ song song với 2 góc nhìn khác nhau (ví dụ: Cửa sổ 1 mở `Document WYSIWYG`, Cửa sổ 2 mở `Kanban Board` hoặc `Slide Deck`) **để** vừa viết nội dung chi tiết vừa quan sát/sắp xếp cấu trúc tổng thể.
- **Tiêu chí nghiệm thu (AC)**:
  - Thao tác *"Mở trong cửa sổ mới (Split to New Window)"* gắn cửa sổ mới vào cùng phiên tài liệu (`DocumentSession`) trong RAM.
  - Mọi chỉnh sửa ở cửa sổ A phản ánh sang cửa sổ B gần như tức thời (`< 50ms`) ngay trong RAM trước cả khi người dùng bấm `Ctrl+S`.
  - Bấm `Ctrl+S` ở bất kỳ cửa sổ nào sẽ lưu phiên chung xuống đĩa và xóa cờ `*` (dirty) trên tất cả các tab/cửa sổ đang gắn với file đó.

---

### 3.2. Nhóm B — Kiến trúc hiển thị Hybrid (2 Tầng giao diện)

#### US-B1: Tầng A — Trình soạn thảo WYSIWYG nhúng Widget (Chế độ mặc định)
- **Là** người dùng mở bất kỳ file `.md` nào, **tôi muốn** đọc và sửa trực tiếp trên bề mặt văn bản trực quan kèm các widget tương tác ngay tại chỗ.
- **Tiêu chí nghiệm thu (AC)**:
  - Hỗ trợ đầy đủ CommonMark + GFM: Heading `H1..H6`, đoạn văn, in đậm/nghiêng/gạch ngang, inline code, danh sách có thứ tự / không thứ tự / lồng nhau, task list (`- [ ]`, `- [x]`) tick trực tiếp, trích dẫn (blockquote), bảng GFM, liên kết, thước ngang `---`, fenced code block có tô màu cú pháp (syntax highlighting) và nút copy nhanh.
  - **GitHub Alerts Widget**: Nhận diện `> [!NOTE]`, `> [!TIP]`, `> [!IMPORTANT]`, `> [!WARNING]`, `> [!CAUTION]` để hiển thị khung callout màu/icon chuẩn; cho phép đổi loại Alert qua menu chọn nhanh (chỉ sửa token `[!TYPE]` trong blockquote gốc).
  - **Mermaid & KaTeX Widget**: Render trực tiếp khối ```` ```mermaid ```` thành sơ đồ SVG và `$...$` (inline) / `$$...$$` (block) thành công thức toán; click vào widget mở khung sửa mã nguồn (CodeMirror 6) kèm live preview và thông báo lỗi cú pháp rõ ràng nếu biểu thức không hợp lệ (không làm crash trang).
  - **Inline Section Lens Toggle**: Phía trên mỗi bảng GFM hoặc cụm Heading chứa danh sách Task có thanh pill nhỏ cho phép chuyển riêng khối đó sang **Inline Data Grid / Cards** hoặc **Inline Kanban** ngay trong mạch bài viết mà không cần rời chế độ Document.

#### US-B2: Tầng B — Thanh chuyển đổi Chế độ toàn trang (Document View Switcher)
- **Là** người dùng muốn tập trung vào một tác vụ chuyên biệt, **tôi muốn** chuyển toàn bộ vùng làm việc sang một trong 5 chế độ:
  `[Document (WYSIWYG)]` | `[Kanban Board]` | `[Data Grid / Cards]` | `[Slide Deck]` | `[Raw Markdown]`
- **Tiêu chí nghiệm thu (AC)**:
  - Chuyển đổi qua lại giữa các chế độ không làm mất trạng thái `dirty` chưa lưu trong phiên.
  - Lưu lại chế độ View đang chọn của từng file vào Sidecar Store để lần mở sau khôi phục đúng góc nhìn ưa thích mà không chạm vào file `.md`.
  - Chế độ **Raw Markdown** dùng CodeMirror 6 hiển thị chính xác nội dung chuỗi Markdown hiện thời của phiên (bao gồm mọi thay đổi chưa lưu từ các Lens khác) và cho phép sửa tự do toàn văn.

---

### 3.3. Nhóm C — Đặc tả 5 Giao diện ứng dụng chuyên biệt (App UI Lenses)

#### Lens 1: Metadata Properties Form (YAML Frontmatter)
- **Cấu trúc Markdown nhận diện**: Khối YAML Frontmatter giới hạn bởi `---` ở dòng đầu tiên của file và dòng đóng `---` (hoặc `...`).
- **Quy tắc hiển thị & Suy luận kiểu**:
  - `string` $\rightarrow$ Text input (hoặc Date picker nếu khớp định dạng ISO `YYYY-MM-DD` / RFC3339).
  - `number` (int/float) $\rightarrow$ Number input.
  - `boolean` (`true`/`false`) $\rightarrow$ Toggle / Checkbox.
  - `sequence of scalars` (`tags: [a, b]` hoặc danh sách `- a`) $\rightarrow$ Multi-tag chips editor.
  - Nested map phức tạp $\rightarrow$ Hiển thị dạng khung YAML thu gọn có thể sửa an toàn bằng mini code editor (không ép phẳng làm mất cấu trúc).
- **Quy tắc biến đổi về Markdown**:
  - Sửa giá trị trường `K`: chỉ cập nhật node giá trị của `K` trong khối YAML, giữ nguyên thứ tự tất cả các khóa khác, giữ nguyên kiểu danh sách (inline `[a, b]` hay block `- a`) và giữ nguyên mọi dòng comment `# ...` bên trong YAML.
  - Thêm/xóa trường: chèn cặp `key: value` mới ở cuối khối Frontmatter hoặc xóa đúng dòng/khối của khóa đó. Nếu file chưa có Frontmatter và người dùng bấm *"Thêm Property"*, tạo mới khối `---\nkey: value\n---\n\n` ở đầu file.

#### Lens 2: Interactive Data Grid (Bảng GFM)
- **Cấu trúc Markdown nhận diện**: Mọi bảng GFM hợp lệ (header row + delimiter row `| --- | :---: | ---: |` + body rows). Nếu tài liệu có nhiều bảng, hiển thị thanh chọn bảng (Table Selector theo Heading gần nhất hoặc chỉ mục `Bảng #1, #2...`).
- **Quy tắc hiển thị & Tương tác**:
  - Sửa trực tiếp nội dung từng ô (hỗ trợ inline code, in đậm/nghiêng, link; tự động escape ký tự `|` thành `\|` khi lưu).
  - Thêm/xóa hàng, thêm/xóa cột, kéo-thả đổi thứ tự hàng hoặc cột, đổi căn lề cột (Trái / Giữa / Phải).
  - **Sort & Filter nhiều điều kiện**: Mặc định **chỉ áp dụng ở tầng View** và lưu cấu hình filter/sort vào Sidecar Store (không chạm vào file `.md`).
- **Quy tắc biến đổi về Markdown**:
  - Sửa ô / thêm xóa hàng cột $\rightarrow$ serialize lại riêng khối bảng GFM đó theo quy ước khoảng trắng đệm (padding) của bảng gốc.
  - Chỉ khi người dùng chủ động bấm nút **"Áp dụng thứ tự sắp xếp này vào file" (Commit Sort to File)**, ứng dụng mới sắp xếp lại thứ tự các dòng dữ liệu trong bảng Markdown thực tế.

#### Lens 3: Kanban / Task Board
- **Cấu trúc Markdown nhận diện**:
  - Các Heading cùng cấp $H_k$ (mặc định tự động chọn cấp Heading có chứa nhiều task list nhất, ví dụ `H2`, cho phép người dùng đổi cấp `H1..H4` và nhớ lựa chọn vào Sidecar Store) đóng vai trò **Cột (Column)**.
  - Mỗi mục danh sách công việc cấp 1 (`- [ ] Tiêu đề` hoặc `- [x] Tiêu đề`, hỗ trợ cả `*` và `+`) trực thuộc Heading cột đóng vai trò **Thẻ (Card)**.
  - Toàn bộ phần nội dung con thụt lề bên dưới task item đó (sub-tasks `- [ ]`, sub-bullets, đoạn mô tả thụt lề, code snippet con) thuộc về phần thân chi tiết của chính Card đó.
- **Quy tắc biến đổi về Markdown**:
  - **Kéo-thả Card sang cột khác hoặc đổi vị trí trong cùng cột**: Cắt nguyên vẹn toàn bộ dải dòng của task item gốc (bao gồm mọi dòng con thụt lề của nó) và chèn vào vị trí đích dưới Heading cột mới, tự động dùng đúng dấu list marker (`-` hoặc `*`) của danh sách đích.
  - **Tick hoàn thành trên Card**: Đổi chính xác `[ ]` $\leftrightarrow$ `[x]` tại dòng tiêu đề Card (hoặc sub-task tương ứng khi mở chi tiết Card).
  - **Thêm/đổi tên Cột**: Thêm khối Heading cùng cấp $H_k$ mới hoặc sửa text của Heading cột tương ứng.

#### Lens 4: Card / List Dashboard
- **Cấu trúc Markdown nhận diện (2 chế độ nguồn dữ liệu)**:
  1. **Table-backed Cards**: Chiếu từ một bảng GFM — cột đầu tiên làm tiêu đề Card, các cột còn lại làm cặp thuộc tính `Tên cột: Giá trị`.
  2. **Heading-backed Cards**: Chiếu từ chuỗi các tiểu mục lặp lại cùng cấp (ví dụ các khối `### Tên mục` nằm dưới cùng một `## Danh mục`), trong đó danh sách bullet dạng `- Key: Value` (hoặc `- **Key**: Value`) được trích xuất thành thuộc tính có cấu trúc trên mặt thẻ, và phần văn bản còn lại của tiểu mục là nội dung mô tả chi tiết (Card Body).
- **Quy tắc hiển thị & Biến đổi về Markdown**:
  - Cung cấp thanh tìm kiếm tức thời (instant search) và lọc theo giá trị thuộc tính ở tầng View (lưu cấu hình vào Sidecar).
  - Bấm vào Card mở Drawer chỉnh sửa chi tiết: sửa tiêu đề, sửa giá trị từng trường `Key: Value`, hoặc sửa nội dung mô tả $\rightarrow$ cập nhật chính xác dòng bảng GFM tương ứng (ở chế độ 1) hoặc tiểu mục `###` tương ứng (ở chế độ 2).

#### Lens 5: Slide / Deck View
- **Cấu trúc Markdown nhận diện**:
  - Toàn bộ phần thân tài liệu (sau khối YAML Frontmatter nếu có) được chia tách thành các trang Slide bởi các thẻ **Thematic Break (`---`)** đứng độc lập ở cấp root của AST.
- **Quy tắc hiển thị & Biến đổi về Markdown**:
  - Mỗi phân đoạn render trên khung tỷ lệ chuẩn **16:9** (tự động co giãn chữ hợp lý, hỗ trợ đầy đủ Heading, danh sách, bảng, ảnh local, code block, Mermaid, KaTeX, GitHub Alerts) kèm chế độ toàn màn hình (Fullscreen Presentation).
  - Dải ảnh thu nhỏ (Thumbnail strip) bên trái cho phép duyệt nhanh, thêm Slide mới (chèn `\n\n---\n\n# Slide mới`), xóa Slide (xóa phân đoạn và dấu `---` liền kề hợp lệ), hoặc kéo-thả đảo thứ tự trang Slide (hoán đổi vị trí các phân đoạn quanh các dấu phân cách `---`).
  - Cho phép click vào tiêu đề/nội dung ngay trên khung Slide để biên tập trực tiếp từng block bên trong phân đoạn đó.

---

## 4. Ma trận Trường hợp biên & Xử lý xung đột (Edge Cases & Error Handling)

| Mã | Tình huống biên | Hành vi bắt buộc của hệ thống |
| :- | :--- | :--- |
| **EC-01** | **Nội dung phi-task dưới Heading cột Kanban** (đoạn văn mở đầu, blockquote, bảng hoặc văn bản kết nằm dưới `## Doing` cùng với danh sách `- [ ]`) | Tuyệt đối không làm mất hay ghi đè. Phần nội dung đứng trước danh sách task hiển thị thành **Ghi chú đầu cột (Column Header Note)**; phần đứng sau danh sách task giữ nguyên vị trí sau danh sách khi chèn/kéo-thả thẻ task. |
| **EC-02** | **Nhập nhằng dấu `---`** (YAML Frontmatter vs Ngắt Slide vs Setext Heading H2 `Tiêu đề\n---` vs `---` nằm trong fenced code block) | Chỉ khối `--- ... ---` bắt đầu ngay tại dòng 1 (hoặc sau BOM UTF-8) mới là YAML Frontmatter. Dấu `---` có dòng chữ liền ngay phía trên không có dòng trống là Setext Heading H2 theo chuẩn CommonMark, **không** ngắt Slide. Dấu `---` trong fenced code block bị bỏ qua hoàn toàn. |
| **EC-03** | **Độ lệch bảng mã Unicode (Tiếng Việt NFC/NFD, Emoji tổ hợp ZWJ `👨‍👩‍👧‍👦`) & Hỗn hợp `CRLF`/`LF`** | Không truyền byte/char offset qua ranh giới Go $\leftrightarrow$ JS. Mọi định vị byte thực hiện độc quyền trên mảng `[]byte` UTF-8 tại Go. File dùng `CRLF` hoặc `LF` được bảo toàn đúng kiểu xuống dòng của file đó; không bao giờ cắt giữa chừng multi-byte UTF-8 sequence. |
| **EC-04** | **Bảng GFM không đồng đều hoặc chứa ký tự đặc biệt** (hàng thiếu ô, hàng thừa ô, ô chứa `\|`, `` `a | b` ``, hoặc `<br>`) | Khi đọc: chuẩn hóa số ô hiển thị theo số cột của dòng Header (đệm ô trống ảo khi thiếu, gộp hoặc hiển thị cảnh báo cho ô thừa). Khi sửa ô có gõ `|` ngoài code span: tự động escape thành `\|`. Bảo toàn `<br>` cho nội dung nhiều dòng trong một ô bảng. |
| **EC-05** | **HTML thô nhúng hoặc cú pháp mở rộng lạ** (`<details><summary>`, `<kbd>`, `<div align="center">`, footnote, directive lạ) | Bọc thành **Raw Passthrough Block** trong WYSIWYG: hiển thị khung preview đã khử độc (DOMPurify/sanitized) kèm nút chuyển sang sửa mã thô; nếu người dùng không chạm tới block này, lát cắt byte gốc được giữ nguyên 100%. |
| **EC-06** | **Tài liệu không khớp cấu trúc của Lens được chọn** (ví dụ mở file chỉ toàn văn xuôi nhưng bấm sang `Kanban Board` hoặc `Data Grid`) | Hiển thị màn hình **Empty Lens State** giải thích cấu trúc Markdown chuẩn cần có (ví dụ: *"Cần ít nhất một bảng GFM"*), cung cấp 2 nút: **Quay lại Document View** hoặc **Chèn mẫu chuẩn vào cuối file** (không tự động sửa file nếu người dùng không bấm xác nhận). |
| **EC-07** | **Xung đột sửa ngoài, xóa file, hoặc khóa file trên Windows** | Nếu file bị sửa ngoài khi đang `dirty`: bật thanh giải quyết xung đột (Reload / Overwrite / Diff). Nếu file bị xóa/di chuyển ngoài app khi đang mở: chuyển phiên sang trạng thái *Orphaned/Dirty* để người dùng bấm `Ctrl+S` khôi phục lại file hoặc `Save As`. Nếu Windows khóa file tạm thời (antivirus/indexer): cơ chế retry ngắn có backoff trước khi báo lỗi rõ ràng, giữ nguyên dữ liệu trong RAM. |
| **EC-08** | **Trạng thái Sidecar bị cũ (Stale Sidecar Drift)** khi file `.md` đã bị sửa bằng công cụ khác (đổi tên cột bảng, xóa Heading) | Khi nạp file, so khớp `content_sha256` và kiểm tra tính hợp lệ của các cột filter/sort lưu trong Sidecar. Quy tắc nào trỏ tới cột không còn tồn tại sẽ tự động bị loại bỏ êm thấm (graceful degradation), không báo lỗi chặn việc mở file. |
| **EC-09** | **Ảnh local bị thiếu (404) hoặc chứa đường dẫn vượt quyền (`../../../../etc/passwd`)** | Ảnh thiếu hiển thị khung placeholder báo rõ đường dẫn tương đối bị lỗi (không làm vỡ layout, không xóa link gốc). Asset Middleware chặn nghiêm ngặt các truy cập thoát khỏi phạm vi thư mục gốc được cấp phép của tài liệu/workspace đang mở. |
| **EC-10** | **File dung lượng rất lớn** (ví dụ log Markdown `> 10 MB` hoặc bảng `> 5.000` dòng) | Trên ngưỡng cảnh báo cấu hình được (mặc định `5 MB` cho WYSIWYG đầy đủ), tự động dùng ảo hóa danh sách (virtualized rows/cards) cho Data Grid/Kanban và đề xuất mở ở chế độ Raw Markdown nếu vượt ngưỡng giới hạn an toàn bộ nhớ WebView. |

---

## 5. Ngoài phạm vi (Out-of-Scope cho v1.0)

1. **Cộng tác thời gian thực nhiều người dùng qua mạng (Cloud Multiplayer CRDT/OT)**: Ứng dụng là công cụ Local-first Desktop làm việc trực tiếp trên hệ thống file cục bộ và phối hợp nhóm qua Git.
2. **Truy vấn liên file / Cơ sở dữ liệu toàn Vault (Cross-file SQL / Dataview Query Engine)**: Mỗi UI Lens trong v1.0 ánh xạ trên phạm vi cấu trúc của từng file `.md` đang mở; chế độ Folder Workspace phục vụ điều hướng và quản lý cây file.
3. **Hệ sinh thái Plugin thực thi mã bên thứ ba**: Không tải hoặc chạy mã JS/Go động từ plugin bên ngoài để đảm bảo an toàn, tốc độ khởi động và tính ổn định của bất biến bảo toàn định dạng.
4. **Xuất bản chế bản nâng cao (PDF dàn trang in ấn phức tạp, DOCX, PPTX)**: Không nằm trong v1.0.
5. **Tích hợp AI sinh/viết lại văn bản tự động**: Tập trung tuyệt đối vào biên tập cấu trúc tất định (deterministic editing).
6. **Ứng dụng Mobile (iOS/Android) hoặc Web App chạy trên trình duyệt từ xa**.

---

## 6. Yêu cầu phi chức năng & Chỉ số chất lượng (NFRs & Quality Metrics)

- **Tính toàn vẹn dữ liệu & Định dạng**:
  - `No-op Save Integrity`: 100% file `.md` bất kỳ khi mở lên và lưu lại không chỉnh sửa phải có `SHA-256` trùng khớp tuyệt đối với file gốc.
  - `Locality of Diff`: Sửa 1 ô trong bảng 500 dòng hoặc kéo 1 thẻ trong Kanban 100 thẻ chỉ tạo `git diff` trên đúng khối bị tác động; 0 dòng thay đổi ngoài phạm vi khối đó.
- **Hiệu năng**:
  - Thời gian quét AST & nạp phiên tại Go cho file `.md` kích thước `1 MB` (`~15.000` dòng): `< 80 ms`.
  - Độ trễ đồng bộ sự kiện chỉnh sửa giữa 2 cửa sổ đang mở cùng file (Multi-Window Live Sync): `< 30 ms` (p95).
  - Thời gian chuyển đổi giữa các UI Lenses trên tài liệu tiêu chuẩn (`< 200 KB`): `< 50 ms`.
- **Bảo mật**:
  - Khử độc toàn bộ HTML passthrough và SVG output của Mermaid để chống Stored XSS khi mở file `.md` không tin cậy từ Internet.
  - Asset HTTP Middleware kiểm tra canonical path (`filepath.EvalSymlinks` + root containment), từ chối mọi request đọc file hệ thống ngoài thư mục tài liệu/workspace đã mở.
- **Cấu hình vận hành**:
  - Không hard-code đường dẫn tương đối phụ thuộc `CWD` hay tham số vận hành trong entrypoint; hỗ trợ đầy đủ thứ tự ưu tiên `CLI flag > OS Env > .env > OS/Workspace Default` kèm `.env.example`.

---

## 7. Lộ trình triển khai & Điều kiện nghiệm thu giai đoạn (Phased Roadmap)

### Giai đoạn 1 — Nền tảng Wails v3 & Go Lossless Session Engine (MVP Core)
- **Hạng mục**:
  - Khởi tạo cấu trúc chuẩn Go + Wails v3 (`cmd/`, `internal/config`, `internal/session`, `internal/mdscan`, `internal/mdpatch`, `internal/fsatomic`, `internal/sidecar`, `Taskfile.yml` pin phiên bản `wails3`, `.env.example`).
  - Single-Instance Lock, CLI/OS File Open, Native File Drop (`WindowFilesDropped`), Folder Workspace Sidebar, `fsnotify` File Watcher + xử lý xung đột, Atomic Save (`Ctrl+S` + Auto-save), SQLite Sidecar Store.
  - Engine `goldmark` AST Scanner + `mdpatch` Block Serializer + chế độ `Raw Markdown` (CodeMirror 6).
- **Điều kiện nghiệm thu (Exit Gate)**:
  - Pass toàn bộ bộ test round-trip & surgical byte-patching (tiếng Việt UTF-8 NFC/NFD, Emoji ZWJ, `CRLF`/`LF`, mixed list markers).
  - Chạy kiểm thử sống (Live Smoke Invocation) binary thực tế từ thư mục gốc với tham số mặc định và `.env.example`: kiểm chứng mở file thứ 2 gộp vào cùng instance, sửa từ bên ngoài kích hoạt watcher, và lưu không làm bẩn `git diff`.

### Giai đoạn 2 — Trình soạn thảo WYSIWYG, Embedded Widgets, Multi-Window & Lenses 1–2
- **Hạng mục**:
  - Trình soạn thảo WYSIWYG giao tiếp theo `BlockID`, Local Asset Middleware + kéo-thả/dán ảnh tương đối.
  - Embedded Widgets: GitHub Alerts, Mermaid live editor, KaTeX live editor, Raw HTML Passthrough an toàn.
  - Multi-Window Dual-Lens Live Sync qua Wails v3 Event Bus.
  - **Lens 1** (Metadata Properties Form) và **Lens 2** (Interactive Data Grid — inline & full-page).
- **Điều kiện nghiệm thu (Exit Gate)**:
  - Mở cùng 1 file trên 2 cửa sổ (WYSIWYG + Data Grid), sửa ô bảng ở cửa sổ 2 cập nhật tức thời sang cửa sổ 1 và chỉ patch đúng khối bảng trong file `.md` khi lưu.

### Giai đoạn 3 — App UI Lenses nâng cao (Lenses 3–5) & Hoàn thiện UX
- **Hạng mục**:
  - **Lens 3**: Kanban / Task Board (toàn trang & inline section, bảo toàn Column Header/Footer Note).
  - **Lens 4**: Card / List Dashboard (chiếu từ bảng GFM và danh sách tiểu mục `###` + `- Key: Value`).
  - **Lens 5**: Slide / Deck View 16:9 (trình chiếu, sửa trực tiếp trên slide, kéo-thả sắp xếp phân đoạn `---`).
- **Điều kiện nghiệm thu (Exit Gate)**:
  - Kiểm thử tích hợp đầu-cuối (E2E) mở cùng một tài liệu phức tạp chứa đủ YAML Frontmatter + Bảng + Kanban + Tiểu mục + Ngắt trang `---`, thao tác qua cả 5 Lenses mà không làm hỏng cấu trúc hay rò rỉ bất kỳ metadata UI nào vào file `.md`.
