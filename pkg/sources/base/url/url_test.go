package url

import "testing"

func TestBuildURL(t *testing.T) {
	t.Parallel()

	source := NewSource("https://example.com/releases/")
	got, err := source.BuildURL("/stable/tool name.zip")
	if want := "https://example.com/releases/stable/tool%20name.zip"; err != nil || got != want {
		t.Fatalf("BuildURL() = %q, %v; want %q", got, err, want)
	}
	if _, err := source.BuildURL("stable/../tool.zip"); err == nil {
		t.Fatal("BuildURL accepted a parent path segment")
	}
}
