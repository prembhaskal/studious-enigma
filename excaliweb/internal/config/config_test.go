package config

import "testing"

func TestParsesRootWithTildeQuotesAndComments(t *testing.T) {
	text := "# comment\nOTHER=1\n\n  root = \"~/Google Drive/My Drive/excalidraw\"\r\n"
	if got := Parse(text, "/Users/me").Root; got != "/Users/me/Google Drive/My Drive/excalidraw" {
		t.Errorf("got %q", got)
	}
	if got := Parse("ROOT='/abs/path'", "/h").Root; got != "/abs/path" {
		t.Errorf("got %q", got)
	}
	if got := Parse("ROOT=~", "/h").Root; got != "/h" {
		t.Errorf("got %q", got)
	}
	if got := Parse(`ROOT=~\Docs`, `C:\Users\me`).Root; got != `C:\Users\me\Docs` {
		t.Errorf("got %q", got)
	}
}

func TestMissingOrEmptyRoot(t *testing.T) {
	for _, text := range []string{"", "ROOT=", "# ROOT=/x"} {
		if got := Parse(text, "/h").Root; got != "" {
			t.Errorf("%q: got %q", text, got)
		}
	}
	if got := Load("/nonexistent/config", "/h").Root; got != "" {
		t.Errorf("got %q", got)
	}
}
