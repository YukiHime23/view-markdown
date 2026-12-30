import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type ReactNode
} from "react";
import { TableRowOp } from "../../../bindings/github.com/antigravity/mdui/internal/mdpatch/models.js";
import type { ParsedDocument } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  CardViewConfig,
  type DocumentUIState
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import {
  StructuredSectionPatchRequest,
  TablePatchRequest
} from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import { InlineMarkdownView } from "../../editor/InlineMarkdownView.tsx";
import type {
  ActiveSurfaceHandle,
  SurfaceHighlightState
} from "../../shell/surfaceContracts.ts";
import { CardDetailDrawer } from "./CardDetailDrawer.tsx";
import {
  buildAttributeFacets,
  buildCardSources,
  buildNewSectionTemplate,
  filterCards,
  hasActiveCardFilters,
  type DashboardCardItem
} from "./cardViewEngine.ts";
import "./cards.css";

export const CARDS_VIRTUALIZE_THRESHOLD = 200;
export const CARDS_ROW_HEIGHT_ESTIMATE = 196;
export const CARDS_OVERSCAN_ROWS = 3;
export const CARDS_FALLBACK_VIEWPORT_HEIGHT = 600;
export const CARDS_FALLBACK_CONTAINER_WIDTH = 900;
export const CARDS_GRID_GAP = 16;

