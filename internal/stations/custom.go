package stations

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// FileName is the optional file, inside the config directory, that adds or
// overrides stations.
const FileName = "stations.json"

// defaultAccent is used when a custom station does not give a colour.
const defaultAccent = "#FFB347"

type stationFile struct {
	Stations []Station `json:"stations"`
}

// LoadFile reads custom stations from path. A missing file is not an error.
// Every entry is cleaned up and validated, so a typo fails loudly instead of
// showing a station that cannot play.
func LoadFile(path string) ([]Station, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f stationFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make([]Station, 0, len(f.Stations))
	for i, s := range f.Stations {
		st, err := normalizeStation(s)
		if err != nil {
			return nil, fmt.Errorf("station %d: %w", i+1, err)
		}
		out = append(out, st)
	}
	return out, nil
}

// Merge combines the built-in line-up with custom stations. A custom entry
// with the same slug replaces the built-in one; the rest are appended.
func Merge(custom []Station) []Station {
	out := All()
	for _, c := range custom {
		replaced := false
		for i := range out {
			if strings.EqualFold(out[i].Slug, c.Slug) {
				out[i] = c
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, c)
		}
	}
	return out
}

func normalizeStation(s Station) (Station, error) {
	s.Slug = slugify(s.Slug)
	if s.Slug == "" {
		s.Slug = slugify(s.Name)
	}
	s.Name = strings.TrimSpace(s.Name)
	s.Genre = strings.TrimSpace(s.Genre)
	s.Description = strings.TrimSpace(s.Description)
	s.Tag = strings.TrimSpace(s.Tag)
	s.Stream = strings.TrimSpace(s.Stream)
	s.Accent = strings.TrimSpace(s.Accent)

	if s.Name == "" {
		return Station{}, fmt.Errorf("missing name")
	}
	if s.Slug == "" {
		return Station{}, fmt.Errorf("%s: missing slug", s.Name)
	}
	u, err := url.Parse(s.Stream)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Station{}, fmt.Errorf("%s: stream must be an http(s) URL", s.Name)
	}
	if s.Genre == "" {
		s.Genre = "Custom"
	}
	if s.Description == "" {
		s.Description = s.Name + " · custom stream"
	}
	if s.Tag == "" {
		s.Tag = strings.ToLower(strings.Fields(s.Genre)[0])
	}
	s.Tag = truncateRunes(s.Tag, 8)
	if s.Accent == "" || !strings.HasPrefix(s.Accent, "#") {
		s.Accent = defaultAccent
	}
	return s, nil
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case r == ' ' || r == '_' || r == '-':
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
