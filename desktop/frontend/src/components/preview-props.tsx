import { createContext, useContext, useEffect, useState } from "react";
import { Circle, Plus, RotateCcw, Square, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Checkbox } from "@/components/ui/checkbox";
import { choiceKey, clearGeneratedEnumChoices, type ChoiceValue, type InputPath, type RenderOutcome } from "@/lib/preview-inputs";

export type Shape = {
  kind: string;
  text?: string;
  nullable?: boolean;
  optional?: boolean;
  options?: (string | number)[];
  of?: Shape;
  keys?: string[] | null;
  value?: Shape;
  fields?: { name: string; optional: boolean; shape: Shape }[];
};
export type PropInfo = {
  name: string;
  types: string[];
  required: boolean;
  default?: unknown;
  type?: string;
  options?: (string | number)[];
  shape?: Shape;
  sample?: unknown;
};
export type PropSchema = { props: PropInfo[]; events: string[] };
export type PreviewStep = { action: "click"; label: string; target: { tag: string; name: string; src?: string; nth: number } };
export type PreviewCase = { name: string; route?: string; props?: Record<string, unknown>; fill?: boolean; steps?: PreviewStep[] };

export const shapeOfProp = (p: PropInfo): Shape => {
  if (p.shape) return p.shape;
  if (p.options?.length) return { kind: "enum", options: p.options };
  const t = p.types.filter((x) => x !== "any");
  const one: Record<string, string> = { Boolean: "boolean", String: "string", Number: "number", Function: "function", Array: "array", Object: "unknown" };
  return { kind: t.length === 1 ? (one[t[0]] ?? "unknown") : "unknown", ...(t[0] === "Array" ? { of: { kind: "unknown" } } : {}) };
};

export function sampleOf(shape: Shape | undefined, depth = 0): unknown {
  if (!shape || depth > 6) return undefined;
  if (shape.nullable) return null;
  switch (shape.kind) {
    case "string":
    case "node":
      return "Sample text";
    case "number":
      return 0;
    case "boolean":
      return false;
    case "enum":
      return shape.options?.[0];
    case "array":
      return [];
    case "record":
      return {};
    case "object": {
      const out: Record<string, unknown> = {};
      for (const f of shape.fields ?? []) {
        if (f.optional) continue;
        const v = sampleOf(f.shape, depth + 1);
        if (v !== undefined) out[f.name] = v;
      }
      return out;
    }
    default:
      return undefined;
  }
}

const nonNull = (s: Shape): Shape => ({ ...s, nullable: false });
const isObj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const complex = (s: Shape) => s.kind === "object" || s.kind === "array" || s.kind === "record";
const input = "bg-background h-7 w-full min-w-0 rounded-md border px-2";
const link = "text-muted-foreground hover:text-foreground text-[11px] underline-offset-2 hover:underline";
export const PreviewFieldsOnly = createContext(false);
export const PreviewChoiceOutcomes = createContext<ReadonlyMap<string, RenderOutcome> | undefined>(undefined);

