package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type Param struct {
	Name        string
	Type        string
	Description string
	Required    bool
}

type Spec struct {
	Name        string
	Description string
	Params      []Param
}

type Call struct {
	Name      string
	Arguments json.RawMessage
}

type Result struct {
	Content   string
	IsError   bool
	Truncated bool
	Metadata  map[string]any
}

type Tool interface {
	Spec() Spec
	Run(ctx context.Context, args json.RawMessage) Result
}

type Registry struct {
	order  []Tool
	byName map[string]Tool
}

func NewRegistry() *Registry {
	return &Registry{byName: map[string]Tool{}}
}

func (r *Registry) Add(tool Tool) {
	if tool == nil {
		return
	}
	name := tool.Spec().Name
	if _, exists := r.byName[name]; exists {
		return
	}
	r.order = append(r.order, tool)
	r.byName[name] = tool
}

func (r *Registry) Get(name string) (Tool, bool) {
	tool, ok := r.byName[strings.ToLower(strings.TrimSpace(name))]
	return tool, ok
}

func (r *Registry) Tools() []Tool {
	return append([]Tool{}, r.order...)
}

func (r *Registry) Specs() []Spec {
	specs := make([]Spec, 0, len(r.order))
	for _, tool := range r.order {
		specs = append(specs, tool.Spec())
	}
	return specs
}

func (r *Registry) Prompt() string {
	return FormatSpecs(r.Specs())
}

func FormatSpecs(specs []Spec) string {
	var b strings.Builder
	for _, spec := range specs {
		b.WriteString("- ")
		b.WriteString(spec.Name)
		b.WriteString(": ")
		b.WriteString(spec.Description)
		b.WriteByte('\n')
		if len(spec.Params) == 0 {
			continue
		}
		b.WriteString("  arguments: ")
		for i, param := range spec.Params {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(param.Name)
			b.WriteString(" (")
			b.WriteString(param.Type)
			if param.Required {
				b.WriteString(", required")
			}
			b.WriteString(")")
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func errorResult(err error) Result {
	return Result{Content: err.Error(), IsError: true}
}

func textResult(format string, args ...any) Result {
	return Result{Content: fmt.Sprintf(format, args...)}
}

func paramDesc(params []Param, name string) string {
	for _, param := range params {
		if strings.EqualFold(param.Name, name) {
			return param.Description
		}
	}
	return ""
}
