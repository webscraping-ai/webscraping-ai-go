package webscrapingai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// newTestServer returns a server whose handler captures the most recent
// request's URL.RawQuery and serves the response defined by handler.
func newTestServer(handler http.HandlerFunc) (*httptest.Server, *capturedRequest) {
	cap := &capturedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.Method = r.Method
		cap.Path = r.URL.Path
		cap.RawQuery = r.URL.RawQuery
		cap.UserAgent = r.Header.Get("User-Agent")
		handler(w, r)
	}))
	return srv, cap
}

type capturedRequest struct {
	Method    string
	Path      string
	RawQuery  string
	UserAgent string
}

func newTestClient(t *testing.T, srv *httptest.Server) *Client {
	t.Helper()
	c, err := NewClient(&Config{
		APIKey:  "test-key",
		BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

func boolPtr(b bool) *bool        { return &b }
func intPtr(i int) *int           { return &i }
func floatPtr(f float64) *float64 { return &f }

// --- NewClient ---------------------------------------------------------

func TestNewClient_RequiresAPIKey(t *testing.T) {
	t.Setenv("WEBSCRAPING_AI_API_KEY", "")
	if _, err := NewClient(nil); err == nil {
		t.Fatal("expected error without API key")
	}
}

func TestNewClient_EnvFallback(t *testing.T) {
	t.Setenv("WEBSCRAPING_AI_API_KEY", "env-key")
	c, err := NewClient(nil)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.apiKey != "env-key" {
		t.Fatalf("apiKey = %q, want env-key", c.apiKey)
	}
}

func TestNewClient_ExplicitKeyWinsOverEnv(t *testing.T) {
	t.Setenv("WEBSCRAPING_AI_API_KEY", "env-key")
	c, err := NewClient(&Config{APIKey: "explicit"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.apiKey != "explicit" {
		t.Fatalf("apiKey = %q, want explicit", c.apiKey)
	}
}

func TestNewClient_BaseURLTrimsTrailingSlashes(t *testing.T) {
	c, err := NewClient(&Config{APIKey: "k", BaseURL: "https://example.com//"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.baseURL != "https://example.com" {
		t.Fatalf("baseURL = %q", c.baseURL)
	}
}

// --- Account ----------------------------------------------------------

func TestClient_Account(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"email":"vlad@example.com","remaining_api_calls":12345,"remaining_monthly_credits":12345,"remaining_payg_credits":500,"remaining_total_credits":12845,"resets_at":1780358400,"remaining_concurrency":7}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	info, err := c.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Email != "vlad@example.com" || info.RemainingAPICalls != 12345 ||
		info.RemainingMonthlyCredits != 12345 || info.RemainingPaygCredits != 500 ||
		info.RemainingTotalCredits != 12845 ||
		info.ResetsAt != 1780358400 || info.RemainingConcurrency != 7 {
		t.Fatalf("unexpected AccountInfo: %+v", info)
	}
	if cap.Path != "/account" {
		t.Fatalf("path = %q", cap.Path)
	}
	if cap.RawQuery != "api_key=test-key" {
		t.Fatalf("RawQuery = %q", cap.RawQuery)
	}
	if !strings.HasPrefix(cap.UserAgent, "webscraping-ai-go/") {
		t.Fatalf("User-Agent = %q", cap.UserAgent)
	}
}

// --- HTML -------------------------------------------------------------

func TestClient_HTML_BasicURL(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>ok</html>"))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.HTML(context.Background(), &HTMLOptions{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if out != "<html>ok</html>" {
		t.Fatalf("got %q", out)
	}
	if cap.Path != "/html" {
		t.Fatalf("path = %q", cap.Path)
	}
	if !strings.Contains(cap.RawQuery, "url=https%3A%2F%2Fexample.com") {
		t.Fatalf("RawQuery missing url: %q", cap.RawQuery)
	}
}

func TestClient_HTML_PropagatesCommonOptions(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	_, err := c.HTML(context.Background(), &HTMLOptions{
		URL: "https://example.com",
		CommonOptions: CommonOptions{
			Headers:    map[string]string{"X-Custom": "yes"},
			Timeout:    intPtr(15000),
			JS:         boolPtr(false),
			Proxy:      "residential",
			Country:    "us",
			ErrorOn404: boolPtr(true),
		},
	})
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	q := cap.RawQuery
	for _, want := range []string{
		"headers%5BX-Custom%5D=yes",
		"timeout=15000",
		"js=false",
		"proxy=residential",
		"country=us",
		"error_on_404=true",
	} {
		if !strings.Contains(q, want) {
			t.Errorf("query missing %q in %q", want, q)
		}
	}
}

// --- Text -------------------------------------------------------------

func TestClient_Text(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello world"))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Text(context.Background(), &TextOptions{
		URL:         "https://example.com",
		TextFormat:  "json",
		ReturnLinks: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Text: %v", err)
	}
	if out != "hello world" {
		t.Fatalf("got %q", out)
	}
	if !strings.Contains(cap.RawQuery, "text_format=json") || !strings.Contains(cap.RawQuery, "return_links=true") {
		t.Fatalf("RawQuery = %q", cap.RawQuery)
	}
}

// --- Selected ---------------------------------------------------------

func TestClient_Selected(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<h1>Title</h1>"))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Selected(context.Background(), &SelectedOptions{
		URL:      "https://example.com",
		Selector: "h1",
	})
	if err != nil {
		t.Fatalf("Selected: %v", err)
	}
	if out != "<h1>Title</h1>" {
		t.Fatalf("got %q", out)
	}
	if !strings.Contains(cap.RawQuery, "selector=h1") {
		t.Fatalf("RawQuery = %q", cap.RawQuery)
	}
}

func TestClient_Selected_OptionalSelector(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>ok</html>"))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Selected(context.Background(), &SelectedOptions{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("Selected: %v", err)
	}
	if out != "<html>ok</html>" {
		t.Fatalf("got %q", out)
	}
	// With no selector, the param must be omitted entirely.
	if strings.Contains(cap.RawQuery, "selector=") {
		t.Fatalf("selector should be omitted: %q", cap.RawQuery)
	}
}

// --- SelectedMultiple -------------------------------------------------

func TestClient_SelectedMultiple(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[["Title"],["First para"]]`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.SelectedMultiple(context.Background(), &SelectedMultipleOptions{
		URL:       "https://example.com",
		Selectors: []string{"h1", "p"},
	})
	if err != nil {
		t.Fatalf("SelectedMultiple: %v", err)
	}
	if len(out) != 2 || out[0][0] != "Title" || out[1][0] != "First para" {
		t.Fatalf("unexpected shape: %+v", out)
	}
	// Selectors must repeat the same key without brackets.
	if !strings.Contains(cap.RawQuery, "selectors=h1&selectors=p") {
		t.Fatalf("RawQuery = %q", cap.RawQuery)
	}
}

// Selectors is required by the API; without it the API returns a billed
// [[]]. The client does not validate it, it only omits the param.
func TestClient_SelectedMultiple_NoSelectorsOmitsParam(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[[]]`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.SelectedMultiple(context.Background(), &SelectedMultipleOptions{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("SelectedMultiple: %v", err)
	}
	if len(out) != 1 || len(out[0]) != 0 {
		t.Fatalf("unexpected shape: %+v", out)
	}
	// With no selectors, the param must be omitted entirely.
	if strings.Contains(cap.RawQuery, "selectors=") {
		t.Fatalf("selectors should be omitted: %q", cap.RawQuery)
	}
}

// --- Question ---------------------------------------------------------

func TestClient_Question_UnwrapsJSONString(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`"This page is about an example domain."`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Question(context.Background(), &QuestionOptions{
		URL:      "https://example.com",
		Question: "What is this page?",
	})
	if err != nil {
		t.Fatalf("Question: %v", err)
	}
	if out != "This page is about an example domain." {
		t.Fatalf("got %q", out)
	}
}

// --- Fields -----------------------------------------------------------

func TestClient_Fields(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"title":"Example Domain","description":null}}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Fields(context.Background(), &FieldsOptions{
		URL:    "https://example.com",
		Fields: map[string]string{"title": "Page title", "description": "Short description"},
	})
	if err != nil {
		t.Fatalf("Fields: %v", err)
	}
	if out.Result["title"] != "Example Domain" {
		t.Fatalf("title = %q", out.Result["title"])
	}
	// Fields use deepObject brackets.
	if !strings.Contains(cap.RawQuery, "fields%5Btitle%5D=Page%20title") {
		t.Fatalf("RawQuery missing deepObject fields: %q", cap.RawQuery)
	}
}

