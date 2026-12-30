import React, { useEffect, useRef, useState } from "react";
import type { OpenTab } from "./types.ts";

export interface TabBarProps {
  tabs: OpenTab[];
  activeSessionId: string | null;
  onSelectTab: (sessionId: string) => void;
  onCloseTab: (sessionId: string) => void;
  onSplitTab?: (sessionId: string) => void;
}

interface ContextMenuState {
  sessionId: string;
  x: number;
  y: number;
}

export const TabBar: React.FC<TabBarProps> = ({
  tabs,
  activeSessionId,
  onSelectTab,
  onCloseTab,
  onSplitTab
}) => {
  const [menuState, setMenuState] = useState<ContextMenuState | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!menuState) return;

    const handlePointerDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuState(null);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setMenuState(null);
      }
    };
    const handleBlur = () => setMenuState(null);

    window.addEventListener("mousedown", handlePointerDown);
    window.addEventListener("keydown", handleKeyDown);
    window.addEventListener("blur", handleBlur);
    return () => {
      window.removeEventListener("mousedown", handlePointerDown);
      window.removeEventListener("keydown", handleKeyDown);
      window.removeEventListener("blur", handleBlur);
    };
  }, [menuState]);

  return (
    <>
      <div className="mdui-tabbar" role="tablist" aria-label="Tài liệu đang mở">
        {tabs.map((tab) => {
          const isActive = tab.sessionId === activeSessionId;
          const { dto } = tab;
          const label = dto.fileName || "Untitled.md";

          return (
            <div
              key={tab.sessionId}
              role="tab"
              tabIndex={0}
              aria-selected={isActive}
              title={
                dto.orphaned
                  ? `${dto.canonicalPath} (File bị xóa/di chuyển ngoài đĩa)`
                  : dto.canonicalPath
              }
              className={`mdui-tab${isActive ? " is-active" : ""}${dto.orphaned ? " is-orphaned" : ""}`}
              onClick={() => onSelectTab(tab.sessionId)}
              onContextMenu={(e) => {
                e.preventDefault();
                setMenuState({
                  sessionId: tab.sessionId,
                  x: e.clientX,
                  y: e.clientY
                });
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  onSelectTab(tab.sessionId);
                }
              }}
            >
              <span className="mdui-tab-title">{label}</span>
              {dto.dirty ? (
                <span
                  className="mdui-tab-dirty-star"
                  aria-label="Chưa lưu"
                  title="Có thay đổi chưa lưu"
                >
                  *
                </span>
              ) : null}
              <button
                type="button"
                className="mdui-tab-close"
                aria-label={`Đóng tab ${label}`}
                title={`Đóng ${label}`}
                onClick={(e) => {
                  e.stopPropagation();
                  onCloseTab(tab.sessionId);
                }}
              >
                ×
              </button>
            </div>
          );
        })}
      </div>

      {menuState ? (
        <div
          ref={menuRef}
          className="mdui-context-menu"
          role="menu"
          data-testid="tab-context-menu"
          style={{ left: `${menuState.x}px`, top: `${menuState.y}px` }}
        >
          {onSplitTab ? (
            <button
              type="button"
              role="menuitem"
              className="mdui-context-menu-item"
              onClick={() => {
                const targetId = menuState.sessionId;
                setMenuState(null);
                onSplitTab(targetId);
              }}
            >
              Split to New Window
            </button>
          ) : null}
          <button
            type="button"
            role="menuitem"
            className="mdui-context-menu-item is-danger"
            onClick={() => {
              const targetId = menuState.sessionId;
              setMenuState(null);
              onCloseTab(targetId);
            }}
          >
            Đóng tab
          </button>
        </div>
      ) : null}
    </>
  );
};
