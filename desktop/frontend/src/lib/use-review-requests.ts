import { useCallback, useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { PRService, type ReviewRequests } from "@/lib/api";

export const prsChangedEvent = "prs:changed";
export const prOpenEvent = "prs:open";

export function useReviewRequests() {
  const [data, setData] = useState<ReviewRequests | null>(null);
  const load = useCallback(() => PRService.Requests().then((r) => setData(r)), []);
  useEffect(() => {
    load();
    const off = Events.On(prsChangedEvent, () => load());
    return () => off();
  }, [load]);
  return { data, reload: load };
}
