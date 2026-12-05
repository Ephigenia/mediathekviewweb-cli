package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const apiURL = "https://mediathekviewweb.de/api/query"
const maxAPIResponseSize = 10 << 20

type searchQuery struct {
	Fields []string `json:"fields"`
	Query  string   `json:"query"`
}

type searchRequest struct {
	Queries   []searchQuery `json:"queries"`
	SortBy    string        `json:"sortBy"`
	SortOrder string        `json:"sortOrder"`
	Future    bool          `json:"future"`
	Offset    int           `json:"offset"`
	Size      int           `json:"size"`
}

type video struct {
	Channel            string `json:"channel"`
	Topic              string `json:"topic"`
	Title              string `json:"title"`
	Description        string `json:"description"`
	Timestamp          *int64 `json:"timestamp"`
	Duration           *int64 `json:"duration"`
	Size               *int64 `json:"size"`
	Website            string `json:"url_website"`
	Subtitle           string `json:"url_subtitle"`
	URL                string `json:"url_video"`
	Low                string `json:"url_video_low"`
	HD                 string `json:"url_video_hd"`
	FilmlisteTimestamp *int64 `json:"filmlisteTimestamp"`
	ID                 string `json:"id"`
}

type searchResponse struct {
	Result *struct {
		Results []video `json:"results"`
	} `json:"result"`
	Err json.RawMessage `json:"err"`
	raw json.RawMessage
}

func main() {
	client := &http.Client{Timeout: 30 * time.Second}
	if err := run(os.Args[1:], os.Stdout, os.Stderr, client, apiURL); err != nil {
		fmt.Fprintln(os.Stderr, "mediathekviewweb:", err)
		os.Exit(1)
	}
}

