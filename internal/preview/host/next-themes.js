import { createElement, useLayoutEffect, useState, useSyncExternalStore } from "react";
import { ThemeProvider as AppThemeProvider, useTheme } from "next-themes";

export * from "next-themes";

function SyncTheme({ theme, storageKey }) {
  const { theme: current, setTheme } = useTheme();
  useLayoutEffect(() => {
    if (current === theme) return;
    setTheme(theme);
    // Keep the selection in this preview's React state only.
    try { localStorage.removeItem(storageKey); } catch {}
  }, [current, setTheme, storageKey, theme]);
  return null;
}

export function ThemeProvider({ children, ...props }) {
  const preview = window.__pvTheme;
  const override = useSyncExternalStore(preview.subscribe, preview.get);
  const [storageKey] = useState(() => `dgm-pv-theme:${crypto.randomUUID()}`);
  const appDefault = props.defaultTheme ?? (props.enableSystem === false ? "light" : "system");
  const forcedTheme = override ?? props.forcedTheme;
  useLayoutEffect(preview.useProvider, [preview]);
  return createElement(
    AppThemeProvider,
    { ...props, storageKey, defaultTheme: forcedTheme ?? appDefault, forcedTheme },
    createElement(SyncTheme, { theme: forcedTheme ?? appDefault, storageKey }),
    children,
  );
}
