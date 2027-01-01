package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionAndHelp(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"version"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("version exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "dryprobe ") {
		t.Fatalf("version output %q", out.String())
	}
	if currentVersion() == "" {
		t.Fatal("currentVersion returned empty")
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"help"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("help exit %d", code)
	}
	if !strings.Contains(out.String(), "dryprobe check") {
		t.Fatalf("help missing check: %s", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := run(nil, strings.NewReader(""), &out, &errb); code != 3 {
		t.Fatalf("empty args exit %d, want 3", code)
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"nope"}, strings.NewReader(""), &out, &errb); code != 3 {
		t.Fatalf("unknown command exit %d, want 3", code)
	}
}

func TestCheckMissingAPIKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DRYPROBE_API_KEY", "")
	t.Setenv("DRYPROBE_API_URL", "http://127.0.0.1:1")
	var out, errb bytes.Buffer
	code := run([]string{"check", "a@example.com"}, strings.NewReader(""), &out, &errb)
	if code != 3 {
		t.Fatalf("exit %d, want 3", code)
	}
	if !strings.Contains(errb.String(), "missing API key") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func fakeAPI(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	t.Setenv("DRYPROBE_API_URL", ts.URL)
	t.Setenv("DRYPROBE_API_KEY", "dp_live_test")
	t.Setenv("HOME", t.TempDir())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func TestCheckHumanAndJSON(t *testing.T) {
	fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/verify" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer dp_live_test" {
			t.Errorf("Authorization %q", got)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["email"] != "ok@example.com" {
			t.Errorf("email %v", body["email"])
		}
		writeJSON(w, 200, verifyResp{
			Result:  result{Email: "ok@example.com", Verdict: "valid", Reason: "accepted", LatencyMS: 12},
			Charged: 1,
		})
	})

	var out, errb bytes.Buffer
	if code := run([]string{"check", "ok@example.com"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "valid") || !strings.Contains(out.String(), "ok@example.com") {
		t.Fatalf("human output %q", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"check", "--json", "ok@example.com"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("json exit %d: %s", code, errb.String())
	}
	var vr verifyResp
	if err := json.Unmarshal(out.Bytes(), &vr); err != nil {
		t.Fatalf("json: %v (%s)", err, out.String())
	}
	if vr.Result.Verdict != "valid" || vr.Charged != 1 {
		t.Fatalf("json payload %+v", vr)
	}
}

func TestCheckExitCodes(t *testing.T) {
	cases := []struct {
		verdict string
		want    int
	}{
		{"valid", 0},
		{"invalid", 1},
		{"disposable", 1},
		{"catch_all", 2},
		{"unknown", 2},
	}
	for _, tc := range cases {
		t.Run(tc.verdict, func(t *testing.T) {
			fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, 200, verifyResp{Result: result{Email: "a@example.com", Verdict: tc.verdict}})
			})
			var out, errb bytes.Buffer
			code := run([]string{"check", "-q", "a@example.com"}, strings.NewReader(""), &out, &errb)
			if code != tc.want {
				t.Fatalf("exit %d, want %d (%s)", code, tc.want, errb.String())
			}
			if out.Len() != 0 {
				t.Fatalf("quiet printed %q", out.String())
			}
		})
	}
}

func TestCheckStdinAndFresh(t *testing.T) {
	var sawFresh bool
	fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["fresh"] == true {
			sawFresh = true
		}
		email, _ := body["email"].(string)
		verdict := "valid"
		if strings.HasPrefix(email, "bad") {
			verdict = "invalid"
		}
		writeJSON(w, 200, verifyResp{Result: result{Email: email, Verdict: verdict, Reason: "checked"}})
	})
	var out, errb bytes.Buffer
	code := run([]string{"check", "--fresh", "-"}, strings.NewReader("ok@example.com\nbad@example.com\n"), &out, &errb)
	if code != 1 {
		t.Fatalf("exit %d, want 1 (%s)", code, errb.String())
	}
	if !sawFresh {
		t.Fatal("fresh flag was not sent")
	}
	if !strings.Contains(out.String(), "ok@example.com") || !strings.Contains(out.String(), "bad@example.com") {
		t.Fatalf("stdout %q", out.String())
	}
}

