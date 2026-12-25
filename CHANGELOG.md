# Changelog

All notable changes to `github.com/webscraping-ai/webscraping-ai-go` are
documented in this file.

## [Unreleased]
### Changed

- Deprecated `SerpSearchInformation.TotalResults` (`SerpResult.SearchInformation.TotalResults`): the API no longer returns `total_results`, so it is always nil. The field stays for compatibility.
- Docs: `Text` returns the page as Markdown (boilerplate stripped), not "visible text". `SelectedMultiple`'s doc said `Selectors` was optional and that an empty list returned the whole page; it is required, and without it the API returns `[[]]` (billed).
- Docs: `DataOptions.Country` has no fixed `"us"` default. Without it, a page on an Indeed country site (e.g. uk.indeed.com) uses that site's country; everything else uses `us`.
- Docs: `Timeout` max is 25000 ms (larger values are capped); `JSTimeout` max is 20000 ms. `Proxy` also accepts `"auto"` (tries datacenter, then residential, then stealth; bills only the tier that worked; not with `CustomProxy`).
- Docs: `Selected` without a selector, or with one that matches nothing, returns a 400 "Element not found"; it never returns the whole page. `Format: "json"` wraps the body as `{"result": ...}`, not `{"html": ...}`.
- Docs: `/ai/fields`' `result` wrapper is no longer described as drift from the spec; values are strings or null. `GL` defaults to the country of `Location`, `Lat`/`Lon` or `UULE`, otherwise `us`. The `/data` example now shows type `book` and currency `£`. `/data` can return retryable 500s with `error_code` `timeout` or `ai_unavailable`, and `Question`/`Fields` a 500 `ai_unavailable` (not charged).
- `cmd/smoke` accepts a 500 `ai_unavailable` from `/data` on a page without a dedicated parser.
- **Breaking:** requires Go 1.26 or newer (`go.mod` declared `go 1.22`; 1.22–1.25 are end-of-life). CI tests on Go 1.26 and 1.27; lint runs on Go 1.27 with staticcheck 2026.2.2, and `mise.toml` pins Go 1.27.
- `AccountInfo` gains `RemainingMonthlyCredits`, `RemainingPaygCredits` and `RemainingTotalCredits`; `RemainingAPICalls` is deprecated (alias of the monthly count). Docs: examples and `cmd/smoke` use `title`/`p` selectors (example.com no longer has an `<h1>`); `SelectedMultiple` docs say the response holds one array per selector, in request order; `JSScript` is only run by `HTML`.
- Docs: `SerpOptions.Page`/`Pages` no longer state numeric limits (the old 1–100 and 1–5 are out of date); the current limits are in the API docs (https://webscraping.ai/docs#serp).
- `SerpPagination.PagesCapped` (`pages_capped`): true when the API stopped a `Pages` run at its page limit.

## 4.3.0 — 2026-10-24
### Added

- `SerpOptions` gains `Pages` (`*int`, 1–5 consecutive pages starting at `Page`, returned as one de-duplicated list and billed per page returned), `Location` (a location name such as `"Austin, TX"` or `"Austin,Texas,United States"`, or a location id), `UULE`, `Lat`/`Lon` (`*float64`) and `Radius` (`*int`, meters). Every search runs from one fixed location (`Location`, `Lat` + `Lon`, or `UULE`, otherwise the capital of the `GL` country), so repeats and later pages are consistent; `GL` defaults to the location's country.
- `Serp` rejects a `Pages` or `Radius` below 1 and a non-finite `Lat`/`Lon` (NaN, ±Inf) before sending. Ranges and which location options combine are checked by the server (a 400, not billed). `Lat`/`Lon` are sent as plain decimals with at most 7 fractional digits (`1e-7` → `0.0000001`, `48` → `48`), never in exponent notation.
- `Client.SerpLocations` for the new `GET /serp/locations` endpoint (free, needs no API key): looks up location names to pass as `Location`. Options via `SerpLocationsOptions` (`Q`, `Limit`; `Limit` below 1 is rejected before sending; nil options are allowed). Returns `[]SerpLocation` (`ID`, `GoogleID`, `GoogleParentID` (nil when absent), `Name`, `CanonicalName`, `CountryCode`, `TargetType`, `Reach`, `GPS` as `[longitude, latitude]`); ids and reach are `int64`.
- `SerpResult` fields: `SearchParameters.Pages`, `LocationRequested`, `LocationUsed`, `Lat`, `Lon`, `Radius`; `SerpOrganicResult.Page`; `SerpPagination.PagesReturned`. All are pointers, nil when absent. With `Pages` above 1, `Position` counts through the combined list.
- `cmd/smoke` runs a two-page `Serp` from `"Austin, TX"` (asserting `location_used` contains Austin) and a `SerpLocations` lookup for `"austin"`.

### Changed

- Docs: stop stating credit prices (they're set server-side and change); link to https://webscraping.ai/docs pricing instead.

## 4.2.0 — 2026-09-25
### Added

- `Client.Data` for the new `GET /data` endpoint: structured JSON for a page on a supported site (e.g. a YouTube video, TikTok profile, X post, LinkedIn company, Instagram reel or Reddit thread). Options via `DataOptions` (`URL` required; `Country`, `Transcript`, `TranscriptLanguage` optional; `Params` for extra query parameters, sent as-is). Returns a `*DataResult` with `RequestParameters` (`URL`, `Provider`, `Type`), `ParseStatus` and `Data` as `json.RawMessage`. A JSON null `data` decodes to nil, including when you unmarshal a `DataResult` yourself. Priced per site (see https://webscraping.ai/docs#data); failed fetches are not charged.
- The client doesn't check the site or page type. Only a blank `URL` is rejected before sending. Sites are added on the server, and an unsupported URL or page type returns a 400 that is not charged (`*BadRequestError`). Its message lists what is supported. `Provider`, `Type` and `ParseStatus` are plain strings.
- `Params` rejects `api_key` and `url` keys (including case and `[...]` variants), and the typed option names `country`, `transcript` and `transcript_language` whether or not the matching field is set (the error names the field to use).
- `cmd/smoke` runs one `Data` call on a YouTube video (asserting `parse_status` ok, provider youtube and a non-empty title) and checks that the server answers `https://example.com/` with a 400 whose message contains `Unsupported URL`.

## 4.1.0 — 2026-09-25

### Added

- `Client.Serp` for the new `GET /serp` endpoint: parsed Google search results for a query. Options via `SerpOptions` (`Q` required; `Engine`, `GL`, `HL`, `Page` optional). Returns a typed `*SerpResult` (`SearchParameters`, `SearchInformation`, `OrganicResults`, `RelatedSearches`, `Pagination`); optional response fields are pointers. Priced per search (see https://webscraping.ai/docs#serp); failed searches are not charged.
- `cmd/smoke` now exercises `Serp`.
- `Serp` rejects a blank (empty or whitespace-only) `Q` and a `Page` below 1 before sending a request; the server also rejects an invalid page with a 400 (not billed), so checking client-side saves the round trip. `Q` is sent untrimmed. Pages are 1–100: the server rejects a `Page` above 100 with a 400.
- `cmd/smoke` asserts on results (non-empty page output, at least one non-empty `SelectedMultiple` match, `Fields` `result` present, `Serp` organic results and echoed query), runs page tools with `js=false` and the datacenter proxy to keep the sweep cheap, turns panics into FAIL lines, and redacts the API key from output.

### Fixed

- Transport errors no longer leak the API key. A timeout or cancelled context used to keep net/http's `*url.Error` as the `TimeoutError` cause, and that error includes the full request URL with `api_key` (for example `Get "https://…/serp?api_key=…&q=…": context deadline exceeded`). All transport, request-building and body-read errors now drop the URL, and a final check redacts any leftover `api_key=` or key value. `errors.Is(err, context.DeadlineExceeded)` / `context.Canceled` still works.
- `NewClient` rejects a `BaseURL` that is not an absolute http(s) URL. Before, it failed later with an error that carried the key-bearing URL.
- README quick start handles errors from `Serp`, `Fields` and `Account` instead of dereferencing a possibly-nil result.

## 4.0.2 — 2026-07-17

### Changed

- Documentation: expanded README — API docs, signup/dashboard links, badges, and links to the other official clients.

## 4.0.1 — 2026-06-21

### Fixed

- `AccountInfo` now matches the live `/account` response — `ResetsAt` (`resets_at`) and `RemainingConcurrency` (`remaining_concurrency`), replacing the stale `ResumesAt` field.
- `Selected` and `SelectedMultiple` no longer require a selector; omitting it returns whole-page HTML, matching the API.
- Corrected the `Config.Timeout` GoDoc: zero selects the 60s default and a negative value disables the implicit timeout (it previously claimed zero disables it).

## 4.0.0 — 2026-05-12

First release of the official Go client.

The version starts at `4.0.0` to keep the version line aligned with the
other hand-authored WebScraping.AI SDKs (Ruby, Python, PHP, JavaScript —
all at 4.0.x). There was no earlier Go client; the major bump is purely
for cross-SDK coherence.

Per Go's [semantic import versioning](https://go.dev/ref/mod#major-version-suffixes),
modules at major version ≥ 2 carry the major version as a suffix in the
import path. The import path is therefore
`github.com/webscraping-ai/webscraping-ai-go/v4` (the `/v4` is intentional
and required by Go tooling).

### Highlights

- Single `webscrapingai.Client` with seven methods, one per endpoint:
  `HTML`, `Text`, `Selected`, `SelectedMultiple`, `Question`, `Fields`,
  `Account`.
- Each method takes a `context.Context` plus a typed options struct.
- Zero runtime dependencies — `net/http` only.
- Typed return values where the response shape is stable
  (`*AccountInfo`, `*FieldsResult`, `SelectedMultipleResult`) and
  `string` for the HTML/text-style endpoints.
- Typed error hierarchy mirroring the other SDKs: `*APIError` and its
  per-status subtypes (`*BadRequestError`, `*PaymentRequiredError`,
  `*AuthenticationError`, `*RateLimitError`, `*ServerError`,
  `*GatewayTimeoutError`) plus `*TimeoutError` / `*ConnectionError` for
  transport failures. All implement the `webscrapingai.Error` marker
  interface; branch via `errors.As`.
- `WEBSCRAPING_AI_API_KEY` is read from the environment as a fallback
  when `Config.APIKey` is empty.
