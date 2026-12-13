//go:build unix

package player

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// control talks to mpv over its JSON IPC socket. Sending a command to a
// running process is much faster than starting the stream again.
type control struct {
	mu     sync.Mutex
	conn   net.Conn
	path   string
	closed bool
}

// socketPath returns a fresh, private socket path for this process.
func socketPath() string {
	name := fmt.Sprintf("mangoamp-%d-%x.sock", os.Getpid(), time.Now().UnixNano())
	return filepath.Join(os.TempDir(), name)
}

func newControl(path string) *control {
	return &control{path: path}
}

// connect waits for mpv to create the socket and opens it. mpv needs a moment
// after start, so a short bounded retry avoids a needless restart.
func (c *control) connect() {
	if c == nil || c.path == "" {
		return
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, err := net.DialTimeout("unix", c.path, 200*time.Millisecond)
		if err == nil {
			c.mu.Lock()
			if c.closed {
				c.mu.Unlock()
				conn.Close()
				return
			}
			c.conn = conn
			c.mu.Unlock()
			// Drain replies so the socket buffer never fills up.
			go func() {
				buf := make([]byte, 512)
				for {
					if _, err := conn.Read(buf); err != nil {
						return
					}
				}
			}()
			return
		}
		if c.isClosed() || time.Now().After(deadline) {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
}

func (c *control) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// do sends one mpv command and reports whether it reached the socket.
func (c *control) do(command ...any) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return false
	}
	line, err := json.Marshal(map[string]any{"command": command})
	if err != nil {
		return false
	}
	line = append(line, '\n')
	if err := c.conn.SetWriteDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
		return false
	}
	_, err = c.conn.Write(line)
	return err == nil
}

// close ends the socket connection and removes the socket file.
func (c *control) close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	conn := c.conn
	c.conn = nil
	c.closed = true
	path := c.path
	c.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	if path != "" {
		_ = os.Remove(path)
	}
}
