//go:build !unix

package player

// control is a no-op outside Unix: mpv named pipes are not used, and the TUI
// falls back to restarting the stream when the volume or pause state changes.
type control struct{}

func socketPath() string { return "" }

func newControl(string) *control { return &control{} }

func (c *control) connect() {}

func (c *control) do(...any) bool { return false }

func (c *control) close() {}
