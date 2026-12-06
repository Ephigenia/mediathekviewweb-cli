package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunDownloadsNamedFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Path)
	}))
	defer server.Close()

	dir := t.TempDir()
	input := server.URL + "/a.mp4?token=example Summen der Bienen\n" +
		server.URL + "/b.mkv\t\tGemüsefußball\n" +
		server.URL + "/c.mp4 Ins Shirleyversum, Teil 2\n" +
		"Die Werkel-Häschen-Schule\t" + server.URL + "/d.mp4"
	if err := run(strings.NewReader(input), dir, server.Client()); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"Summen der Bienen.mp4":         "/a.mp4",
		"Gemüsefußball.mkv":             "/b.mkv",
		"Ins Shirleyversum, Teil 2.mp4": "/c.mp4",
		"Die Werkel-Häschen-Schule.mp4": "/d.mp4",
	} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, error %v, want %q", name, got, err, want)
		}
	}
}

func TestRunDownloadsQuotedTSVTitle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("quotes cannot be used in Windows filenames")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "video")
	}))
	defer server.Close()

	dir := t.TempDir()
	input := `"Kleine ""Melody"""` + "\t" + server.URL + "/video.mp4\n"
	if err := run(strings.NewReader(input), dir, server.Client()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, `Kleine "Melody".mp4`))
	if err != nil || string(content) != "video" {
		t.Fatalf("content = %q, error %v", content, err)
	}
}

func TestRunRejectsInvalidInput(t *testing.T) {
	tests := []string{
		"https://example.test/a.mp4\n",
		"https://example.test/a.mp4 ../outside\n",
		"https://example.test/no-extension Title\n",
		"file:///tmp/a.mp4 Title\n",
		"https://example.test/a.mp4 Same\nhttps://example.test/b.mp4 Same\n",
	}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			dir := t.TempDir()
			if err := run(strings.NewReader(input), dir, http.DefaultClient); err == nil {
				t.Fatal("expected invalid input error")
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("unexpected files: %v, error: %v", entries, err)
			}
		})
	}
}

func TestRunReportsFailuresAndPreservesExistingFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail.mp4" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		fmt.Fprint(w, "new")
	}))
	defer server.Close()

	dir := t.TempDir()
	existing := filepath.Join(dir, "Existing.mp4")
	if err := os.WriteFile(existing, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	input := server.URL + "/ok.mp4 Existing\n" + server.URL + "/fail.mp4 Failed\n"
	err := run(strings.NewReader(input), dir, server.Client())
	if err == nil || !strings.Contains(err.Error(), "line 1") || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected both errors, got %v", err)
	}
	content, err := os.ReadFile(existing)
	if err != nil || string(content) != "old" {
		t.Fatalf("existing file = %q, error %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Failed.mp4")); !os.IsNotExist(err) {
		t.Fatalf("failed download was not removed: %v", err)
	}
}