// --- Serp -------------------------------------------------------------

// serpBody keeps search_information.total_results (no longer returned by the
// API) only to check that the deprecated TotalResults field still decodes.
const serpBody = `{
  "search_parameters": {"engine":"google","q":"coffee machines","gl":"de","hl":"de","page":2,"location_used":"Berlin,Berlin,Germany","lat":52.52,"lon":13.405},
  "search_information": {"query_displayed":"coffee machines","organic_results_state":"Results for exact spelling","total_results":160000000},
  "organic_results": [
    {"position":1,"title":"Best Coffee Machines","link":"https://www.example.com/best","domain":"example.com","displayed_link":"www.example.com › Reviews","snippet":"We tested 20 machines","date":"Apr 13, 2026"},
    {"position":2,"title":"Other","link":"https://other.test/","domain":"other.test","displayed_link":"other.test"}
  ],
  "related_searches": [{"query":"best espresso machine"}],
  "pagination": {"current":2,"next":3}
}`

func TestClient_Serp(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(serpBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Serp(context.Background(), &SerpOptions{
		Q:      "coffee machines",
		Engine: "google",
		GL:     "de",
		HL:     "de",
		Page:   intPtr(2),
	})
	if err != nil {
		t.Fatalf("Serp: %v", err)
	}
	if cap.Method != http.MethodGet || cap.Path != "/serp" {
		t.Fatalf("request = %s %s", cap.Method, cap.Path)
	}
	want := "api_key=test-key&q=coffee%20machines&engine=google&gl=de&hl=de&page=2"
	if cap.RawQuery != want {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, want)
	}

	if out.SearchParameters.Q != "coffee machines" || out.SearchParameters.Page != 2 {
		t.Fatalf("SearchParameters = %+v", out.SearchParameters)
	}
	info := out.SearchInformation
	if info.OrganicResultsState != "Results for exact spelling" || info.ShowingResultsFor != nil ||
		info.TotalResults == nil || *info.TotalResults != 160000000 {
		t.Fatalf("SearchInformation = %+v", info)
	}
	if len(out.OrganicResults) != 2 {
		t.Fatalf("OrganicResults len = %d", len(out.OrganicResults))
	}
	first := out.OrganicResults[0]
	if first.Position != 1 || first.Domain != "example.com" || first.DisplayedLink != "www.example.com › Reviews" ||
		first.Snippet == nil || *first.Snippet != "We tested 20 machines" || first.Date == nil {
		t.Fatalf("OrganicResults[0] = %+v", first)
	}
	if second := out.OrganicResults[1]; second.Snippet != nil || second.Date != nil {
		t.Fatalf("absent optional fields should be nil: %+v", second)
	}
	if len(out.RelatedSearches) != 1 || out.RelatedSearches[0].Query != "best espresso machine" {
		t.Fatalf("RelatedSearches = %+v", out.RelatedSearches)
	}
	if out.Pagination.Current != 2 || out.Pagination.Next == nil || *out.Pagination.Next != 3 {
		t.Fatalf("Pagination = %+v", out.Pagination)
	}
}