function JsonField({ value, onChange, label, loose }: { value: unknown; onChange: (v: unknown) => void; label: string; loose: boolean }) {
  const [text, setText] = useState(() => (value === undefined ? "" : JSON.stringify(value, null, 2)));
  const [error, setError] = useState("");
  useEffect(() => {
    setText(value === undefined ? "" : JSON.stringify(value, null, 2));
    setError("");
  }, [value]);
  return (
    <div className="grid gap-1">
      <textarea
        aria-label={label}
        value={text}
        spellCheck={false}
        rows={Math.min(12, Math.max(2, text.split("\n").length))}
        onChange={(e) => setText(e.target.value)}
        onBlur={() => {
          if (text.trim() === "") return onChange(undefined);
          try {
            onChange(JSON.parse(text));
            setError("");
          } catch {
            if (loose && !/^\s*[[{"]/.test(text)) {
              onChange(text);
              setError("");
            } else {
              setError("Not valid JSON. Write text in quotes (\"text\"), or a number, true/false, [list] or {object}.");
            }
          }
        }}
        className="bg-background w-full rounded-md border px-2 py-1 font-mono text-[11px]"
      />
      {error && <span className="text-destructive text-[11px]">{error}</span>}
    </div>
  );
}

// Editor is the control for one value of a shape. Unset values show as
// empty controls; complex ones get a button to start from a sample.
function Editor({ shape, value, onChange, label, placeholder, path }: {
  shape: Shape; value: unknown; onChange: (v: unknown) => void; label: string; placeholder?: string; path: InputPath;
}) {
  const [asJson, setAsJson] = useState(false);
  const fieldsOnly = useContext(PreviewFieldsOnly);
  const outcomes = useContext(PreviewChoiceOutcomes);
  const choiceLabel = (option: ChoiceValue, text = String(option)) => {
    const outcome = outcomes?.get(choiceKey(path, option));
    if (outcome === "blank") return `${text} · Blank preview`;
    if (outcome === "renders") return `${text} · Renders`;
    if (outcome === "error") return `${text} · Render error`;
    if (outcome === "unknown") return `${text} · Could not check`;
    return text;
  };
  const editorSample = (next: Shape) => {
    const sample = sampleOf(next);
    return fieldsOnly ? clearGeneratedEnumChoices(next, sample) : sample;
  };
  if (value === null && shape.nullable && !(fieldsOnly && (shape.kind === "enum" || shape.kind === "boolean"))) {
    return (
      <div className="flex items-center gap-2 text-[11px]">
        <span className="text-muted-foreground font-mono">null</span>
        <button type="button" className={link} onClick={() => {
          const sample = editorSample(nonNull(shape));
          onChange(fieldsOnly && shape.kind === "enum" ? sample : sample ?? "");
        }}>
          Set a value
        </button>
      </div>
    );
  }
  switch (shape.kind) {
    case "function":
      return <span className="text-muted-foreground text-[11px]">A function; calls show under Events.</span>;
    case "boolean":
      if (fieldsOnly) {
        return (
          <select aria-label={label} value={value === undefined ? "" : String(value)} className={input}
            onChange={(e) => onChange(e.target.value === "" ? undefined : e.target.value === "null" ? null : e.target.value === "true")}>
            <option value="">{shape.optional ? choiceLabel(undefined, "Use default") : "Select a value"}</option>
            <option value="true">{choiceLabel(true, "True")}</option>
            <option value="false">{choiceLabel(false, "False")}</option>
            {shape.nullable && <option value="null">{choiceLabel(null)}</option>}
          </select>
        );
      }
      return <Checkbox aria-label={label} checked={value === true} onCheckedChange={(v) => onChange(v === true)} />;
    case "enum": {
      const opts = shape.options ?? [];
      const at = opts.findIndex((o) => o === value);
      return (
        <select
          aria-label={label}
          value={value === null ? "null" : at >= 0 ? String(at) : ""}
          onChange={(e) => onChange(e.target.value === "" ? undefined : e.target.value === "null" ? null : opts[Number(e.target.value)])}
          className="bg-background h-7 w-full rounded-md border px-1.5"
        >
          <option value="">{fieldsOnly && shape.optional
            ? choiceLabel(undefined, placeholder ?? "Use default")
            : placeholder ?? (fieldsOnly ? "Select a value" : "not set")}</option>
          {opts.map((o, i) => (
            <option key={i} value={i}>
              {choiceLabel(o)}
            </option>
          ))}
          {shape.nullable && <option value="null">{choiceLabel(null)}</option>}
        </select>
      );
    }
    case "string":
    case "node":
    case "number": {
      const literalText = fieldsOnly && shape.kind === "string";
      return (
        <input
          aria-label={label}
          type={shape.kind === "number" ? "number" : "text"}
          step={shape.kind === "number" ? "any" : undefined}
          autoCapitalize={literalText ? "none" : undefined}
          autoCorrect={literalText ? "off" : undefined}
          spellCheck={literalText ? false : undefined}
          value={value === undefined ? "" : String(value)}
          placeholder={placeholder}
          onChange={(e) => onChange(e.target.value === "" ? undefined : shape.kind === "number" ? Number(e.target.value) : e.target.value)}
          className={input}
        />
      );
    }
  }
  if (!complex(shape)) return fieldsOnly
    ? <span className="text-muted-foreground text-xs">Could not resolve the type for this field.</span>
    : <JsonField label={label} value={value} onChange={onChange} loose />;
  if (value === undefined && (!fieldsOnly || shape.optional)) {
    return (
      <div className="flex items-center gap-2 text-[11px]">
        <span className="text-muted-foreground">{placeholder ?? "not set"}</span>
        <button type="button" className={link} onClick={() => onChange(editorSample(nonNull(shape)))}>
          Fill in
        </button>
      </div>
    );
  }
  const toggle = (
    <button type="button" className={link} onClick={() => setAsJson((v) => !v)}>
      {asJson ? "Edit as fields" : "Edit as JSON"}
    </button>
  );
  if (asJson) {
    return (
      <div className="grid gap-1">
        <JsonField label={label} value={value} onChange={onChange} loose={false} />
        <div>{toggle}</div>
      </div>
    );
  }
  let body;
  if (shape.kind === "object") {
    const obj = isObj(value) ? value : {};
    body = (shape.fields ?? []).map((f) => (
      <Row
        key={f.name}
        name={f.name}
        path={[...path, f.name]}
        shape={f.shape}
        optional={f.optional}
        value={obj[f.name]}
        onChange={(v) => {
          const next = { ...obj };
          if (v === undefined) delete next[f.name];
          else next[f.name] = v;
          onChange(next);
        }}
      />
    ));
  } else if (shape.kind === "array") {
    const list = Array.isArray(value) ? value : [];
    const of = shape.of ?? { kind: "unknown" };
    body = (
      <>
        {list.map((item, i) => (
          <div key={i} className="flex items-start gap-1.5">
            <span className="text-muted-foreground w-4 pt-1.5 text-right font-mono text-[10px]">{i}</span>
            <div className="min-w-0 flex-1">
              <Editor shape={of} value={item} label={`${label} ${i}`} path={[...path, i]} onChange={(v) => onChange(list.map((x, j) => (j === i ? v : x)))} />
            </div>
            <button type="button" aria-label={`Remove item ${i}`} className="text-muted-foreground hover:text-foreground pt-1.5" onClick={() => onChange(list.filter((_, j) => j !== i))}>
              <X className="size-3" />
            </button>
          </div>
        ))}
        <div>
          <button type="button" className={link} onClick={() => onChange([...list, editorSample(of) ?? (of.kind === "unknown" ? "" : undefined)])}>
            + Add item
          </button>
        </div>
      </>
    );
  } else {
    const rec = isObj(value) ? value : {};
    const vs = shape.value ?? { kind: "unknown" };
    const set = (k: string, v: unknown) => {
      const next = { ...rec };
      if (v === undefined) delete next[k];
      else next[k] = v;
      onChange(next);
    };
    body = shape.keys ? (
      shape.keys.map((k) => <Row key={k} name={k} path={[...path, k]} shape={vs} optional value={rec[k]} onChange={(v) => set(k, v)} />)
    ) : (
      <>
        {Object.entries(rec).map(([k, v]) => (
          <div key={k} className="flex items-start gap-1.5">
            <input
              aria-label={`${label} key`}
              defaultValue={k}
              onBlur={(e) => {
                const nk = e.target.value.trim();
                if (!nk || nk === k || nk in rec) return;
                const next: Record<string, unknown> = {};
                for (const [a, b] of Object.entries(rec)) next[a === k ? nk : a] = b;
                onChange(next);
              }}
              className={`${input} w-24 flex-none font-mono`}
            />
            <div className="min-w-0 flex-1">
              <Editor shape={vs} value={v} label={`${label} ${k}`} path={[...path, k]} onChange={(nv) => set(k, nv)} />
            </div>
            <button type="button" aria-label={`Remove ${k}`} className="text-muted-foreground hover:text-foreground pt-1.5" onClick={() => set(k, undefined)}>
              <X className="size-3" />
            </button>
          </div>
        ))}
        <div>
          <button
            type="button"
            className={link}
            onClick={() => {
              let n = 1;
              while (`key${n}` in rec) n++;
              const sample = editorSample(vs);
              onChange({ ...rec, [`key${n}`]: fieldsOnly && vs.kind === "enum" ? sample : sample ?? "" });
            }}
          >
            + Add entry
          </button>
        </div>
      </>
    );
  }
  return (
    <div className="grid gap-1.5">
      <div role="group" aria-label={label} className="grid gap-2 border-l pl-2.5">{body}</div>
      {!fieldsOnly && <div>{toggle}</div>}
    </div>
  );
}

// Row is a labelled value inside an object or record.
function Row({ name, path, shape, optional, value, onChange }: {
  name: string; path: InputPath; shape: Shape; optional: boolean; value: unknown; onChange: (v: unknown) => void;
}) {
  if (["string", "number", "enum", "node"].includes(shape.kind) && !(shape.nullable && value === null)) {
    return (
      <label className="grid grid-cols-[minmax(4rem,auto)_1fr] items-center gap-2 text-xs">
        <span className="flex min-w-0 items-center gap-1">
          <code className="truncate">{name}</code>
          {shape.nullable && value !== undefined && (
            <button type="button" className={link} title="Set to null" onClick={(e) => (e.preventDefault(), onChange(null))}>
              null
            </button>
          )}
        </span>
        <Editor shape={optional ? { ...shape, optional } : shape} value={value} onChange={onChange} label={name} path={path} placeholder={optional ? "optional" : undefined} />
      </label>
    );
  }
  const inline = shape.kind === "boolean";
  return (
    <div className={inline ? "flex items-center gap-2 text-xs" : "grid gap-1 text-xs"}>
      {inline && <Editor shape={optional ? { ...shape, optional } : shape} value={value} onChange={onChange} label={name} path={path} />}
      <span className="flex min-w-0 items-center gap-1.5">
        <code className="truncate">{name}</code>
        {optional && <span className="text-muted-foreground text-[10px]">optional</span>}
        {shape.nullable && value !== null && value !== undefined && (
          <button type="button" className={`${link} ml-auto`} onClick={() => onChange(null)}>
            Set to null
          </button>
        )}
      </span>
      {!inline && <Editor shape={optional ? { ...shape, optional } : shape} value={value} onChange={onChange} label={name} path={path} />}
    </div>
  );
}

export function Field({ p, value, set, onlyIn }: { p: PropInfo; value: unknown; set: (v: unknown) => void; onlyIn?: "old" | "new" }) {
  const fieldsOnly = useContext(PreviewFieldsOnly);
  const propShape = shapeOfProp(p);
  const shape = fieldsOnly && (!p.required || p.default !== undefined) ? { ...propShape, optional: true } : propShape;
  const unset = value === undefined;
  const usesSample = !fieldsOnly && unset && p.default === undefined && p.sample !== undefined;
  const shown = usesSample ? p.sample : value;
  const placeholder = p.default !== undefined ? `default: ${JSON.stringify(p.default)}` : undefined;
  const inline = shape.kind === "boolean";
  const label = (
    <span className="flex min-w-0 items-center gap-1.5">
      <code className="shrink-0 font-medium">{p.name}</code>
      <span className="text-muted-foreground truncate font-mono text-[11px]" title={p.type}>
        {p.type ?? (p.types.includes("any") ? "type unknown" : p.types.join(" | "))}
      </span>
      {p.required && <Badge variant="secondary" className="h-4 px-1 text-[10px]">required</Badge>}
      {usesSample && <Badge variant="outline" className="h-4 px-1 text-[10px]" title="A value of the right type, used until you change it">sample</Badge>}
      {onlyIn && <Badge variant="outline" className="h-4 px-1 text-[10px]">{onlyIn} only</Badge>}
      <span className="ml-auto flex items-center gap-2">
        {shape.nullable && shown !== null && shown !== undefined && (
          <button type="button" className={link} onClick={() => set(null)}>
            Set to null
          </button>
        )}
        {!fieldsOnly && !unset && (
          <button type="button" className="text-muted-foreground hover:text-foreground" title={p.default !== undefined ? "Back to the component's default" : "Back to the sample value"} onClick={() => set(undefined)}>
            <RotateCcw className="size-3" />
          </button>
        )}
      </span>
    </span>
  );
  return (
    <div className={inline ? "flex items-center gap-2 text-xs" : "grid gap-1 text-xs"}>
      {inline && <Editor shape={shape} value={shown} onChange={set} label={p.name} path={[p.name]} />}
      {label}
      {!inline && <Editor shape={shape} value={shown} onChange={set} label={p.name} path={[p.name]} placeholder={placeholder} />}
    </div>
  );
}

export function PropsPanel({
  schema,
  oldSchema,
  cases,
  current,
  onCurrent,
  onChange,
  events,
  routes,
  recording,
  onRecording,
}: {
  schema: PropSchema | null;
  oldSchema: PropSchema | null;
  cases: PreviewCase[];
  current: string;
  onCurrent: (name: string) => void;
  onChange: (cases: PreviewCase[], live: boolean) => void;
  events: string[];
  routes: string[];
  recording: boolean;
  onRecording: (on: boolean) => void;
}) {
  const c = cases.find((x) => x.name === current) ?? cases[0];
  const [route, setRoute] = useState(c?.route ?? "");
  const [name, setName] = useState(c?.name ?? "");
  useEffect(() => {
    setRoute(c?.route ?? "");
    setName(c?.name ?? "");
  }, [c?.name, c?.route]);
  if (!c) return null;

  const update = (next: PreviewCase, live: boolean) => onChange(cases.map((x) => (x.name === c.name ? next : x)), live);
  const setProp = (k: string, v: unknown) => {
    const props = { ...(c.props ?? {}) };
    if (v === undefined) delete props[k];
    else props[k] = v;
    update({ ...c, props }, true);
  };

  const newNames = new Set(schema?.props.map((p) => p.name) ?? []);
  const oldNames = new Set(oldSchema?.props.map((p) => p.name) ?? []);
  const all = [...(schema?.props ?? []), ...(oldSchema?.props.filter((p) => !newNames.has(p.name)) ?? [])];

  return (
    <section className="grid min-w-0 grid-cols-1 gap-2">
      <div className="flex items-center gap-2">
        <h3 className="font-medium">Props</h3>
        <span className="text-muted-foreground text-xs">the same for old and new</span>
        <Button
          size="sm"
          variant="ghost"
          className="ml-auto h-6 text-xs"
          onClick={() => {
            let n = 2;
            while (cases.some((x) => x.name === `case ${n}`)) n++;
            const added = { name: `case ${n}`, route: c.route, props: { ...(c.props ?? {}) } };
            onChange([...cases, added], false);
            onCurrent(added.name);
          }}
        >
          <Plus /> Case
        </Button>
        {cases.length > 1 && (
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label={`Delete case ${c.name}`}
            onClick={() => {
              const rest = cases.filter((x) => x.name !== c.name);
              onChange(rest, false);
              onCurrent(rest[0].name);
            }}
          >
            <Trash2 />
          </Button>
        )}
      </div>
      <div className="grid grid-cols-2 gap-2 text-xs">
        <label className="grid gap-1">
          <span className="text-muted-foreground">Case name</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            onBlur={() => {
              const n = name.trim();
              if (!n || n === c.name || cases.some((x) => x.name === n)) return setName(c.name);
              onChange(cases.map((x) => (x.name === c.name ? { ...x, name: n } : x)), false);
              onCurrent(n);
            }}
            className="bg-background h-7 rounded-md border px-2"
          />
        </label>
        <label className="grid gap-1">
          <span className="text-muted-foreground">Route</span>
          <input
            value={route}
            placeholder="/"
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
            list={routes.length ? "pv-routes" : undefined}
            onChange={(e) => setRoute(e.target.value)}
            onBlur={() => {
              const r = route.trim();
              if (r && !r.startsWith("/")) return setRoute(c.route ?? "");
              if (r !== (c.route ?? "")) update({ ...c, route: r || undefined }, false);
            }}
            onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
            className="bg-background h-7 rounded-md border px-2 font-mono"
          />
          {routes.length > 0 && (
            <datalist id="pv-routes">
              {routes.map((r) => (
                <option key={r} value={r} />
              ))}
            </datalist>
          )}
        </label>
      </div>
      <label className="flex items-start gap-2 text-xs">
        <Checkbox className="mt-0.5" checked={!!c.fill} onCheckedChange={(v) => update({ ...c, fill: v === true || undefined }, false)} />
        <span className="grid gap-0.5">
          <span>Fill the frame's height</span>
          <span className="text-muted-foreground text-[11px]">For sidebars, pages and layouts that stretch to their parent in the app.</span>
        </span>
      </label>
      <StepsEditor
        steps={c.steps ?? []}
        recording={recording}
        onRecording={onRecording}
        onSteps={(steps) => update({ ...c, steps: steps.length ? steps : undefined }, false)}
      />
      {!schema ? (
        <p className="text-muted-foreground text-xs">The props show once the component has started.</p>
      ) : all.length === 0 ? (
        <p className="text-muted-foreground text-xs">This component takes no props.</p>
      ) : (
        <div className="grid gap-2.5">
          {all.map((p) => (
            <Field
              key={p.name}
              p={p}
              value={c.props?.[p.name]}
              set={(v) => setProp(p.name, v)}
              onlyIn={!newNames.has(p.name) ? "old" : oldSchema && !oldNames.has(p.name) ? "new" : undefined}
            />
          ))}
        </div>
      )}
      {events.length > 0 && (
        <details className="text-xs" open>
          <summary className="text-muted-foreground cursor-pointer">Events ({events.length})</summary>
          <ul className="mt-1 grid gap-0.5 font-mono text-[11px]">
            {events.slice(-8).map((e, i) => (
              <li key={i} className="truncate">
                {e}
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}

function StepsEditor({
  steps,
  recording,
  onRecording,
  onSteps,
}: {
  steps: PreviewStep[];
  recording: boolean;
  onRecording: (on: boolean) => void;
  onSteps: (steps: PreviewStep[]) => void;
}) {
  return (
    <div className="grid gap-1.5 text-xs">
      <div className="flex items-center gap-2">
        <span>Steps</span>
        {steps.length > 0 && <span className="text-muted-foreground">{steps.length}</span>}
        <Button variant={recording ? "secondary" : "outline"} size="sm" className="ml-auto h-6 text-xs" onClick={() => onRecording(!recording)}>
          {recording ? <Square className="fill-current" /> : <Circle className="text-danger fill-current" />}
          {recording ? "Stop recording" : "Record clicks"}
        </Button>
        {steps.length > 0 && !recording && (
          <Button variant="ghost" size="sm" className="h-6 text-xs" onClick={() => onSteps([])}>
            Clear
          </Button>
        )}
      </div>
      <p className="text-muted-foreground text-[11px]">
        {recording
          ? "Click in the new version to reach the state to preview and check, such as another tab or an open menu."
          : "Clicks that run after the component starts, so the preview and its accessibility check show the state they reach."}
      </p>
      {steps.length > 0 && (
        <ol className="grid gap-0.5">
          {steps.map((s, i) => (
            <li key={i} className="flex items-center gap-1.5">
              <span className="text-muted-foreground w-4 shrink-0 text-right">{i + 1}.</span>
              <span className="min-w-0 flex-1 truncate" title={s.target.src ? `${s.target.tag} · ${s.target.src}` : s.target.tag}>
                Click {s.label} <span className="text-muted-foreground">· {s.target.tag}</span>
              </span>
              {!recording && (
                <Button variant="ghost" size="icon-xs" aria-label={`Remove step ${i + 1}`} onClick={() => onSteps(steps.filter((_, j) => j !== i))}>
                  <X />
                </Button>
              )}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
