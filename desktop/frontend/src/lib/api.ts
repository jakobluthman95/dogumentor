export {
  DocsService,
  HistoryService,
  NotionService,
  CodeReviewService,
  ReviewService,
  SetupService,
  ShareService,
  UpdateService,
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
  CLIState,
  DocsFolder,
  PathPlan,
  Locations,
  CodeSession,
  FileVersions,
  PRInfo,
  RepoStatus,
  HelpPage,
  Target,
  Statuses,
  Version,
  UpdateState,
} from "../../bindings/github.com/jakobluthman95/dogumentor/desktop";
export type { PageStatus } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/notion";
export type { Attachment, Comment, Review } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/review";
export { Decision, Kind, Origin } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/review";
export type {
  BaseChoice,
  FileChange,
  PR,
  PRFeedback,
  ReviewSummary,
  Rule,
  SnapshotInfo,
  Thread,
  ThreadComment,
} from "../../bindings/github.com/jakobluthman95/dogumentor/internal/codereview";
export type { Check } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/setup";
export { CheckState } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/setup";
export type { Status as AgentStatus, Step as ConnectStep } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/connect";
export type { Topic as HelpTopic } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/guide";
export type { Entry as ShareEntry } from "../../bindings/github.com/jakobluthman95/dogumentor/internal/share";

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "object" && err && "message" in err) return String((err as { message: unknown }).message);
  return String(err);
}
