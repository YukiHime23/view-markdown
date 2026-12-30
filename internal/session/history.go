package session

const (
	defaultMaxUndoSteps = 50
	defaultMaxUndoBytes = int64(20 * 1024 * 1024) // 20 MiB
	largeMaxUndoSteps   = 10
	largeMaxUndoBytes   = int64(32 * 1024 * 1024) // 32 MiB
)

type historyLimits struct {
	maxSteps int
	maxBytes int64
}

func limitsForFile(isLargeFile bool) historyLimits {
	if isLargeFile {
		return historyLimits{
			maxSteps: largeMaxUndoSteps,
			maxBytes: largeMaxUndoBytes,
		}
	}
	return historyLimits{
		maxSteps: defaultMaxUndoSteps,
		maxBytes: defaultMaxUndoBytes,
	}
}

type historyStack struct {
	undo      [][]byte
	redo      [][]byte
	undoBytes int64
	redoBytes int64
}

func (h *historyStack) clear() {
	h.undo = nil
	h.redo = nil
	h.undoBytes = 0
	h.redoBytes = 0
}

func (h *historyStack) pushUndo(snapshot []byte, limits historyLimits) {
	h.redo = nil
	h.redoBytes = 0
	h.appendUndo(snapshot, limits)
}

func (h *historyStack) appendUndo(snapshot []byte, limits historyLimits) {
	if limits.maxSteps <= 0 || limits.maxBytes <= 0 {
		h.undo = nil
		h.undoBytes = 0
		return
	}
	if int64(len(snapshot)) > limits.maxBytes {
		// Single snapshot exceeds the cumulative memory budget; do not retain stale
		// snapshots that would outlive the boundary or violate the memory cap.
		h.undo = nil
		h.undoBytes = 0
		return
	}

	cp := make([]byte, len(snapshot))
	copy(cp, snapshot)

	h.undo = append(h.undo, cp)
	h.undoBytes += int64(len(cp))

	for len(h.undo) > 1 && (len(h.undo) > limits.maxSteps || h.undoBytes > limits.maxBytes) {
		evicted := h.undo[0]
		h.undo[0] = nil
		h.undo = h.undo[1:]
		h.undoBytes -= int64(len(evicted))
	}
}

func (h *historyStack) appendRedo(snapshot []byte, limits historyLimits) {
	if limits.maxSteps <= 0 || limits.maxBytes <= 0 {
		h.redo = nil
		h.redoBytes = 0
		return
	}
	if int64(len(snapshot)) > limits.maxBytes {
		h.redo = nil
		h.redoBytes = 0
		return
	}

	cp := make([]byte, len(snapshot))
	copy(cp, snapshot)

	h.redo = append(h.redo, cp)
	h.redoBytes += int64(len(cp))

	for len(h.redo) > 1 && (len(h.redo) > limits.maxSteps || h.redoBytes > limits.maxBytes) {
		evicted := h.redo[0]
		h.redo[0] = nil
		h.redo = h.redo[1:]
		h.redoBytes -= int64(len(evicted))
	}
}

func (h *historyStack) stepUndo(current []byte, limits historyLimits) ([]byte, bool) {
	if len(h.undo) == 0 {
		return nil, false
	}
	idx := len(h.undo) - 1
	prev := h.undo[idx]
	h.undo[idx] = nil
	h.undo = h.undo[:idx]
	h.undoBytes -= int64(len(prev))

	h.appendRedo(current, limits)
	return prev, true
}

func (h *historyStack) stepRedo(current []byte, limits historyLimits) ([]byte, bool) {
	if len(h.redo) == 0 {
		return nil, false
	}
	idx := len(h.redo) - 1
	next := h.redo[idx]
	h.redo[idx] = nil
	h.redo = h.redo[:idx]
	h.redoBytes -= int64(len(next))

	h.appendUndo(current, limits)
	return next, true
}
