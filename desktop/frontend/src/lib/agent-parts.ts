import type { AgentStatus } from "@/lib/api";

export type Tone = "ok" | "warn" | "off" | "info";

export const parts: { key: "instructions" | "tools" | "planHook" | "delivery"; label: string }[] = [
  { key: "instructions", label: "Instructions" },
  { key: "tools", label: "Tools" },
  { key: "planHook", label: "Plans" },
  { key: "delivery", label: "Reviews" },
];

export function describePart(part: string, state: string): { tone: Tone; text: string } {
  switch (part) {
    case "instructions":
      return (
        {
          ok: { tone: "ok", text: "The skill tells the agent how to use Dogumentor" },
          missing: { tone: "off", text: "The skill isn't installed yet" },
          update: { tone: "warn", text: "The skill is older or was changed; Connect shows the difference" },
          manual: { tone: "info", text: "Added by hand in the agent (Connect shows how)" },
        } as Record<string, { tone: Tone; text: string }>
      )[state] ?? { tone: "info", text: "Not available" };
    case "tools":
      return (
        {
          ok: { tone: "ok", text: "Has Dogumentor's tools (reviews, finding and writing docs)" },
          missing: { tone: "off", text: "Doesn't have Dogumentor's tools yet" },
          update: { tone: "warn", text: "Has a different Dogumentor entry" },
          manual: { tone: "info", text: "Added by hand in the agent (Connect shows how)" },
        } as Record<string, { tone: Tone; text: string }>
      )[state] ?? { tone: "info", text: "Not available" };
    case "planHook":
      return (
        {
          ok: { tone: "ok", text: "Plans open in this app by themselves" },
          pending: { tone: "warn", text: "Set up, but plans still show in the agent; Connect turns it on" },
          missing: { tone: "off", text: "Plans can open here by themselves once connected" },
          other: { tone: "warn", text: "Another tool handles plans; Take over lets Dogumentor do it" },
          update: { tone: "warn", text: "Needs an update" },
          manual: { tone: "info", text: "Set up by hand" },
          none: { tone: "info", text: "The agent sends plans with review_plan; it has no hook to do it by itself" },
        } as Record<string, { tone: Tone; text: string }>
      )[state] ?? { tone: "info", text: state };
    default:
      return (
        {
          ok: { tone: "ok", text: "Reviews you send arrive in the agent by themselves" },
          missing: { tone: "off", text: "Reviews can arrive by themselves once connected" },
          update: { tone: "warn", text: "Needs an update" },
          approve: { tone: "warn", text: "Set up, but waiting for you to approve the hooks in the agent" },
          notes: { tone: "info", text: "Reviews arrive when the agent next uses a Dogumentor tool" },
        } as Record<string, { tone: Tone; text: string }>
      )[state] ?? { tone: "info", text: state };
  }
}

export function needsAction(a: Pick<AgentStatus, "instructions" | "tools" | "planHook" | "delivery">) {
  return [a.instructions, a.tools].some((s) => s === "missing" || s === "update") ||
    [a.planHook, a.delivery].some((s) => s === "missing" || s === "pending" || s === "update");
}

