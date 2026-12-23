import { createRequire } from "node:module";
import { writeFileSync } from "node:fs";

const require = createRequire(import.meta.url);
const axe = require("axe-core");
const impact = Object.fromEntries(axe._audit.rules.map((r) => [r.id, r.impact]));
const keep = (t) => /^wcag2(1|2)?(a|aa|aaa)$/.test(t) || ["best-practice", "experimental", "deprecated"].includes(t) || t.startsWith("cat.");
const rules = axe
  .getRules()
  .map((r) => ({
    id: r.ruleId,
    help: r.help,
    description: r.description,
    impact: impact[r.ruleId] ?? "moderate",
    tags: r.tags.filter(keep),
    url: r.helpUrl.replace(/\?.*$/, ""),
  }))
  .sort((a, b) => a.id.localeCompare(b.id));
writeFileSync(new URL("../src/lib/axe-rules.json", import.meta.url), JSON.stringify({ version: axe.version, rules }, null, 1) + "\n");
console.log(`axe-core ${axe.version}: ${rules.length} rules`);
