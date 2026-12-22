import { useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage, ReviewService, type DocFile, type SubmitResult, type Target } from "@/lib/api";

export function slug(name: string): string {
  return (
    name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "") || "board"
  );
}

function splitRef(ref: string): { folder: string; file: string } {
  const i = ref.lastIndexOf("/");
  return i < 0 ? { folder: "", file: ref } : { folder: ref.slice(0, i), file: ref.slice(i + 1) };
}

export function SaveBoardDialog({
  open,
  mode,
  name,
  current,
  folders,
  onOpenChange,
  onSave,
}: {
  open: boolean;
  mode: "save" | "rename";
  name: string;
  current: string;
  folders: string[];
  onOpenChange: (open: boolean) => void;
  onSave: (rel: string, title: string) => Promise<void>;
}) {
  const [title, setTitle] = useState("");
  const [folder, setFolder] = useState("");
  const [file, setFile] = useState("");
  const [fileTouched, setFileTouched] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    const t = name && name !== "Untitled board" ? name : "";
    setTitle(t);
    if (current) {
      const s = splitRef(current);
      setFolder(s.folder);
      setFile(s.file.replace(/\.excalidraw$/, ""));
      setFileTouched(true);
    } else {
      setFolder(folders[0] ?? "");
      setFile(t ? slug(t) : "");
      setFileTouched(false);
    }
  }, [open, name, current, folders]);

  const rel = `${folder.replace(/^\/+|\/+$/g, "")}${folder.trim() ? "/" : ""}${file.trim() || "board"}.excalidraw`;

  async function submit() {
    setBusy(true);
    try {
      await onSave(rel, title.trim());
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{mode === "save" ? "Save to the docs folder" : "Rename or move"}</DialogTitle>
          <DialogDescription>
            Boards go next to your docs, in the folder for their repo, so agents and docs can use them.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="board-title">Title</Label>
            <Input
              id="board-title"
              value={title}
              placeholder="Auth flow"
              onChange={(e) => {
                setTitle(e.target.value);
                if (!fileTouched) setFile(slug(e.target.value));
              }}
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="board-folder">Folder</Label>
            <Input id="board-folder" list="board-folders" value={folder} placeholder="my-repo" onChange={(e) => setFolder(e.target.value)} />
            <datalist id="board-folders">
              {folders.map((f) => (
                <option key={f} value={f} />
              ))}
            </datalist>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="board-file">File name</Label>
            <Input
              id="board-file"
              value={file}
              placeholder="ABC-1234-auth-flow"
              onChange={(e) => {
                setFile(e.target.value);
                setFileTouched(true);
              }}
            />
            <p className="text-muted-foreground text-xs">Saved as {rel}</p>
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={busy}>
            {busy && <Loader2 className="animate-spin" />}
            {mode === "save" ? "Save" : "Move"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function AddToDocDialog({
  open,
  docs,
  onOpenChange,
  onAdd,
}: {
  open: boolean;
  docs: DocFile[];
  onOpenChange: (open: boolean) => void;
  onAdd: (doc: string, format: "png" | "svg", confirmed: boolean) => Promise<{ image: string; added: boolean } | null>;
}) {
  const [doc, setDoc] = useState("");
  const [format, setFormat] = useState<"png" | "svg">("png");
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const known = useMemo(() => new Set(docs.map((d) => d.rel)), [docs]);

  useEffect(() => {
    if (open) setConfirm(false);
  }, [open]);

  async function submit(confirmed: boolean) {
    setBusy(true);
    try {
      const res = await onAdd(doc, format, confirmed);
      if (res) {
        toast.success(res.added ? `Added the board to ${doc}` : `Updated the board's image in ${doc}`, {
          description: "It's exported again whenever the board changes.",
        });
        onOpenChange(false);
      }
    } catch (err) {
      const msg = errorMessage(err);
      if (msg.includes("not-ours")) setConfirm(true);
      else toast.error(msg);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Add to a doc</DialogTitle>
          <DialogDescription>
            An image of the board goes in the folder named after the doc, and a line showing it goes at the end of the doc.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="board-doc">Doc</Label>
            <Input
              id="board-doc"
              list="board-docs"
              value={doc}
              placeholder="my-repo/ABC-1234-plan.md"
              onChange={(e) => {
                setDoc(e.target.value);
                setConfirm(false);
              }}
            />
            <datalist id="board-docs">
              {docs.map((d) => (
                <option key={d.rel} value={d.rel} />
              ))}
            </datalist>
          </div>
          <div className="grid gap-1.5">
            <Label>Format</Label>
            <RadioGroup value={format} onValueChange={(v) => setFormat(v as "png" | "svg")} className="flex gap-4">
              <label className="flex items-center gap-2 text-sm">
                <RadioGroupItem value="png" />
                PNG (works in Notion)
              </label>
              <label className="flex items-center gap-2 text-sm">
                <RadioGroupItem value="svg" />
                SVG
              </label>
            </RadioGroup>
          </div>
          {confirm && (
            <p className="text-warning text-sm">
              This doc wasn't created through Dogumentor, so it may belong to someone else. Add the image anyway?
            </p>
          )}
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={() => submit(confirm)} disabled={busy || !known.has(doc)}>
            {busy && <Loader2 className="animate-spin" />}
            {confirm ? "Add anyway" : "Add"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const anyAgent = "__any";

export function SendBoardDialog({
  open,
  onOpenChange,
  onSend,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSend: (note: string, target: string) => Promise<SubmitResult | null>;
}) {
  const [targets, setTargets] = useState<Target[]>([]);
  const [target, setTarget] = useState(anyAgent);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    ReviewService.Targets().then((t) => {
      const list = t ?? [];
      setTargets(list);
      const live = list.find((x) => x.delivery === "right away" || x.delivery === "delivered now");
      setTarget(live?.id || anyAgent);
    });
  }, [open]);

  const chosen = targets.find((t) => (t.id || anyAgent) === target);

  async function submit() {
    setBusy(true);
    try {
      const res = await onSend(note.trim(), target === anyAgent ? "" : target);
      toast.success(res?.note || `Sent to ${chosen?.label ?? "any agent"}. It arrives ${chosen?.delivery ?? "when an agent next checks for reviews"}.`);
      setNote("");
      onOpenChange(false);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Send to an agent</DialogTitle>
          <DialogDescription>The agent gets the board and your note, and looks at it with read_board.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="board-note">What should it do?</Label>
            <Textarea
              id="board-note"
              rows={4}
              value={note}
              placeholder="Tidy this up, or turn it into a plan"
              onChange={(e) => setNote(e.target.value)}
            />
          </div>
          <div className="grid gap-1.5">
            <Label className="text-muted-foreground text-xs font-normal">Send to</Label>
            <Select value={target} onValueChange={setTarget}>
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {targets.map((t) => (
                  <SelectItem key={t.id || anyAgent} value={t.id || anyAgent}>
                    {t.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {chosen && <p className="text-muted-foreground text-xs">Arrives {chosen.delivery}.</p>}
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={busy}>
            {busy && <Loader2 className="animate-spin" />}
            Send
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