func TestClient_Serp_OnlyQuery(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"search_parameters":{"engine":"google","q":"asdf","gl":"us","hl":"en","page":1},"search_information":{"query_displayed":"asdf","organic_results_state":"Fully empty"},"organic_results":[],"pagination":{"current":1}}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Serp(context.Background(), &SerpOptions{Q: "asdf"})
	if err != nil {
		t.Fatalf("Serp: %v", err)
	}
	// Optional params are omitted so the API applies its defaults.
	if cap.RawQuery != "api_key=test-key&q=asdf" {
		t.Fatalf("RawQuery = %q", cap.RawQuery)
	}
	if out.SearchInformation.OrganicResultsState != "Fully empty" || len(out.OrganicResults) != 0 ||
		out.RelatedSearches != nil || out.Pagination.Next != nil || out.SearchInformation.TotalResults != nil {
		t.Fatalf("unexpected result: %+v", out)
	}
}

func TestClient_Serp_ErrorMapping(t *testing.T) {
	// /serp error bodies need not follow the scraping Error envelope.
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(402)
		_, _ = w.Write([]byte(`{"message":"Your requests quota is exceeded."}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	_, err := c.Serp(context.Background(), &SerpOptions{Q: "coffee machines"})
	var pr *PaymentRequiredError
	if !errors.As(err, &pr) {
		t.Fatalf("expected *PaymentRequiredError, got %v", err)
	}
	if pr.HTTPStatus != 402 || pr.Message != "Your requests quota is exceeded." {
		t.Fatalf("APIError = %+v", pr.APIError)
	}
}

func TestClient_Serp_ErrorWithoutMessage(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"error":"upstream failed"}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	_, err := c.Serp(context.Background(), &SerpOptions{Q: "coffee machines"})
	var se *ServerError
	if !errors.As(err, &se) {
		t.Fatalf("expected *ServerError, got %v", err)
	}
	if se.Message != `{"error":"upstream failed"}` {
		t.Fatalf("Message = %q", se.Message)
	}
}

// --- Required-arg validation -----------------------------------------

func TestClient_MissingURL(t *testing.T) {
	c, _ := NewClient(&Config{APIKey: "k"})
	if _, err := c.HTML(context.Background(), &HTMLOptions{}); err == nil {
		t.Error("HTML should require URL")
	}
	if _, err := c.Text(context.Background(), &TextOptions{}); err == nil {
		t.Error("Text should require URL")
	}
	if _, err := c.Selected(context.Background(), &SelectedOptions{}); err == nil {
		t.Error("Selected should require URL")
	}
	if _, err := c.SelectedMultiple(context.Background(), &SelectedMultipleOptions{}); err == nil {
		t.Error("SelectedMultiple should require URL")
	}
	if _, err := c.Question(context.Background(), &QuestionOptions{URL: "x"}); err == nil {
		t.Error("Question should require Question")
	}
	if _, err := c.Fields(context.Background(), &FieldsOptions{URL: "x"}); err == nil {
		t.Error("Fields should require Fields")
	}
	if _, err := c.Serp(context.Background(), &SerpOptions{}); err == nil {
		t.Error("Serp should require Q")
	}
	if _, err := c.Serp(context.Background(), nil); err == nil {
		t.Error("Serp should reject nil opts")
	}
}

// --- Error mapping ----------------------------------------------------

func TestClient_ErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		check  func(error) bool
	}{
		{400, func(e error) bool { var t *BadRequestError; return errors.As(e, &t) }},
		{402, func(e error) bool { var t *PaymentRequiredError; return errors.As(e, &t) }},
		{403, func(e error) bool { var t *AuthenticationError; return errors.As(e, &t) }},
		{429, func(e error) bool { var t *RateLimitError; return errors.As(e, &t) }},
		{500, func(e error) bool { var t *ServerError; return errors.As(e, &t) }},
		{504, func(e error) bool { var t *GatewayTimeoutError; return errors.As(e, &t) }},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprintf(w, `{"message":"boom","status_code":%d,"status_message":"bad upstream","body":"target body"}`, tc.status)
			})
			defer srv.Close()
			c := newTestClient(t, srv)
			_, err := c.HTML(context.Background(), &HTMLOptions{URL: "x"})
			if err == nil {
				t.Fatalf("expected error")
			}
			if !tc.check(err) {
				t.Fatalf("typed-check failed: %v", err)
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("should unwrap to *APIError")
			}
			if apiErr.HTTPStatus != tc.status {
				t.Fatalf("HTTPStatus = %d, want %d", apiErr.HTTPStatus, tc.status)
			}
			if apiErr.Message != "boom" || apiErr.StatusCode != tc.status || apiErr.Body != "target body" {
				t.Fatalf("APIError envelope not parsed: %+v", apiErr)
			}
		})
	}
}

func TestClient_ErrorBodyNotJSON(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		_, _ = w.Write([]byte("text-only body"))
	})
	defer srv.Close()
	c := newTestClient(t, srv)
	_, err := c.HTML(context.Background(), &HTMLOptions{URL: "x"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %v", err)
	}
	if apiErr.Message != "text-only body" {
		t.Fatalf("Message = %q", apiErr.Message)
	}
}

// --- Transport errors -------------------------------------------------

func TestClient_TimeoutOnContextDeadline(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	})
	defer srv.Close()
	c := newTestClient(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := c.HTML(ctx, &HTMLOptions{URL: "x"})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("expected *TimeoutError, got %v", err)
	}
}

func TestClient_ConnectionErrorOnRefused(t *testing.T) {
	c, _ := NewClient(&Config{
		APIKey:  "k",
		BaseURL: "http://127.0.0.1:1", // unlikely to be listening
	})
	_, err := c.HTML(context.Background(), &HTMLOptions{URL: "x"})
	var ce *ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConnectionError, got %v", err)
	}
}

func TestClient_DefaultTimeoutApplied(t *testing.T) {
	// 200ms server pause; client has 30ms default timeout, no
	// context deadline.
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	})
	defer srv.Close()
	c, _ := NewClient(&Config{
		APIKey:  "k",
		BaseURL: srv.URL,
		Timeout: 30 * time.Millisecond,
	})
	_, err := c.HTML(context.Background(), &HTMLOptions{URL: "x"})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("expected *TimeoutError, got %v", err)
	}
}

// --- Marker interface -------------------------------------------------

func TestClient_ErrorsImplementMarker(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"message":"rl"}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)
	_, err := c.HTML(context.Background(), &HTMLOptions{URL: "x"})
	var marker Error
	if !errors.As(err, &marker) {
		t.Fatalf("expected Error marker, got %v", err)
	}
}

// --- Serp argument validation ----------------------------------------

func TestClient_Serp_RejectsInvalidArgsBeforeRequest(t *testing.T) {
	hits := 0
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) { hits++ })
	defer srv.Close()
	c := newTestClient(t, srv)

	cases := map[string]*SerpOptions{
		"empty q":      {Q: ""},
		"whitespace q": {Q: " \t\n "},
		"page 0":       {Q: "coffee", Page: intPtr(0)},
		"page -1":      {Q: "coffee", Page: intPtr(-1)},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Serp(context.Background(), opts); err == nil {
				t.Fatalf("expected an error for %s", name)
			}
		})
	}
	if hits != 0 {
		t.Fatalf("invalid args reached the server %d times", hits)
	}
}

func TestClient_Serp_SendsQUntrimmedAndPageOne(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(serpBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	if _, err := c.Serp(context.Background(), &SerpOptions{Q: " coffee ", Page: intPtr(1)}); err != nil {
		t.Fatalf("Serp: %v", err)
	}
	if want := "api_key=test-key&q=%20coffee%20&page=1"; cap.RawQuery != want {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, want)
	}
}

// --- Serp location + pages ------------------------------------------

const serpPagesBody = `{
  "search_parameters": {"engine":"google","q":"coffee machines","gl":"us","hl":"en","page":1,"pages":2,"location_requested":"Austin, TX","location_used":"Austin,Texas,United States","radius":500},
  "search_information": {"query_displayed":"coffee machines","organic_results_state":"Results for exact spelling"},
  "organic_results": [
    {"position":1,"title":"A","link":"https://a.test/","domain":"a.test","displayed_link":"a.test","page":1},
    {"position":11,"title":"B","link":"https://b.test/","domain":"b.test","displayed_link":"b.test","page":2}
  ],
  "pagination": {"current":2,"next":3,"pages_returned":2}
}`

func TestClient_Serp_LocationAndPages(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(serpPagesBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Serp(context.Background(), &SerpOptions{
		Q:        "coffee machines",
		Pages:    intPtr(2),
		Location: " Austin, TX ",
		Radius:   intPtr(500),
	})
	if err != nil {
		t.Fatalf("Serp: %v", err)
	}
	// Location is sent untrimmed.
	if want := "api_key=test-key&q=coffee%20machines&pages=2&location=%20Austin%2C%20TX%20&radius=500"; cap.RawQuery != want {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, want)
	}
	sp := out.SearchParameters
	if sp.Pages == nil || *sp.Pages != 2 || sp.LocationRequested == nil || *sp.LocationRequested != "Austin, TX" ||
		sp.LocationUsed == nil || *sp.LocationUsed != "Austin,Texas,United States" ||
		sp.Radius == nil || *sp.Radius != 500 || sp.Lat != nil || sp.Lon != nil {
		t.Fatalf("SearchParameters = %+v", sp)
	}
	if len(out.OrganicResults) != 2 || out.OrganicResults[1].Position != 11 ||
		out.OrganicResults[1].Page == nil || *out.OrganicResults[1].Page != 2 {
		t.Fatalf("OrganicResults = %+v", out.OrganicResults)
	}
	if out.Pagination.PagesReturned == nil || *out.Pagination.PagesReturned != 2 {
		t.Fatalf("Pagination = %+v", out.Pagination)
	}
}

func TestClient_Serp_PagesCappedAtPage3(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"organic_results":[],"pagination":{"current":2,"pages_returned":2,"pages_capped":true}}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Serp(context.Background(), &SerpOptions{Q: "coffee", Page: intPtr(2), Pages: intPtr(3)})
	if err != nil {
		t.Fatalf("Serp: %v", err)
	}
	p := out.Pagination
	if !p.PagesCapped || p.Next != nil || p.PagesReturned == nil || *p.PagesReturned != 2 {
		t.Fatalf("Pagination = %+v", p)
	}
}

func TestClient_Serp_SinglePageOmitsPagesFields(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(serpBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Serp(context.Background(), &SerpOptions{Q: "coffee machines"})
	if err != nil {
		t.Fatalf("Serp: %v", err)
	}
	sp := out.SearchParameters
	if sp.Pages != nil || sp.LocationRequested != nil || sp.Radius != nil ||
		out.OrganicResults[0].Page != nil || out.Pagination.PagesReturned != nil || out.Pagination.PagesCapped {
		t.Fatalf("absent optional fields should be nil: %+v", out)
	}
	// Without a location the search still runs from the GL capital.
	if sp.LocationUsed == nil || *sp.LocationUsed != "Berlin,Berlin,Germany" ||
		sp.Lat == nil || *sp.Lat != 52.52 || sp.Lon == nil || *sp.Lon != 13.405 {
		t.Fatalf("fallback location = %+v", sp)
	}
}

func TestClient_Serp_LatLonWireFormat(t *testing.T) {
	cases := []struct {
		lat, lon         float64
		wantLat, wantLon string
	}{
		{30.2672, -97.7431, "30.2672", "-97.7431"},
		{0, 0, "0", "0"},
		{math.Copysign(0, -1), math.Copysign(0, -1), "0", "0"},
		{1e-7, -1e-7, "0.0000001", "-0.0000001"},
		{1e-9, -1e-9, "0", "0"},
		{1e-5, 1.5e-6, "0.00001", "0.0000015"},
		{48, -180, "48", "-180"},
		{90, 100, "90", "100"},
		{-33.86882, 151.2092955, "-33.86882", "151.2092955"},
		{12.34567891, 0.12345675, "12.3456789", "0.1234568"},
	}
	var raw string
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		raw = r.URL.RawQuery
		_, _ = w.Write([]byte(serpBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	for _, tc := range cases {
		if _, err := c.Serp(context.Background(), &SerpOptions{Q: "x", Lat: floatPtr(tc.lat), Lon: floatPtr(tc.lon)}); err != nil {
			t.Fatalf("Serp(%v, %v): %v", tc.lat, tc.lon, err)
		}
		if want := "api_key=test-key&q=x&lat=" + tc.wantLat + "&lon=" + tc.wantLon; raw != want {
			t.Errorf("lat=%v lon=%v: RawQuery = %q, want %q", tc.lat, tc.lon, raw, want)
		}
	}
}

func TestFormatCoord_MatchesServerPattern(t *testing.T) {
	pattern := regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	for _, v := range []float64{0, 1e-7, 1e-9, -1e-20, 1e-300, 5e-324, 179.99999999, -89.9999999, 1e21, 123456789.123} {
		if s := formatCoord(v); !pattern.MatchString(s) {
			t.Errorf("formatCoord(%v) = %q, not a plain decimal", v, s)
		}
	}
}

func TestClient_Serp_RejectsInvalidLocationArgsBeforeRequest(t *testing.T) {
	hits := 0
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) { hits++ })
	defer srv.Close()
	c := newTestClient(t, srv)

	cases := map[string]*SerpOptions{
		"pages 0":       {Q: "coffee", Pages: intPtr(0)},
		"pages -1":      {Q: "coffee", Pages: intPtr(-1)},
		"radius 0":      {Q: "coffee", Lat: floatPtr(1), Lon: floatPtr(1), Radius: intPtr(0)},
		"radius -5":     {Q: "coffee", Location: "Austin, TX", Radius: intPtr(-5)},
		"lat NaN":       {Q: "coffee", Lat: floatPtr(math.NaN()), Lon: floatPtr(1)},
		"lat +Inf":      {Q: "coffee", Lat: floatPtr(math.Inf(1)), Lon: floatPtr(1)},
		"lon -Inf":      {Q: "coffee", Lat: floatPtr(1), Lon: floatPtr(math.Inf(-1))},
		"lon NaN":       {Q: "coffee", Lat: floatPtr(1), Lon: floatPtr(math.NaN())},
		"lat only -Inf": {Q: "coffee", Lat: floatPtr(math.Inf(-1))},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Serp(context.Background(), opts); err == nil {
				t.Fatalf("expected an error for %s", name)
			}
		})
	}
	if hits != 0 {
		t.Fatalf("invalid args reached the server %d times", hits)
	}
}

func TestClient_Serp_LeavesLocationCombinationsToServer(t *testing.T) {
	// Mutual exclusivity and ranges are server-side only (free 400).
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"message":"location cannot be combined with uule"}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	_, err := c.Serp(context.Background(), &SerpOptions{Q: "x", Location: "Austin", UULE: "w+CAIQICI", Pages: intPtr(9), Radius: intPtr(5000)})
	var br *BadRequestError
	if !errors.As(err, &br) {
		t.Fatalf("expected *BadRequestError, got %v", err)
	}
	if want := "api_key=test-key&q=x&pages=9&location=Austin&uule=w%2BCAIQICI&radius=5000"; cap.RawQuery != want {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, want)
	}
}

// --- SerpLocations ----------------------------------------------------

const serpLocationsBody = `[
  {"id":"1026201","google_id":1026201,"google_parent_id":21176,"name":"Austin","canonical_name":"Austin,Texas,United States","country_code":"US","target_type":"City","reach":974447,"gps":[-97.7431,30.2672]},
  {"id":"2840","google_id":2840,"name":"United States","canonical_name":"United States","country_code":"US","target_type":"Country","reach":9007199254740993,"gps":[-77.0369,38.9072]}
]`

func TestClient_SerpLocations(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(serpLocationsBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.SerpLocations(context.Background(), &SerpLocationsOptions{Q: "austin", Limit: intPtr(3)})
	if err != nil {
		t.Fatalf("SerpLocations: %v", err)
	}
	if cap.Method != http.MethodGet || cap.Path != "/serp/locations" {
		t.Fatalf("request = %s %s", cap.Method, cap.Path)
	}
	if want := "api_key=test-key&q=austin&limit=3"; cap.RawQuery != want {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, want)
	}
	if len(out) != 2 {
		t.Fatalf("len = %d", len(out))
	}
	a := out[0]
	if a.ID != "1026201" || a.GoogleID != 1026201 || a.GoogleParentID == nil || *a.GoogleParentID != 21176 ||
		a.Name != "Austin" || a.CanonicalName != "Austin,Texas,United States" || a.CountryCode != "US" ||
		a.TargetType != "City" || a.Reach != 974447 || len(a.GPS) != 2 || a.GPS[0] != -97.7431 || a.GPS[1] != 30.2672 {
		t.Fatalf("out[0] = %+v", a)
	}
	us := out[1]
	if us.GoogleParentID != nil || us.TargetType != "Country" || us.Reach != 9007199254740993 {
		t.Fatalf("out[1] = %+v", us)
	}
}

func TestClient_SerpLocations_NilOptsSendsNoParams(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"2840","google_id":2840,"google_parent_id":null,"name":"United States","canonical_name":"United States","country_code":"US","target_type":"Country","reach":1,"gps":[0,0]}]`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.SerpLocations(context.Background(), nil)
	if err != nil {
		t.Fatalf("SerpLocations: %v", err)
	}
	if cap.RawQuery != "api_key=test-key" {
		t.Fatalf("RawQuery = %q", cap.RawQuery)
	}
	if len(out) != 1 || out[0].GoogleParentID != nil {
		t.Fatalf("out = %+v", out)
	}
}

func TestClient_SerpLocations_RejectsInvalidLimitBeforeRequest(t *testing.T) {
	hits := 0
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) { hits++ })
	defer srv.Close()
	c := newTestClient(t, srv)

	for _, limit := range []int{0, -1} {
		if _, err := c.SerpLocations(context.Background(), &SerpLocationsOptions{Limit: intPtr(limit)}); err == nil {
			t.Fatalf("expected an error for limit %d", limit)
		}
	}
	if hits != 0 {
		t.Fatalf("invalid args reached the server %d times", hits)
	}
}

