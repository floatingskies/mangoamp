package stations

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLineUp(t *testing.T) {
	all := All()
	if len(all) != len(cliampLineUp)+len(somaLineUp) {
		t.Fatalf("got %d stations, want %d", len(all), len(cliampLineUp)+len(somaLineUp))
	}
	// The cliamp channels keep their order so the old number keys still work.
	want := []string{
		"lofi", "meditative", "synthwave", "edm", "chiptune", "amiga",
		"ncs", "ncs-house", "ncs-dubstep", "ncs-dnb", "ncs-trap",
		"ncs-phonk", "ncs-pop", "ncs-chill",
	}
	seen := map[string]bool{}
	for i, st := range all {
		if i < len(want) && st.Slug != want[i] {
			t.Errorf("station %d: got slug %q, want %q", i, st.Slug, want[i])
		}
		if seen[st.Slug] {
			t.Errorf("duplicate slug %q", st.Slug)
		}
		seen[st.Slug] = true
		if st.Name == "" || st.Genre == "" || st.Description == "" || st.Tag == "" {
			t.Errorf("%s: missing display metadata: %+v", st.Slug, st)
		}
		if len(st.Tag) > 8 {
			t.Errorf("%s: tag %q is too long for the station list", st.Slug, st.Tag)
		}
		if !strings.HasPrefix(st.Accent, "#") || len(st.Accent) != 7 {
			t.Errorf("%s: accent %q is not a hex colour", st.Slug, st.Accent)
		}
		u, err := url.Parse(st.Stream)
		if err != nil || u.Scheme != "https" {
			t.Errorf("%s: unexpected stream URL %q", st.Slug, st.Stream)
			continue
		}
		if i < len(want) {
			if u.Host != "radio.cliamp.stream" {
				t.Errorf("%s: unexpected cliamp host %q", st.Slug, u.Host)
			}
			continue
		}
		if u.Host != "ice1.somafm.com" || !strings.HasSuffix(u.Path, "-128-mp3") {
			t.Errorf("%s: unexpected SomaFM stream %q", st.Slug, st.Stream)
		}
	}
	if seen["omarchy"] {
		t.Fatal("the Omarchy channel must not be included")
	}
}

// TestSomaFMStyles checks the styles the line-up promises: rock, folk, and
// metal are all there, next to the other SomaFM channels.
func TestSomaFMStyles(t *testing.T) {
	if len(somaLineUp) < 20 {
		t.Fatalf("only %d SomaFM channels", len(somaLineUp))
	}
	required := map[string]string{
		"indie-pop":       "rock",
		"underground-80s": "rock",
		"folk-forward":    "folk",
		"boot-liquor":     "folk",
		"metal-detector":  "metal",
		"doomed":          "metal",
	}
	for slug, style := range required {
		if _, ok := BySlug(slug); !ok {
			t.Errorf("%s station %q is missing", style, slug)
		}
	}
	for _, st := range somaLineUp {
		if !strings.HasPrefix(st.Stream, "https://ice1.somafm.com/") {
			t.Errorf("%s: stream should come from SomaFM", st.Slug)
		}
	}
}

func TestAllReturnsCopy(t *testing.T) {
	all := All()
	all[0].Name = "mutated"
	if All()[0].Name == "mutated" {
		t.Fatal("All must return a copy")
	}
}

func TestResolve(t *testing.T) {
	cases := map[string]string{
		"lofi":      "lofi",
		"LOFI":      "lofi",
		"NCS Chill": "ncs-chill",
		"ncs chill": "ncs-chill",
		"14":        "ncs-chill",
		"1":         "lofi",
		"house":     "ncs-house",
	}
	for in, want := range cases {
		st, ok := Resolve(in)
		if !ok || st.Slug != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", in, st.Slug, ok, want)
		}
	}
	for _, in := range []string{"", "omarchy", "99", "not-a-station"} {
		if st, ok := Resolve(in); ok {
			t.Errorf("Resolve(%q) unexpectedly matched %q", in, st.Slug)
		}
	}
}

func TestLoadFileAndMerge(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	body := `{"stations":[
		{"slug":"Omarchy Radio","name":"Omarchy","genre":"Omarchy","stream":"https://radio.omarchy.org/stream","accent":"#7AA2F7"},
		{"slug":"lofi","name":"Lofi Deluxe","stream":"https://example.test/lofi"}
	]}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	custom, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if len(custom) != 2 {
		t.Fatalf("got %d custom stations, want 2", len(custom))
	}
	omarchy := custom[0]
	if omarchy.Slug != "omarchy-radio" || omarchy.Tag != "omarchy" {
		t.Errorf("custom station was not normalized: %+v", omarchy)
	}
	if custom[1].Tag == "" || custom[1].Accent == "" || custom[1].Description == "" {
		t.Errorf("defaults were not filled in: %+v", custom[1])
	}

	lineup := Merge(custom)
	if len(lineup) != len(builtin)+1 {
		t.Errorf("merged line-up has %d stations, want %d", len(lineup), len(builtin)+1)
	}
	if st, ok := ResolveIn(lineup, "omarchy"); !ok || st.Name != "Omarchy" {
		t.Errorf("ResolveIn(omarchy) = %+v, %v", st, ok)
	}
	number := strconv.Itoa(len(builtin) + 1)
	if st, ok := ResolveIn(lineup, number); !ok || st.Slug != "omarchy-radio" {
		t.Errorf("number lookup should reach custom stations: %+v, %v", st, ok)
	}
	if st, ok := BySlugIn(lineup, "lofi"); !ok || st.Name != "Lofi Deluxe" {
		t.Errorf("custom entry should replace the built-in one: %+v, %v", st, ok)
	}
	// The built-in line-up is untouched.
	if st, _ := Resolve("lofi"); st.Name != "Lofi" {
		t.Errorf("Merge changed the built-in line-up: %+v", st)
	}
}

func TestLoadFileErrors(t *testing.T) {
	if got, err := LoadFile(filepath.Join(t.TempDir(), "missing.json")); err != nil || got != nil {
		t.Errorf("missing file: %v, %v", got, err)
	}

	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"stations":[{"name":"Bad","stream":"ftp://nope"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Error("expected an error for a non-http stream")
	}
}

func TestIndexAndLookup(t *testing.T) {
	if got := Index("ncs-dnb"); got != 9 {
		t.Errorf("Index(ncs-dnb) = %d, want 9", got)
	}
	if got := Index("folk-forward"); got != 22 {
		t.Errorf("Index(folk-forward) = %d, want 22", got)
	}
	if got := Index("omarchy"); got != -1 {
		t.Errorf("Index(omarchy) = %d, want -1", got)
	}
	if st, ok := BySlug("amiga"); !ok || !strings.EqualFold(st.Name, "Amiga") {
		t.Errorf("BySlug(amiga) = %+v, %v", st, ok)
	}
}
