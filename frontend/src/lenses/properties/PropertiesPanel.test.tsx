import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import {
  FrontmatterBlock,
  FrontmatterField
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { PropertiesSlotProps } from "../../shell/surfaceContracts.ts";
import { PropertiesPanel } from "./PropertiesPanel.tsx";

const SESSION_ID = "sess-props-1";
const BASE_REV = 7;

function makeField(
  Key: string,
  Kind: string,
  Value: unknown,
  RawYAML = ""
): FrontmatterField {
  return new FrontmatterField({ Key, Kind, Value, RawYAML });
}

function makeFrontmatter(
  overrides: Partial<FrontmatterBlock> = {}
): FrontmatterBlock {
  return new FrontmatterBlock({
    ID: "fm-1",
    RawYAML: "title: Xin chào\n",
    ClosingDelimiter: "---",
    Valid: true,
    ParseError: "",
    Fields: [],
    ...overrides
  });
}

function makeAllKindFields(): FrontmatterField[] {
  return [
    makeField("title", "string", "Tài liệu mẫu"),
    makeField("published", "date", "2026-04-15T09:30:00Z"),
    makeField("priority", "number", 42),
    makeField("draft", "bool", true),
    makeField("tags", "list", ["alpha", "beta"]),
    makeField(
      "meta",
      "map",
      { author: "An", level: 2 },
      "author: An\nlevel: 2\n"
    ),
    makeField("subtitle", "null", null)
  ];
}

function renderPanel(overrides: Partial<PropertiesSlotProps> = {}) {
  const onPatchFrontmatter = vi.fn().mockResolvedValue(null);
  const onReplaceFrontmatterRaw = vi.fn().mockResolvedValue(null);

  const props: PropertiesSlotProps = {
    sessionId: SESSION_ID,
    revision: BASE_REV,
    frontmatter: makeFrontmatter({ Fields: makeAllKindFields() }),
    readOnly: false,
    onPatchFrontmatter,
    onReplaceFrontmatterRaw,
    ...overrides
  };

  const utils = render(<PropertiesPanel {...props} />);
  return {
    ...utils,
    props,
    onPatchFrontmatter,
    onReplaceFrontmatterRaw
  };
}

describe("PropertiesPanel (M2.4)", () => {
  it("renders all 7 FrontmatterField kinds with expected values and controls", () => {
    renderPanel();

    // 1. string
    const titleInput = screen.getByLabelText("title") as HTMLInputElement;
    expect(titleInput).toHaveValue("Tài liệu mẫu");

    // 2. date (picker date part + raw RFC3339/ISO text input)
    const datePicker = screen.getByLabelText("published date") as HTMLInputElement;
    const dateRaw = screen.getByLabelText("published") as HTMLInputElement;
    expect(datePicker).toHaveValue("2026-04-15");
    expect(dateRaw).toHaveValue("2026-04-15T09:30:00Z");

    // 3. number
    const numberInput = screen.getByLabelText("priority") as HTMLInputElement;
    expect(numberInput).toHaveValue(42);

    // 4. bool
    const boolSwitch = screen.getByRole("switch", { name: "draft" });
    expect(boolSwitch).toHaveAttribute("aria-checked", "true");
    expect(within(screen.getByTestId("property-row-draft")).getByText("true")).toBeInTheDocument();

    // 5. list
    const chipsBox = screen.getByTestId("chips-editor-tags");
    expect(within(chipsBox).getByText("alpha")).toBeInTheDocument();
    expect(within(chipsBox).getByText("beta")).toBeInTheDocument();

    // 6. map (initialized from RawYAML)
    const mapYaml = screen.getByLabelText("meta YAML") as HTMLTextAreaElement;
    expect(mapYaml).toHaveValue("author: An\nlevel: 2\n");
    expect(
      within(screen.getByTestId("map-yaml-card-meta")).getByText("raw_yaml")
    ).toBeInTheDocument();

    // 7. null
    const nullInput = screen.getByLabelText("subtitle") as HTMLInputElement;
    expect(nullInput).toHaveValue("");
    expect(nullInput).toHaveAttribute("placeholder", "null (nhập giá trị hoặc × để xóa)");
  });

  it("edits each of the 7 kinds and emits the expected FrontmatterPatchRequest payload", async () => {
    const { onPatchFrontmatter } = renderPanel();

    // string
    const titleInput = screen.getByLabelText("title");
    fireEvent.change(titleInput, { target: { value: "Tiêu đề mới" } });
    fireEvent.blur(titleInput);
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "title",
            kind: "string",
            value: "Tiêu đề mới",
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });

    // number -> numeric conversion (float and int)
    onPatchFrontmatter.mockClear();
    const numberInput = screen.getByLabelText("priority");
    fireEvent.change(numberInput, { target: { value: "99.5" } });
    fireEvent.keyDown(numberInput, { key: "Enter" });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          { key: "priority", kind: "number", value: 99.5, preserveStyle: true }
        ],
        deletions: []
      });
    });

    // bool -> role="switch" toggle
    onPatchFrontmatter.mockClear();
    fireEvent.click(screen.getByRole("switch", { name: "draft" }));
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          { key: "draft", kind: "bool", value: false, preserveStyle: true }
        ],
        deletions: []
      });
    });

    // date -> preserves RFC3339 suffix when picker changes, validates raw ISO/RFC3339
    onPatchFrontmatter.mockClear();
    const datePicker = screen.getByLabelText("published date");
    fireEvent.change(datePicker, { target: { value: "2026-05-01" } });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "published",
            kind: "date",
            value: "2026-05-01T09:30:00Z",
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });

    onPatchFrontmatter.mockClear();
    const dateRaw = screen.getByLabelText("published");
    fireEvent.change(dateRaw, { target: { value: "not-a-date" } });
    fireEvent.blur(dateRaw);
    expect(onPatchFrontmatter).not.toHaveBeenCalled();
    expect(
      within(screen.getByTestId("property-row-published")).getByRole("alert")
    ).toBeInTheDocument();

    fireEvent.change(dateRaw, { target: { value: "2026-06-20" } });
    fireEvent.keyDown(dateRaw, { key: "Enter" });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "published",
            kind: "date",
            value: "2026-06-20",
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });

    // list -> preserveStyle: true
    onPatchFrontmatter.mockClear();
    const tagInput = screen.getByLabelText("Thêm thẻ cho tags");
    fireEvent.change(tagInput, { target: { value: "gamma" } });
    fireEvent.keyDown(tagInput, { key: "Enter" });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "tags",
            kind: "list",
            value: ["alpha", "beta", "gamma"],
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });

    // map -> raw_yaml
    onPatchFrontmatter.mockClear();
    const mapYaml = screen.getByLabelText("meta YAML");
    fireEvent.change(mapYaml, {
      target: { value: "author: Bình\nlevel: 3\n" }
    });
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng YAML" }));
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "meta",
            kind: "raw_yaml",
            value: "author: Bình\nlevel: 3\n",
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });

    // null -> typing non-empty value converts to string
    onPatchFrontmatter.mockClear();
    const nullInput = screen.getByLabelText("subtitle");
    fireEvent.change(nullInput, { target: { value: "Phụ đề" } });
    fireEvent.keyDown(nullInput, { key: "Enter" });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "subtitle",
            kind: "string",
            value: "Phụ đề",
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });
  });

  it("supports tag chips add via Enter/comma and remove via × and Backspace", async () => {
    const onPatchFrontmatter = vi.fn().mockResolvedValue(null);
    const { rerender } = render(
      <PropertiesPanel
        sessionId={SESSION_ID}
        revision={BASE_REV}
        frontmatter={makeFrontmatter({
          Fields: [makeField("tags", "list", ["alpha", "beta"])]
        })}
        readOnly={false}
        onPatchFrontmatter={onPatchFrontmatter}
        onReplaceFrontmatterRaw={vi.fn()}
      />
    );

    const getTagInput = () => screen.getByLabelText("Thêm thẻ cho tags");

    // Add via Enter
    fireEvent.change(getTagInput(), { target: { value: "gamma" } });
    fireEvent.keyDown(getTagInput(), { key: "Enter" });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenLastCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "tags",
            kind: "list",
            value: ["alpha", "beta", "gamma"],
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });

    // Simulate updated DTO from host
    rerender(
      <PropertiesPanel
        sessionId={SESSION_ID}
        revision={BASE_REV + 1}
        frontmatter={makeFrontmatter({
          Fields: [makeField("tags", "list", ["alpha", "beta", "gamma"])]
        })}
        readOnly={false}
        onPatchFrontmatter={onPatchFrontmatter}
        onReplaceFrontmatterRaw={vi.fn()}
      />
    );

    // Add via comma input
    onPatchFrontmatter.mockClear();
    fireEvent.change(getTagInput(), { target: { value: "delta," } });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenLastCalledWith(
        SESSION_ID,
        BASE_REV + 1,
        {
          upserts: [
            {
              key: "tags",
              kind: "list",
              value: ["alpha", "beta", "gamma", "delta"],
              preserveStyle: true
            }
          ],
          deletions: []
        }
      );
    });

    rerender(
      <PropertiesPanel
        sessionId={SESSION_ID}
        revision={BASE_REV + 2}
        frontmatter={makeFrontmatter({
          Fields: [
            makeField("tags", "list", ["alpha", "beta", "gamma", "delta"])
          ]
        })}
        readOnly={false}
        onPatchFrontmatter={onPatchFrontmatter}
        onReplaceFrontmatterRaw={vi.fn()}
      />
    );

    // Remove via × button
    onPatchFrontmatter.mockClear();
    fireEvent.click(screen.getByRole("button", { name: "Xóa thẻ beta" }));
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenLastCalledWith(
        SESSION_ID,
        BASE_REV + 2,
        {
          upserts: [
            {
              key: "tags",
              kind: "list",
              value: ["alpha", "gamma", "delta"],
              preserveStyle: true
            }
          ],
          deletions: []
        }
      );
    });

    rerender(
      <PropertiesPanel
        sessionId={SESSION_ID}
        revision={BASE_REV + 3}
        frontmatter={makeFrontmatter({
          Fields: [makeField("tags", "list", ["alpha", "gamma", "delta"])]
        })}
        readOnly={false}
        onPatchFrontmatter={onPatchFrontmatter}
        onReplaceFrontmatterRaw={vi.fn()}
      />
    );

    // Remove last tag via Backspace on empty input
    onPatchFrontmatter.mockClear();
    fireEvent.keyDown(getTagInput(), { key: "Backspace" });
    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenLastCalledWith(
        SESSION_ID,
        BASE_REV + 3,
        {
          upserts: [
            {
              key: "tags",
              kind: "list",
              value: ["alpha", "gamma"],
              preserveStyle: true
            }
          ],
          deletions: []
        }
      );
    });
  });

  it("deletes a field via × button with { upserts: [], deletions: [key] }", async () => {
    const { onPatchFrontmatter } = renderPanel();

    fireEvent.click(screen.getByRole("button", { name: "Xóa thuộc tính priority" }));

    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledTimes(1);
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [],
        deletions: ["priority"]
      });
    });
  });

  it("renders slim + Thêm Property bar when frontmatter is null and creates a new property", async () => {
    const { onPatchFrontmatter } = renderPanel({ frontmatter: null });

    const trigger = screen.getByRole("button", {
      name: /Chưa có YAML Frontmatter — \+ Thêm Property/i
    });
    expect(trigger).toBeInTheDocument();
    expect(screen.queryByTestId("add-property-row")).not.toBeInTheDocument();

    fireEvent.click(trigger);

    const addForm = screen.getByTestId("add-property-row");
    expect(addForm).toBeInTheDocument();

    const keyInput = screen.getByLabelText("Tên thuộc tính mới");
    const kindSelect = screen.getByLabelText("Kiểu thuộc tính");
    fireEvent.change(keyInput, { target: { value: "status" } });
    fireEvent.change(kindSelect, { target: { value: "bool" } });
    fireEvent.submit(addForm);

    await waitFor(() => {
      expect(onPatchFrontmatter).toHaveBeenCalledWith(SESSION_ID, BASE_REV, {
        upserts: [
          {
            key: "status",
            kind: "bool",
            value: false,
            preserveStyle: true
          }
        ],
        deletions: []
      });
    });
  });

  it("handles invalid YAML by disabling structured inputs, showing ParseError, and submitting raw YAML repair", async () => {
    const { onReplaceFrontmatterRaw } = renderPanel({
      frontmatter: makeFrontmatter({
        ID: "fm-broken",
        Valid: false,
        ClosingDelimiter: "...",
        RawYAML: "title: [unclosed\n",
        ParseError: "yaml: line 1: did not find expected node content",
        Fields: [makeField("title", "string", "should-not-render")]
      })
    });

    // Structured field controls must not render
    expect(screen.queryByTestId("property-row-title")).not.toBeInTheDocument();
    expect(screen.queryByTestId("add-property-row")).not.toBeInTheDocument();

    // ParseError displayed inside alert banner
    const errorBanner = screen.getByTestId("frontmatter-error-banner");
    expect(errorBanner).toHaveAttribute("role", "alert");
    expect(errorBanner).toHaveTextContent(
      "yaml: line 1: did not find expected node content"
    );

    // Edit raw YAML and submit repair
    const repairTextarea = screen.getByLabelText("Sửa YAML Frontmatter thô");
    expect(repairTextarea).toHaveValue("title: [unclosed\n");
    fireEvent.change(repairTextarea, { target: { value: "title: Fixed\n" } });
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng sửa YAML" }));

    await waitFor(() => {
      expect(onReplaceFrontmatterRaw).toHaveBeenCalledWith(
        SESSION_ID,
        BASE_REV,
        "fm-broken",
        "---\ntitle: Fixed\n...\n"
      );
    });
  });

  it("toggles collapsible header visibility cleanly and disables editing when readOnly is true", () => {
    const { rerender, onPatchFrontmatter } = renderPanel();

    const panel = screen.getByTestId("properties-panel");
    const toggleBtn = screen.getByRole("button", { name: /Properties/i });
    const bodyWrap = panel.querySelector(".mdui-props-body-wrap");

    expect(panel).toHaveAttribute("data-collapsed", "false");
    expect(toggleBtn).toHaveAttribute("aria-expanded", "true");
    expect(bodyWrap).toHaveAttribute("aria-hidden", "false");

    fireEvent.click(toggleBtn);
    expect(panel).toHaveAttribute("data-collapsed", "true");
    expect(toggleBtn).toHaveAttribute("aria-expanded", "false");
    expect(bodyWrap).toHaveAttribute("aria-hidden", "true");

    fireEvent.click(toggleBtn);
    expect(panel).toHaveAttribute("data-collapsed", "false");
    expect(toggleBtn).toHaveAttribute("aria-expanded", "true");

    // readOnly disables all structured inputs, add row, delete buttons, and blocks mutations
    rerender(
      <PropertiesPanel
        sessionId={SESSION_ID}
        revision={BASE_REV}
        frontmatter={makeFrontmatter({ Fields: makeAllKindFields() })}
        readOnly={true}
        onPatchFrontmatter={onPatchFrontmatter}
        onReplaceFrontmatterRaw={vi.fn()}
      />
    );

    expect(screen.getByLabelText("title")).toBeDisabled();
    expect(screen.getByLabelText("published date")).toBeDisabled();
    expect(screen.getByLabelText("published")).toBeDisabled();
    expect(screen.getByLabelText("priority")).toBeDisabled();
    expect(screen.getByRole("switch", { name: "draft" })).toBeDisabled();
    expect(screen.getByLabelText("Thêm thẻ cho tags")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Xóa thẻ alpha" })).toBeDisabled();
    expect(screen.getByLabelText("meta YAML")).toBeDisabled();
    expect(screen.getByLabelText("subtitle")).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Xóa thuộc tính title" })
    ).toBeDisabled();
    expect(screen.getByLabelText("Tên thuộc tính mới")).toBeDisabled();
    expect(screen.getByLabelText("Kiểu thuộc tính")).toBeDisabled();

    fireEvent.click(screen.getByRole("switch", { name: "draft" }));
    expect(onPatchFrontmatter).not.toHaveBeenCalled();

    // readOnly on null frontmatter & invalid frontmatter
    rerender(
      <PropertiesPanel
        sessionId={SESSION_ID}
        revision={BASE_REV}
        frontmatter={null}
        readOnly={true}
        onPatchFrontmatter={onPatchFrontmatter}
        onReplaceFrontmatterRaw={vi.fn()}
      />
    );
    expect(
      screen.getByRole("button", {
        name: /Chưa có YAML Frontmatter — \+ Thêm Property/i
      })
    ).toBeDisabled();

    rerender(
      <PropertiesPanel
        sessionId={SESSION_ID}
        revision={BASE_REV}
        frontmatter={makeFrontmatter({
          ID: "fm-bad",
          Valid: false,
          RawYAML: "bad: [",
          ParseError: "syntax error"
        })}
        readOnly={true}
        onPatchFrontmatter={onPatchFrontmatter}
        onReplaceFrontmatterRaw={vi.fn()}
      />
    );
    expect(screen.getByLabelText("Sửa YAML Frontmatter thô")).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Áp dụng sửa YAML" })
    ).toBeDisabled();
  });
});