func TestClient_SerpLocations_BadRequestMapping(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"message":"Invalid limit parameter: expected a whole number from 1 to 10"}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	_, err := c.SerpLocations(context.Background(), &SerpLocationsOptions{Limit: intPtr(11)})
	var br *BadRequestError
	if !errors.As(err, &br) || !strings.Contains(br.Message, "Invalid limit") {
		t.Fatalf("expected *BadRequestError, got %v", err)
	}
}

// --- Base URL validation ----------------------------------------------

func TestNewClient_RejectsInvalidBaseURL(t *testing.T) {
	for _, base := range []string{"http://bad host", "ftp://example.com", "example.com", "http://", "://x"} {
		if _, err := NewClient(&Config{APIKey: "secret-key-123456", BaseURL: base}); err == nil {
			t.Errorf("BaseURL %q should be rejected", base)
		} else if strings.Contains(err.Error(), "secret-key-123456") {
			t.Errorf("error leaks key: %v", err)
		}
	}
}

// --- API key never leaks into transport errors -------------------------

const leakKey = "secret-key-123456"

func assertNoKeyInChain(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for e := err; e != nil; e = errors.Unwrap(e) {
		msg := e.Error()
		if strings.Contains(msg, leakKey) || (strings.Contains(msg, "api_key=") && !strings.Contains(msg, "api_key=REDACTED")) {
			t.Fatalf("error chain leaks the API key: %T: %s", e, msg)
		}
		var urlErr *url.Error
		if errors.As(e, &urlErr) {
			t.Fatalf("error chain still contains a *url.Error: %v", urlErr)
		}
	}
}

func newSlowServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	return srv
}

func TestClient_TimeoutErrorDoesNotLeakKey(t *testing.T) {
	srv := newSlowServer(t)
	c, err := NewClient(&Config{APIKey: leakKey, BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err = c.Serp(ctx, &SerpOptions{Q: "x"})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("expected *TimeoutError, got %v", err)
	}
	assertNoKeyInChain(t, err)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("errors.Is(err, context.DeadlineExceeded) = false for %v", err)
	}
}

func TestClient_DefaultTimeoutDoesNotLeakKey(t *testing.T) {
	srv := newSlowServer(t)
	c, err := NewClient(&Config{APIKey: leakKey, BaseURL: srv.URL, Timeout: 30 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.HTML(context.Background(), &HTMLOptions{URL: "x"})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("expected *TimeoutError, got %v", err)
	}
	assertNoKeyInChain(t, err)
}

func TestClient_CancelledContextDoesNotLeakKey(t *testing.T) {
	srv := newSlowServer(t)
	c, err := NewClient(&Config{APIKey: leakKey, BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	_, err = c.Serp(ctx, &SerpOptions{Q: "x"})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("expected *TimeoutError, got %v", err)
	}
	assertNoKeyInChain(t, err)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("errors.Is(err, context.Canceled) = false for %v", err)
	}

	// Already-cancelled context: fails before a connection is made.
	done, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	_, err = c.Serp(done, &SerpOptions{Q: "x"})
	assertNoKeyInChain(t, err)
}

func TestClient_ConnectionErrorDoesNotLeakKey(t *testing.T) {
	c, err := NewClient(&Config{APIKey: leakKey, BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Serp(context.Background(), &SerpOptions{Q: "x"})
	var ce *ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConnectionError, got %v", err)
	}
	assertNoKeyInChain(t, err)
}

func TestSanitizeCause_RedactsResidualKey(t *testing.T) {
	c := &Client{apiKey: leakKey}
	err := c.sanitizeCause(fmt.Errorf("wrapped: %w", errors.New("GET /x?api_key="+leakKey+"&q=1 failed")))
	assertNoKeyInChain(t, err)
	if !strings.Contains(err.Error(), "api_key=REDACTED") {
		t.Fatalf("unexpected message: %v", err)
	}
	plain := errors.New("connection reset")
	if got := c.sanitizeCause(plain); got != plain {
		t.Fatalf("clean errors should pass through unchanged, got %v", got)
	}
}

// --- Data -------------------------------------------------------------

const dataBody = `{
  "request_parameters": {"url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ","provider":"youtube","type":"video"},
  "parse_status": "ok",
  "data": {"video_id":"dQw4w9WgXcQ","title":"Never Gonna Give You Up","view_count":1600000000,"transcript":null}
}`

func TestClient_Data(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(dataBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Data(context.Background(), &DataOptions{
		URL:                "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=1s",
		Country:            "de",
		Transcript:         boolPtr(true),
		TranscriptLanguage: "en",
		Params:             map[string]string{"zeta": "a b", "alpha": "x&y=z", "k&v=1": "ok"},
	})
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	if cap.Method != http.MethodGet || cap.Path != "/data" {
		t.Fatalf("request = %s %s", cap.Method, cap.Path)
	}
	want := "api_key=test-key&url=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3DdQw4w9WgXcQ%26t%3D1s" +
		"&country=de&transcript=true&transcript_language=en" +
		"&alpha=x%26y%3Dz&k%26v%3D1=ok&zeta=a%20b"
	if cap.RawQuery != want {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, want)
	}
	// The server sees exactly one api_key and one url.
	parsed, _ := url.ParseQuery(cap.RawQuery)
	if len(parsed["api_key"]) != 1 || len(parsed["url"]) != 1 || parsed["k&v=1"][0] != "ok" {
		t.Fatalf("parsed query = %v", parsed)
	}

	rp := out.RequestParameters
	if rp.Provider != "youtube" || rp.Type != "video" || rp.URL != "https://www.youtube.com/watch?v=dQw4w9WgXcQ" {
		t.Fatalf("RequestParameters = %+v", rp)
	}
	if out.ParseStatus != "ok" {
		t.Fatalf("ParseStatus = %q", out.ParseStatus)
	}
	var data map[string]any
	if err := json.Unmarshal(out.Data, &data); err != nil {
		t.Fatalf("Data is not a JSON object: %v", err)
	}
	if data["title"] != "Never Gonna Give You Up" || data["view_count"].(float64) != 1600000000 {
		t.Fatalf("data = %v", data)
	}
	if v, ok := data["transcript"]; !ok || v != nil {
		t.Fatalf("null fields inside data should survive: %v", data)
	}
}

func TestClient_Data_TranscriptFalse(t *testing.T) {
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(dataBody))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	if _, err := c.Data(context.Background(), &DataOptions{URL: "https://x.com/a/status/1", Transcript: boolPtr(false)}); err != nil {
		t.Fatalf("Data: %v", err)
	}
	if want := "api_key=test-key&url=https%3A%2F%2Fx.com%2Fa%2Fstatus%2F1&transcript=false"; cap.RawQuery != want {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, want)
	}
}

