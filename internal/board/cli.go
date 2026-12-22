package board

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const cliUsage = `Usage:
  dgm board list                     the boards in the docs folder, and unsaved drafts
  dgm board new [path] [--name N] [--mermaid FILE|-] [--png FILE]
                                     make a board (a draft without a path), optionally from Mermaid
  dgm board show <ref> [--json] [--png FILE]
                                     print a board's elements; --png writes an image of it
  dgm board edit <ref> --hash H <ops.json|-> [--png FILE]
                                     apply ops (see the update_board tool) to a board made through Dogumentor
  dgm board export <ref> [--format png|svg|excalidraw] (-o FILE | --doc DOC)
                                     export a board, or add an image of it to a doc

A ref is a path in the docs folder ending in .excalidraw, or draft:<id>.
Changes and images are made by the Dogumentor app, which starts if it isn't running.
`

// Run is dgm board.
func Run(docsDir string, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(cliUsage)
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "list":
		for _, b := range List(docsDir) {
			fmt.Printf("%s\t%s\t%s\n", b.Ref, b.Name, b.Modified.Format(time.DateTime))
		}
		for _, b := range ListDrafts() {
			fmt.Printf("%s\t%s (unsaved)\t%s\n", b.Ref, b.Name, b.Modified.Format(time.DateTime))
		}
		return nil
	case "new":
		fs := flag.NewFlagSet("new", flag.ContinueOnError)
		name := fs.String("name", "", "title")
		mermaid := fs.String("mermaid", "", "Mermaid file, or - for stdin")
		png := fs.String("png", "", "write an image of the board here")
		path, err := parseWithArgs(fs, rest, 0, 1)
		if err != nil {
			return err
		}
		src := ""
		if *mermaid != "" {
			b, err := readInput(*mermaid)
			if err != nil {
				return err
			}
			src = string(b)
		}
		o, err := NewBoard(docsDir, first(path), *name, src, nil, "dgm board new", *png != "")
		if err != nil {
			return err
		}
		return printOut(o, false, *png)
	case "show":
		fs := flag.NewFlagSet("show", flag.ContinueOnError)
		asJSON := fs.Bool("json", false, "print JSON")
		png := fs.String("png", "", "write an image of the board here")
		pos, err := parseWithArgs(fs, rest, 1, 1)
		if err != nil {
			return err
		}
		o, err := Read(docsDir, pos[0], false, *png != "")
		if err != nil {
			return err
		}
		return printOut(o, *asJSON, *png)
	case "edit":
		fs := flag.NewFlagSet("edit", flag.ContinueOnError)
		hash := fs.String("hash", "", "the hash from dgm board show")
		png := fs.String("png", "", "write an image of the board here")
		pos, err := parseWithArgs(fs, rest, 2, 2)
		if err != nil {
			return err
		}
		b, err := readInput(pos[1])
		if err != nil {
			return err
		}
		ops, err := ParseOps(b)
		if err != nil {
			return err
		}
		o, err := Update(docsDir, pos[0], *hash, ops, *png != "")
		if err != nil {
			return err
		}
		return printOut(o, false, *png)
	case "export":
		fs := flag.NewFlagSet("export", flag.ContinueOnError)
		format := fs.String("format", "png", "png, svg or excalidraw")
		out := fs.String("o", "", "file to write")
		doc := fs.String("doc", "", "doc to add the image to")
		pos, err := parseWithArgs(fs, rest, 1, 1)
		if err != nil {
			return err
		}
		o, err := Export(docsDir, pos[0], *format, *out, *doc)
		if err != nil {
			return err
		}
		if o.File != "" {
			fmt.Println("Wrote", o.File)
		} else {
			fmt.Println("Added", o.Image, "to", *doc)
		}
		return nil
	}
	return fmt.Errorf("unknown command dgm board %s (see dgm board --help)", cmd)
}

// parseWithArgs parses flags that may come before or after the positional
// arguments.
func parseWithArgs(fs *flag.FlagSet, args []string, min, max int) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
	if len(pos) < min || len(pos) > max {
		return nil, errors.New("wrong number of arguments (see dgm board --help)")
	}
	return pos, nil
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func readInput(name string) ([]byte, error) {
	if name == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(name)
}

func printOut(o Out, asJSON bool, png string) error {
	if png != "" {
		if len(o.PNG) == 0 {
			fmt.Fprintln(os.Stderr, "dgm: no image:", o.Note)
		} else if err := os.WriteFile(png, o.PNG, 0o644); err != nil {
			return err
		}
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(o)
	}
	fmt.Printf("%s  %s\nhash %s\n", o.Ref, o.Name, o.Hash)
	for _, e := range o.Elements {
		line := fmt.Sprintf("  %-10s %-24s (%.0f,%.0f %.0f×%.0f)", e.Type, e.ID, e.X, e.Y, e.Width, e.Height)
		if e.Start != "" || e.End != "" {
			line += fmt.Sprintf(" %s → %s", e.Start, e.End)
		}
		if e.Text != "" {
			line += " " + strings.ReplaceAll(e.Text, "\n", " / ")
		}
		fmt.Println(line)
	}
	if o.Note != "" {
		fmt.Println(o.Note)
	}
	return nil
}
