/** "*auth-client*" is shown as "auth-client"; other patterns are shown as written. */
export function patternToText(pattern: string): string {
  const inner = pattern.slice(1, -1);
  return pattern.length > 2 && pattern.startsWith("*") && pattern.endsWith("*") && !/[*?[\]]/.test(inner) ? inner : pattern;
}

/** Plain text means "contains"; text with *, ? or [ is used as a pattern. */
export function textToPattern(text: string): string {
  const t = text.trim();
  return /[*?[]/.test(t) ? t : `*${t}*`;
}
