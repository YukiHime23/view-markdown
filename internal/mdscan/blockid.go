package mdscan

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"io"
	"strconv"
	"strings"
)

type fpKey struct {
	kind string
	fp   [6]byte
}

func assignBlockIDs(doc *ParsedDocument, prev *ParsedDocument) {
	est := len(doc.Blocks) + 16
	used := make(map[BlockID]bool, est)
	baseCounts := make(map[fpKey]int, est)
	hasher := sha256.New()
	var sumBuf [sha256.Size]byte
	var idBuf [96]byte

	allocFromHash := func(kind string) BlockID {
		sum := hasher.Sum(sumBuf[:0])
		var fp [6]byte
		copy(fp[:], sum[:6])
		key := fpKey{kind: kind, fp: fp}
		occ := baseCounts[key]

		// Build "<kind>:<12-hex>#<occ>" on stack
		n := copy(idBuf[:], kind)
		idBuf[n] = ':'
		n++
		hex.Encode(idBuf[n:n+12], fp[:])
		n += 12
		idBuf[n] = '#'
		n++

		for {
			end := len(strconv.AppendInt(idBuf[n:n], int64(occ), 10))
			candidate := BlockID(idBuf[:n+end])
			occ++
			if !used[candidate] {
				baseCounts[key] = occ
				used[candidate] = true
				return candidate
			}
		}
	}

	// Frontmatter ID
	if doc.Frontmatter != nil {
		var id BlockID
		if prev != nil && prev.Frontmatter != nil && prev.Frontmatter.ID != "" {
			id = prev.Frontmatter.ID
			used[id] = true
		} else {
			hasher.Reset()
			_, _ = io.WriteString(hasher, "frontmatter:")
			_, _ = io.WriteString(hasher, doc.Frontmatter.RawYAML)
			id = allocFromHash("frontmatter")
		}
		doc.Frontmatter.ID = id
	}

	n := len(doc.Blocks)
	if n == 0 {
		return
	}

	assigned := make([]bool, n)

	if prev != nil && len(prev.Blocks) > 0 {
		pn := len(prev.Blocks)
		// 1. Unchanged prefix
		p := 0
		for p < pn && p < n && blocksContentEqual(prev.Blocks[p], doc.Blocks[p]) {
			id := prev.Blocks[p].ID
			if id != "" && !used[id] {
				doc.Blocks[p].ID = id
				used[id] = true
				assigned[p] = true
				if doc.Blocks[p].List != nil && prev.Blocks[p].List != nil {
					reuseTaskIDsExact(doc.Blocks[p].List.TaskItems, prev.Blocks[p].List.TaskItems, used)
				}
			}
			p++
		}

		// 2. Unchanged suffix
		sPrev := pn
		sNew := n
		for sPrev > p && sNew > p && blocksContentEqual(prev.Blocks[sPrev-1], doc.Blocks[sNew-1]) {
			id := prev.Blocks[sPrev-1].ID
			if id != "" && !used[id] {
				doc.Blocks[sNew-1].ID = id
				used[id] = true
				assigned[sNew-1] = true
				if doc.Blocks[sNew-1].List != nil && prev.Blocks[sPrev-1].List != nil {
					reuseTaskIDsExact(doc.Blocks[sNew-1].List.TaskItems, prev.Blocks[sPrev-1].List.TaskItems, used)
				}
			}
			sPrev--
			sNew--
		}

		// 3. Single middle block edited in place with same Kind
		if sNew-p == 1 && sPrev-p == 1 && !assigned[p] && prev.Blocks[p].Kind == doc.Blocks[p].Kind {
			id := prev.Blocks[p].ID
			if id != "" && !used[id] {
				doc.Blocks[p].ID = id
				used[id] = true
				assigned[p] = true
			}
			if doc.Blocks[p].List != nil && prev.Blocks[p].List != nil {
				alignTaskItemsWithPrev(doc.Blocks[p].List.TaskItems, prev.Blocks[p].List.TaskItems, used)
			}
		}
	}

	// Assign fingerprints for all remaining unassigned blocks and task items
	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		if !assigned[i] || b.ID == "" {
			hashBlockFingerprint(hasher, b)
			b.ID = allocFromHash(string(b.Kind))
		}
		if b.List != nil && len(b.List.TaskItems) > 0 {
			assignMissingTaskIDs(b.List.TaskItems, hasher, allocFromHash)
		}
	}
}

func blocksContentEqual(a, b Block) bool {
	if a.Kind != b.Kind {
		return false
	}
	return normalizeEOL(a.RawMarkdown) == normalizeEOL(b.RawMarkdown)
}

func reuseTaskIDsExact(dst, src []TaskItem, used map[BlockID]bool) {
	for i := 0; i < len(dst) && i < len(src); i++ {
		if src[i].ID != "" && !used[src[i].ID] {
			dst[i].ID = src[i].ID
			used[src[i].ID] = true
		}
		if len(dst[i].Children) > 0 && len(src[i].Children) > 0 {
			reuseTaskIDsExact(dst[i].Children, src[i].Children, used)
		}
	}
}

