package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// A model reads all its tools again with every step it takes. What is in daily use it has at hand; the
// rest (op.Op.Rare) stands in one tool, a line each, and says what it takes when it is asked.

const useMore = "useMore"

func (a *Agent) more(ctx context.Context, without ...string) *ai.Tool {
	var b strings.Builder
	for _, o := range a.R.Tools(ctx) {
		if o.Rare && !slices.Contains(without, o.Name) {
			b.WriteString("\n- " + o.Name + takes(o.ToolSchema()) + ": " + short(o.About))
			if o.MayWait() {
				b.WriteString(" Waits for their yes.")
			}
		}
	}
	if b.Len() == 0 {
		return nil
	}
	return &ai.Tool{Name: useMore,
		About: "Everything else this app can do, also what your instructions name and you do not see among your tools, with what each takes (? may be left out, {…} has parts). Call it with a name and its input. With the name alone it says what exactly it takes and does nothing, unless it only reads and needs nothing: do that first where a part is {…} or you are not sure." + b.String(),
		Schema: map[string]any{"type": "object", "required": []string{"tool"}, "additionalProperties": false, "properties": map[string]any{
			"tool":  map[string]any{"type": "string", "description": "its name from the list"},
			"input": map[string]any{"type": "object", "description": "what it takes, by name", "additionalProperties": true},
		}}}
}

// useMore calls one of them. name is the operation it was, for the step people see: useMore while it
// only said what it takes.
func (a *Agent) useMore(ctx context.Context, raw json.RawMessage) (out any, text []byte, name string, err error) {
	var in struct {
		Tool  string          `json:"tool"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, nil, useMore, fault.Bad("Das konnte ich so nicht annehmen. | | ", "It takes the name of a tool and its input. | | ").With(err)
	}
	o := a.R.Get(in.Tool)
	if o == nil {
		_, err := a.R.Run(ctx, in.Tool, nil)
		return nil, nil, useMore, err
	}
	var written string // some models write the input as text
	if json.Unmarshal(in.Input, &written) == nil {
		in.Input = json.RawMessage(written)
	}
	if len(in.Input) == 0 && len(o.In.Properties) > 0 && (o.Kind != op.Read || len(o.In.Required) > 0) {
		return map[string]any{"does": o.ToolAbout(), "takes": o.ToolSchema(), "says": "Nothing has happened yet: this is what it takes."}, nil, useMore, nil
	}
	out, text, err = a.R.Tell(ctx, in.Tool, in.Input)
	if err != nil && fault.Of(err).Code == "input" {
		return map[string]any{"error": fault.Of(err).Tell("en", who.From(ctx).Admin), "takes": o.ToolSchema()}, nil, in.Tool, err
	}
	return out, text, in.Tool, err
}
