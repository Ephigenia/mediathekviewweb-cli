package main

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"
)

type download struct {
	url      string
	filename string
	line     int
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: download-named <file>")
		os.Exit(1)
	}
	file, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "download-named:", err)
		os.Exit(1)
	}
	err = run(file, ".", http.DefaultClient)
	err = errors.Join(err, file.Close())
	if err != nil {
		fmt.Fprintln(os.Stderr, "download-named:", err)
		os.Exit(1)
	}
}

func run(input io.Reader, directory string, client *http.Client) error {
	downloads, err := parseDownloads(input)
	if err != nil {
		return err
	}
	jobs := make(chan download)
	results := make(chan error, len(downloads))
	var workers sync.WaitGroup
	for i := 0; i < 5 && i < len(downloads); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for job := range jobs {
				if err := downloadFile(client, directory, job); err != nil {
					results <- fmt.Errorf("line %d: %w", job.line, err)
				}
			}
		}()
	}
	for _, job := range downloads {
		jobs <- job
	}
	close(jobs)
	workers.Wait()
	close(results)
	var errs []error
	for err := range results {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func parseDownloads(input io.Reader) ([]download, error) {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	var downloads []download
	seen := make(map[string]int)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		separator := strings.IndexFunc(text, unicode.IsSpace)
		if separator < 0 {
			return nil, fmt.Errorf("line %d: expected a URL and title", line)
		}
		rawURL, title := text[:separator], strings.TrimSpace(text[separator:])
		if strings.Contains(text, "\t") {
			reader := csv.NewReader(strings.NewReader(text))
			reader.Comma = '\t'
			reader.FieldsPerRecord = -1
			record, err := reader.Read()
			if err != nil {
				return nil, fmt.Errorf("line %d: reading tab-separated fields: %w", line, err)
			}
			if len(record) == 2 {
				rawURL, title = strings.TrimSpace(record[0]), strings.TrimSpace(record[1])
			}
		}
		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			candidate := title
			if lastSeparator := strings.LastIndexFunc(candidate, unicode.IsSpace); lastSeparator >= 0 {
				candidate = strings.TrimSpace(candidate[lastSeparator:])
				title = strings.TrimSpace(text[:strings.LastIndexFunc(text, unicode.IsSpace)])
			} else {
				title = rawURL
			}
			if lastURL, parseErr := url.Parse(candidate); parseErr == nil && lastURL.Host != "" &&
				(lastURL.Scheme == "http" || lastURL.Scheme == "https") {
				rawURL, parsed, err = candidate, lastURL, nil
			}
		}
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("line %d: invalid HTTP URL %q", line, rawURL)
		}
		if title == "" || title == "." || title == ".." ||
			strings.ContainsAny(title, `/\<>:|?*`) || (runtime.GOOS == "windows" && strings.Contains(title, `"`)) ||
			strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("line %d: invalid title %q", line, title)
		}
		ext := path.Ext(parsed.Path)
		if ext == "" || ext == "." || strings.ContainsAny(ext, `/\<>:"|?*`) || strings.IndexFunc(ext, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("line %d: URL has no usable file extension", line)
		}
		filename := title + ext
		if previous, ok := seen[filename]; ok {
			return nil, fmt.Errorf("line %d: duplicate filename %q (line %d)", line, filename, previous)
		}
		seen[filename] = line
		downloads = append(downloads, download{url: rawURL, filename: filename, line: line})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading input: %w", err)
	}
	return downloads, nil
}

func downloadFile(client *http.Client, directory string, job download) (result error) {
	filename := filepath.Join(directory, job.filename)
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return fmt.Errorf("creating %q: %w", job.filename, err)
	}
	defer func() {
		result = errors.Join(result, file.Close())
		if result != nil {
			if err := os.Remove(filename); err != nil {
				result = errors.Join(result, fmt.Errorf("removing incomplete %q: %w", job.filename, err))
			}
		}
	}()

	resp, err := client.Get(job.url)
	if err != nil {
		return fmt.Errorf("downloading %q: %w", job.url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("downloading %q: HTTP %s", job.url, resp.Status)
	}
	if _, err := io.Copy(file, resp.Body); err != nil {
		return fmt.Errorf("writing %q: %w", job.filename, err)
	}
	return nil
}
