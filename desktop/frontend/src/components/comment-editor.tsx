import { useEffect, useState, type ClipboardEvent, type KeyboardEvent } from "react";
import { toast } from "sonner";
import { ImagePlus, Loader2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { ImageViewer } from "@/components/image-viewer";
import { errorMessage, ReviewService, type Attachment } from "@/lib/api";

export const maxImages = 5;

export function CommentEditor({
  reviewId: givenId,
  resolveReview,
  value,
  onChange,
  images,
  onImages,
  rows = 3,
  autoFocus,
  placeholder,
  onSubmit,
  onCancel,
}: {
  reviewId?: string;
  resolveReview?: () => Promise<string | null>;
  value: string;
  onChange: (v: string) => void;
  images: Attachment[];
  onImages: (a: Attachment[]) => void;
  rows?: number;
  autoFocus?: boolean;
  placeholder?: string;
  onSubmit?: () => void;
  onCancel?: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [startedId, setStartedId] = useState<string | undefined>();
  const reviewId = givenId ?? startedId;
  const canAttach = !!reviewId || !!resolveReview;
  const room = maxImages - images.length;

  async function idForUpload(): Promise<string | null> {
    if (reviewId) return reviewId;
    const id = (await resolveReview?.()) ?? null;
    if (id) setStartedId(id);
    return id;
  }

  async function onPaste(e: ClipboardEvent<HTMLTextAreaElement>) {
    if (!canAttach) return;
    const files = Array.from(e.clipboardData.items)
      .filter((i) => i.kind === "file" && i.type.startsWith("image/"))
      .map((i) => i.getAsFile())
      .filter((f): f is File => !!f);
    if (files.length === 0) return;
    e.preventDefault();
    if (files.length > room) {
      toast.error(`Up to ${maxImages} images per comment`);
      return;
    }
    setBusy(true);
    try {
      const id = await idForUpload();
      if (!id) return;
      const added: Attachment[] = [];
      for (const f of files) {
        const data = await readAsDataURL(f);
        added.push(await ReviewService.AddImage(id, f.name || "pasted.png", data));
      }
      onImages([...images, ...added]);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function pick() {
    setBusy(true);
    try {
      const id = await idForUpload();
      if (!id) return;
      const added = (await ReviewService.PickImages(id)) ?? [];
      if (images.length + added.length > maxImages) {
        toast.error(`Up to ${maxImages} images per comment; the first ${room} were added`);
      }
      onImages([...images, ...added].slice(0, maxImages));
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Escape" && onCancel) {
      e.preventDefault();
      onCancel();
      return;
    }
    if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && value.trim() && onSubmit) {
      e.preventDefault();
      onSubmit();
    }
  }

  return (
    <div className="grid min-w-0 gap-2">
      <Textarea
        autoFocus={autoFocus}
        rows={rows}
        value={value}
        placeholder={placeholder}
        className="min-w-0 [overflow-wrap:anywhere]"
        onChange={(e) => onChange(e.target.value)}
        onPaste={onPaste}
        onKeyDown={onKeyDown}
      />
      {canAttach && (
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {reviewId && images.map((a) => (
            <ImageThumb key={a.file} reviewId={reviewId} image={a} onRemove={() => onImages(images.filter((x) => x.file !== a.file))} />
          ))}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="text-muted-foreground h-7 px-2 text-xs"
            disabled={busy || room <= 0}
            onClick={pick}
            title="Attach images (or paste them into the comment)"
          >
            {busy ? <Loader2 className="animate-spin" /> : <ImagePlus />}
            Image
          </Button>
        </div>
      )}
    </div>
  );
}

export function ImageThumb({ reviewId, image, onRemove }: { reviewId: string; image: Attachment; onRemove?: () => void }) {
  const [src, setSrc] = useState("");
  const [open, setOpen] = useState(false);
  useEffect(() => {
    let alive = true;
    ReviewService.Image(reviewId, image.file)
      .then((s) => alive && setSrc(s))
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [reviewId, image.file]);

  return (
    <>
      <span className="group/img relative inline-flex">
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="bg-muted size-14 overflow-hidden rounded-md border"
          title={image.name}
        >
          {src && <img src={src} alt={image.name} className="size-full object-cover" />}
        </button>
        {onRemove && (
          <button
            type="button"
            onClick={onRemove}
            aria-label={`Remove ${image.name}`}
            className="bg-background absolute -top-1.5 -right-1.5 hidden rounded-full border p-0.5 group-hover/img:block"
          >
            <X className="size-3" />
          </button>
        )}
      </span>
      <ImageViewer image={open && src ? { src, alt: image.name } : null} onClose={() => setOpen(false)} />
    </>
  );
}

function readAsDataURL(f: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result));
    r.onerror = () => reject(r.error);
    r.readAsDataURL(f);
  });
}
