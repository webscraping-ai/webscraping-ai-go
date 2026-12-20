package webscrapingai

import "encoding/json"

// AccountInfo is the parsed response from Client.Account.
type AccountInfo struct {
	// Email is the account email.
	Email string `json:"email"`
	// RemainingAPICalls is the remaining monthly credit count.
	//
	// Deprecated: alias of RemainingMonthlyCredits, kept for backward
	// compatibility. Use RemainingMonthlyCredits or RemainingTotalCredits.
	RemainingAPICalls int `json:"remaining_api_calls"`
	// RemainingMonthlyCredits is the remaining monthly credit count on the
	// subscription plan (excludes pay-as-you-go credits).
	RemainingMonthlyCredits int `json:"remaining_monthly_credits"`
	// RemainingPaygCredits is the remaining pay-as-you-go credit count,
	// consumed after the monthly quota is exhausted.
	RemainingPaygCredits int `json:"remaining_payg_credits"`
	// RemainingTotalCredits is the total remaining credit count (monthly
	// plus pay-as-you-go).
	RemainingTotalCredits int `json:"remaining_total_credits"`
	// ResetsAt is the UNIX timestamp of the next billing cycle start, at
	// which the remaining API calls quota resets.
	ResetsAt int `json:"resets_at"`
	// RemainingConcurrency is the remaining number of concurrent requests
	// allowed for the account.
	RemainingConcurrency int `json:"remaining_concurrency"`
}

// FieldsResult is the parsed response from Client.Fields.
//
// The API wraps the extracted values under a "result" key, so callers
// reach the data via .Result["title"] / .Result["price"] / etc. Every
// value is a string or null; a null decodes to "".
type FieldsResult struct {
	Result map[string]string `json:"result"`
}

// SelectedMultipleResult is the parsed response from
// Client.SelectedMultiple.
//
// It holds one inner array per requested selector, in request order, each
// with the inner HTML of every element that selector matched (empty when
// nothing matches). The client passes the response through verbatim — see
// README.
type SelectedMultipleResult [][]string

// SerpResult is the parsed response from Client.Serp. Field names follow
// the common SERP API naming.
type SerpResult struct {
	// SearchParameters are the normalized parameters the search ran with.
	SearchParameters SerpSearchParameters `json:"search_parameters"`
	// SearchInformation is what the engine reported about the search.
	SearchInformation SerpSearchInformation `json:"search_information"`
	// OrganicResults are the organic (non-ad) results, in rank order.
	OrganicResults []SerpOrganicResult `json:"organic_results"`
	// RelatedSearches are the engine's "Related searches" suggestions.
	// Nil when the page shows none.
	RelatedSearches []SerpRelatedSearch `json:"related_searches,omitempty"`
	// Pagination describes the current and next results page.
	Pagination SerpPagination `json:"pagination"`
}

// SerpSearchParameters mirrors SerpResult.search_parameters.
type SerpSearchParameters struct {
	Engine string `json:"engine"`
	Q      string `json:"q"`
	GL     string `json:"gl"`
	HL     string `json:"hl"`
	Page   int    `json:"page"`
	// Pages is the number of pages requested; nil unless Pages above 1
	// was sent.
	Pages *int `json:"pages,omitempty"`
	// LocationRequested is the Location or UULE as sent; nil when
	// neither was given.
	LocationRequested *string `json:"location_requested,omitempty"`
	// LocationUsed is the canonical name of the location the search ran
	// from: the match for Location, or the capital of the GL country
	// when no location was given. Nil for searches located by Lat/Lon
	// or a coordinate UULE.
	LocationUsed *string `json:"location_used,omitempty"`
	// Lat and Lon are the point the search ran from, including the GL
	// capital fallback. Nil only when GL is outside the location list.
	Lat *float64 `json:"lat,omitempty"`
	Lon *float64 `json:"lon,omitempty"`
	// Radius is the Radius sent; nil when none was.
	Radius *int `json:"radius,omitempty"`
}

// SerpSearchInformation mirrors SerpResult.search_information.
type SerpSearchInformation struct {
	// QueryDisplayed is the query the results are for. Equals Q unless
	// the engine applied a spelling fix.
	QueryDisplayed string `json:"query_displayed"`
	// OrganicResultsState is one of "Results for exact spelling",
	// "Empty showing fixed spelling results" (see ShowingResultsFor), or
	// "Fully empty" (no organic results; still a successful, billed
	// search).
	OrganicResultsState string `json:"organic_results_state"`
	// ShowingResultsFor is the auto-corrected query, set only when the
	// engine applied a spelling fix.
	ShowingResultsFor *string `json:"showing_results_for,omitempty"`
	// TotalResults was the engine's estimated total result count.
	//
	// Deprecated: the API no longer returns this field; it is always nil.
	TotalResults *int64 `json:"total_results,omitempty"`
}

