package output

import (
	"fmt"
	"io"
)

// HumanRenderable renders its own human-readable representation.
type HumanRenderable interface {
	RenderHuman(w io.Writer) error
}

// HumanRenderer renders a value for human-readable output.
type HumanRenderer interface {
	Render(w io.Writer, value any) error
}

// DefaultHumanRenderer renders strings directly and falls back to fmt.
type DefaultHumanRenderer struct{}

// Render writes one human-readable value.
func (renderer DefaultHumanRenderer) Render(w io.Writer, value any) error {
	if renderable, ok := value.(HumanRenderable); ok {
		return renderable.RenderHuman(w)
	}
	_, err := fmt.Fprintln(w, value)
	return err
}
