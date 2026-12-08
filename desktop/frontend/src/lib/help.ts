export type HelpTarget = { topic: string; anchor?: string };

const eventName = "dgm:help";

/** Opens a guide in the Help view, from anywhere in the app. */
export function openHelp(topic: string, anchor?: string) {
  window.dispatchEvent(new CustomEvent<HelpTarget>(eventName, { detail: { topic, anchor } }));
}

export function onOpenHelp(fn: (t: HelpTarget) => void): () => void {
  const listener = (e: Event) => fn((e as CustomEvent<HelpTarget>).detail);
  window.addEventListener(eventName, listener);
  return () => window.removeEventListener(eventName, listener);
}