func alignTaskItemsWithPrev(dst, src []TaskItem, used map[BlockID]bool) {
	n := len(dst)
	pn := len(src)
	p := 0
	for p < pn && p < n && taskItemSameText(src[p], dst[p]) {
		if src[p].ID != "" && !used[src[p].ID] {
			dst[p].ID = src[p].ID
			used[src[p].ID] = true
		}
		if len(dst[p].Children) > 0 && len(src[p].Children) > 0 {
			alignTaskItemsWithPrev(dst[p].Children, src[p].Children, used)
		}
		p++
	}
	sPrev := pn
	sNew := n
	for sPrev > p && sNew > p && taskItemSameText(src[sPrev-1], dst[sNew-1]) {
		if src[sPrev-1].ID != "" && !used[src[sPrev-1].ID] {
			dst[sNew-1].ID = src[sPrev-1].ID
			used[src[sPrev-1].ID] = true
		}
		if len(dst[sNew-1].Children) > 0 && len(src[sPrev-1].Children) > 0 {
			alignTaskItemsWithPrev(dst[sNew-1].Children, src[sPrev-1].Children, used)
		}
		sPrev--
		sNew--
	}
	if sNew-p == 1 && sPrev-p == 1 && dst[p].ID == "" {
		if src[p].ID != "" && !used[src[p].ID] {
			dst[p].ID = src[p].ID
			used[src[p].ID] = true
		}
		if len(dst[p].Children) > 0 && len(src[p].Children) > 0 {
			alignTaskItemsWithPrev(dst[p].Children, src[p].Children, used)
		}
	}
}

func taskItemSameText(a, b TaskItem) bool {
	if a.Text != b.Text || len(a.Children) != len(b.Children) {
		return false
	}
	for i := range a.Children {
		if !taskItemSameText(a.Children[i], b.Children[i]) {
			return false
		}
	}
	return true
}

func assignMissingTaskIDs(items []TaskItem, h hash.Hash, alloc func(kind string) BlockID) {
	for i := range items {
		t := &items[i]
		if t.ID == "" {
			hashTaskFingerprint(h, t)
			t.ID = alloc(string(BlockKindTaskItem))
		}
		if len(t.Children) > 0 {
			assignMissingTaskIDs(t.Children, h, alloc)
		}
	}
}

var (
	colonByte = []byte{':'}
	pipeByte  = []byte{'|'}
	usByte    = []byte{0x1f}
	rsByte    = []byte{0x1e}
	nlByte    = []byte{'\n'}
)

func hashTaskFingerprint(h hash.Hash, t *TaskItem) {
	h.Reset()
	_, _ = io.WriteString(h, "task_item:task_item:")
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(t.Depth))
	_, _ = h.Write(buf[:])
	_, _ = h.Write(colonByte)
	_, _ = io.WriteString(h, t.Text)
	for i := range t.Children {
		_, _ = h.Write(pipeByte)
		_, _ = io.WriteString(h, t.Children[i].Text)
	}
}

func hashBlockFingerprint(h hash.Hash, b *Block) {
	h.Reset()
	_, _ = io.WriteString(h, string(b.Kind))
	_, _ = h.Write(colonByte)
	switch b.Kind {
	case BlockKindHeading:
		if b.Heading != nil {
			var meta [4]byte
			meta[0] = 'L'
			meta[1] = byte('0' + b.Heading.Level)
			if b.Heading.Setext {
				meta[2] = '1'
			} else {
				meta[2] = '0'
			}
			meta[3] = ':'
			_, _ = h.Write(meta[:])
			_, _ = io.WriteString(h, b.Heading.Text)
			return
		}
	case BlockKindTable:
		if b.Table != nil {
			for i, col := range b.Table.Headers {
				if i > 0 {
					_, _ = h.Write(usByte)
				}
				_, _ = io.WriteString(h, col)
			}
			_, _ = h.Write(rsByte)
			for _, row := range b.Table.Rows {
				for i, cell := range row {
					if i > 0 {
						_, _ = h.Write(usByte)
					}
					_, _ = io.WriteString(h, cell)
				}
				_, _ = h.Write(nlByte)
			}
			return
		}
	case BlockKindCodeBlock:
		if b.Code != nil {
			_, _ = io.WriteString(h, b.Code.Language)
			var meta [3]byte
			meta[0] = ':'
			meta[1] = b.Code.FenceChar
			meta[2] = ':'
			_, _ = h.Write(meta[:])
			_, _ = io.WriteString(h, b.Code.Content)
			return
		}
	case BlockKindMathBlock:
		if b.Math != nil {
			_, _ = io.WriteString(h, b.Math.RawDelimiter)
			_, _ = h.Write(colonByte)
			_, _ = io.WriteString(h, b.Math.Content)
			return
		}
	case BlockKindAlert:
		if b.Alert != nil {
			_, _ = io.WriteString(h, b.Alert.AlertType)
			_, _ = h.Write(colonByte)
			_, _ = io.WriteString(h, b.Alert.Body)
			return
		}
	}
	trimmed := strings.TrimRight(normalizeEOL(b.RawMarkdown), "\n")
	_, _ = io.WriteString(h, trimmed)
}

func normalizeEOL(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(s, "\r\n", "\n")
}
