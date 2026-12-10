import * as monaco from "monaco-editor/editor/editor.api";

monaco.editor.defineTheme("dgm-dark", {
  base: "vs-dark",
  inherit: true,
  rules: [
    { token: "comment", foreground: "8C7C6B", fontStyle: "italic" },
    { token: "string", foreground: "C9D9A8" },
    { token: "keyword", foreground: "E0A85A" },
    { token: "number", foreground: "F8ECDE" },
    { token: "type", foreground: "5C9BFF" },
  ],
  colors: {
    "editor.background": "#17130F",
    "editor.foreground": "#F3EBDF",
    "editorLineNumber.foreground": "#6E5D4E",
    "editorLineNumber.activeForeground": "#A89886",
    "editor.lineHighlightBackground": "#1F1A15",
    "editor.selectionBackground": "#005AED55",
    "editorGutter.background": "#17130F",
    "diffEditor.insertedTextBackground": "#8DB86A2E",
    "diffEditor.removedTextBackground": "#FF7A522E",
    "diffEditor.insertedLineBackground": "#8DB86A1A",
    "diffEditor.removedLineBackground": "#FF7A521A",
    "diffEditorGutter.insertedLineBackground": "#8DB86A2A",
    "diffEditorGutter.removedLineBackground": "#FF7A522A",
    "diffEditor.unchangedRegionBackground": "#1F1A15",
    "diffEditor.unchangedRegionForeground": "#A89886",
    "scrollbarSlider.background": "#3A302888",
    "scrollbarSlider.hoverBackground": "#3A3028CC",
  },
});

monaco.editor.defineTheme("dgm-light", {
  base: "vs",
  inherit: true,
  rules: [
    { token: "comment", foreground: "8C7C6B", fontStyle: "italic" },
    { token: "string", foreground: "3E6B1F" },
    { token: "keyword", foreground: "9A5B12" },
    { token: "type", foreground: "004BD0" },
  ],
  colors: {
    "editor.background": "#FEFAF4",
    "editor.foreground": "#2B2118",
    "editorLineNumber.foreground": "#A89886",
    "editorLineNumber.activeForeground": "#6E5D4E",
    "editor.lineHighlightBackground": "#F8ECDE",
    "editor.selectionBackground": "#005AED33",
    "editorGutter.background": "#FEFAF4",
    "diffEditor.insertedTextBackground": "#507D2A26",
    "diffEditor.removedTextBackground": "#CC300022",
    "diffEditor.insertedLineBackground": "#507D2A14",
    "diffEditor.removedLineBackground": "#CC300012",
    "diffEditor.unchangedRegionBackground": "#F5EDE1",
    "diffEditor.unchangedRegionForeground": "#6E5D4E",
  },
});

export function editorTheme(resolved: string | undefined) {
  return resolved === "light" ? "dgm-light" : "dgm-dark";
}
