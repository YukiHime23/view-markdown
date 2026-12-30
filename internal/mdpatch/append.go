package mdpatch

import (
	"bytes"
	"strings"

	"github.com/antigravity/mdui/internal/mdscan"
)

func applyAppendMarkdownSnippet(raw []byte, doc *mdscan.ParsedDocument, op AppendMarkdownSnippetOp) (PatchResult, error) {
	if strings.TrimSpace(op.SnippetMarkdown) == "" {
		return noopResult(raw), nil
	}

	le := lineEndingForDoc(doc)
	snippetHasTrailingNL := strings.HasSuffix(op.SnippetMarkdown, "\n") || strings.HasSuffix(op.SnippetMarkdown, "\r")
	norm := strings.Trim(normalizeToLineEnding(op.SnippetMarkdown, le), "\r\n")

	var buf bytes.Buffer
	isEmptyOrBOMOnly := len(raw) == 0 ||
		(len(raw) == 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF)

	if isEmptyOrBOMOnly {
		buf.WriteString(norm)
		if snippetHasTrailingNL || (doc != nil && doc.Style.TrailingNewline) {
			buf.WriteString(le)
		}
	} else {
		if raw[len(raw)-1] != '\n' {
			buf.WriteString(le)
		}
		if !endsWithBlankLine(raw) {
			buf.WriteString(le)
		}
		buf.WriteString(norm)
		if (doc != nil && doc.Style.TrailingNewline) || (doc == nil && raw[len(raw)-1] == '\n') {
			buf.WriteString(le)
		}
	}

	return splice(raw, []byteEdit{{
		Start:       len(raw),
		End:         len(raw),
		Replacement: buf.Bytes(),
	}})
}
