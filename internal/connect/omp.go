package connect

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

const ompMarker = "// @dogumentor-managed"

func ompExtensionPath(home string) string {
	return filepath.Join(home, ".omp", "agent", "extensions", "dogumentor.ts")
}

func ompExtension(exe string) []byte {
	q, _ := json.Marshal(exe)
	return []byte(strings.ReplaceAll(ompTemplate, "__DGM__", string(q)))
}

const ompTemplate = ompMarker + `
// Added by dgm connect omp. dgm disconnect omp removes it.
import { spawn } from "node:child_process"

const DGM = __DGM__

function dgm(event: string, payload: Record<string, unknown>): Promise<any> {
  return new Promise((resolve) => {
    let out = ""
    let child
    try {
      child = spawn(DGM, ["review", "hook", event, "--agent", "omp"], { stdio: ["pipe", "pipe", "ignore"] })
    } catch {
      resolve(null)
      return
    }
    child.stdout.on("data", (d: Buffer) => (out += d.toString()))
    child.on("error", () => resolve(null))
    child.on("close", () => {
      try {
        resolve(out.trim() ? JSON.parse(out) : null)
      } catch {
        resolve(null)
      }
    })
    child.stdin.end(JSON.stringify(payload))
  })
}

function sessionOf(ctx: any): string {
  try {
    return ctx?.sessionManager?.getSessionId?.() ?? ""
  } catch {
    return ""
  }
}

export default function (pi: any) {
  pi.on("session_start", async (_event: any, ctx: any) => {
    const r = await dgm("session", { session_id: sessionOf(ctx), cwd: ctx?.cwd ?? process.cwd() })
    if (r?.context) {
      pi.sendMessage({ customType: "dogumentor", content: r.context, display: true }, { deliverAs: "nextTurn" })
    }
  })

  pi.on("before_agent_start", async (_event: any, ctx: any) => {
    const r = await dgm("prompt", { session_id: sessionOf(ctx), cwd: ctx?.cwd ?? process.cwd() })
    if (r?.context) {
      return { message: { customType: "dogumentor", content: r.context, display: true } }
    }
  })

  pi.on("plan_review_requested", (event: any, ctx: any) => {
    dgm("plan", {
      session_id: event?.sessionId ?? sessionOf(ctx),
      cwd: ctx?.cwd ?? process.cwd(),
      plan: event?.planContent ?? "",
    }).then((r) => {
      if (r?.decision === "approve") ctx.resolvePlanReview(event.reviewId, "execute")
      else if (r?.decision === "changes") ctx.resolvePlanReview(event.reviewId, "refine", { feedback: r.feedback })
    })
  })
}
`