func TestClient_Data_UnknownSiteSentUnmodified(t *testing.T) {
	// No client-side site allowlist or URL normalisation: any URL goes to
	// the server byte for byte, and whatever provider/type/status comes
	// back round-trips.
	srv, cap := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"request_parameters":{"url":"https://example.com/anything","provider":"brand_new_site","type":"hologram"},"parse_status":"partially_parsed","data":{"nested":{"a":[1,2]}}}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	const target = "  https://Example.COM/A%2Fb/ünï?x=1&y=a b#Frag  "
	out, err := c.Data(context.Background(), &DataOptions{URL: target})
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	const wantQuery = "api_key=test-key&url=%20%20https%3A%2F%2FExample.COM%2FA%252Fb%2F%C3%BCn%C3%AF%3Fx%3D1%26y%3Da%20b%23Frag%20%20"
	if cap.RawQuery != wantQuery {
		t.Fatalf("RawQuery = %q, want %q", cap.RawQuery, wantQuery)
	}
	parsed, _ := url.ParseQuery(cap.RawQuery)
	if got := parsed["url"]; len(got) != 1 || got[0] != target {
		t.Fatalf("server received url %q, want %q", got, target)
	}
	if out.RequestParameters.Provider != "brand_new_site" || out.RequestParameters.Type != "hologram" ||
		out.ParseStatus != "partially_parsed" || string(out.Data) != `{"nested":{"a":[1,2]}}` {
		t.Fatalf("unexpected result: %+v (data %s)", out, out.Data)
	}
}

