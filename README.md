# webscraping-ai-go

[![CI](https://github.com/webscraping-ai/webscraping-ai-go/actions/workflows/ci.yml/badge.svg)](https://github.com/webscraping-ai/webscraping-ai-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/webscraping-ai/webscraping-ai-go/v4.svg)](https://pkg.go.dev/github.com/webscraping-ai/webscraping-ai-go/v4)

Official Go client for the [WebScraping.AI](https://webscraping.ai) API —
web scraping with Chromium JavaScript rendering, rotating
datacenter/residential/stealth proxies, and AI-powered question answering and
structured field extraction on any page. See the
[API documentation](https://webscraping.ai/docs) for the full parameter reference.

## Install

```bash
go get github.com/webscraping-ai/webscraping-ai-go/v4@latest
```

The `/v4` suffix in the import path is Go's
[semantic import versioning](https://go.dev/ref/mod#major-version-suffixes)
convention for modules at major version ≥ 2. The version line is kept
in lockstep with the other WebScraping.AI SDKs (Ruby, Python, PHP,
JavaScript, Java, .NET — all on the 4.x line).

Requires Go 1.22 or newer. Zero runtime dependencies — uses the standard
library's `net/http`.

## Quick start

[Sign up](https://webscraping.ai/) to get an API key — a free
trial, no credit card required. Your key lives in the
[dashboard](https://webscraping.ai/dashboard).

```go
package main

import (
    "context"
    "fmt"
    "log"

    webscrapingai "github.com/webscraping-ai/webscraping-ai-go/v4"
)

func main() {
    client, err := webscrapingai.NewClient(&webscrapingai.Config{
        APIKey: "YOUR_API_KEY",
    })
    if err != nil {
        log.Fatal(err)
    }

    ctx := context.Background()

    // Full HTML
    html, err := client.HTML(ctx, &webscrapingai.HTMLOptions{
        URL: "https://example.com",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(html)

    // Page as Markdown (boilerplate stripped)
    text, _ := client.Text(ctx, &webscrapingai.TextOptions{
        URL:        "https://example.com",
        TextFormat: "json",
    })
    fmt.Println(text)

    // CSS-selected HTML
    heading, _ := client.Selected(ctx, &webscrapingai.SelectedOptions{
        URL:      "https://example.com",
        Selector: "title",
    })
    fmt.Println(heading)

    // Multiple selectors at once
    parts, _ := client.SelectedMultiple(ctx, &webscrapingai.SelectedMultipleOptions{
        URL:       "https://example.com",
        Selectors: []string{"title", "p"},
    })
    fmt.Println(parts)

    // LLM-powered helpers
    answer, _ := client.Question(ctx, &webscrapingai.QuestionOptions{
        URL:      "https://example.com",
        Question: "What is this page about?",
    })
    fmt.Println(answer)

    fields, err := client.Fields(ctx, &webscrapingai.FieldsOptions{
        URL: "https://example.com",
        Fields: map[string]string{
            "title": "Main product title",
            "price": "Current product price",
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(fields.Result)

    // Google search results
    serp, err := client.Serp(ctx, &webscrapingai.SerpOptions{
        Q: "coffee machines",
    })
    if err != nil {
        log.Fatal(err)
    }
    for _, r := range serp.OrganicResults {
        fmt.Println(r.Position, r.Title, r.Link)
    }

    // Structured data for any public web page
    data, err := client.Data(ctx, &webscrapingai.DataOptions{
        URL: "https://books.toscrape.com/catalogue/a-light-in-the-attic_1000/index.html",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(data.RequestParameters.Provider, data.ParseStatus, string(data.Data))

    // Account quota
    info, err := client.Account(ctx)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("%s — %d remaining\n", info.Email, info.RemainingTotalCredits)
}
```

`Config.APIKey` is read from the `WEBSCRAPING_AI_API_KEY` environment
variable as a fallback:

```go
// WEBSCRAPING_AI_API_KEY="..." in the environment
client, err := webscrapingai.NewClient(nil)
```

## Search engine results (SERP)

`Serp` calls `GET /serp` and returns parsed Google results as a typed
`*SerpResult`. It is query-shaped — pass the search query in `Q` instead
of a URL. None of the page-scraping options (JS, proxy, country, …)
apply. Billed per results page returned (see [pricing](https://webscraping.ai/docs#serp)); failed searches are not charged.

`Serp` rejects a blank (empty or whitespace-only) `Q`, a `Page`, `Pages` or
`Radius` below 1, and a non-finite `Lat`/`Lon` (NaN, ±Inf) before sending
anything. The server also rejects these with a 400 (not billed); checking
client-side saves the round trip. Pages are 1–3: Google requires sign-in
beyond page 3, so the server rejects a `Page` above 3 with a 400.

```go
page := 2
serp, err := client.Serp(ctx, &webscrapingai.SerpOptions{
    Q:      "coffee machines", // required
    Engine: "google",          // optional, default "google" (only engine today)
    GL:     "de",              // optional two-letter country; default: the country of Location, Lat/Lon or UULE, otherwise "us"
    HL:     "de",              // optional two-letter language, default "en"
    Page:   &page,             // optional, 1-3, 10 results per page (server rejects > 3 with a 400)
})
if err != nil {
    log.Fatal(err)
}

fmt.Println(serp.SearchInformation.OrganicResultsState) // "Results for exact spelling"
for _, r := range serp.OrganicResults {
    // Position restarts at 1 on every page; (page-1)*10 + Position is
    // the absolute rank.
    fmt.Println(r.Position, r.Title, r.Link, r.Domain)
    if r.Snippet != nil {
        fmt.Println("  ", *r.Snippet)
    }
}
for _, rs := range serp.RelatedSearches {
    fmt.Println("related:", rs.Query)
}
if serp.Pagination.Next != nil {
    fmt.Println("next page:", *serp.Pagination.Next)
}
```

Optional response fields (`Snippet`, `Date`, `ShowingResultsFor`,
`Pagination.Next`) are pointers and are `nil` when the API omits them; `RelatedSearches` is `nil` when the page shows none.

### Location and multiple pages

Every search runs from one fixed location — `Location`, `Lat` + `Lon`, or
`UULE`, otherwise the capital of the `GL` country — so repeats and later
pages are consistent. `GL` defaults to the location's country. `Pages`
(1–3) fetches consecutive pages starting at `Page` as one de-duplicated
list, billed per page returned. A run that would go past page 3, where
Google requires sign-in, stops there and is billed for the pages returned;
`Pagination.PagesCapped` is then `true`.

```go
pages := 2
serp, err := client.Serp(ctx, &webscrapingai.SerpOptions{
    Q:        "coffee machines",
    Location: "Austin, TX", // or "Austin,Texas,United States", or an id such as "1026201"
    Pages:    &pages,       // 1-3
})
if err != nil {
    log.Fatal(err)
}
if used := serp.SearchParameters.LocationUsed; used != nil {
    fmt.Println(*used) // "Austin,Texas,United States"
}
for _, r := range serp.OrganicResults {
    // With Pages > 1, Position counts through the combined list and
    // Page says which results page each result came from.
    if r.Page != nil {
        fmt.Println(r.Position, *r.Page, r.Title)
    }
}
if n := serp.Pagination.PagesReturned; n != nil {
    fmt.Println("pages returned:", *n)
}
```

Instead of `Location`, pass `Lat` and `Lon` (`*float64`, decimal degrees;
sent as plain decimals with up to 7 fractional digits) or a Google-encoded
`UULE`; `Radius` (meters, 1–1000) applies to `Location` or `Lat`/`Lon`.
Which of these combine is checked by the server (a 400, not billed).
`SearchParameters.Pages`, `Pagination.PagesReturned` and each result's
`Page` are set only when `Pages` is above 1. `LocationRequested` is the
`Location` or `UULE` as sent. `LocationUsed` is the matched name for
`Location`, or the `GL` country's capital when no location was given; it
is `nil` for `Lat`/`Lon` and coordinate-`UULE` searches. `Lat`/`Lon` are
the point the search ran from, including that fallback (`nil` only when
`GL` is outside the location list). `Radius` and `Pages` are `nil` when
not sent.

`SerpLocations` looks up location names (`GET /serp/locations`, free and
needs no API key). It matches English names and returns up to 10
locations, most populous first; pass a result's `CanonicalName` (or `ID`)
as `Location`:

```go
limit := 3
locations, err := client.SerpLocations(ctx, &webscrapingai.SerpLocationsOptions{
    Q:     "austin", // optional; empty returns the most populous locations
    Limit: &limit,   // optional, 1-10 (default 10)
})
if err != nil {
    log.Fatal(err)
}
for _, l := range locations {
    // GPS is [longitude, latitude]; GoogleParentID is nil for countries.
    fmt.Println(l.ID, l.CanonicalName, l.TargetType, l.Reach, l.GPS)
}
```

## Structured data (/data)

`Data` calls `GET /data` and returns structured JSON for any public web page.
Pass the page's normal URL; the site the page belongs to (`Provider`, e.g.
`toscrape.com`) and the kind of page (`Type`, e.g. `book`) are detected
on the server. Some popular sites have dedicated parsers with fixed fields;
for other sites an AI model learns the structure of each kind of page once,
and after that pages of that kind return data straight away for every user.
The client never checks the URL beyond rejecting a blank one.

Priced per request (see [webscraping.ai/docs#data](https://webscraping.ai/docs#data)),
including results with `ParseStatus` `parse_failed` or `not_found`. Failed
fetches are not charged.

```go
transcript := true
res, err := client.Data(ctx, &webscrapingai.DataOptions{
    URL:                "https://books.toscrape.com/catalogue/a-light-in-the-attic_1000/index.html", // required
    Country:            "us",         // optional two-letter proxy country (default below)
    Transcript:         &transcript, // optional, video pages on sites with a dedicated parser only
    TranscriptLanguage: "en",         // optional caption language, with Transcript
    // Params: map[string]string{"some_new_param": "value"}, // extra params, sent as-is
})
if err != nil {
    log.Fatal(err)
}

fmt.Println(res.RequestParameters.Provider, res.RequestParameters.Type, res.ParseStatus) // toscrape.com book ok

// Data is raw JSON (json.RawMessage) whose shape depends on Provider and
// Type; it is nil when the API returned null. Decode it into a map or your
// own struct, e.g. {"title": "A Light in the Attic", "price": 51.77, "currency": "£"}.
var page struct {
    Title    string  `json:"title"`
    Price    float64 `json:"price"`
    Currency string  `json:"currency"`
}
if res.Data != nil {
    if err := json.Unmarshal(res.Data, &page); err != nil {
        log.Fatal(err)
    }
}
fmt.Println(page.Title)
```

- `Country`: two-letter country code of the proxy used to fetch the page.
  Without it, a page on an Indeed country site (e.g. `uk.indeed.com`)
  uses that site's country; everything else uses `us`. Some dedicated
  parsers use a fixed route and ignore it. The server rejects unknown
  codes with a 400.
- `Transcript`: video pages on sites with a dedicated parser only. Also
  fetch the video's transcript into `data.transcript`. It's null when no
  matching captions are available. If the transcript fetch itself fails,
  the whole request fails with a 500 and is not charged.
- `TranscriptLanguage`: with `Transcript` set to true, the caption language
  to pick, e.g. `en` or `de`. Without it, English is preferred, then the
  first available track. If the video has no captions in that language,
  `data.transcript` is null.

`Provider`, `Type` and `ParseStatus` are plain strings and open sets.
`ParseStatus` is `ok`, `parse_failed` (fetched but not parsed; `Data` may
be nil or partial) or `not_found`.

`Params` sends extra query parameters as-is, so options added on the server
later work without upgrading the client. For pages without a dedicated
parser the API also accepts `timeout`, `js_timeout`, `wait_for` and
`device`, which you can pass through `Params`; they don't apply to sites
with a dedicated parser. There are no `js` or `proxy` options: `/data`
renders pages with JavaScript where the site needs it and always uses
`proxy=auto`.
`Params` rejects `api_key` and `url` keys, and the typed option names
`country`, `transcript` and `transcript_language` (use `Country`,
`Transcript` and `TranscriptLanguage`), whether or not those fields are set.

### Structure still being learned (503) and no structured data (422)

On a site without a dedicated parser, the first request for a new kind of
page also learns its structure, so it can take up to about 45 seconds; keep
`Config.Timeout` (60 seconds by default) or your context deadline above
that. When learning takes longer, or another request is already learning
that site, the API returns HTTP 503 with
`{"message": "...", "error_code": "structure_processing", "retry_after": 30}`
(and a `Retry-After` header). It is not charged. The client returns it as a
plain `*APIError` with `HTTPStatus == 503`; the raw JSON body (including
`error_code` and `retry_after`) is in `ResponseBody`. Retry after
`retry_after` seconds; the retry can return data (if learning failed
meanwhile, it may learn again or return the 422 below):

```go
res, err := client.Data(ctx, opts)
var apiErr *webscrapingai.APIError
if errors.As(err, &apiErr) && apiErr.HTTPStatus == 503 {
    var body struct {
        RetryAfter int `json:"retry_after"`
    }
    _ = json.Unmarshal([]byte(apiErr.ResponseBody), &body)
    time.Sleep(time.Duration(body.RetryAfter) * time.Second)
    res, err = client.Data(ctx, opts)
}
```

If no structured data can be found on the page (an empty page, a login
wall), the API returns HTTP 422 with `error_code` `structure_unavailable`.
It is not charged; use `Fields` instead. The client returns it as a plain
`*APIError` with `HTTPStatus == 422`; the raw JSON body (including
`error_code`) is in `ResponseBody`.

Redirects within the same site (http→https, `www`, trailing slash) are
followed; a redirect to another site returns a `*ServerError` (HTTP 500,
`error_code` `target_redirect`, the target in the message), not charged.
Starting too many new kinds of pages in an hour returns a `*RateLimitError`
(HTTP 429, `error_code` `rate_limited`). Two retryable `*ServerError`s (HTTP
500, not charged) can also come back: `error_code` `timeout` (loading the
page or extracting the data ran out of time) and `ai_unavailable` (the AI
model is busy). Try again.

## Configuration

```go
client, err := webscrapingai.NewClient(&webscrapingai.Config{
    APIKey:     "YOUR_API_KEY",
    BaseURL:    "https://api.webscraping.ai",  // default
    Timeout:    60 * time.Second,              // default per-request timeout
    HTTPClient: &http.Client{},                // optional: inject your own
})
```

`Config.Timeout` is the *fallback* per-request deadline used when the
caller passes a `context.Context` without its own deadline. Set it to a
negative value to disable the implicit timeout entirely (caller manages
it via `context.WithTimeout`).

## Error handling

Every non-2xx response is mapped to a typed error. Branch on what
matters with `errors.As`:

```go
import "errors"

_, err := client.HTML(ctx, &webscrapingai.HTMLOptions{URL: "https://example.com"})

var (
    apiErr  *webscrapingai.APIError
    authErr *webscrapingai.AuthenticationError
    rlErr   *webscrapingai.RateLimitError
    timeout *webscrapingai.TimeoutError
)
switch {
case errors.As(err, &authErr):
    // 403 — wrong or missing API key
case errors.As(err, &rlErr):
    // 429 — too many concurrent requests
case errors.As(err, &timeout):
    // request did not complete in time
case errors.As(err, &apiErr):
    // any other HTTP response error
}
```

Full error hierarchy:

- `webscrapingai.Error` (interface — base marker for everything from this SDK)
  - `*APIError` (HTTP response received, non-2xx)
    - `*BadRequestError` — HTTP 400
    - `*PaymentRequiredError` — HTTP 402
    - `*AuthenticationError` — HTTP 403
    - `*RateLimitError` — HTTP 429
    - `*ServerError` — HTTP 500
    - `*GatewayTimeoutError` — HTTP 504
  - `*TimeoutError` — no response, context deadline elapsed
  - `*ConnectionError` — no response, transport-level error

Each typed wrapper embeds `*APIError`, so `errors.As(err, &apiErr)` on
`*APIError` also matches any of the per-status wrappers.

`APIError.StatusCode`, `StatusMessage`, `Body`, and `ResponseBody` are
populated when the API surfaces target-page errors as a 5xx.

`Question` and `Fields` can also return a `*ServerError` (HTTP 500) with
`error_code` `ai_unavailable` in `ResponseBody` when the AI model is busy.
It is not charged; try again.

## Response shapes

- **`Fields`** wraps the extracted fields under `Result`:
  `{Result: {"title": "...", "price": "..."}}`. Access via
  `fields.Result["title"]`. Every value is a string or null (a null
  decodes to `""`).
- **`SelectedMultiple`** returns `[][]string`: one inner array per
  requested selector, in request order, each with the inner HTML of every
  element that selector matched (empty when nothing matches).

## Development

```bash
go test ./...           # all tests
go vet ./...
gofmt -l .              # any output → unformatted files

# Live smoke (hits production, uses real credits; see cmd/smoke):
WEBSCRAPING_AI_API_KEY=... go run ./cmd/smoke
```

## Links

- [WebScraping.AI](https://webscraping.ai) — features, pricing, signup
- [API documentation](https://webscraping.ai/docs)
- [Dashboard](https://webscraping.ai/dashboard) — API key, usage, request builder
- Other official clients: [Python](https://github.com/webscraping-ai/webscraping-ai-python) · [JavaScript](https://github.com/webscraping-ai/webscraping-ai-js) · [Ruby](https://github.com/webscraping-ai/webscraping-ai-ruby) · [PHP](https://github.com/webscraping-ai/webscraping-ai-php) · [Java](https://github.com/webscraping-ai/webscraping-ai-java) · [.NET](https://github.com/webscraping-ai/webscraping-ai-dotnet) · [CLI](https://github.com/webscraping-ai/webscraping-ai-cli) · [MCP server](https://github.com/webscraping-ai/webscraping-ai-mcp-server) · [n8n node](https://github.com/webscraping-ai/webscraping-ai-n8n)
- Support: [support@webscraping.ai](mailto:support@webscraping.ai)

## License

MIT — see [LICENSE](LICENSE).