func run(args []string, out, errOut io.Writer, client *http.Client, endpoint string) error {
	var usage bytes.Buffer
	flags := flag.NewFlagSet("mediathekviewweb", flag.ContinueOnError)
	flags.SetOutput(&usage)
	query := flags.String("query", "", "search text matched against -search-fields")
	channel := flags.String("channel", "", "filter results by channel")
	topic := flags.String("topic", "", "filter results by topic")
	searchFieldsFlag := flags.String("search-fields", "topic,title", "comma-separated fields to search")
	fields := flags.String("fields", "url", "comma-separated output fields (ignored with -json)")
	sortBy := flags.String("sort-by", "timestamp", "field to sort by")
	sortOrder := flags.String("sort-order", "desc", "sort order: asc or desc")
	future := flags.Bool("future", true, "include future broadcasts")
	offset := flags.Int("offset", 0, "number of results to skip")
	size := flags.Int("size", 50, "number of results to request (1-1000)")
	quality := flags.String("quality", "best", "video URL quality: best, normal, low, hd, or all")
	jsonOutput := flags.Bool("json", false, "print the complete API response as JSON (ignores -quality and -fields)")
	flags.Usage = func() {
		fmt.Fprintln(&usage, "Usage: mediathekviewweb [-query <text>] [-topic <topic>] [-channel <channel>] [options]")
		flags.PrintDefaults()
		fmt.Fprintln(&usage, `
Examples:
  mediathekviewweb -query "der superwurm"
  mediathekviewweb -channel ard -topic tatort
  mediathekviewweb -query zacki -fields title,url_video_hd
  mediathekviewweb -query zacki -offset 100 -size 50
  mediathekviewweb -query zacki -quality all -future=false > urls.txt`)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if _, err := io.Copy(errOut, &usage); err != nil {
				return fmt.Errorf("writing help: %w", err)
			}
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if strings.TrimSpace(*query) == "" && strings.TrimSpace(*topic) == "" && strings.TrimSpace(*channel) == "" {
		return errors.New("at least one of -query, -topic, or -channel is required")
	}
	if *offset < 0 {
		return errors.New("-offset must be non-negative")
	}
	if *size < 1 || *size > 1000 {
		return errors.New("-size must be between 1 and 1000")
	}
	if strings.TrimSpace(*sortBy) == "" {
		return errors.New("-sort-by must not be empty")
	}
	if *sortOrder != "asc" && *sortOrder != "desc" {
		return errors.New("-sort-order must be asc or desc")
	}
	switch *quality {
	case "best", "normal", "low", "hd", "all":
	default:
		return errors.New("-quality must be best, normal, low, hd, or all")
	}

	searchFields := strings.Split(*searchFieldsFlag, ",")
	for i, field := range searchFields {
		searchFields[i] = strings.TrimSpace(field)
		if searchFields[i] == "" {
			return errors.New("-search-fields must contain non-empty field names")
		}
	}
	outputFields := strings.Split(*fields, ",")
	hasURL := false
	if !*jsonOutput {
		for i, field := range outputFields {
			field = strings.TrimSpace(field)
			switch field {
			case "url":
				hasURL = true
			case "title", "topic", "channel", "date", "timestamp", "description", "duration", "size",
				"url_video", "url_video_low", "url_video_hd", "url_website", "url_subtitle", "filmlisteTimestamp", "id":
			default:
				return fmt.Errorf("invalid -fields value %q", field)
			}
			outputFields[i] = field
		}
	}

	queries := []searchQuery{}
	if strings.TrimSpace(*channel) != "" {
		queries = append(queries, searchQuery{Fields: []string{"channel"}, Query: *channel})
	}
	if strings.TrimSpace(*topic) != "" {
		queries = append(queries, searchQuery{Fields: []string{"topic"}, Query: *topic})
	}
	if strings.TrimSpace(*query) != "" {
		queries = append(queries, searchQuery{Fields: searchFields, Query: *query})
	}

	request := searchRequest{
		Queries:   queries,
		SortBy:    *sortBy,
		SortOrder: *sortOrder,
		Future:    *future,
		Offset:    *offset,
		Size:      *size,
	}
	response, err := search(client, endpoint, request)
	if err != nil {
		return err
	}

	if *jsonOutput {
		if _, err := fmt.Fprintln(out, string(response.raw)); err != nil {
			return fmt.Errorf("writing JSON response: %w", err)
		}
		return nil
	}

	writer := csv.NewWriter(out)
	writer.Comma = '\t'
	for _, video := range response.Result.Results {
		if !hasURL {
			if err := writer.Write(video.outputFields(outputFields, "")); err != nil {
				return fmt.Errorf("writing result: %w", err)
			}
			continue
		}
		var urls []string
		switch *quality {
		case "best":
			switch {
			case video.HD != "":
				urls = []string{video.HD}
			case video.URL != "":
				urls = []string{video.URL}
			case video.Low != "":
				urls = []string{video.Low}
			}
		case "normal":
			urls = []string{video.URL}
		case "low":
			urls = []string{video.Low}
		case "hd":
			urls = []string{video.HD}
		case "all":
			urls = []string{video.URL, video.Low, video.HD}
		}
		for _, url := range urls {
			if url == "" {
				continue
			}
			if len(outputFields) == 1 {
				if _, err := fmt.Fprintln(out, url); err != nil {
					return fmt.Errorf("writing video URL: %w", err)
				}
			} else if err := writer.Write(video.outputFields(outputFields, url)); err != nil {
				return fmt.Errorf("writing result: %w", err)
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("writing result: %w", err)
	}
	return nil
}

func (v video) outputFields(fields []string, url string) []string {
	values := make([]string, len(fields))
	for i, field := range fields {
		switch field {
		case "url":
			values[i] = url
		case "title":
			values[i] = v.Title
		case "topic":
			values[i] = v.Topic
		case "channel":
			values[i] = v.Channel
		case "description":
			values[i] = v.Description
		case "date":
			if v.Timestamp != nil {
				values[i] = time.Unix(*v.Timestamp, 0).UTC().Format("2006-01-02")
			}
		case "timestamp":
			values[i] = formatNumber(v.Timestamp)
		case "duration":
			values[i] = formatNumber(v.Duration)
		case "size":
			values[i] = formatNumber(v.Size)
		case "url_video":
			values[i] = v.URL
		case "url_video_low":
			values[i] = v.Low
		case "url_video_hd":
			values[i] = v.HD
		case "url_website":
			values[i] = v.Website
		case "url_subtitle":
			values[i] = v.Subtitle
		case "filmlisteTimestamp":
			values[i] = formatNumber(v.FilmlisteTimestamp)
		case "id":
			values[i] = v.ID
		}
	}
	return values
}

func formatNumber(n *int64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(*n, 10)
}

func search(client *http.Client, endpoint string, payload searchRequest) (*searchResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encoding search request: %w", err)
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("creating search request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending search request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if err != nil {
			return nil, fmt.Errorf("API returned %s; reading response: %w", resp.Status, err)
		}
		if message := strings.TrimSpace(string(detail)); message != "" {
			return nil, fmt.Errorf("API returned %s: %s", resp.Status, message)
		}
		return nil, fmt.Errorf("API returned %s", resp.Status)
	}

	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("reading API response: %w", err)
	}
	if len(responseBody) > maxAPIResponseSize {
		return nil, fmt.Errorf("API response exceeds %d-byte limit", maxAPIResponseSize)
	}

	var result searchResponse
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return nil, fmt.Errorf("decoding API response: %w", err)
	}
	if len(result.Err) != 0 && string(bytes.TrimSpace(result.Err)) != "null" {
		return nil, fmt.Errorf("API error: %s", result.Err)
	}
	if result.Result == nil || result.Result.Results == nil {
		return nil, errors.New("API response is missing results")
	}
	result.raw = responseBody
	return &result, nil
}