func TestCheckAPIError(t *testing.T) {
	fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 401, map[string]string{"error": "invalid api key"})
	})
	var out, errb bytes.Buffer
	code := run([]string{"check", "a@example.com"}, strings.NewReader(""), &out, &errb)
	if code != 3 {
		t.Fatalf("exit %d, want 3", code)
	}
	if !strings.Contains(errb.String(), "invalid api key (HTTP 401)") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestAccount(t *testing.T) {
	fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/account" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, accountResp{Label: "prod", RemainingCredits: 42, TotalChecks: 7})
	})
	var out, errb bytes.Buffer
	if code := run([]string{"account"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "label: prod") || !strings.Contains(out.String(), "remaining_credits: 42") {
		t.Fatalf("stdout %q", out.String())
	}

	out.Reset()
	if code := run([]string{"account", "--json"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("json exit %d: %s", code, errb.String())
	}
	var acct accountResp
	if err := json.Unmarshal(out.Bytes(), &acct); err != nil || acct.RemainingCredits != 42 {
		t.Fatalf("json %+v %v", acct, err)
	}
}

func TestBatchCSVFile(t *testing.T) {
	fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/verify/batch" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Emails []string `json:"emails"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		resp := batchResp{}
		for _, e := range req.Emails {
			resp.Results = append(resp.Results, batchItem{Result: result{Email: e, Verdict: "valid", Reason: "accepted"}})
		}
		writeJSON(w, 200, resp)
	})

	dir := t.TempDir()
	path := filepath.Join(dir, "list.csv")
	if err := os.WriteFile(path, []byte("email,name\nada@example.com,Ada\nbob@example.com,Bob\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"batch", "--csv", path}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	got := out.String()
	if !strings.HasPrefix(got, "email,verdict") {
		t.Fatalf("csv header missing: %q", got)
	}
	if !strings.Contains(got, "ada@example.com") || !strings.Contains(got, "bob@example.com") {
		t.Fatalf("csv rows %q", got)
	}
}

func TestParseList(t *testing.T) {
	emails, err := parseList("list.txt", []byte("# comment\n\na@example.com\nb@example.com\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(emails, ",") != "a@example.com,b@example.com" {
		t.Fatalf("plain list %v", emails)
	}

	emails, err = parseList("-", []byte("name,email\nAda,ada@example.com\nBob,bob@example.com\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(emails, ",") != "ada@example.com,bob@example.com" {
		t.Fatalf("csv list %v", emails)
	}
}

func TestLoadConfigFromFileAndEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DRYPROBE_API_KEY", "")
	t.Setenv("DRYPROBE_API_URL", "")
	dir := filepath.Join(home, ".config", "dryprobe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"api_key":"dp_live_file","api_url":"https://example.test/"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig()
	if cfg.APIKey != "dp_live_file" {
		t.Fatalf("api key %q", cfg.APIKey)
	}
	if cfg.APIURL != "https://example.test" {
		t.Fatalf("api url %q", cfg.APIURL)
	}

	t.Setenv("DRYPROBE_API_KEY", "dp_live_env")
	t.Setenv("DRYPROBE_API_URL", "https://env.test/")
	cfg = loadConfig()
	if cfg.APIKey != "dp_live_env" || cfg.APIURL != "https://env.test" {
		t.Fatalf("env override %+v", cfg)
	}
}

func TestCheckUsageErrors(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DRYPROBE_API_KEY", "dp_live_test")
	var out, errb bytes.Buffer
	if code := run([]string{"check"}, strings.NewReader(""), &out, &errb); code != 3 {
		t.Fatalf("missing email exit %d", code)
	}
	errb.Reset()
	if code := run([]string{"batch", "--json", "--csv", "x"}, strings.NewReader(""), &out, &errb); code != 3 {
		t.Fatalf("two formats exit %d", code)
	}
	if !strings.Contains(errb.String(), "choose only one") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestAPIErrorFallback(t *testing.T) {
	if got := apiError(500, []byte("nope")); got != "HTTP 500" {
		t.Fatalf("got %q", got)
	}
}

func TestWorseAndVerdictCode(t *testing.T) {
	if worse(0, 2) != 2 || worse(2, 1) != 2 {
		t.Fatal("worse")
	}
	if verdictCode("valid") != 0 || verdictCode("other") != 3 {
		t.Fatal("verdictCode")
	}
}

func TestClientDoRejectsBadURL(t *testing.T) {
	c := &client{base: ":", key: "k", http: http.DefaultClient}
	if _, _, err := c.do(http.MethodGet, "/v1/account", nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestCheckEmptyStdin(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DRYPROBE_API_KEY", "dp_live_test")
	var out, errb bytes.Buffer
	if code := run([]string{"check", "-"}, strings.NewReader("\n"), &out, &errb); code != 3 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), "no emails on stdin") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestBatchNoEmails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DRYPROBE_API_KEY", "dp_live_test")
	var out, errb bytes.Buffer
	if code := run([]string{"batch", "-"}, strings.NewReader("# none\n"), &out, &errb); code != 3 {
		t.Fatalf("exit %d", code)
	}
}

func TestNewClientRequiresKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DRYPROBE_API_KEY", "")
	if _, err := newClient(); err == nil {
		t.Fatal("expected missing key")
	}
}

func TestPrintHumanCached(t *testing.T) {
	var b bytes.Buffer
	printHuman(&b, result{Email: "a@example.com", Verdict: "valid", Reason: "accepted", Cached: true, LatencyMS: 3})
	if !strings.Contains(b.String(), "cached") {
		t.Fatalf("%q", b.String())
	}
}

func TestBatchItemErrorHuman(t *testing.T) {
	var b bytes.Buffer
	bw := newBatchWriter(&b, false, false, false)
	bw.write([]batchItem{{Result: result{Email: "a@example.com"}, Error: "nope"}})
	bw.close()
	if !strings.Contains(b.String(), "error") || !strings.Contains(b.String(), "nope") {
		t.Fatalf("%q", b.String())
	}
}

func TestMainRunHelpDoesNotNeedNetwork(t *testing.T) {
	// Guard that help/version stay offline so packaging smoke tests can run
	// the binary without an API key.
	var out bytes.Buffer
	if code := run([]string{"--help"}, strings.NewReader(""), &out, io.Discard); code != 0 {
		t.Fatalf("exit %d", code)
	}
}
