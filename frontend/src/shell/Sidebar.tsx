import React, { useState } from "react";
import type { FileTreeNode } from "../../bindings/github.com/antigravity/mdui/internal/workspace/models.js";
import type { RecentWorkspace } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { baseName } from "./types.ts";

export interface SidebarProps {
  visible: boolean;
  isMobileDrawer?: boolean;
  workspaceRoot: string | null;
  tree: FileTreeNode | null;
  filter: string;
  activeCanonicalPath: string | null;
  recentItems: RecentWorkspace[];
  onFilterChange: (nextFilter: string) => void;
  onOpenWorkspacePicker: () => void;
  onOpenWorkspacePath: (dirPath: string) => void;
  onOpenFilePath: (absPath: string) => void;
  onCreateFile: (relPath: string) => Promise<void>;
  onRenameFile: (oldRelPath: string, newRelPath: string) => Promise<void>;
  onRequestDeleteFile: (relPath: string, name: string) => void;
  onRefreshTree: () => void;
}

export const Sidebar: React.FC<SidebarProps> = ({
  visible,
  isMobileDrawer = false,
  workspaceRoot,
  tree,
  filter,
  activeCanonicalPath,
  recentItems,
  onFilterChange,
  onOpenWorkspacePicker,
  onOpenWorkspacePath,
  onOpenFilePath,
  onCreateFile,
  onRenameFile,
  onRequestDeleteFile,
  onRefreshTree
}) => {
  const [creating, setCreating] = useState(false);
  const [newRelPath, setNewRelPath] = useState("");
  const [renamingRelPath, setRenamingRelPath] = useState<string | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [collapsedDirs, setCollapsedDirs] = useState<Record<string, boolean>>({});

  if (!visible) {
    return null;
  }

  const normalizedActive = activeCanonicalPath
    ? activeCanonicalPath.replace(/\\/g, "/").toLowerCase()
    : "";

  const toggleDir = (relPath: string) => {
    setCollapsedDirs((prev) => ({
      ...prev,
      [relPath]: !prev[relPath]
    }));
  };

  const handleCreateSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = newRelPath.trim();
    if (!trimmed) return;
    await onCreateFile(trimmed);
    setNewRelPath("");
    setCreating(false);
  };

  const handleRenameSubmit = async (e: React.FormEvent, oldRelPath: string) => {
    e.preventDefault();
    const trimmed = renameValue.trim();
    if (!trimmed || trimmed === oldRelPath) {
      setRenamingRelPath(null);
      return;
    }
    await onRenameFile(oldRelPath, trimmed);
    setRenamingRelPath(null);
  };

  const renderNode = (node: FileTreeNode, depth: number): React.ReactNode => {
    if (node.isDir) {
      const isRoot = node.relPath === "";
      const isCollapsed = !isRoot && Boolean(collapsedDirs[node.relPath]);
      const children = node.children ?? [];

      if (isRoot) {
        return children.map((child) => renderNode(child, 0));
      }

      return (
        <div key={node.absPath || node.relPath}>
          <div
            className="mdui-tree-row"
            style={{ paddingLeft: `${6 + depth * 14}px` }}
          >
            <button
              type="button"
              className="mdui-tree-btn"
              onClick={() => toggleDir(node.relPath)}
              aria-expanded={!isCollapsed}
            >
              <span className="tabular-nums" aria-hidden="true">
                {isCollapsed ? "▸" : "▾"}
              </span>
              <span className="mdui-tree-name">{node.name}</span>
            </button>
          </div>
          {!isCollapsed ? children.map((child) => renderNode(child, depth + 1)) : null}
        </div>
      );
    }

    const isActive =
      normalizedActive !== "" &&
      node.absPath.replace(/\\/g, "/").toLowerCase() === normalizedActive;

    if (renamingRelPath === node.relPath) {
      return (
        <form
          key={node.absPath || node.relPath}
          onSubmit={(e) => void handleRenameSubmit(e, node.relPath)}
          style={{
            padding: "4px 6px",
            paddingLeft: `${6 + depth * 14}px`,
            display: "flex",
            gap: "4px"
          }}
        >
          <input
            type="text"
            className="mdui-input"
            aria-label="Tên file mới"
            value={renameValue}
            autoFocus
            onChange={(e) => setRenameValue(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                setRenamingRelPath(null);
              }
            }}
          />
          <button type="submit" className="mdui-btn mdui-btn-sm mdui-btn-primary">
            Lưu
          </button>
        </form>
      );
    }

    return (
      <div
        key={node.absPath || node.relPath}
        className={`mdui-tree-row${isActive ? " is-active" : ""}`}
        style={{ paddingLeft: `${6 + depth * 14}px` }}
      >
        <button
          type="button"
          className="mdui-tree-btn"
          title={node.relPath}
          onClick={() => onOpenFilePath(node.absPath)}
        >
          <span aria-hidden="true" style={{ color: "var(--text-subtle)" }}>
            #
          </span>
          <span className="mdui-tree-name">{node.name}</span>
        </button>

        <div className="mdui-tree-row-actions">
          <button
            type="button"
            className="mdui-icon-btn"
            title={`Đổi tên ${node.name}`}
            aria-label={`Đổi tên ${node.name}`}
            onClick={(e) => {
              e.stopPropagation();
              setRenamingRelPath(node.relPath);
              setRenameValue(node.relPath);
            }}
          >
            ✎
          </button>
          <button
            type="button"
            className="mdui-icon-btn"
            title={`Xóa ${node.name}`}
            aria-label={`Xóa ${node.name}`}
            onClick={(e) => {
              e.stopPropagation();
              onRequestDeleteFile(node.relPath, node.name);
            }}
          >
            ×
          </button>
        </div>
      </div>
    );
  };

  return (
    <aside
      className={`mdui-sidebar${isMobileDrawer ? " is-mobile-drawer" : ""}`}
      aria-label="Cây thư mục Workspace"
      data-testid="sidebar"
    >
      <div className="mdui-sidebar-header">
        <span className="mdui-sidebar-title" title={workspaceRoot ?? "Workspace"}>
          {workspaceRoot ? baseName(workspaceRoot) : "Workspace"}
        </span>
        <div className="mdui-sidebar-tools">
          {workspaceRoot ? (
            <>
              <button
                type="button"
                className="mdui-icon-btn"
                title="Tạo file .md mới"
                aria-label="Tạo file .md mới"
                onClick={() => setCreating((v) => !v)}
              >
                +
              </button>
              <button
                type="button"
                className="mdui-icon-btn"
                title="Làm mới cây thư mục"
                aria-label="Làm mới cây thư mục"
                onClick={onRefreshTree}
              >
                ↻
              </button>
            </>
          ) : null}
          <button
            type="button"
            className="mdui-icon-btn"
            title="Mở thư mục Workspace"
            aria-label="Mở thư mục Workspace"
            onClick={onOpenWorkspacePicker}
          >
            ⌂
          </button>
        </div>
      </div>

      {workspaceRoot ? (
        <>
          <div className="mdui-sidebar-search">
            <input
              type="search"
              className="mdui-input"
              placeholder="Lọc file .md..."
              aria-label="Lọc file Markdown trong workspace"
              value={filter}
              onChange={(e) => onFilterChange(e.target.value)}
            />
          </div>

          {creating ? (
            <form
              onSubmit={(e) => void handleCreateSubmit(e)}
              style={{
                padding: "0 10px 8px",
                display: "flex",
                gap: "4px"
              }}
            >
              <input
                type="text"
                className="mdui-input"
                placeholder="notes/todo.md"
                aria-label="Đường dẫn file mới"
                value={newRelPath}
                autoFocus
                onChange={(e) => setNewRelPath(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Escape") {
                    setCreating(false);
                  }
                }}
              />
              <button type="submit" className="mdui-btn mdui-btn-sm mdui-btn-primary">
                Tạo
              </button>
            </form>
          ) : null}

          <div className="mdui-sidebar-scroll">
            {tree && (tree.children?.length ?? 0) > 0 ? (
              renderNode(tree, 0)
            ) : (
              <div className="mdui-empty-note" style={{ margin: "6px 2px" }}>
                {filter ? (
                  <>
                    <div>Không khớp file .md nào.</div>
                    <button
                      type="button"
                      className="mdui-btn mdui-btn-sm"
                      style={{ marginTop: "6px" }}
                      onClick={() => onFilterChange("")}
                    >
                      Xóa bộ lọc
                    </button>
                  </>
                ) : (
                  "Thư mục này chưa có file Markdown (.md / .markdown)."
                )}
              </div>
            )}
          </div>
        </>
      ) : (
        <div className="mdui-sidebar-scroll">
          <div style={{ padding: "8px 4px" }}>
            <button
              type="button"
              className="mdui-btn"
              style={{ width: "100%" }}
              onClick={onOpenWorkspacePicker}
            >
              Mở thư mục Workspace...
            </button>
          </div>

          <div className="mdui-recent-section">
            <div className="mdui-recent-heading">Mở gần đây</div>
            {recentItems.length === 0 ? (
              <div
                style={{
                  padding: "6px",
                  fontSize: "12px",
                  color: "var(--text-subtle)"
                }}
              >
                Chưa có file hoặc thư mục mở gần đây.
              </div>
            ) : (
              recentItems.map((item) => {
                const isFolder = item.entryKind === "folder";
                return (
                  <div key={item.canonicalPath} className="mdui-tree-row">
                    <button
                      type="button"
                      className="mdui-tree-btn"
                      title={item.canonicalPath}
                      onClick={() =>
                        isFolder
                          ? onOpenWorkspacePath(item.canonicalPath)
                          : onOpenFilePath(item.canonicalPath)
                      }
                    >
                      <span aria-hidden="true" style={{ color: "var(--text-subtle)" }}>
                        {isFolder ? "▸" : "#"}
                      </span>
                      <span className="mdui-tree-name">{baseName(item.canonicalPath)}</span>
                    </button>
                  </div>
                );
              })
            )}
          </div>
        </div>
      )}
    </aside>
  );
};
