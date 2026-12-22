package mcpserve

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jakobluthman95/dogumentor/internal/board"
)

type NewBoardIn struct {
	Path     string           `json:"path,omitempty" jsonschema:"where to save it in the docs folder, ending in .excalidraw, following the same placement as docs ({repo}/{name}.excalidraw); leave out for an unsaved draft the user can save later"`
	Name     string           `json:"name,omitempty" jsonschema:"the board's title"`
	Mermaid  string           `json:"mermaid,omitempty" jsonschema:"Mermaid source to start from (flowchart, sequence or class diagram); it becomes editable shapes"`
	Elements []map[string]any `json:"elements,omitempty" jsonschema:"Excalidraw element skeletons to start from, as for update_board's add"`
	NoImage  bool             `json:"no_image,omitempty" jsonschema:"skip the PNG of the board in the result"`
}

type ReadBoardIn struct {
	Ref     string `json:"ref" jsonschema:"the board: its path in the docs folder, or draft:<id>"`
	Full    bool   `json:"full,omitempty" jsonschema:"also return the raw Excalidraw elements"`
	NoImage bool   `json:"no_image,omitempty" jsonschema:"skip the PNG of the board"`
}

type UpdateBoardIn struct {
	Ref      string     `json:"ref" jsonschema:"the board: its path in the docs folder, or draft:<id>"`
	BaseHash string     `json:"base_hash" jsonschema:"the hash read_board (or new_board) returned; refused if the board changed since"`
	Ops      []board.Op `json:"ops" jsonschema:"the changes, applied in order"`
	NoImage  bool       `json:"no_image,omitempty" jsonschema:"skip the PNG of the board in the result"`
}

type ExportBoardIn struct {
	Ref    string `json:"ref" jsonschema:"the board: its path in the docs folder, or draft:<id>"`
	Format string `json:"format,omitempty" jsonschema:"png (default), svg or excalidraw"`
	File   string `json:"file,omitempty" jsonschema:"absolute path to write the export to, outside the docs folder"`
	Doc    string `json:"doc,omitempty" jsonschema:"instead of file: a doc created through Dogumentor to add the image to (png or svg); the image is kept up to date when the board changes"`
}

func (s *Server) registerBoardTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "new_board",
		Description: "Make an Excalidraw whiteboard the user can open and edit in the Dogumentor app: empty, from Mermaid, or " +
			"from element skeletons. With a path it's saved in the docs folder; without, it's a draft the user can save. " +
			"Returns its ref, a hash for update_board, its elements and a PNG of it. Use when the user asks for a drawing, " +
			"diagram or whiteboard.",
	}, learn(s, s.newBoard))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "read_board",
		Description: "Look at a whiteboard: its elements (id, type, text, position, size, arrow ends) and a PNG of it. " +
			"Read-only. Use it before update_board, and when the user sends you a board.",
	}, learn(s, s.readBoard))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "update_board",
		Description: "Change a whiteboard made through Dogumentor (other boards are refused): add skeletons or Mermaid, " +
			"update or delete elements by id, or replace everything. If the user has the board open, your change merges " +
			"with theirs. Pass the hash from your last read_board, new_board or update_board: if the board changed since, " +
			"your change still goes through unless the elements it touches changed, and the result says what changed. " +
			"Returns the new hash, the elements and a PNG; look at the PNG and fix overlaps or misplaced arrows.",
	}, learn(s, s.updateBoard))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "export_board",
		Description: "Export a whiteboard as PNG, SVG or .excalidraw to a file, or add an image of it to a doc created " +
			"through Dogumentor (kept up to date when the board changes).",
	}, learn(s, s.exportBoard))
}

func (s *Server) by(tool string) string {
	if c := s.info().Client; c != "" {
		return tool + " (" + c + ")"
	}
	return tool
}

func boardResult(o board.Out) *mcp.CallToolResult {
	if len(o.PNG) == 0 {
		return nil
	}
	text, _ := json.Marshal(o)
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: string(text)},
		&mcp.ImageContent{Data: o.PNG, MIMEType: "image/png"},
	}}
}

func (s *Server) newBoard(_ context.Context, _ *mcp.CallToolRequest, in NewBoardIn) (*mcp.CallToolResult, board.Out, error) {
	o, err := board.NewBoard(s.dir, in.Path, in.Name, in.Mermaid, in.Elements, s.by("new_board"), !in.NoImage)
	if err != nil {
		return nil, board.Out{}, err
	}
	o.Note = joinNotes(o.Note, s.note())
	return boardResult(o), o, nil
}

func (s *Server) readBoard(_ context.Context, _ *mcp.CallToolRequest, in ReadBoardIn) (*mcp.CallToolResult, board.Out, error) {
	o, err := board.Read(s.dir, in.Ref, in.Full, !in.NoImage)
	if err != nil {
		return nil, board.Out{}, err
	}
	o.Note = joinNotes(o.Note, s.note())
	return boardResult(o), o, nil
}

func (s *Server) updateBoard(_ context.Context, _ *mcp.CallToolRequest, in UpdateBoardIn) (*mcp.CallToolResult, board.Out, error) {
	o, err := board.Update(s.dir, in.Ref, in.BaseHash, in.Ops, !in.NoImage)
	if err != nil {
		return nil, board.Out{}, err
	}
	o.Note = joinNotes(o.Note, s.note())
	return boardResult(o), o, nil
}

func (s *Server) exportBoard(_ context.Context, _ *mcp.CallToolRequest, in ExportBoardIn) (*mcp.CallToolResult, board.ExportOut, error) {
	o, err := board.Export(s.dir, in.Ref, in.Format, in.File, in.Doc)
	if err != nil {
		return nil, board.ExportOut{}, err
	}
	o.Note = joinNotes(o.Note, s.note())
	return nil, o, nil
}
