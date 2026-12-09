import { buildTree, type TreeNode } from "./tree.ts";

/** A folder tree of changed paths, with single-child folders merged ("apps/web-app/pages"). */
export function codeTree(paths: string[]): TreeNode[] {
  const nodes = buildTree(paths.map((rel) => ({ rel }) as never));
  const compact = (n: TreeNode): TreeNode => {
    if (!n.children) return n;
    let node = n;
    while (node.children && node.children.length === 1 && node.children[0].children) {
      const only = node.children[0];
      node = { name: `${node.name}/${only.name}`, path: only.path, children: only.children };
    }
    return { ...node, children: node.children!.map(compact) };
  };
  return nodes.map(compact);
}