func TestClient_Data_NullData(t *testing.T) {
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"request_parameters":{"url":"https://www.tiktok.com/@x","provider":"tiktok","type":"profile"},"parse_status":"parse_failed","data":null}`))
	})
	defer srv.Close()
	c := newTestClient(t, srv)

	out, err := c.Data(context.Background(), &DataOptions{URL: "https://www.tiktok.com/@x"})
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	if out.ParseStatus != "parse_failed" || out.Data != nil || out.RequestParameters.Provider != "tiktok" {
		t.Fatalf("unexpected result: %+v (data %q)", out, out.Data)
	}
}

func TestClient_Data_RejectsInvalidArgsBeforeRequest(t *testing.T) {
	hits := 0
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) { hits++ })
	defer srv.Close()
	c := newTestClient(t, srv)

	u := "https://www.youtube.com/watch?v=1"
	cases := map[string]*DataOptions{
		"nil opts":        nil,
		"empty url":       {URL: ""},
		"whitespace url":  {URL: " \t\n "},
		"extra api_key":   {URL: u, Params: map[string]string{"api_key": "other"}},
		"extra API_KEY":   {URL: u, Params: map[string]string{"API_KEY": "other"}},
		"extra api_key[]": {URL: u, Params: map[string]string{"api_key[]": "other"}},
		"extra url":       {URL: u, Params: map[string]string{"url": "https://evil.test"}},
		"extra url[0]":    {URL: u, Params: map[string]string{"url[0]": "https://evil.test"}},
		"extra blank key": {URL: u, Params: map[string]string{"": "v"}},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Data(context.Background(), opts); err == nil {
				t.Fatalf("expected an error for %s", name)
			}
		})
	}
	if hits != 0 {
		t.Fatalf("invalid args reached the server %d times", hits)
	}
}

func TestClient_Data_RejectsTypedParamNamesInExtras(t *testing.T) {
	hits := 0
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) { hits++ })
	defer srv.Close()
	c := newTestClient(t, srv)

	cases := map[string]struct {
		opts  *DataOptions
		field string
	}{
		"country unset":             {&DataOptions{URL: "u", Params: map[string]string{"country": "gb"}}, "Country"},
		"country set":               {&DataOptions{URL: "u", Country: "us", Params: map[string]string{"country": "de"}}, "Country"},
		"transcript unset":          {&DataOptions{URL: "u", Params: map[string]string{"transcript": "true"}}, "Transcript"},
		"transcript set":            {&DataOptions{URL: "u", Transcript: boolPtr(true), Params: map[string]string{"transcript": "false"}}, "Transcript"},
		"transcript_language unset": {&DataOptions{URL: "u", Params: map[string]string{"transcript_language": "de"}}, "TranscriptLanguage"},
		"Country upper-case":        {&DataOptions{URL: "u", Params: map[string]string{"Country": "de"}}, "Country"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := c.Data(context.Background(), tc.opts)
			if err == nil {
				t.Fatalf("expected an error for %s", name)
			}
			if !strings.Contains(err.Error(), "DataOptions."+tc.field) {
				t.Fatalf("error should name the option to use: %v", err)
			}
		})
	}
	if hits != 0 {
		t.Fatalf("invalid args reached the server %d times", hits)
	}
}

func TestDataResult_UnmarshalJSON_NullDataIsNil(t *testing.T) {
	var r DataResult
	if err := json.Unmarshal([]byte(`{"request_parameters":{"url":"u","provider":"p","type":"t"},"parse_status":"not_found","data":null}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Data != nil || r.ParseStatus != "not_found" || r.RequestParameters.Provider != "p" {
		t.Fatalf("unexpected result: %+v (data %q)", r, r.Data)
	}
	if err := json.Unmarshal([]byte(`{"parse_status":"ok"}`), &r); err != nil || r.Data != nil {
		t.Fatalf("absent data should be nil: %q, %v", r.Data, err)
	}
	if err := json.Unmarshal([]byte(`{"parse_status":"ok","data":{"a":1}}`), &r); err != nil || string(r.Data) != `{"a":1}` {
		t.Fatalf("object data should be kept verbatim: %q, %v", r.Data, err)
	}
	if err := json.Unmarshal([]byte(`{"parse_status":`), &r); err == nil {
		t.Fatal("expected a syntax error")
	}
}

