import { useCallback, useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { toast } from "sonner";
import { errorMessage, UpdateService, type UpdateState } from "@/lib/api";

export function useUpdate() {
  const [state, setState] = useState<UpdateState | null>(null);

  useEffect(() => {
    const load = () => UpdateService.Status().then(setState);
    load();
    return Events.On("update:changed", load);
  }, []);

  const check = useCallback(async () => {
    try {
      const st = await UpdateService.Check();
      setState(st);
      return st;
    } catch (err) {
      toast.error(errorMessage(err));
      return null;
    }
  }, []);

  const install = useCallback(async () => {
    try {
      const note = await UpdateService.Install();
      toast.success(note);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }, []);

  return { state, check, install };
}
