package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestRunHelpShowsExamples(t *testing.T) {
	for _, arg := range []string{"-h", "--help"} {
		t.Run(arg, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if err := run([]string{arg}, &out, &errOut, http.DefaultClient, ""); err != nil {
				t.Fatal(err)
			}
			if out.Len() != 0 {
				t.Errorf("unexpected stdout: %q", out.String())
			}
			_, examples, ok := strings.Cut(errOut.String(), "\nExamples:\n")
			if !ok || !strings.Contains(examples, `mediathekviewweb -query "der superwurm"`) ||
				!strings.Contains(examples, "mediathekviewweb -channel ard -topic tatort") {
				t.Errorf("help is missing example invocations:\n%s", errOut.String())
			}
		})
	}
}

func TestRunSendsExampleSearchAndPrintsBestAvailableURLs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		assertRequest(t, r, `{"queries":[{"fields":["topic","title"],"query":"zacki"}],"sortBy":"timestamp","sortOrder":"desc","future":true,"offset":100,"size":50}`)
		fmt.Fprint(w, `{"result":{"results":[
			{"url_video":"https://example.test/normal.mp4","url_video_low":"https://example.test/low.mp4","url_video_hd":"https://example.test/hd.mp4","url_website":"https://example.test/page"},
			{"url_video":"https://example.test/normal-fallback.mp4","url_video_low":"https://example.test/low-fallback.mp4","url_video_hd":""},
			{"url_video":"","url_video_low":"https://example.test/low-only.mp4","url_video_hd":""},
			{"url_video":"","url_video_low":"","url_video_hd":""}
		]},"err":null}`)
	}))
	defer server.Close()

	var out, errOut bytes.Buffer
	err := run([]string{"-query", "zacki", "-offset", "100", "-size", "50"}, &out, &errOut, server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "https://example.test/hd.mp4\nhttps://example.test/normal-fallback.mp4\nhttps://example.test/low-only.mp4\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestRunChannelFilter(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "example channel filter",
			args: []string{"-query", "grisuu", "-channel", "kika"},
			want: `{"queries":[{"fields":["channel"],"query":"kika"},{"fields":["topic","title"],"query":"grisuu"}],"sortBy":"timestamp","sortOrder":"desc","future":true,"offset":0,"size":50}`,
		},
		{
			name: "custom search fields",
			args: []string{"-query", "grisuu", "-channel", "kika", "-search-fields", "title"},
			want: `{"queries":[{"fields":["channel"],"query":"kika"},{"fields":["title"],"query":"grisuu"}],"sortBy":"timestamp","sortOrder":"desc","future":true,"offset":0,"size":50}`,
		},
		{
			name: "empty channel leaves search unchanged",
			args: []string{"-query", "grisuu", "-channel", ""},
			want: `{"queries":[{"fields":["topic","title"],"query":"grisuu"}],"sortBy":"timestamp","sortOrder":"desc","future":true,"offset":0,"size":50}`,
		},
		{
			name: "channel and topic without query",
			args: []string{"-channel", "ard", "-topic", "tatort"},
			want: `{"queries":[{"fields":["channel"],"query":"ard"},{"fields":["topic"],"query":"tatort"}],"sortBy":"timestamp","sortOrder":"desc","future":true,"offset":0,"size":50}`,
		},
		{
			name: "topic with query",
			args: []string{"-topic", "tatort", "-query", "münster", "-search-fields", "title"},
			want: `{"queries":[{"fields":["topic"],"query":"tatort"},{"fields":["title"],"query":"münster"}],"sortBy":"timestamp","sortOrder":"desc","future":true,"offset":0,"size":50}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertRequest(t, r, tt.want)
				fmt.Fprint(w, `{"result":{"results":[{"url_video":"https://example.test/video.mp4"}]},"err":null}`)
			}))
			defer server.Close()

			var out, errOut bytes.Buffer
			if err := run(tt.args, &out, &errOut, server.Client(), server.URL); err != nil {
				t.Fatal(err)
			}
			if got, want := out.String(), "https://example.test/video.mp4\n"; got != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}

func TestRunQualitiesAndSearchOptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, `{"queries":[{"fields":["channel","title"],"query":"example"}],"sortBy":"title","sortOrder":"asc","future":false,"offset":0,"size":50}`)
		fmt.Fprint(w, `{"result":{"results":[
			{"url_video":"https://example.test/normal1","url_video_low":"https://example.test/low1","url_video_hd":""},
			{"url_video":"https://example.test/normal2","url_video_low":"","url_video_hd":"https://example.test/hd2"}
		]},"err":null}`)
	}))
	defer server.Close()

	tests := []struct {
		quality string
		want    string
	}{
		{"best", "https://example.test/normal1\nhttps://example.test/hd2\n"},
		{"normal", "https://example.test/normal1\nhttps://example.test/normal2\n"},
		{"low", "https://example.test/low1\n"},
		{"hd", "https://example.test/hd2\n"},
		{"all", "https://example.test/normal1\nhttps://example.test/low1\nhttps://example.test/normal2\nhttps://example.test/hd2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.quality, func(t *testing.T) {
			var out, errOut bytes.Buffer
			args := []string{"-query", "example", "-search-fields", "channel, title", "-sort-by", "title", "-sort-order", "asc", "-future=false", "-quality", tt.quality}
			if err := run(args, &out, &errOut, server.Client(), server.URL); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunOutputFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, `{"queries":[{"fields":["channel"],"query":"kika"},{"fields":["topic","title"],"query":"Shaun das Schaf"}],"sortBy":"timestamp","sortOrder":"desc","future":true,"offset":0,"size":50}`)
		fmt.Fprint(w, `{"result":{"results":[
			{"title":"Shaun\t1","channel":"KiKA","description":"First\nSecond","timestamp":0,"url_video":"normal","url_video_low":"low","url_video_hd":"hd"},
			{"title":"No URL","timestamp":null}
		]},"err":null}`)
	}))
	defer server.Close()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"API fields", []string{"-fields", "title, url_video_hd,date"}, "\"Shaun\t1\"\thd\t1970-01-01\nNo URL\t\t\n"},
		{"selected URL and all qualities", []string{"-fields", "channel,url,title", "-quality", "all"}, "KiKA\tnormal\t\"Shaun\t1\"\nKiKA\tlow\t\"Shaun\t1\"\nKiKA\thd\t\"Shaun\t1\"\n"},
		{"metadata regardless of quality", []string{"-fields", "title,description,timestamp", "-quality", "hd"}, "\"Shaun\t1\"\t\"First\nSecond\"\t0\nNo URL\t\t\n"},
		{"reordered", []string{"-fields", "url,title"}, "hd\t\"Shaun\t1\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			args := append([]string{"-query", "Shaun das Schaf", "-channel", "kika"}, tt.args...)
			if err := run(args, &out, &errOut, server.Client(), server.URL); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
		})
	}

	err := run([]string{"-query", "Shaun das Schaf", "-channel", "kika", "-fields", "title"}, errorWriter{}, io.Discard, server.Client(), server.URL)
	if err == nil || !strings.Contains(err.Error(), "writing result") {
		t.Errorf("error = %v, want output write error", err)
	}
}

func TestRunJSONOutput(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name: "complete response",
			body: `{"result":{"results":[{"title":"Example","url_video":"normal","url_video_hd":"hd","extra":{"value":42}}],"totalResults":1},"err":null,"other":"metadata"}`,
		},
		{name: "empty results", body: `{"result":{"results":[],"totalResults":0},"err":null}`},
		{name: "API error", body: `{"result":null,"err":["bad query"]}`, wantErr: "bad query"},
		{name: "invalid JSON", body: `{`, wantErr: "decoding API response"},
		{name: "missing results", body: `{"result":{},"err":null}`, wantErr: "missing results"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tt.body)
			}))
			defer server.Close()

			var out, errOut bytes.Buffer
			err := run([]string{"-query", "example", "--json", "-quality", "low", "-fields", "title,url_video_hd"}, &out, &errOut, server.Client(), server.URL)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %v, want an error containing %q", err, tt.wantErr)
				}
				if out.Len() != 0 {
					t.Errorf("unexpected output: %q", out.String())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, want := out.String(), tt.body+"\n"; got != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestRunJSONOutputWriteError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"result":{"results":[]},"err":null}`)
	}))
	defer server.Close()

	err := run([]string{"-query", "example", "--json"}, errorWriter{}, io.Discard, server.Client(), server.URL)
	if err == nil || !strings.Contains(err.Error(), "writing JSON response") {
		t.Errorf("error = %v, want JSON output write error", err)
	}
}

