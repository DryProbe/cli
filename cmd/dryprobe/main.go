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
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

// version is overridden at release time with -ldflags "-X main.version=...".
// When that is absent, currentVersion falls back to the module version from
// runtime/debug.ReadBuildInfo so `go install ...@vX.Y.Z` does not report "dev".
var version = "dev"

func currentVersion() string {
	if version != "" && version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		v := strings.TrimPrefix(info.Main.Version, "v")
		if v != "" && v != "(devel)" {
			return v
		}
	}
	if version == "" {
		return "dev"
	}
	return version
}

type config struct {
	APIKey string `json:"api_key"`
	APIURL string `json:"api_url"`
}

type client struct {
	base string
	key  string
	http *http.Client
}

type result struct {
	Email        string `json:"email"`
	Verdict      string `json:"verdict"`
	Reason       string `json:"reason"`
	SMTPCode     int    `json:"smtp_code"`
	MXHost       string `json:"mx_host"`
	IsRole       bool   `json:"is_role"`
	IsDisposable bool   `json:"is_disposable"`
	IsCatchAll   bool   `json:"is_catch_all"`
	DidYouMean   string `json:"did_you_mean,omitempty"`
	Cached       bool   `json:"cached"`
	CheckedAt    string `json:"checked_at"`
	LatencyMS    int64  `json:"latency_ms"`
}

type verifyResp struct {
	Result  result `json:"result"`
	Charged int    `json:"credits_charged"`
}

type batchItem struct {
	Result  result `json:"result"`
	Charged int    `json:"credits_charged"`
	Error   string `json:"error,omitempty"`
}

type batchResp struct {
	Results []batchItem `json:"results"`
	Charged int         `json:"credits_charged"`
}

