import { registerCustomTheme } from "@pierre/diffs";

const dark = {
  name: "dgm-dark",
  type: "dark",
  colors: {
    "editor.background": "#17130F",
    "editor.foreground": "#F3EBDF",
    "editorLineNumber.foreground": "#6E5D4E",
    "editorLineNumber.activeForeground": "#A89886",
    "editor.selectionBackground": "#005AED55",
  },
  tokenColors: [
    { scope: ["comment", "punctuation.definition.comment"], settings: { foreground: "#8C7C6B", fontStyle: "italic" } },
    { scope: ["string", "string.quoted", "string.template"], settings: { foreground: "#C9D9A8" } },
    { scope: ["keyword", "storage", "storage.type", "keyword.control", "keyword.operator.new"], settings: { foreground: "#E0A85A" } },
    { scope: ["constant.numeric", "constant.language"], settings: { foreground: "#F8ECDE" } },
    { scope: ["entity.name.type", "support.type", "entity.name.tag", "support.class"], settings: { foreground: "#5C9BFF" } },
    { scope: ["entity.name.function", "support.function"], settings: { foreground: "#E8CFA8" } },
    { scope: ["entity.other.attribute-name"], settings: { foreground: "#D9B98C" } },
  ],
};

const light = {
  name: "dgm-light",
  type: "light",
  colors: {
    "editor.background": "#FEFAF4",
    "editor.foreground": "#2B2118",
    "editorLineNumber.foreground": "#A89886",
    "editorLineNumber.activeForeground": "#6E5D4E",
    "editor.selectionBackground": "#005AED33",
  },
  tokenColors: [
    { scope: ["comment", "punctuation.definition.comment"], settings: { foreground: "#8C7C6B", fontStyle: "italic" } },
    { scope: ["string", "string.quoted", "string.template"], settings: { foreground: "#3E6B1F" } },
    { scope: ["keyword", "storage", "storage.type", "keyword.control", "keyword.operator.new"], settings: { foreground: "#9A5B12" } },
    { scope: ["entity.name.type", "support.type", "entity.name.tag", "support.class"], settings: { foreground: "#004BD0" } },
    { scope: ["entity.name.function", "support.function"], settings: { foreground: "#6B4A1F" } },
    { scope: ["entity.other.attribute-name"], settings: { foreground: "#7A5A2E" } },
  ],
};

registerCustomTheme("dgm-dark", async () => dark as never);
registerCustomTheme("dgm-light", async () => light as never);

export const diffThemes = { dark: "dgm-dark", light: "dgm-light" } as const;

export function diffThemeType(resolved: string | undefined): "dark" | "light" {
  return resolved === "light" ? "light" : "dark";
}