func TestRunReportsInvalidOptions(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{nil, "at least one of -query, -topic, or -channel is required"},
		{[]string{"-query", "  ", "-topic", " "}, "at least one of -query, -topic, or -channel is required"},
		{[]string{"-query", "x", "-offset", "-1"}, "-offset"},
		{[]string{"-query", "x", "-size", "0"}, "-size"},
		{[]string{"-query", "x", "-size", "1001"}, "-size"},
		{[]string{"-query", "x", "-sort-by", ""}, "-sort-by"},
		{[]string{"-query", "x", "-sort-order", "sideways"}, "-sort-order"},
		{[]string{"-query", "x", "-quality", "4k"}, "-quality must be best, normal, low, hd, or all"},
		{[]string{"-query", "x", "-fields", "title, "}, "-fields"},
		{[]string{"-query", "x", "-fields", "unknown"}, "-fields"},
		{[]string{"-query", "x", "-search-fields", "title, "}, "-search-fields"},
		{[]string{"-query", "x", "extra"}, "unexpected argument"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var out, errOut bytes.Buffer
			err := run(tt.args, &out, &errOut, http.DefaultClient, "http://127.0.0.1:1")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want an error containing %q", err, tt.want)
			}
			if out.Len() != 0 {
				t.Errorf("unexpected output: %q", out.String())
			}
		})
	}
}

func TestRunHandlesAPIResponses(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{"no results", http.StatusOK, `{"result":{"results":[]},"err":null}`, ""},
		{"HTTP error", http.StatusInternalServerError, `{"result":null,"err":["Search query failed"]}`, "Search query failed"},
		{"API error", http.StatusOK, `{"result":null,"err":["bad query"]}`, "bad query"},
		{"invalid JSON", http.StatusOK, `{`, "decoding API response"},
		{"missing results", http.StatusOK, `{"result":{},"err":null}`, "missing results"},
		{"oversized response", http.StatusOK, `{"result":{"results":[]},"err":null}` + strings.Repeat(" ", maxAPIResponseSize), "exceeds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer server.Close()

			var out, errOut bytes.Buffer
			err := run([]string{"-query", "example"}, &out, &errOut, server.Client(), server.URL)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want an error containing %q", err, tt.wantErr)
			}
			if out.Len() != 0 {
				t.Errorf("unexpected output: %q", out.String())
			}
		})
	}
}

func assertRequest(t *testing.T, r *http.Request, wantJSON string) {
	t.Helper()
	var got, want any
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Errorf("decode request: %v", err)
		return
	}
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Errorf("decode expected request: %v", err)
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("request = %#v, want %#v", got, want)
	}
}
