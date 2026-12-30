package mdpatch

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/antigravity/mdui/internal/mdscan"
)

func applyPatchAlertType(raw []byte, doc *mdscan.ParsedDocument, op PatchAlertTypeOp) (PatchResult, error) {
	targetType := strings.ToUpper(strings.TrimSpace(op.AlertType))
	switch targetType {
	case "NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION":
	default:
		return PatchResult{}, fmt.Errorf("%w: unsupported alert type %q", ErrUnsupportedOp, op.AlertType)
	}

	if doc == nil || op.BlockID == "" {
		return PatchResult{}, ErrBlockNotFound
	}

	var blk *mdscan.Block
	for i := range doc.Blocks {
		if doc.Blocks[i].ID == op.BlockID {
			blk = &doc.Blocks[i]
			break
		}
	}
	if blk == nil {
		return PatchResult{}, fmt.Errorf("%w: %s", ErrBlockNotFound, op.BlockID)
	}
	if blk.Kind != mdscan.BlockKindAlert || blk.Alert == nil {
		return PatchResult{}, fmt.Errorf("%w: expected alert, got %s", ErrInvalidBlockKind, blk.Kind)
	}

	r, ok := doc.RangeIndex[op.BlockID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: missing range for %s", ErrBlockNotFound, op.BlockID)
	}
	if r.Start < 0 || r.End < r.Start || r.End > len(raw) {
		return PatchResult{}, fmt.Errorf("%w: invalid alert range", ErrOverlappingEdits)
	}

	lineEnd := r.Start
	for lineEnd < r.End && raw[lineEnd] != '\n' && raw[lineEnd] != '\r' {
		lineEnd++
	}

	pos := r.Start
	for i := 0; i < 3 && pos < lineEnd && raw[pos] == ' '; i++ {
		pos++
	}
	if pos >= lineEnd || raw[pos] != '>' {
		return PatchResult{}, fmt.Errorf("%w: alert opening line missing '>'", ErrInvalidBlockKind)
	}
	pos++
	if pos < lineEnd && raw[pos] == ' ' {
		pos++
	}
	for pos < lineEnd && (raw[pos] == ' ' || raw[pos] == '\t') {
		pos++
	}

	tokEnd := lineEnd
	for tokEnd > pos && (raw[tokEnd-1] == ' ' || raw[tokEnd-1] == '\t') {
		tokEnd--
	}

	token := raw[pos:tokEnd]
	if len(token) < 4 || !bytes.HasPrefix(token, []byte("[!")) || token[len(token)-1] != ']' {
		return PatchResult{}, fmt.Errorf("%w: alert opening token not found", ErrInvalidBlockKind)
	}

	replacement := []byte("[!" + targetType + "]")
	if bytes.Equal(token, replacement) {
		return noopResult(raw), nil
	}

	return splice(raw, []byteEdit{{
		Start:       pos,
		End:         tokEnd,
		Replacement: replacement,
	}})
}
