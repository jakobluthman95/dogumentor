import { useCallback, useEffect, useRef, useState, type PointerEvent, type WheelEvent } from "react";
import { Maximize, Minus, Plus, X } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { center, fit, zoomAt, type View } from "@/lib/zoom";

export type ViewerImage = { src: string; alt: string };

export function ImageViewer({ image, onClose }: { image: ViewerImage | null; onClose: () => void }) {
  const boxRef = useRef<HTMLDivElement>(null);
  const [natural, setNatural] = useState<{ w: number; h: number } | null>(null);
  const [view, setView] = useState<View>({ scale: 1, x: 0, y: 0 });
  const drag = useRef<{ x: number; y: number; vx: number; vy: number } | null>(null);
  const moved = useRef(false);

  useEffect(() => setNatural(null), [image?.src]);

  const box = () => {
    const r = boxRef.current?.getBoundingClientRect();
    return { w: r?.width ?? window.innerWidth, h: r?.height ?? window.innerHeight, left: r?.left ?? 0, top: r?.top ?? 0 };
  };

  const toFit = useCallback(() => {
    if (!natural) return;
    const b = box();
    setView(fit(natural.w, natural.h, b.w, b.h));
  }, [natural]);

  useEffect(toFit, [toFit]);

  function zoomBy(factor: number, cx?: number, cy?: number) {
    const b = box();
    setView((v) => zoomAt(v, v.scale * factor, cx ?? b.w / 2, cy ?? b.h / 2));
  }

  function onWheel(e: WheelEvent<HTMLDivElement>) {
    const b = box();
    if (e.ctrlKey || e.metaKey) {
      setView((v) => zoomAt(v, v.scale * Math.exp(-e.deltaY * 0.01), e.clientX - b.left, e.clientY - b.top));
    } else {
      setView((v) => ({ ...v, x: v.x - e.deltaX, y: v.y - e.deltaY }));
    }
  }

  function onPointerDown(e: PointerEvent<HTMLDivElement>) {
    if (e.button !== 0) return;
    (e.target as HTMLElement).setPointerCapture(e.pointerId);
    drag.current = { x: e.clientX, y: e.clientY, vx: view.x, vy: view.y };
    moved.current = false;
  }

  function onPointerMove(e: PointerEvent<HTMLDivElement>) {
    const d = drag.current;
    if (!d) return;
    if (Math.abs(e.clientX - d.x) + Math.abs(e.clientY - d.y) > 3) moved.current = true;
    setView((v) => ({ ...v, x: d.vx + e.clientX - d.x, y: d.vy + e.clientY - d.y }));
  }

  function onDoubleClick(e: React.MouseEvent<HTMLDivElement>) {
    if (!natural) return;
    const b = box();
    const fitted = fit(natural.w, natural.h, b.w, b.h);
    if (Math.abs(view.scale - fitted.scale) < 0.01 && fitted.scale < 1) {
      setView((v) => zoomAt(v, 1, e.clientX - b.left, e.clientY - b.top));
    } else {
      setView(fitted);
    }
  }

  function actualSize() {
    if (!natural) return;
    const b = box();
    setView(center(natural.w, natural.h, b.w, b.h, 1));
  }

  return (
    <Dialog open={!!image} onOpenChange={(o) => !o && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="!top-0 !left-0 flex h-screen w-screen !max-w-none !translate-x-0 !translate-y-0 flex-col gap-0 rounded-none bg-black/90 p-0 ring-0"
      >
        <DialogTitle className="sr-only">{image?.alt || "Image"}</DialogTitle>
        <DialogDescription className="sr-only">Pinch or ⌘-scroll to zoom, drag to move, Esc to close.</DialogDescription>
        <div
          ref={boxRef}
          className="relative min-h-0 flex-1 cursor-grab overflow-hidden select-none active:cursor-grabbing"
          onWheel={onWheel}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={() => (drag.current = null)}
          onPointerCancel={() => (drag.current = null)}
          onDoubleClick={onDoubleClick}
          onClick={(e) => e.target === e.currentTarget && !moved.current && onClose()}
        >
          {image && (
            <img
              src={image.src}
              alt={image.alt}
              draggable={false}
              onLoad={(e) => setNatural({ w: e.currentTarget.naturalWidth, h: e.currentTarget.naturalHeight })}
              className="absolute top-0 left-0 max-w-none origin-top-left"
              style={{
                transform: `translate(${view.x}px, ${view.y}px) scale(${view.scale})`,
                visibility: natural ? "visible" : "hidden",
              }}
            />
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1 border-t border-white/10 bg-black/60 px-3 py-2 text-sm text-white/80">
          <span className="min-w-0 flex-1 truncate">{image?.alt}</span>
          <Button variant="ghost" size="icon-sm" className="text-white hover:bg-white/10" onClick={() => zoomBy(1 / 1.25)} aria-label="Zoom out">
            <Minus />
          </Button>
          <button type="button" className="w-14 text-center tabular-nums hover:text-white" onClick={actualSize} title="Actual size">
            {Math.round(view.scale * 100)}%
          </button>
          <Button variant="ghost" size="icon-sm" className="text-white hover:bg-white/10" onClick={() => zoomBy(1.25)} aria-label="Zoom in">
            <Plus />
          </Button>
          <Button variant="ghost" size="icon-sm" className="text-white hover:bg-white/10" onClick={toFit} aria-label="Fit to window">
            <Maximize />
          </Button>
          <Button variant="ghost" size="icon-sm" className="text-white hover:bg-white/10" onClick={onClose} aria-label="Close">
            <X />
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
