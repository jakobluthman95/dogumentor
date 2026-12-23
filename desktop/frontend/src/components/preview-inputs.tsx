import { useEffect, useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Field, PreviewChoiceOutcomes, PreviewFieldsOnly, sampleOf, shapeOfProp, type PreviewCase, type PropInfo } from "@/components/preview-props";
import { choiceKey, clearGeneratedEnumChoices, inputChoices, missingFields, resolveRoute, routeFields, withInputChoice, type RenderOutcome } from "@/lib/preview-inputs";
import { checkPreviewRendering } from "@/lib/preview-render-check";

const outcomeText: Record<RenderOutcome, string> = {
  renders: "The current inputs render.",
  blank: "The current inputs produce a blank preview.",
  error: "The current inputs produce a render error.",
  unknown: "Dogumentor could not check the current inputs.",
};

export function PreviewInputs({ previewCase, props, routes, page, width, height, onClose, onApply }: {
  previewCase: PreviewCase;
  props: PropInfo[];
  routes: string[];
  page: string;
  width: number;
  height: number;
  onClose: () => void;
  onApply: (next: PreviewCase) => void;
}) {
  const [values, setValues] = useState<Record<string, unknown>>(() => ({
    ...Object.fromEntries(props.filter((prop) => prop.required && prop.default === undefined).map((prop) => {
      const shape = shapeOfProp(prop);
      const sample = prop.sample === undefined && shape.kind === "object" ? sampleOf(shape) : prop.sample;
      return [prop.name, clearGeneratedEnumChoices(shape, sample)];
    })),
    ...previewCase.props,
  }));
  const [pattern, setPattern] = useState(!previewCase.route && routes.length === 1 ? routes[0] : "");
  const [path, setPath] = useState(previewCase.route ?? "");
  const [params, setParams] = useState<Record<string, string>>({});
  const parameters = routeFields(pattern);
  const required = props.filter((prop) => prop.required && prop.default === undefined);
  const additional = props.filter((prop) => !prop.required || prop.default !== undefined);
  const missing = required.flatMap((prop) => missingFields(shapeOfProp(prop), values[prop.name], prop.name));
  const route = pattern ? resolveRoute(pattern, params) : path.trim();
  const invalidRoute = route !== undefined && route !== "" && (!route.startsWith("/") || /^\/[\/\\]/.test(route) || route.includes("\\"));
  const checks = useMemo(() => {
    const groups = new Map<string, { props: Record<string, unknown>; keys: string[] }>();
    if (!page || route === undefined || invalidRoute) return groups;
    const add = (input: Record<string, unknown>, key: string) => {
      if (props.some((prop) => prop.required && prop.default === undefined
        && missingFields(shapeOfProp(prop), input[prop.name], prop.name).length > 0)) return;
      const signature = JSON.stringify(input);
      const group = groups.get(signature);
      if (group) group.keys.push(key);
      else groups.set(signature, { props: input, keys: [key] });
    };
    add(values, "current");
    for (const prop of props) {
      const shape = { ...shapeOfProp(prop), optional: !prop.required || prop.default !== undefined };
      for (const option of inputChoices(shape, values[prop.name], [prop.name])) {
        add(withInputChoice(values, option.path, option.value), choiceKey(option.path, option.value));
      }
    }
    return groups;
  }, [page, route, invalidRoute, props, values]);
  const [results, setResults] = useState<{ checks: typeof checks; outcomes: Map<string, RenderOutcome> }>();
  const outcomes = results?.checks === checks ? results.outcomes : undefined;
  const currentOutcome = outcomes?.get("current");
  const fill = previewCase.fill;
  useEffect(() => {
    if (route === undefined || !checks.size) return;
    const controller = new AbortController();
    const timer = window.setTimeout(async () => {
      const outcomes = new Map<string, RenderOutcome>();
      for (const check of checks.values()) {
        const outcome = await checkPreviewRendering({ page, route, width, height, props: check.props, fill, signal: controller.signal }).catch(() => "unknown" as const);
        if (controller.signal.aborted) return;
        for (const key of check.keys) outcomes.set(key, outcome);
        setResults({ checks, outcomes: new Map(outcomes) });
      }
    }, 350);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [checks, route, page, width, height, fill]);
  const checking = [...checks.values()].some((check) => check.keys.some((key) => !outcomes?.has(key)));
  const fields = (items: PropInfo[]) => items.map((p) => (
    <Field key={p.name} p={p} value={values[p.name]} set={(value) => setValues((prev) => ({ ...prev, [p.name]: value }))} />
  ));

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
      <DialogContent className="max-h-[80vh] overflow-y-auto sm:max-w-lg">
        <DialogTitle>Preview inputs</DialogTitle>
        <DialogDescription>Fill in the values this preview case should use, then render it again.</DialogDescription>
        <form className="grid gap-4" onSubmit={(event) => {
          event.preventDefault();
          if (!invalidRoute && route !== undefined && !missing.length) {
            onApply({ ...previewCase, route: route || undefined, props: values });
          }
        }}>
          <PreviewFieldsOnly.Provider value>
            <PreviewChoiceOutcomes.Provider value={outcomes}>
              {required.length > 0 && (
                <fieldset className="grid min-w-0 gap-3">
                  <legend className="mb-2 font-medium">Required props</legend>
                  {fields(required)}
                  {missing.length > 0 && <p className="text-muted-foreground text-xs">Still needed · {missing.join(", ")}</p>}
                </fieldset>
              )}
              {additional.length > 0 && (
                <details open={!required.length}>
                  <summary className="cursor-pointer font-medium">Other props</summary>
                  <div className="mt-2 grid gap-3">{fields(additional)}</div>
                </details>
              )}
            </PreviewChoiceOutcomes.Provider>
          </PreviewFieldsOnly.Provider>
          <fieldset className="grid gap-2">
            <legend className="mb-2 font-medium">Route</legend>
            {routes.length > 0 && (
              <select aria-label="Route pattern" className="bg-background h-8 rounded-md border px-2" value={pattern}
                onChange={(event) => { setPattern(event.target.value); setParams({}); }}>
                <option value="">Enter a route path</option>
                {routes.map((route) => <option key={route}>{route}</option>)}
              </select>
            )}
            {pattern ? parameters.map(({ name, optional }) => (
              <label key={name} className="grid gap-1 text-xs">
                <span>{name}{optional ? " (optional)" : ""}</span>
                <input
                  required={!optional}
                  value={params[name] ?? ""}
                  autoCapitalize="none"
                  autoCorrect="off"
                  spellCheck={false}
                  onChange={(event) => setParams((prev) => ({ ...prev, [name]: event.target.value }))}
                  className="bg-background h-8 rounded-md border px-2"
                />
              </label>
            )) : (
              <input
                aria-label="Route path"
                value={path}
                placeholder="/"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                onChange={(event) => setPath(event.target.value)}
                className="bg-background h-8 rounded-md border px-2 font-mono"
              />
            )}
            {invalidRoute && <p className="text-destructive text-xs">Enter a path starting with a single slash.</p>}
          </fieldset>
          {page && (
            <div className="text-muted-foreground grid gap-1 text-xs" aria-live="polite">
              <p>Choice results use the other inputs, route, and current preview width ({width} px).</p>
              {currentOutcome && <p>{outcomeText[currentOutcome]}</p>}
              {checking && <p>Checking which inputs render…</p>}
              {!checks.size && <p>Fill in the route and remaining required inputs to check rendering.</p>}
            </div>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
            <Button type="submit" disabled={invalidRoute || route === undefined || missing.length > 0}>Render preview</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
