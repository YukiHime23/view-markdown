package workspace

// TrashMover abstracts moving a file to the operating system's Recycle Bin / Trash
// so tests can substitute a mock mover without polluting the host Trash.
type TrashMover interface {
	MoveToTrash(absPath string) error
}

// OSTrashMover moves deleted files to the native OS Recycle Bin / Trash.
type OSTrashMover struct{}

// MoveToTrash moves absPath to the OS Recycle Bin (Windows) or Trash (macOS / Linux).
func (OSTrashMover) MoveToTrash(absPath string) error {
	return moveToOSTrash(absPath)
}
