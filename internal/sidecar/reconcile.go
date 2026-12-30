package sidecar

import (
	"slices"
	"strings"
)

// ReconcileWithDocument checks whether the persisted UI state has drifted from the
// current document content hash (EC-08). When state.LastContentHash != currentHash,
// it preserves ActiveLens, KanbanHeadingLv, SectionLenses, and ScratchNotes,
// prunes GridViews and CardViews entries whose sources or referenced columns/attributes
// no longer exist in schema, updates LastContentHash to currentHash, and returns drifted = true.
func ReconcileWithDocument(state *DocumentUIState, schema DocumentSchema, currentHash string) (cleaned *DocumentUIState, drifted bool) {
	if state == nil {
		return nil, false
	}

	cleaned = cloneDocumentUIState(state)
	if state.LastContentHash == currentHash {
		return cleaned, false
	}

	drifted = true
	cleaned.LastContentHash = currentHash

	reconciledGridViews := make(map[string]GridViewConfig, len(state.GridViews))
	for tableAnchor, cfg := range state.GridViews {
		cols, exists := schema.Tables[tableAnchor]
		if !exists {
			continue
		}

		colSet := make(map[string]struct{}, len(cols))
		for _, col := range cols {
			colSet[col] = struct{}{}
		}

		var pruned GridViewConfig
		for _, rule := range cfg.Sort {
			if _, ok := colSet[rule.Column]; ok {
				pruned.Sort = append(pruned.Sort, rule)
			}
		}
		for _, rule := range cfg.Filters {
			if _, ok := colSet[rule.Column]; ok {
				pruned.Filters = append(pruned.Filters, rule)
			}
		}
		for _, col := range cfg.HiddenColumns {
			if _, ok := colSet[col]; ok {
				pruned.HiddenColumns = append(pruned.HiddenColumns, col)
			}
		}
		reconciledGridViews[tableAnchor] = pruned
	}
	cleaned.GridViews = reconciledGridViews

	reconciledCardViews := make(map[string]CardViewConfig, len(state.CardViews))
	for sourceKey, cfg := range state.CardViews {
		validAttrs, exists := validCardAttributesForSource(schema, sourceKey)
		if !exists {
			continue
		}

		var prunedFilters map[string][]string
		for attrKey, vals := range cfg.AttributeFilters {
			if len(vals) == 0 {
				continue
			}
			if _, ok := validAttrs[attrKey]; ok {
				if prunedFilters == nil {
					prunedFilters = make(map[string][]string)
				}
				prunedFilters[attrKey] = slices.Clone(vals)
			}
		}

		if strings.TrimSpace(cfg.SearchQuery) == "" && len(prunedFilters) == 0 {
			continue
		}

		reconciledCardViews[sourceKey] = CardViewConfig{
			SearchQuery:      cfg.SearchQuery,
			AttributeFilters: prunedFilters,
		}
	}
	cleaned.CardViews = reconciledCardViews

	return cleaned, drifted
}

func validCardAttributesForSource(schema DocumentSchema, sourceKey string) (map[string]struct{}, bool) {
	if strings.HasPrefix(sourceKey, "table#") {
		cols, exists := schema.Tables[sourceKey]
		if !exists {
			return nil, false
		}
		set := make(map[string]struct{})
		if len(cols) > 1 {
			for _, col := range cols[1:] {
				set[col] = struct{}{}
			}
		}
		return set, true
	}

	if strings.HasPrefix(sourceKey, "sections#") {
		attrs, exists := schema.SectionAttrs[sourceKey]
		if !exists {
			return nil, false
		}
		set := make(map[string]struct{}, len(attrs))
		for _, a := range attrs {
			set[a] = struct{}{}
		}
		return set, true
	}

	return nil, false
}
