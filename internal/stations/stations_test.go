package stations

import (
	"net/url"
	"strings"
	"testing"
)

func TestLineUp(t *testing.T) {
	all := All()
	if len(all) != 14 {
		t.Fatalf("got %d stations, want 14", len(all))
	}
	want := []string{
		"lofi", "meditative", "synthwave", "edm", "chiptune", "amiga",
		"ncs", "ncs-house", "ncs-dubstep", "ncs-dnb", "ncs-trap",
		"ncs-phonk", "ncs-pop", "ncs-chill",
	}
	seen := map[string]bool{}
	for i, st := range all {
		if st.Slug != want[i] {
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
		u, err := url.Parse(st.Stream)
		if err != nil || u.Scheme != "https" || u.Host != "radio.cliamp.stream" {
			t.Errorf("%s: unexpected stream URL %q", st.Slug, st.Stream)
		}
	}
	if seen["omarchy"] {
		t.Fatal("the Omarchy channel must not be included")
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

func TestIndexAndLookup(t *testing.T) {
	if got := Index("ncs-dnb"); got != 9 {
		t.Errorf("Index(ncs-dnb) = %d, want 9", got)
	}
	if got := Index("omarchy"); got != -1 {
		t.Errorf("Index(omarchy) = %d, want -1", got)
	}
	if st, ok := BySlug("amiga"); !ok || !strings.EqualFold(st.Name, "Amiga") {
		t.Errorf("BySlug(amiga) = %+v, %v", st, ok)
	}
}
