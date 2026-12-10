import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { Clipboard } from "@wailsio/runtime";
import { Decision, errorMessage, ReviewService, type Attachment, type Comment, type Review, type SubmitResult } from "@/lib/api";

export function useReview(review: Review | null) {
  const [comments, setComments] = useState<Comment[]>([]);
  const [note, setNote] = useState("");
  const [missing, setMissing] = useState<string[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  const latest = useRef({ comments, note });
  latest.current = { comments, note };

  useEffect(() => {
    setComments(review?.comments ?? []);
    setNote(review?.note ?? "");
    setActiveId(null);
    setMissing([]);
    return () => window.clearTimeout(timer.current);
  }, [review?.id]);

  const editable = !!review && review.decision === Decision.Open;

  function change(next: Comment[], nextNote: string) {
    setComments(next);
    setNote(nextNote);
    if (!review || !editable) return;
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      ReviewService.Update(review.id, next, nextNote).catch((err) => toast.error(errorMessage(err)));
    }, 300);
  }

  function add(c: { quote: string; section: string; body: string; attachments?: Attachment[] }) {
    const comment = { id: crypto.randomUUID(), ...c };
    change([...comments, comment], note);
    setActiveId(comment.id);
  }

  async function flush() {
    if (!review || !editable) return;
    window.clearTimeout(timer.current);
    await ReviewService.Update(review.id, latest.current.comments, latest.current.note);
  }

  async function submit(decision: Decision, mode: string, target: string): Promise<SubmitResult | null> {
    if (!review) return null;
    setBusy(true);
    try {
      await flush();
      return await ReviewService.Submit(review.id, decision, mode, target);
    } catch (err) {
      toast.error(errorMessage(err));
      return null;
    } finally {
      setBusy(false);
    }
  }

  async function copy() {
    if (!review) return;
    try {
      await flush();
      await Clipboard.SetText(await ReviewService.Feedback(review.id));
      toast.success("Review copied");
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const onMissing = useCallback((ids: string[]) => setMissing(ids), []);

  return { comments, note, missing, activeId, setActiveId, busy, editable, change, add, submit, copy, onMissing };
}