export interface CardDashboardSurfaceProps {
  mode?: "full" | "inline";
  scopeSourceKey?: string;
  sessionId: string;
  revision: number;
  document: ParsedDocument | null;
  cardViews?: { [_ in string]?: CardViewConfig };
  readOnly?: boolean;
  highlight?: SurfaceHighlightState;
  headerExtra?: ReactNode;
  surfaceRef?: React.Ref<ActiveSurfaceHandle>;
  onPatchTable: (
    sessionId: string,
    baseRev: number,
    req: TablePatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onPatchStructuredSection: (
    sessionId: string,
    baseRev: number,
    req: StructuredSectionPatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onUpdateCardView: (
    sessionId: string,
    sourceKey: string,
    config: CardViewConfig
  ) => Promise<DocumentUIState | null | void>;
  onAppendTemplate: (
    sessionId: string,
    baseRev: number,
    snippetMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
}

function serializeCardConfig(cfg?: CardViewConfig | null): string {
  if (!cfg) return "";
  const sortedFilters: Record<string, string[]> = {};
  for (const key of Object.keys(cfg.attributeFilters ?? {}).sort()) {
    const vals = cfg.attributeFilters?.[key] ?? [];
    if (vals.length > 0) {
      sortedFilters[key] = [...vals];
    }
  }
  return JSON.stringify({
    searchQuery: cfg.searchQuery ?? "",
    attributeFilters: sortedFilters
  });
}

function cloneCardConfig(cfg?: CardViewConfig | null): CardViewConfig {
  const filters: Record<string, string[]> = {};
  for (const [k, vals] of Object.entries(cfg?.attributeFilters ?? {})) {
    if (vals && vals.length > 0) {
      filters[k] = [...vals];
    }
  }
  return new CardViewConfig({
    searchQuery: cfg?.searchQuery ?? "",
    attributeFilters: filters
  });
}

function stripMarkdownPreview(raw: string): string {
  if (!raw) return "";
  return raw
    .replace(/^#{1,6}\s+/gm, "")
    .replace(/!\[([^\]]*)\]\([^)]+\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1")
    .replace(/[*_~`>]+/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

export const CardDashboardSurface = forwardRef<
  ActiveSurfaceHandle,
  CardDashboardSurfaceProps
>(function CardDashboardSurface(
  {
    mode = "full",
    scopeSourceKey,
    sessionId,
    revision,
    document,
    cardViews,
    readOnly = false,
    highlight,
    headerExtra,
    surfaceRef,
    onPatchTable,
    onPatchStructuredSection,
    onUpdateCardView,
    onAppendTemplate
  },
  ref
) {
  const sources = useMemo(() => buildCardSources(document), [document]);

  const [selectedSourceKey, setSelectedSourceKey] = useState<string>(() => {
    if (scopeSourceKey) return scopeSourceKey;
    return sources[0]?.sourceKey ?? "";
  });
  const [selectedCardId, setSelectedCardId] = useState<string | null>(null);
  const [addingItem, setAddingItem] = useState<boolean>(false);
  const [scrollTop, setScrollTop] = useState<number>(0);
  const [viewportHeight, setViewportHeight] = useState<number>(
    CARDS_FALLBACK_VIEWPORT_HEIGHT
  );
  const [containerWidth, setContainerWidth] = useState<number>(
    CARDS_FALLBACK_CONTAINER_WIDTH
  );

  const drawerRef = useRef<ActiveSurfaceHandle | null>(null);
  const scrollContainerRef = useRef<HTMLDivElement | null>(null);

  // Resolve active source respecting scopeSourceKey if provided
  const activeSource = useMemo(() => {
    if (sources.length === 0) return null;
    if (scopeSourceKey) {
      return sources.find((s) => s.sourceKey === scopeSourceKey) ?? null;
    }
    return (
      sources.find((s) => s.sourceKey === selectedSourceKey) ?? sources[0] ?? null
    );
  }, [scopeSourceKey, selectedSourceKey, sources]);

  useEffect(() => {
    if (!scopeSourceKey && activeSource && activeSource.sourceKey !== selectedSourceKey) {
      setSelectedSourceKey(activeSource.sourceKey);
    }
  }, [activeSource, scopeSourceKey, selectedSourceKey]);

  const activeSourceKey = activeSource?.sourceKey ?? "";
  const propConfig = activeSourceKey ? cardViews?.[activeSourceKey] : undefined;
  const propConfigSerialized = serializeCardConfig(propConfig);

  const [localConfig, setLocalConfig] = useState<CardViewConfig>(() =>
    cloneCardConfig(propConfig)
  );
  const lastPropSyncRef = useRef<{ sourceKey: string; serialized: string }>({
    sourceKey: activeSourceKey,
    serialized: propConfigSerialized
  });

  useEffect(() => {
    if (
      lastPropSyncRef.current.sourceKey !== activeSourceKey ||
      lastPropSyncRef.current.serialized !== propConfigSerialized
    ) {
      lastPropSyncRef.current = {
        sourceKey: activeSourceKey,
        serialized: propConfigSerialized
      };
      setLocalConfig(cloneCardConfig(propConfig));
    }
  }, [activeSourceKey, propConfig, propConfigSerialized]);

  // Clear selectedCardId if the card no longer exists in activeSource
  const selectedCard: DashboardCardItem | null = useMemo(() => {
    if (!activeSource || !selectedCardId) return null;
    return activeSource.cards.find((c) => c.cardId === selectedCardId) ?? null;
  }, [activeSource, selectedCardId]);

  useEffect(() => {
    if (selectedCardId && !selectedCard) {
      setSelectedCardId(null);
    }
  }, [selectedCard, selectedCardId]);

  // Measure viewport height & container width for row-batched virtualization (EC-10)
  useEffect(() => {
    const el = scrollContainerRef.current;
    if (!el) return;

    const measure = () => {
      const h = el.clientHeight;
      const w = el.clientWidth;
      setViewportHeight(h > 0 ? h : CARDS_FALLBACK_VIEWPORT_HEIGHT);
      setContainerWidth(w > 0 ? w : CARDS_FALLBACK_CONTAINER_WIDTH);
    };

    measure();

    if (typeof ResizeObserver !== "undefined") {
      const ro = new ResizeObserver(measure);
      ro.observe(el);
      return () => ro.disconnect();
    }
    window.addEventListener("resize", measure);
    return () => window.removeEventListener("resize", measure);
  }, []);

  const surfaceHandle = useMemo<ActiveSurfaceHandle>(
    () => ({
      flush: async () => {
        await drawerRef.current?.flush();
      },
      focus: () => {
        scrollContainerRef.current?.focus();
      }
    }),
    []
  );

  useImperativeHandle(ref, () => surfaceHandle, [surfaceHandle]);
  useImperativeHandle(surfaceRef, () => surfaceHandle, [surfaceHandle]);

  const facets = useMemo(() => buildAttributeFacets(activeSource), [activeSource]);
  const filteredCards = useMemo(
    () => filterCards(activeSource, localConfig),
    [activeSource, localConfig]
  );
  const filtersActive = hasActiveCardFilters(localConfig);

  const commitViewConfig = useCallback(
    (nextConfig: CardViewConfig) => {
      setLocalConfig(nextConfig);
      if (!activeSourceKey) return;
      void onUpdateCardView(sessionId, activeSourceKey, nextConfig);
    },
    [activeSourceKey, onUpdateCardView, sessionId]
  );

  const handleSearchChange = useCallback(
    (nextQuery: string) => {
      const next = new CardViewConfig({
        searchQuery: nextQuery,
        attributeFilters: { ...(localConfig.attributeFilters ?? {}) }
      });
      commitViewConfig(next);
    },
    [commitViewConfig, localConfig.attributeFilters]
  );

  const handleToggleFacetChip = useCallback(
    (attrKey: string, val: string) => {
      const prevMap = localConfig.attributeFilters ?? {};
      const nextMap: Record<string, string[]> = {};
      for (const [k, list] of Object.entries(prevMap)) {
        if (list && list.length > 0) {
          nextMap[k] = [...list];
        }
      }

      const currentVals = nextMap[attrKey] ?? [];
      const existsIdx = currentVals.findIndex(
        (v) => v.toLocaleLowerCase("vi") === val.toLocaleLowerCase("vi")
      );
      if (existsIdx >= 0) {
        const updated = currentVals.filter((_, i) => i !== existsIdx);
        if (updated.length > 0) {
          nextMap[attrKey] = updated;
        } else {
          delete nextMap[attrKey];
        }
      } else {
        nextMap[attrKey] = [...currentVals, val];
      }

      commitViewConfig(
        new CardViewConfig({
          searchQuery: localConfig.searchQuery ?? "",
          attributeFilters: nextMap
        })
      );
    },
    [commitViewConfig, localConfig.attributeFilters, localConfig.searchQuery]
  );

  const handleClearAllFilters = useCallback(() => {
    commitViewConfig(
      new CardViewConfig({
        searchQuery: "",
        attributeFilters: {}
      })
    );
  }, [commitViewConfig]);

  const handleSwitchSource = useCallback(
    async (nextKey: string) => {
      if (nextKey === activeSourceKey) return;
      try {
        await drawerRef.current?.flush();
      } catch {
        return;
      }
      setSelectedCardId(null);
      setSelectedSourceKey(nextKey);
      setScrollTop(0);
    },
    [activeSourceKey]
  );

  const handleSelectCard = useCallback(
    async (cardId: string) => {
      if (selectedCardId === cardId) return;
      try {
        await drawerRef.current?.flush();
      } catch {
        return;
      }
      setSelectedCardId(cardId);
    },
    [selectedCardId]
  );

  const handleAddItem = useCallback(async () => {
    if (!activeSource || readOnly || addingItem) return;
    setAddingItem(true);
    try {
      if (activeSource.kind === "table" && activeSource.blockId) {
        const colCount = Math.max(1, activeSource.tableColumnCount ?? 1);
        const cells = new Array(colCount).fill("");
        cells[0] = "Mục mới";
        const newRowIdx = activeSource.cards.length;
        await onPatchTable(
          sessionId,
          revision,
          new TablePatchRequest({
            blockId: activeSource.blockId,
            rowOps: [
              new TableRowOp({
                Kind: "insert",
                Index: newRowIdx,
                ToIndex: 0,
                Cells: cells
              })
            ]
          })
        );
        setSelectedCardId(`${activeSource.sourceKey}:row#${newRowIdx}`);
      } else if (activeSource.kind === "sections") {
        const template = buildNewSectionTemplate(activeSource);
        await onAppendTemplate(sessionId, revision, template);
      }
    } finally {
      setAddingItem(false);
    }
  }, [
    activeSource,
    addingItem,
    onAppendTemplate,
    onPatchTable,
    readOnly,
    revision,
    sessionId
  ]);

  if (!activeSource) {
    return null;
  }

  const isSyncFlashing =
    highlight != null &&
    highlight.revision === revision &&
    (!highlight.blockId ||
      highlight.blockId === activeSource.blockId ||
      activeSource.cards.some((c) => c.headingBlockId === highlight.blockId));

  // Row-batched virtualization when > 200 filtered cards (EC-10)
  const totalFiltered = filteredCards.length;
  const shouldVirtualize = totalFiltered > CARDS_VIRTUALIZE_THRESHOLD;
  const minCardWidth = containerWidth < 900 ? 220 : 260;
  const colsPerRow = Math.max(
    1,
    Math.floor((containerWidth + CARDS_GRID_GAP) / (minCardWidth + CARDS_GRID_GAP))
  );
  const totalRows = Math.ceil(totalFiltered / colsPerRow);

  let startRow = 0;
  let endRow = totalRows;
  let topSpacerHeight = 0;
  let bottomSpacerHeight = 0;

  if (shouldVirtualize && totalRows > 0) {
    const effHeight =
      viewportHeight > 0 ? viewportHeight : CARDS_FALLBACK_VIEWPORT_HEIGHT;
    const maxScroll = Math.max(0, totalRows * CARDS_ROW_HEIGHT_ESTIMATE - effHeight);
    const clampedScroll = Math.min(scrollTop, maxScroll);
    const firstVisibleRow = Math.floor(clampedScroll / CARDS_ROW_HEIGHT_ESTIMATE);
    const visibleRowCount = Math.ceil(effHeight / CARDS_ROW_HEIGHT_ESTIMATE);

    startRow = Math.max(0, firstVisibleRow - CARDS_OVERSCAN_ROWS);
    endRow = Math.min(totalRows, firstVisibleRow + visibleRowCount + CARDS_OVERSCAN_ROWS);
    topSpacerHeight = startRow * CARDS_ROW_HEIGHT_ESTIMATE;
    bottomSpacerHeight = Math.max(
      0,
      (totalRows - endRow) * CARDS_ROW_HEIGHT_ESTIMATE
    );
  }

  const renderedCards = shouldVirtualize
    ? filteredCards.slice(startRow * colsPerRow, endRow * colsPerRow)
    : filteredCards;

  return (
    <div
      className={`cards-surface ${mode === "inline" ? "is-inline" : "is-full"} ${
        isSyncFlashing ? "is-sync-flash" : ""
      }`}
      data-testid={`cards-surface-${activeSource.sourceKey}`}
    >
      {/* Toolbar */}
      <div className="cards-toolbar" role="toolbar" aria-label="Công cụ bảng thẻ">
        <div className="cards-toolbar-row">
          <div className="cards-toolbar-group">
            {headerExtra}

            {!scopeSourceKey && sources.length > 1 ? (
              <label className="cards-source-selector-wrap">
                <span className="cards-source-label">Nguồn:</span>
                <select
                  className="cards-source-select"
                  aria-label="Chọn nguồn dữ liệu thẻ"
                  value={activeSource.sourceKey}
                  onChange={(e) => void handleSwitchSource(e.target.value)}
                  data-testid="cards-source-selector"
                >
                  {sources.map((src) => (
                    <option key={src.sourceKey} value={src.sourceKey}>
                      {src.label}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <span className="cards-source-pill" data-testid="cards-source-pill">
                {activeSource.label}
              </span>
            )}

            <div className="cards-search-wrap">
              <input
                type="text"
                className="cards-search-input"
                value={localConfig.searchQuery ?? ""}
                onChange={(e) => handleSearchChange(e.target.value)}
                placeholder="Tìm kiếm thẻ..."
                aria-label="Tìm kiếm thẻ"
                data-testid="cards-search-input"
              />
              {(localConfig.searchQuery ?? "") !== "" ? (
                <button
                  type="button"
                  className="cards-search-clear"
                  aria-label="Xóa từ khóa tìm kiếm"
                  title="Xóa tìm kiếm"
                  onClick={() => handleSearchChange("")}
                >
                  ×
                </button>
              ) : null}
            </div>
          </div>

          <div className="cards-toolbar-group">
            {filtersActive ? (
              <span
                className="mdui-pill mdui-sidecar-filter-badge cards-sidecar-badge"
                data-testid="cards-sidecar-filter-badge"
                title="Tìm kiếm & bộ lọc thẻ chỉ lưu ở SQLite Sidecar (không ghi vào file .md)"
              >
                <span>Lọc chỉ trên View (Sidecar)</span>
                <button
                  type="button"
                  className="mdui-sidecar-filter-clear"
                  aria-label="Xóa bộ lọc Sidecar"
                  title="Xóa tất cả tìm kiếm và bộ lọc chip"
                  onClick={handleClearAllFilters}
                  data-testid="cards-clear-filters-btn"
                >
                  ×
                </button>
              </span>
            ) : null}

            <span className="cards-count-label tabular-nums" data-testid="cards-count">
              {filteredCards.length}/{activeSource.cards.length} thẻ
            </span>

            <button
              type="button"
              className="mdui-btn mdui-btn-sm mdui-btn-primary"
              disabled={readOnly || addingItem}
              onClick={() => void handleAddItem()}
              data-testid="cards-add-item-btn"
            >
              + Thêm mục
            </button>
          </div>
        </div>

        {/* Multi-chip attribute filter bar */}
        {facets.length > 0 ? (
          <div
            className="cards-facet-bar"
            role="group"
            aria-label="Bộ lọc thuộc tính (Sidecar-only)"
            data-testid="cards-facet-bar"
          >
            {facets.map((facet) => {
              const selectedSet = new Set(
                (localConfig.attributeFilters?.[facet.key] ?? []).map((v) =>
                  v.trim().toLocaleLowerCase("vi")
                )
              );
              return (
                <div key={facet.key} className="cards-facet-group">
                  <span className="cards-facet-key">{facet.key}:</span>
                  <div className="cards-facet-chips">
                    {facet.values.map((item) => {
                      const isActive = selectedSet.has(
                        item.value.trim().toLocaleLowerCase("vi")
                      );
                      return (
                        <button
                          key={item.value}
                          type="button"
                          className={`cards-chip ${isActive ? "is-active" : ""}`}
                          aria-pressed={isActive}
                          onClick={() => handleToggleFacetChip(facet.key, item.value)}
                          data-testid={`cards-chip-${facet.key}-${item.value}`}
                        >
                          <span>{item.value}</span>
                          <span className="cards-chip-count tabular-nums">
                            {item.count}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
        ) : null}
      </div>

      {/* Main Content: Card Grid + 400px Detail Drawer */}
      <div className="cards-body-split">
        <div
          ref={scrollContainerRef}
          className="cards-grid-scroll"
          tabIndex={0}
          onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
          data-testid="cards-grid-scroll"
        >
          {activeSource.cards.length === 0 ? (
            <div className="cards-empty-filter" data-testid="cards-empty-source">
              <p className="cards-empty-filter-text">
                Nguồn này chưa có mục nào. Nhấn <strong>+ Thêm mục</strong> để tạo thẻ đầu tiên.
              </p>
            </div>
          ) : filteredCards.length === 0 ? (
            <div className="cards-empty-filter" data-testid="cards-empty-filter">
              <p className="cards-empty-filter-text">
                Không có thẻ nào khớp với từ khóa hoặc bộ lọc thuộc tính hiện tại.
              </p>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                onClick={handleClearAllFilters}
                data-testid="cards-empty-clear-filters"
              >
                Xóa bộ lọc Sidecar
              </button>
            </div>
          ) : (
            <div className="cards-virtual-wrap">
              {topSpacerHeight > 0 ? (
                <div
                  style={{ height: `${topSpacerHeight}px` }}
                  aria-hidden="true"
                  data-testid="cards-virtual-spacer-top"
                />
              ) : null}

              <div className="cards-grid" role="list" data-testid="cards-grid">
                {renderedCards.map((card) => {
                  const isActive = selectedCard?.cardId === card.cardId;
                  const visibleAttrs = card.attributes.slice(0, 4);
                  const hiddenAttrCount = Math.max(0, card.attributes.length - 4);
                  const previewText = stripMarkdownPreview(card.bodyMarkdown);

                  return (
                    <article
                      key={card.cardId}
                      role="listitem"
                      className={`cards-card ${isActive ? "is-active" : ""}`}
                      data-testid={`dashboard-card-${card.cardId}`}
                    >
                      <button
                        type="button"
                        className="cards-card-hit"
                        onClick={() => void handleSelectCard(card.cardId)}
                        aria-expanded={isActive}
                      >
                        <h3 className="cards-card-title">
                          {card.title.trim() ? (
                            <InlineMarkdownView
                              text={card.title}
                              sessionId={sessionId}
                            />
                          ) : (
                            <span className="cards-card-untitled">
                              (Chưa đặt tiêu đề)
                            </span>
                          )}
                        </h3>

                        {visibleAttrs.length > 0 ? (
                          <dl className="cards-card-attrs">
                            {visibleAttrs.map((attr, idx) => (
                              <div key={`${attr.key}-${idx}`} className="cards-card-attr-row">
                                <dt className="cards-card-attr-key">{attr.key}</dt>
                                <dd className="cards-card-attr-val">
                                  {attr.value.trim() ? (
                                    <InlineMarkdownView
                                      text={attr.value}
                                      sessionId={sessionId}
                                    />
                                  ) : (
                                    <span className="cards-card-attr-empty">—</span>
                                  )}
                                </dd>
                              </div>
                            ))}
                          </dl>
                        ) : null}

                        {hiddenAttrCount > 0 ? (
                          <div className="cards-card-more-attrs">
                            +{hiddenAttrCount} thuộc tính khác
                          </div>
                        ) : null}

                        {previewText ? (
                          <p className="cards-card-summary" data-testid="cards-card-summary">
                            {previewText}
                          </p>
                        ) : null}
                      </button>
                    </article>
                  );
                })}
              </div>

              {bottomSpacerHeight > 0 ? (
                <div
                  style={{ height: `${bottomSpacerHeight}px` }}
                  aria-hidden="true"
                  data-testid="cards-virtual-spacer-bottom"
                />
              ) : null}
            </div>
          )}
        </div>

        {selectedCard ? (
          <CardDetailDrawer
            ref={drawerRef}
            card={selectedCard}
            source={activeSource}
            sessionId={sessionId}
            revision={revision}
            readOnly={readOnly}
            onClose={() => setSelectedCardId(null)}
            onPatchTable={onPatchTable}
            onPatchStructuredSection={onPatchStructuredSection}
          />
        ) : null}
      </div>
    </div>
  );
});
