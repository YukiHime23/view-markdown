---
title: Complex Mix Fixture
version: 2
published: true
date: 2026-05-01
tags: [go, markdown, gfm]
meta:
  owner: team-core
---

# Architecture Overview

Intro paragraph with **bold**, `inline code`, and [link](https://example.com).

> [!NOTE]
> Important context for reviewers.
> Second line of alert.

> Standard blockquote without alert tag.

## Data Table

| Name | Role | Status |
| :--- | :---: | ---: |
| Alice | **Lead** | Active |
| Bob | `Dev \| Ops` | Ready |

## Tasks

- [ ] Build `mdscan`
  - [x] Style detector
  - [ ] Boundary adjuster
- [x] Write benchmarks

```mermaid
flowchart LR
    A[Raw] --> B[AST]
```

$$
E = mc^2
$$

<details>
<summary>More details</summary>
Raw HTML block content.
</details>

---

## Slide 2

Final paragraph without trailing newline? No, this has one.
