import type { DocFile } from "./api";

export type TreeNode = {
  name: string;
  path: string;
  children?: TreeNode[];
};

export function buildTree(files: DocFile[]): TreeNode[] {
  const root: TreeNode = { name: "", path: "", children: [] };
  for (const file of files) {
    const parts = file.rel.split("/");
    let node = root;
    parts.forEach((part, i) => {
      const path = parts.slice(0, i + 1).join("/");
      if (i === parts.length - 1) {
        node.children!.push({ name: part, path });
        return;
      }
      let child = node.children!.find((c) => c.children && c.name === part);
      if (!child) {
        child = { name: part, path, children: [] };
        node.children!.push(child);
      }
      node = child;
    });
  }
  const sort = (nodes: TreeNode[]) => {
    nodes.sort((a, b) => {
      if (!!a.children !== !!b.children) return a.children ? -1 : 1;
      return a.name.localeCompare(b.name);
    });
    nodes.forEach((n) => n.children && sort(n.children));
  };
  sort(root.children!);
  return root.children!;
}

export function resolveRel(fromRel: string, href: string): string {
  const parts = fromRel.split("/").slice(0, -1);
  for (const seg of decodeURIComponent(href).split("/")) {
    if (seg === "" || seg === ".") continue;
    if (seg === "..") parts.pop();
    else parts.push(seg);
  }
  return parts.join("/");
}
