import { Fragment } from "react";
import { SelectGroup, SelectItem, SelectLabel } from "@/components/ui/select";
import type { Target } from "@/lib/api";

export function TargetName({ target }: { target: Target }) {
  return (
    <span className="flex min-w-0 items-baseline gap-1.5">
      <span className="truncate">{target.label}</span>
      {target.detail && <span className="text-muted-foreground shrink-0 text-xs">{target.detail.split(" · ")[0]}</span>}
    </span>
  );
}

export function TargetText({ target, mayBeAuthor }: { target: Target; mayBeAuthor?: boolean }) {
  return (
    <span className="grid min-w-0 text-left">
      <span className="truncate" title={target.label}>
        {target.label}
      </span>
      {target.detail && <span className="text-muted-foreground truncate text-xs">{target.detail}</span>}
      {mayBeAuthor && <span className="text-warning text-xs">May have written these changes</span>}
    </span>
  );
}

// TargetOptions lists where a request can go, with the agents that are open
// now before earlier sessions. With project, its own sessions come first in a
// group of their own.
export function TargetOptions({
  targets,
  authors,
  anyValue,
  project,
}: {
  targets: Target[];
  authors?: string[];
  anyValue?: string;
  project?: { name: string; ids: string[] };
}) {
  const any = targets.filter((t) => !t.id);
  const groups = [
    { label: `Open now in ${project?.name}`, items: targets.filter((t) => t.id && t.running && project?.ids.includes(t.id)) },
    { label: project ? "Open now in other projects" : "Open now", items: targets.filter((t) => t.id && t.running && !project?.ids.includes(t.id)) },
    { label: "Earlier sessions", items: targets.filter((t) => t.id && !t.running) },
  ];
  return (
    <>
      {anyValue &&
        any.map((t) => (
          <SelectItem key={anyValue} value={anyValue}>
            {t.label}
          </SelectItem>
        ))}
      {groups.map((g) => (
        <Fragment key={g.label}>
          {g.items.length > 0 && (
            <SelectGroup>
              <SelectLabel>{g.label}</SelectLabel>
              {g.items.map((t) => (
                <SelectItem key={t.id} value={t.id} textValue={t.label}>
                  <TargetText target={t} mayBeAuthor={authors?.includes(t.id)} />
                </SelectItem>
              ))}
            </SelectGroup>
          )}
        </Fragment>
      ))}
    </>
  );
}
