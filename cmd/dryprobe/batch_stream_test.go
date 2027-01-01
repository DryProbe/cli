package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeBatchAPI answers /v1/verify/batch with "valid" for every address, and
// fails the request numbered failOn (1-based) with the given status and body.
// 0 never fails. It reports how many requests it saw.
func fakeBatchAPI(t *testing.T, failOn int, status int, body string) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/verify/batch" {
			http.NotFound(w, r)
			return
		}
		n := int(calls.Add(1))
		if n == failOn {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			fmt.Fprint(w, body)
			return
		}
		var req struct {
			Emails []string `json:"emails"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		resp := batchResp{}
		for _, e := range req.Emails {
			resp.Results = append(resp.Results, batchItem{Result: result{Email: e, Verdict: "valid", Reason: "accepted"}, Charged: 1})
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(ts.Close)
	t.Setenv("DRYPROBE_API_URL", ts.URL)
	t.Setenv("DRYPROBE_API_KEY", "dp_live_test")
	t.Setenv("HOME", t.TempDir())
	return &calls
}

func emailList(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "user%03d@example.com\n", i)
	}
	return b.String()
}

// 250 addresses are three requests. When the third failed, the 200 results
// already received (and billed) were discarded and nothing was printed.
func TestCLIBatchKeepsCompletedChunksWhenALaterOneFails(t *testing.T) {
	for _, format := range []string{"--jsonl", "--csv", "--json", ""} {
		name := format
		if name == "" {
			name = "human"
		}
		t.Run(name, func(t *testing.T) {
			calls := fakeBatchAPI(t, 3, 500, `{"error":"upstream timeout"}`)
			args := []string{"batch"}
			if format != "" {
				args = append(args, format)
			}
			args = append(args, "-")
			var out, errb bytes.Buffer
			code := run(args, strings.NewReader(emailList(250)), &out, &errb)
			if code != 3 {
				t.Fatalf("exit code %d, want 3", code)
			}
			if calls.Load() != 3 {
				t.Fatalf("%d requests, want 3", calls.Load())
			}
			got := out.String()
			if n := strings.Count(got, "@example.com"); n != 200 {
				t.Fatalf("%d results printed, want the 200 that completed", n)
			}
			if !strings.Contains(got, "user001@example.com") || !strings.Contains(got, "user200@example.com") || strings.Contains(got, "user201@example.com") {
				t.Fatal("printed results are not exactly the first two chunks")
			}
			switch format {
			case "--json":
				var arr []batchItem
				if err := json.Unmarshal(out.Bytes(), &arr); err != nil || len(arr) != 200 {
					t.Fatalf("--json output is not one valid array of 200: %v (%d)", err, len(arr))
				}
			case "--jsonl":
				for i, line := range strings.Split(strings.TrimSpace(got), "\n") {
					var r result
					if err := json.Unmarshal([]byte(line), &r); err != nil || r.Verdict != "valid" {
						t.Fatalf("line %d is not a result: %q", i+1, line)
					}
				}
			case "--csv":
				lines := strings.Split(strings.TrimSpace(got), "\n")
				if len(lines) != 201 || !strings.HasPrefix(lines[0], "email,verdict") {
					t.Fatalf("csv has %d lines, want one header and 200 rows", len(lines))
				}
				if strings.Count(got, "email,verdict") != 1 {
					t.Fatal("csv header repeated per chunk")
				}
			}
			// The error says what happened and where to resume.
			e := errb.String()
			for _, want := range []string{"upstream timeout (HTTP 500)", "200 of 250", "50 not checked", "user201@example.com"} {
				if !strings.Contains(e, want) {
					t.Fatalf("stderr %q is missing %q", e, want)
				}
			}
		})
	}
}

// Results are printed as each chunk arrives, not held until the end.
func TestCLIBatchStreamsEachChunk(t *testing.T) {
	var seenAtSecondRequest int
	var out bytes.Buffer
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 2 {
			seenAtSecondRequest = strings.Count(out.String(), "@example.com")
		}
		var req struct {
			Emails []string `json:"emails"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		resp := batchResp{}
		for _, e := range req.Emails {
			resp.Results = append(resp.Results, batchItem{Result: result{Email: e, Verdict: "valid"}})
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()
	t.Setenv("DRYPROBE_API_URL", ts.URL)
	t.Setenv("DRYPROBE_API_KEY", "dp_live_test")
	t.Setenv("HOME", t.TempDir())

	var errb bytes.Buffer
	if code := run([]string{"batch", "--csv", "-"}, strings.NewReader(emailList(150)), &out, &errb); code != 0 {
		t.Fatalf("exit code %d: %s", code, errb.String())
	}
	if seenAtSecondRequest != 100 {
		t.Fatalf("%d results were on stdout when the second request started, want 100", seenAtSecondRequest)
	}
	if n := strings.Count(out.String(), "@example.com"); n != 150 {
		t.Fatalf("%d results, want 150", n)
	}
}

// A failure of the very first request prints nothing, as before.
func TestCLIBatchFirstChunkFailure(t *testing.T) {
	for _, format := range []string{"--json", "--csv", "--jsonl"} {
		fakeBatchAPI(t, 1, 402, `{"error":"monthly quota exceeded"}`)
		var out, errb bytes.Buffer
		code := run([]string{"batch", format, "-"}, strings.NewReader(emailList(120)), &out, &errb)
		if code != 3 || out.Len() != 0 {
			t.Fatalf("%s: code %d, stdout %q", format, code, out.String())
		}
		if !strings.Contains(errb.String(), "monthly quota exceeded (HTTP 402)") || strings.Contains(errb.String(), "stopped after") {
			t.Fatalf("%s: stderr %q", format, errb.String())
		}
	}
}

// The successful path is unchanged: one array, one header, exit 0.
func TestCLIBatchSuccessOutputUnchanged(t *testing.T) {
	fakeBatchAPI(t, 0, 0, "")
	var out, errb bytes.Buffer
	if code := run([]string{"batch", "--json", "-"}, strings.NewReader(emailList(230)), &out, &errb); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	var arr []batchItem
	if err := json.Unmarshal(out.Bytes(), &arr); err != nil || len(arr) != 230 {
		t.Fatalf("json: %v (%d items)", err, len(arr))
	}
	if errb.Len() != 0 {
		t.Fatalf("unexpected stderr: %s", errb.String())
	}
}
