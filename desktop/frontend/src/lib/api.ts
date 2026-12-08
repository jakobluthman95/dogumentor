export {
  DocsService,
  HistoryService,
  NotionService,
  ReviewService,
  SetupService,
  ShareService,
} from "../../bindings/github.com/jakobluthman95/dogumentor/desktop";
export type {
  DiffView,
  Doc,
  DocFile,
  PushPlanView,
  PushResultView,
  SharePlanView,
  SubmitResult,
  ConnectPlanView,
  HelpPage,
  Target,
  Statuses,
  Version,
} from "../../bindings/github.com/jakobluthman95/dogumentor/desktop";
export type { PageStatus } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/notion";
export type { Comment, Review } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/review";
export { Decision, Kind, Origin } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/review";
export type { Check } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/setup";
export { CheckState } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/setup";
export type { ClientStatus } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/mcpserve";
export type { Topic as HelpTopic } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/guide";
export type { Entry as ShareEntry } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/share";

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "object" && err && "message" in err) return String((err as { message: unknown }).message);
  return String(err);
}
