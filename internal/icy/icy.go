// Package icy reads ICY (SHOUTcast/Icecast) stream metadata. It keeps a small
// side connection open so the now-playing title can be shown without decoding
// or tapping the audio process.
package icy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ErrNoMetadata means the server accepted the stream but does not expose ICY
// metadata. Retrying will not help; the TUI simply shows the station name.
var ErrNoMetadata = errors.New("this stream does not provide now-playing metadata")

// Update carries stream headers and occasionally a new track title.
type Update struct {
	Title   string
	Channel string
	Genre   string
	Bitrate int
	// Initial is true for the first update, which always carries headers.
	Initial bool
}

// Watch follows a stream's metadata until ctx is cancelled. Transient network
// failures are retried. Each distinct title is reported once.
func Watch(ctx context.Context, streamURL string, onChange func(Update)) error {
	var last string
	first := true
	backoff := 2 * time.Second
	for {
		_, err := watchOnce(ctx, streamURL, func(u Update) {
			if u.Title == last && !u.Initial {
				return
			}
			if u.Title != "" {
				last = u.Title
			}
			u.Initial = first
			first = false
			onChange(u)
		})
		if errors.Is(err, ErrNoMetadata) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// A dropped metadata connection is routine; wait a little and try the
		// stream again without disturbing playback.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func watchOnce(ctx context.Context, streamURL string, onChange func(Update)) (Update, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
	if err != nil {
		return Update{}, err
	}
	req.Header.Set("Icy-MetaData", "1")
	req.Header.Set("User-Agent", "Mangoamp/0.1 (+https://github.com/bjarneo/cliamp)")
	req.Header.Set("Accept", "audio/mpeg, audio/aac, audio/ogg, */*")

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ResponseHeaderTimeout: 12 * time.Second,
		DisableCompression:    true,
	}
	client := &http.Client{Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		return Update{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Update{}, fmt.Errorf("stream returned %s", resp.Status)
	}

	metaint, _ := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Icy-Metaint")))
	u := Update{
		Channel: firstNonEmpty(resp.Header.Get("Icy-Name"), resp.Header.Get("Ice-Name")),
		Genre:   firstNonEmpty(resp.Header.Get("Icy-Genre"), resp.Header.Get("Ice-Genre")),
		Bitrate: atoiHeader(resp.Header.Get("Icy-Br")),
	}
	onChange(u)
	if metaint <= 0 {
		return u, ErrNoMetadata
	}

	br := bufio.NewReaderSize(resp.Body, 32*1024)
	discard := make([]byte, 16*1024)
	meta := make([]byte, 255*16)
	for {
		// Skip the audio payload up to the next metadata block.
		remaining := int64(metaint)
		for remaining > 0 {
			n := int64(len(discard))
			if remaining < n {
				n = remaining
			}
			if _, err := io.ReadFull(br, discard[:n]); err != nil {
				return u, err
			}
			remaining -= n
		}

		length, err := br.ReadByte()
		if err != nil {
			return u, err
		}
		n := int(length) * 16
		if n == 0 {
			continue
		}
		if _, err := io.ReadFull(br, meta[:n]); err != nil {
			return u, err
		}
		title := parseTitle(meta[:n])
		if title == "" || title == u.Title {
			continue
		}
		u.Title = title
		onChange(u)
	}
}

// parseTitle extracts StreamTitle from an ICY metadata block.
func parseTitle(block []byte) string {
	s := string(block)
	start := strings.Index(s, "StreamTitle='")
	if start < 0 {
		// Some encoders send StreamTitle= without quotes.
		start = strings.Index(s, "StreamTitle=")
		if start < 0 {
			return ""
		}
		start += len("StreamTitle=")
		end := strings.IndexByte(s[start:], ';')
		if end < 0 {
			end = len(s) - start
		}
		return clean(s[start : start+end])
	}
	start += len("StreamTitle='")
	rest := s[start:]
	end := strings.Index(rest, "';")
	if end < 0 {
		end = strings.IndexByte(rest, 0)
		if end < 0 {
			end = len(rest)
		}
	}
	return clean(rest[:end])
}

func clean(s string) string {
	s = strings.TrimSpace(strings.TrimRight(s, "\x00"))
	if s == "" {
		return ""
	}
	if !utf8.ValidString(s) {
		// Icecast mostly sends UTF-8, but legacy encoders occasionally send
		// Latin-1. Recover the common case rather than dropping the title.
		r := make([]rune, 0, len(s))
		for _, b := range []byte(s) {
			r = append(r, rune(b))
		}
		s = string(r)
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func atoiHeader(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
