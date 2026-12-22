package board

// Op is one change an agent makes to a board. The app applies it, since
// skeletons and Mermaid need Excalidraw's own code.
type Op struct {
	Op       string           `json:"op" jsonschema:"add, update, delete or replace_all"`
	Elements []map[string]any `json:"elements,omitempty" jsonschema:"for add and replace_all: Excalidraw element skeletons, such as {type:'rectangle', id:'a', x:0, y:0, width:160, height:80, label:{text:'Login'}} or {type:'arrow', x:170, y:40, start:{id:'a'}, end:{id:'b'}, label:{text:'calls'}}; types: rectangle, ellipse, diamond, text, arrow, line, frame (with children ids)"`
	Mermaid  string           `json:"mermaid,omitempty" jsonschema:"for add and replace_all: Mermaid source (flowchart, sequence or class diagram) to turn into editable shapes"`
	X        *float64         `json:"x,omitempty" jsonschema:"for add with mermaid: where the diagram's top-left goes (default: right of what's there)"`
	Y        *float64         `json:"y,omitempty"`
	IDs      []string         `json:"ids,omitempty" jsonschema:"for update and delete: the elements, by id from read_board"`
	Set      map[string]any   `json:"set,omitempty" jsonschema:"for update: properties to set, such as x, y, width, height, text, strokeColor, backgroundColor, fillStyle, strokeWidth, strokeStyle, roughness, opacity, fontSize, link"`
}

// Request is what the app is asked to do with a board.
type Request struct {
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	Name  string `json:"name,omitempty"`
	Ops   []Op   `json:"ops,omitempty"`
	Image  bool   `json:"image,omitempty"`
	Format string `json:"format,omitempty"`
}

const (
	KindApply  = "apply"
	KindRender = "render"
	KindExport = "export"
)

// Result is the app's answer.
type Result struct {
	Hash  string `json:"hash"`
	PNG   []byte `json:"png,omitempty"`
	Data  []byte `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}