// SerpOrganicResult is one entry of SerpResult.OrganicResults.
type SerpOrganicResult struct {
	// Position is the 1-based rank within this page; it restarts at 1 on
	// every page. Compute (page-1)*10 + Position for an absolute rank.
	// With SerpOptions.Pages above 1 it counts through the combined
	// de-duplicated list instead (1..N).
	Position int    `json:"position"`
	Title    string `json:"title"`
	Link     string `json:"link"`
	// Domain is the hostname of Link without a leading "www.".
	Domain string `json:"domain"`
	// DisplayedLink is the breadcrumb-style URL shown under the title
	// (falls back to Domain when none is shown).
	DisplayedLink string `json:"displayed_link"`
	// Snippet is the result description, when one is shown.
	Snippet *string `json:"snippet,omitempty"`
	// Date is the date shown next to the snippet, verbatim (absolute or
	// relative), when present.
	Date *string `json:"date,omitempty"`
	// Page is the results page this result came from; set only when
	// SerpOptions.Pages is above 1.
	Page *int `json:"page,omitempty"`
}

// SerpRelatedSearch is one entry of SerpResult.RelatedSearches.
type SerpRelatedSearch struct {
	Query string `json:"query"`
}

// SerpPagination mirrors SerpResult.pagination.
type SerpPagination struct {
	Current int `json:"current"`
	// Next is the next page number; nil when no further page is offered
	// and after page 3, beyond which Google requires sign-in.
	Next *int `json:"next,omitempty"`
	// PagesReturned is how many pages came back (and were billed); set
	// only when SerpOptions.Pages is above 1. It can be lower than Pages
	// when Google has no further page or a later page couldn't be
	// fetched.
	PagesReturned *int `json:"pages_returned,omitempty"`
	// PagesCapped is true when Page+Pages-1 went past page 3, where
	// Google requires sign-in, so the run stopped at page 3. The API
	// omits it otherwise, which decodes as false.
	PagesCapped bool `json:"pages_capped,omitempty"`
}

// SerpLocation is one entry of the Client.SerpLocations response.
//
// TargetType is a plain string, not an enum: Google adds target types.
type SerpLocation struct {
	// ID is the location id, usable as SerpOptions.Location. It is the
	// Google geo target criteria id, as a string.
	ID       string `json:"id"`
	GoogleID int64  `json:"google_id"`
	// GoogleParentID is nil when absent (e.g. for countries).
	GoogleParentID *int64 `json:"google_parent_id,omitempty"`
	Name           string `json:"name"`
	// CanonicalName is the full name to pass as SerpOptions.Location,
	// e.g. "Austin,Texas,United States".
	CanonicalName string `json:"canonical_name"`
	CountryCode   string `json:"country_code"`
	// TargetType is Google's target type, e.g. "City", "District",
	// "State", "Region" or "Country". An open set.
	TargetType string `json:"target_type"`
	// Reach is the approximate population, used for ordering.
	Reach int64 `json:"reach"`
	// GPS is the point the search is sent from, as [longitude, latitude].
	GPS []float64 `json:"gps"`
}

// DataResult is the parsed response from Client.Data.
//
// Provider, Type and ParseStatus are plain strings, not enums: they are
// open sets.
type DataResult struct {
	// RequestParameters echoes the URL and how it was classified.
	RequestParameters DataRequestParameters `json:"request_parameters"`
	// ParseStatus is "ok" when the page was parsed, "parse_failed" when
	// it was fetched but couldn't be parsed (Data may be nil or partial),
	// or "not_found" when the page doesn't exist. All are successful,
	// charged requests.
	ParseStatus string `json:"parse_status"`
	// Data is the page's fields as raw JSON; its shape depends on
	// Provider and Type. Decode it with json.Unmarshal into a map or your
	// own struct. Nil when the API returned null.
	Data json.RawMessage `json:"data"`
}

// UnmarshalJSON decodes a DataResult, turning a JSON null "data" into a
// nil Data so callers can test out.Data == nil however they decoded it.
func (r *DataResult) UnmarshalJSON(b []byte) error {
	type plain DataResult
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if string(p.Data) == "null" {
		p.Data = nil
	}
	*r = DataResult(p)
	return nil
}

// DataRequestParameters mirrors DataResult.request_parameters.
type DataRequestParameters struct {
	URL string `json:"url"`
	// Provider is the site the page belongs to, e.g. "toscrape.com".
	// An open set.
	Provider string `json:"provider"`
	// Type is the kind of page, e.g. "book". An open set.
	Type string `json:"type"`
}