// leakyTransport fails every request the way net/http does: with a
// *url.Error whose message carries the full request URL, api_key included.
type leakyTransport struct{}

func (leakyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: fmt.Errorf("dial tcp: lookup failed for %s", req.URL.String())}
}

func TestClient_Data_FakeTransportErrorDoesNotLeakKey(t *testing.T) {
	c, err := NewClient(&Config{APIKey: leakKey, BaseURL: "https://api.test", HTTPClient: &http.Client{Transport: leakyTransport{}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Data(context.Background(), &DataOptions{URL: "https://www.youtube.com/watch?v=1"})
	var ce *ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConnectionError, got %v", err)
	}
	assertNoKeyInChain(t, err)
}

func TestClient_Data_BadRequestMapping(t *testing.T) {
	const msg = "Unsupported URL for /data. Supported sites: youtube, tiktok, twitter, linkedin, instagram, reddit. For other sites, use /ai/fields."
	srv, _ := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"message":"` + msg + `"}`))
	})
	defer srv.Close()
	c, err := NewClient(&Config{APIKey: leakKey, BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	_, err = c.Data(context.Background(), &DataOptions{URL: "https://example.com/"})
	var br *BadRequestError
	if !errors.As(err, &br) {
		t.Fatalf("expected *BadRequestError, got %v", err)
	}
	if br.HTTPStatus != 400 || br.Message != msg {
		t.Fatalf("APIError = %+v", br.APIError)
	}
	assertNoKeyInChain(t, err)
}

func TestClient_Data_TransportErrorsDoNotLeakKey(t *testing.T) {
	c, err := NewClient(&Config{APIKey: leakKey, BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Data(context.Background(), &DataOptions{URL: "https://www.youtube.com/watch?v=1"})
	var ce *ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConnectionError, got %v", err)
	}
	assertNoKeyInChain(t, err)

	srv := newSlowServer(t)
	c, err = NewClient(&Config{APIKey: leakKey, BaseURL: srv.URL, Timeout: 30 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Data(context.Background(), &DataOptions{URL: "https://www.youtube.com/watch?v=1"})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("expected *TimeoutError, got %v", err)
	}
	assertNoKeyInChain(t, err)
}
