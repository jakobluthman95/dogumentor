package mcpserve

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jakobluthman95/dogumentor/internal/pr-review"
)

type ProgressIn struct {
	ReviewID  string `json:"review_id" jsonschema:"the agent review id from Dogumentor's request (ar-…)"`
	File      string `json:"file,omitempty" jsonschema:"the file checked, relative to the repo; empty for a check across the change"`
	StartLine int    `json:"start_line,omitempty" jsonschema:"first line checked, in the new version"`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"last line checked"`
	What      string `json:"what,omitempty" jsonschema:"what you checked, in a short line"`
	Why       string `json:"why,omitempty" jsonschema:"why it matters for this change"`
	How       string `json:"how,omitempty" jsonschema:"how you checked it: what you read, traced, compared or ran"`
	Outcome   string `json:"outcome,omitempty" jsonschema:"ok, concern (worth a closer look) or finding (goes into the verdict)"`
	Note      string `json:"note,omitempty" jsonschema:"what you found, in a sentence or two"`
	Phase     string `json:"phase,omitempty" jsonschema:"leave empty when you report a check; set to review, with only review_id and the file you are on if there is one, when you start reviewing or move to another file; set to verdict once every file is done and you start writing the verdict (then only review_id is needed)"`
}

type StartIn struct {
	ReviewID string `json:"review_id" jsonschema:"the agent review id from Dogumentor's request (ar-…)"`
}

type StartOut struct {
	Instructions string `json:"instructions"`
	Note         string `json:"note,omitempty"`
}

type ProgressOut struct {
	Steps int    `json:"steps"`
	Note  string `json:"note,omitempty"`
}

type SuggestionIn struct {
	Description string `json:"description" jsonschema:"the change in one line"`
	Replacement string `json:"replacement" jsonschema:"the exact new text for lines start_line to end_line, indentation included; empty deletes them"`
}

type FindingIn struct {
	Title        string        `json:"title" jsonschema:"at most 80 characters; unique within its file"`
	Severity     string        `json:"severity" jsonschema:"critical (data loss, security hole, outage), high (a real bug users will hit), medium (edge-case bug or clear maintainability problem) or low (small improvement)"`
	Category     string        `json:"category" jsonschema:"bug, security, performance, maintainability, test, style, documentation, dependency, accessibility or other"`
	File         string        `json:"file" jsonschema:"relative to the repo"`
	StartLine    int           `json:"start_line" jsonschema:"1-based, in the new version; prefer lines the change touched"`
	EndLine      int           `json:"end_line,omitempty"`
	Problem      string        `json:"problem" jsonschema:"what is wrong, concretely; list other places with the same problem"`
	Why          string        `json:"why" jsonschema:"the risk, or the rule it breaks (quote it)"`
	When         string        `json:"when" jsonschema:"a real situation where it goes wrong: input, user action or data, and what happens"`
	Fix          string        `json:"fix,omitempty" jsonschema:"how to fix it; required unless a suggestion is given"`
	Standard     string        `json:"standard,omitempty" jsonschema:"the instruction file the rule comes from"`
	Suggestion   *SuggestionIn `json:"suggestion,omitempty" jsonschema:"for a small fix you're certain of, at any severity, that fixes the whole finding; try to give one"`
	NoSuggestion string        `json:"no_suggestion,omitempty" jsonschema:"when you give no suggestion: why not, in one short sentence the user reads"`
}

type StaticNoteIn struct {
	ID      string `json:"id" jsonschema:"a Dogumentor static finding id, such as S1"`
	Verdict string `json:"verdict" jsonschema:"confirmed or dismissed"`
	Note    string `json:"note,omitempty" jsonschema:"why, in a sentence"`
}

type RiskIn struct {
	Level       string   `json:"level" jsonschema:"low, medium or high"`
	Reason      string   `json:"reason" jsonschema:"one or two sentences"`
	HumanChecks []string `json:"human_checks" jsonschema:"medium or high only: questions only a person can answer that matter to the merge decision; empty for low"`
}

type SkippedIn struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type CoverageIn struct {
	Total    int         `json:"total" jsonschema:"the number of files to review in files.md"`
	Reviewed int         `json:"reviewed"`
	Skipped  []SkippedIn `json:"skipped" jsonschema:"each file to review that you skipped, with why"`
}

type VerdictIn struct {
	ReviewID       string         `json:"review_id"`
	Recommendation string         `json:"recommendation" jsonschema:"approve, approve_with_suggestions, needs_closer_look or changes_needed"`
	Reason         string         `json:"reason" jsonschema:"the recommendation's reason, in one sentence"`
	Overview       string         `json:"overview" jsonschema:"one or two sentences on what the change does as a whole, without the findings"`
	Risk           RiskIn         `json:"risk"`
	Findings       []FindingIn    `json:"findings" jsonschema:"new problems only; an empty list is a good result when the code is right"`
	Coverage       CoverageIn     `json:"coverage"`
	WroteChanges   bool           `json:"wrote_changes" jsonschema:"true if you wrote or edited any of the changes under review, in this session or as far as you know from its summary; false if you didn't"`
	Static         []StaticNoteIn `json:"static,omitempty" jsonschema:"your call on each of Dogumentor's static findings"`
}

type VerdictOut struct {
	Saved    bool   `json:"saved"`
	Findings int    `json:"findings"`
	Note     string `json:"note,omitempty"`
}

func (s *Server) registerPRTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "start_review",
		Description: "Start an agent PR review the user started in the Dogumentor app (Dogumentor sends you a request " +
			"with a review id). Call it first: it returns every instruction for this review in the order to follow them " +
			"(the user's notes, the user's own instructions for the repo, then the repo's instruction files and the review guide together), " +
			"and shows the user that you're reading them.",
	}, learn(s, s.startReview))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "review_progress",
		Description: "Report one step of an agent PR review the user started in the Dogumentor app (Dogumentor sends you " +
			"a request with a review id): the file and lines you checked, what, why and how, and the outcome. The " +
			"user follows these live on a timeline, so report each one as soon as it is done, not all at the end. Call it " +
			"with phase review as soon as you have read the instructions. When every file is done, call it once with phase verdict before you " +
			"write the verdict. Only reviews with an open request are accepted.",
	}, learn(s, s.reviewProgress))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "submit_verdict",
		Description: "Finish an agent PR review with your verdict, as the review guide in the request's context folder " +
			"(code-review.md) describes: recommendation and reason, overview, risk with human checks, findings (each " +
			"with why it matters, when it goes wrong and how to fix it; a suggestion only for a small, certain fix), " +
			"coverage of every file to review, whether you wrote any of the changes yourself, and your call on Dogumentor's static findings. A verdict that doesn't " +
			"fit is refused with what to fix; send it again.",
	}, learn(s, s.submitVerdict))
}

func (s *Server) startReview(_ context.Context, _ *mcp.CallToolRequest, in StartIn) (*mcp.CallToolResult, StartOut, error) {
	j, err := prreview.SetPhase(in.ReviewID, s.info().Client, prreview.PhaseInstructions, time.Now())
	if err != nil {
		return nil, StartOut{}, err
	}
	return nil, StartOut{Instructions: prreview.PhaseOne(j), Note: s.note()}, nil
}

func (s *Server) reviewProgress(_ context.Context, _ *mcp.CallToolRequest, in ProgressIn) (*mcp.CallToolResult, ProgressOut, error) {
	if in.Phase != "" && in.Phase != prreview.PhaseReview {
		if in.Phase != prreview.PhaseVerdict {
			return nil, ProgressOut{}, fmt.Errorf("phase must be empty, %s or %s", prreview.PhaseReview, prreview.PhaseVerdict)
		}
		j, err := prreview.SetPhase(in.ReviewID, s.info().Client, prreview.PhaseVerdict, time.Now())
		if err != nil {
			return nil, ProgressOut{}, err
		}
		note := ""
		if left := j.Unreported(); len(left) > 0 {
			note = "No check names these files: " + strings.Join(left, ", ") + ". If you haven't reviewed them, do it now; count them in the verdict's coverage only as reviewed or skipped, whichever is true."
		}
		return nil, ProgressOut{Steps: len(j.Steps), Note: joinNotes(note, s.note())}, nil
	}
	if in.Phase == prreview.PhaseReview && in.What == "" {
		j, err := prreview.SetReviewing(in.ReviewID, s.info().Client, in.File, time.Now())
		if err != nil {
			return nil, ProgressOut{}, err
		}
		return nil, ProgressOut{Steps: len(j.Steps), Note: s.note()}, nil
	}
	j, err := prreview.AddStep(in.ReviewID, s.info().Client, prreview.Step{
		File: in.File, StartLine: in.StartLine, EndLine: in.EndLine,
		What: in.What, Why: in.Why, How: in.How, Outcome: in.Outcome, Note: in.Note,
	}, time.Now())
	if err != nil {
		return nil, ProgressOut{}, err
	}
	return nil, ProgressOut{Steps: len(j.Steps), Note: s.note()}, nil
}

func (s *Server) submitVerdict(_ context.Context, _ *mcp.CallToolRequest, in VerdictIn) (*mcp.CallToolResult, VerdictOut, error) {
	v := prreview.Verdict{
		Recommendation: in.Recommendation, Reason: in.Reason, Overview: in.Overview,
		Risk:     prreview.Risk{Level: in.Risk.Level, Reason: in.Risk.Reason, HumanChecks: in.Risk.HumanChecks},
		Coverage: prreview.Coverage{Total: in.Coverage.Total, Reviewed: in.Coverage.Reviewed},
		ByAuthor: in.WroteChanges,
	}
	for _, sk := range in.Coverage.Skipped {
		v.Coverage.Skipped = append(v.Coverage.Skipped, prreview.Excluded{Path: sk.Path, Reason: sk.Reason})
	}
	for _, f := range in.Findings {
		pf := prreview.Finding{
			Title: f.Title, Severity: f.Severity, Category: f.Category, File: f.File,
			StartLine: f.StartLine, EndLine: f.EndLine, Problem: f.Problem, Why: f.Why,
			When: f.When, Fix: f.Fix, Standard: f.Standard, NoSuggestion: strings.TrimSpace(f.NoSuggestion),
		}
		if f.Suggestion != nil {
			pf.Suggestion = &prreview.Suggestion{Description: f.Suggestion.Description, Replacement: f.Suggestion.Replacement}
		}
		v.Findings = append(v.Findings, pf)
	}
	for _, n := range in.Static {
		v.Static = append(v.Static, prreview.StaticNote{ID: n.ID, Verdict: n.Verdict, Note: n.Note})
	}
	j, err := prreview.SubmitVerdict(in.ReviewID, s.info().Client, v, time.Now())
	if err != nil {
		return nil, VerdictOut{}, err
	}
	note := fmt.Sprintf("Saved %s. The verdict is in the Dogumentor app. Tell the user your recommendation in a sentence or two; don't post anything on GitHub.", j.ID)
	return nil, VerdictOut{Saved: true, Findings: len(j.Verdict.Findings), Note: joinNotes(note, s.note())}, nil
}