type accountResp struct {
	Label            string `json:"label"`
	RemainingCredits int64  `json:"remaining_credits"`
	TotalChecks      int64  `json:"total_checks"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func usage(w io.Writer) {
	fmt.Fprint(w, `dryprobe - verify email addresses without sending mail

Usage:
  dryprobe check [--json] [--fresh] [--max-age seconds] [-q] <email|->
  dryprobe batch [--json|--jsonl|--csv] [--fresh] <file|->
  dryprobe account [--json]
  dryprobe version
  dryprobe help

Environment:
  DRYPROBE_API_KEY   API key (dp_live_...)
  DRYPROBE_API_URL   API base URL (default https://api.dryprobe.com)

Config fallback: ~/.config/dryprobe/config.json
  {"api_key":"dp_live_...","api_url":"https://api.dryprobe.com"}

Exit codes for check:
  0  valid
  1  invalid or disposable
  2  catch_all or unknown
  3  error or auth failure
`)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 3
	}
	switch args[0] {
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "version", "--version":
		fmt.Fprintf(stdout, "dryprobe %s\n", currentVersion())
		return 0
	case "check":
		return cmdCheck(args[1:], stdin, stdout, stderr)
	case "batch":
		return cmdBatch(args[1:], stdin, stdout, stderr)
	case "account":
		return cmdAccount(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "dryprobe: unknown command %q\n", args[0])
		usage(stderr)
		return 3
	}
}

func loadConfig() config {
	cfg := config{APIURL: "https://api.dryprobe.com"}
	home, err := os.UserHomeDir()
	if err == nil {
		b, err := os.ReadFile(filepath.Join(home, ".config", "dryprobe", "config.json"))
		if err == nil {
			_ = json.Unmarshal(b, &cfg)
			if cfg.APIURL == "" {
				cfg.APIURL = "https://api.dryprobe.com"
			}
		}
	}
	if v := strings.TrimSpace(os.Getenv("DRYPROBE_API_URL")); v != "" {
		cfg.APIURL = v
	}
	if v := strings.TrimSpace(os.Getenv("DRYPROBE_API_KEY")); v != "" {
		cfg.APIKey = v
	}
	cfg.APIURL = strings.TrimRight(cfg.APIURL, "/")
	return cfg
}

func newClient() (*client, error) {
	cfg := loadConfig()
	if cfg.APIKey == "" {
		return nil, errors.New("missing API key: set DRYPROBE_API_KEY or ~/.config/dryprobe/config.json")
	}
	return &client{
		base: cfg.APIURL,
		key:  cfg.APIKey,
		http: &http.Client{Timeout: 60 * time.Second},
	}, nil
}

func (c *client) do(method, path string, body any) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}

func verdictCode(v string) int {
	switch v {
	case "valid":
		return 0
	case "invalid", "disposable":
		return 1
	case "catch_all", "unknown":
		return 2
	default:
		return 3
	}
}

func worse(a, b int) int {
	if b > a {
		return b
	}
	return a
}

func printHuman(w io.Writer, r result) {
	extra := r.Reason
	if r.Cached {
		if extra != "" {
			extra += ", "
		}
		extra += "cached"
	}
	fmt.Fprintf(w, "%-11s %s  %s  %dms\n", r.Verdict, r.Email, extra, r.LatencyMS)
}

func cmdCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "print JSON")
	fresh := fs.Bool("fresh", false, "bypass cache")
	maxAge := fs.Int64("max-age", -1, "maximum cache age in seconds")
	quiet := fs.Bool("quiet", false, "no stdout; exit code only")
	quietShort := fs.Bool("q", false, "no stdout; exit code only")
	if err := fs.Parse(args); err != nil {
		return 3
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: dryprobe check [--json] [--fresh] [--max-age seconds] [-q] <email|->")
		return 3
	}
	q := *quiet || *quietShort
	target := fs.Arg(0)
	var emails []string
	if target == "-" {
		b, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "dryprobe: %v\n", err)
			return 3
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				emails = append(emails, line)
			}
		}
		if len(emails) == 0 {
			fmt.Fprintln(stderr, "dryprobe: no emails on stdin")
			return 3
		}
	} else {
		emails = []string{target}
	}
	c, err := newClient()
	if err != nil {
		fmt.Fprintf(stderr, "dryprobe: %v\n", err)
		return 3
	}
	code := 0
	var jsonResults []verifyResp
	for _, email := range emails {
		body := map[string]any{"email": email, "fresh": *fresh}
		if *maxAge >= 0 {
			body["max_age"] = *maxAge
		}
		status, b, err := c.do(http.MethodPost, "/v1/verify", body)
		if err != nil {
			fmt.Fprintf(stderr, "dryprobe: %v\n", err)
			return 3
		}
		if status != 200 {
			fmt.Fprintf(stderr, "dryprobe: %s\n", apiError(status, b))
			return 3
		}
		var vr verifyResp
		if err := json.Unmarshal(b, &vr); err != nil {
			fmt.Fprintf(stderr, "dryprobe: bad response\n")
			return 3
		}
		code = worse(code, verdictCode(vr.Result.Verdict))
		if q {
			continue
		}
		if *jsonOut {
			jsonResults = append(jsonResults, vr)
			continue
		}
		printHuman(stdout, vr.Result)
	}
	if !q && *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if len(jsonResults) == 1 && target != "-" {
			_ = enc.Encode(jsonResults[0])
		} else {
			_ = enc.Encode(jsonResults)
		}
	}
	return code
}

func apiError(status int, b []byte) string {
	var m map[string]string
	if json.Unmarshal(b, &m) == nil && m["error"] != "" {
		return fmt.Sprintf("%s (HTTP %d)", m["error"], status)
	}
	return fmt.Sprintf("HTTP %d", status)
}

func cmdAccount(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("account", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 3
	}
	c, err := newClient()
	if err != nil {
		fmt.Fprintf(stderr, "dryprobe: %v\n", err)
		return 3
	}
	status, b, err := c.do(http.MethodGet, "/v1/account", nil)
	if err != nil {
		fmt.Fprintf(stderr, "dryprobe: %v\n", err)
		return 3
	}
	if status != 200 {
		fmt.Fprintf(stderr, "dryprobe: %s\n", apiError(status, b))
		return 3
	}
	var acct accountResp
	if err := json.Unmarshal(b, &acct); err != nil {
		fmt.Fprintf(stderr, "dryprobe: bad response\n")
		return 3
	}
	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(acct)
		return 0
	}
	fmt.Fprintf(stdout, "label: %s\nremaining_credits: %d\ntotal_checks: %d\n", acct.Label, acct.RemainingCredits, acct.TotalChecks)
	return 0
}

func cmdBatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("batch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "print JSON array")
	jsonl := fs.Bool("jsonl", false, "print one JSON object per line")
	csvOut := fs.Bool("csv", false, "print CSV")
	fresh := fs.Bool("fresh", false, "bypass cache")
	if err := fs.Parse(args); err != nil {
		return 3
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: dryprobe batch [--json|--jsonl|--csv] [--fresh] <file|->")
		return 3
	}
	nfmt := 0
	if *jsonOut {
		nfmt++
	}
	if *jsonl {
		nfmt++
	}
	if *csvOut {
		nfmt++
	}
	if nfmt > 1 {
		fmt.Fprintln(stderr, "dryprobe: choose only one of --json, --jsonl, --csv")
		return 3
	}
	name := fs.Arg(0)
	var data []byte
	var err error
	if name == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(name)
	}
	if err != nil {
		fmt.Fprintf(stderr, "dryprobe: %v\n", err)
		return 3
	}
	emails, err := parseList(name, data)
	if err != nil {
		fmt.Fprintf(stderr, "dryprobe: %v\n", err)
		return 3
	}
	if len(emails) == 0 {
		fmt.Fprintln(stderr, "dryprobe: no emails found")
		return 3
	}
	c, err := newClient()
	if err != nil {
		fmt.Fprintf(stderr, "dryprobe: %v\n", err)
		return 3
	}
	// Each chunk of 100 is written as soon as it comes back. A list of a
	// few thousand addresses takes many requests; when one of them failed,
	// every result already received (and already billed) used to be thrown
	// away with it.
	out := newBatchWriter(stdout, *jsonOut, *jsonl, *csvOut)
	failed := false
	done := 0
	for i := 0; i < len(emails); i += 100 {
		end := i + 100
		if end > len(emails) {
			end = len(emails)
		}
		items, err := c.batchChunk(emails[i:end], *fresh)
		if err != nil {
			out.close()
			fmt.Fprintf(stderr, "dryprobe: %v\n", err)
			if done > 0 {
				fmt.Fprintf(stderr, "dryprobe: stopped after %d of %d addresses; the results above are complete for those. %d not checked, starting with %s\n",
					done, len(emails), len(emails)-done, emails[i])
			}
			return 3
		}
		for _, it := range items {
			if it.Error != "" {
				failed = true
			}
		}
		out.write(items)
		done = end
	}
	out.close()
	if failed {
		return 3
	}
	return 0
}

// batchChunk verifies up to 100 addresses in one request.
func (c *client) batchChunk(emails []string, fresh bool) ([]batchItem, error) {
	status, b, err := c.do(http.MethodPost, "/v1/verify/batch", map[string]any{
		"emails": emails,
		"fresh":  fresh,
	})
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, errors.New(apiError(status, b))
	}
	var br batchResp
	if err := json.Unmarshal(b, &br); err != nil {
		return nil, errors.New("bad response")
	}
	return br.Results, nil
}

// batchWriter prints batch results chunk by chunk in the chosen format.
type batchWriter struct {
	w      io.Writer
	format string // "json", "jsonl", "csv" or "" for the human format
	csv    *csv.Writer
	all    []batchItem // --json only: one array has to be printed whole
}

func newBatchWriter(w io.Writer, jsonOut, jsonl, csvOut bool) *batchWriter {
	bw := &batchWriter{w: w}
	switch {
	case jsonOut:
		bw.format = "json"
	case jsonl:
		bw.format = "jsonl"
	case csvOut:
		bw.format = "csv"
	}
	return bw
}

func (bw *batchWriter) write(items []batchItem) {
	switch bw.format {
	case "json":
		bw.all = append(bw.all, items...)
	case "jsonl":
		enc := json.NewEncoder(bw.w)
		for _, it := range items {
			_ = enc.Encode(it.Result)
		}
	case "csv":
		if bw.csv == nil {
			bw.csv = csv.NewWriter(bw.w)
			_ = bw.csv.Write([]string{"email", "verdict", "reason", "smtp_code", "mx_host", "is_role", "is_disposable", "is_catch_all", "cached", "checked_at", "latency_ms"})
		}
		for _, it := range items {
			r := it.Result
			_ = bw.csv.Write([]string{
				r.Email, r.Verdict, r.Reason, fmt.Sprintf("%d", r.SMTPCode), r.MXHost,
				fmt.Sprintf("%t", r.IsRole), fmt.Sprintf("%t", r.IsDisposable), fmt.Sprintf("%t", r.IsCatchAll),
				fmt.Sprintf("%t", r.Cached), r.CheckedAt, fmt.Sprintf("%d", r.LatencyMS),
			})
		}
		bw.csv.Flush()
	default:
		for _, it := range items {
			if it.Error != "" {
				fmt.Fprintf(bw.w, "%-11s %s  %s\n", "error", it.Result.Email, it.Error)
				continue
			}
			printHuman(bw.w, it.Result)
		}
	}
}

// close finishes the output. For --json this is where the array is printed:
// everything received so far, also when a later chunk failed.
func (bw *batchWriter) close() {
	if bw.format == "json" && len(bw.all) > 0 {
		enc := json.NewEncoder(bw.w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(bw.all)
	}
}

func parseList(name string, data []byte) ([]string, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	isCSV := strings.HasSuffix(strings.ToLower(name), ".csv")
	if !isCSV {
		// If the first non-empty line looks like a CSV header containing email, treat as CSV.
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.Contains(line, ",") && strings.Contains(strings.ToLower(line), "email") {
				isCSV = true
			}
			break
		}
	}
	if !isCSV {
		var out []string
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			out = append(out, line)
		}
		return out, nil
	}
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	col := 0
	start := 0
	header := false
	for i, f := range rows[0] {
		if strings.EqualFold(strings.TrimSpace(f), "email") {
			col = i
			header = true
			break
		}
	}
	if !header {
		// first column; skip header if it doesn't look like an email
		if !strings.Contains(rows[0][0], "@") {
			start = 1
		}
	} else {
		start = 1
	}
	var out []string
	for _, row := range rows[start:] {
		if col >= len(row) {
			continue
		}
		v := strings.TrimSpace(row[col])
		if v != "" {
			out = append(out, v)
		}
	}
	return out, nil
}
