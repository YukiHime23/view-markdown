package sidecar

// ReconcileWithDocument checks whether the persisted UI state has drifted from the
// current document content hash (EC-08). When state.LastContentHash != currentHash,
// it preserves ActiveLens, KanbanHeadingLv, SectionLenses, and ScratchNotes,
// prunes GridViews entries whose "table#<idx>" key or referenced columns
// (Sort, Filters, HiddenColumns) no longer exist in schema.Tables,
// updates LastContentHash to currentHash, and returns drifted = true.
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

	return cleaned, drifted
}
