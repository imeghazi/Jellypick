// Package tmdb proxies the movie metadata provider so the browser never sees
// the API key and a party keeps working when the provider is unreachable.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/config"
)

const (
	// baseURL is the provider's REST endpoint.
	baseURL = "https://api.themoviedb.org/3"
	// requestTimeout bounds a single call to the provider.
	requestTimeout = 15 * time.Second
	// maxBodyBytes bounds one provider answer, generous enough for a page of
	// results with full synopses.
	maxBodyBytes = 4 << 20
	// creditCast is how many billed actors are reported.
	creditCast = 5
)

// Client talks to the movie metadata provider.
type Client struct {
	// baseURL is the provider's REST endpoint, replaced in tests.
	baseURL string
	// apiKey authenticates the requests, empty when the provider is unconfigured.
	apiKey string
	// locale is the BCP 47 tag requested from the provider.
	locale string
	// imageBase prefixes the relative poster paths.
	imageBase string
	// http performs the requests, replaced in tests.
	http *http.Client
	// logger receives the provider failures worth reporting.
	logger *slog.Logger
}

// NewClient builds a provider client that talks to the real service. A nil
// httpClient gets a default with a timeout, and a nil logger discards its output.
func NewClient(cfg config.TMDBConfig, httpClient *http.Client, logger *slog.Logger) *Client {
	return NewClientAt(cfg, baseURL, httpClient, logger)
}

// NewClientAt builds a provider client that talks to the given endpoint, which
// is how a test points the proxy at a stand-in service instead of the real one.
func NewClientAt(cfg config.TMDBConfig, endpoint string, httpClient *http.Client, logger *slog.Logger) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: requestTimeout}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Client{
		baseURL:   endpoint,
		apiKey:    cfg.APIKey,
		locale:    cfg.Locale,
		imageBase: cfg.ImageBase,
		http:      httpClient,
		logger:    logger,
	}
}

// Configured reports whether the provider can be called at all.
func (c *Client) Configured() bool {
	return c.apiKey != ""
}

// Movie is one search result, trimmed to what a party needs.
type Movie struct {
	// TMDBID is the provider identifier.
	TMDBID int `json:"tmdb_id"`
	// Title is the display title in the configured locale.
	Title string `json:"title"`
	// PosterPath is the relative poster path, as stored on a proposal.
	PosterPath string `json:"poster_path,omitempty"`
	// PosterURL is the absolute poster URL, empty when there is no poster.
	PosterURL string `json:"poster_url,omitempty"`
	// Overview is the synopsis.
	Overview string `json:"overview,omitempty"`
	// ReleaseDate is the release date as the provider reports it.
	ReleaseDate string `json:"release_date,omitempty"`
	// Popularity orders the results.
	Popularity float64 `json:"popularity"`
}

// Details is the metadata shown once a movie has been picked.
type Details struct {
	// TMDBID is the provider identifier.
	TMDBID int `json:"tmdb_id"`
	// Title is the display title.
	Title string `json:"title"`
	// PosterPath is the relative poster path, as stored on a proposal.
	PosterPath string `json:"poster_path,omitempty"`
	// PosterURL is the absolute poster URL.
	PosterURL string `json:"poster_url,omitempty"`
	// Overview is the synopsis.
	Overview string `json:"overview,omitempty"`
	// ReleaseDate is the release date as the provider reports it.
	ReleaseDate string `json:"release_date,omitempty"`
	// Runtime is the running time in minutes.
	Runtime int `json:"runtime,omitempty"`
	// Director is the credited director, empty when the provider omits one.
	Director string `json:"director,omitempty"`
	// Actors lists the top-billed cast.
	Actors []string `json:"actors,omitempty"`
	// Genres lists the genre names.
	Genres []string `json:"genres,omitempty"`
}

// Search returns the movies matching a query, most popular first.
//
// A person search runs alongside the movie search so typing an actor's name
// still surfaces the films they are known for; a failure there is reported but
// does not discard the movie results.
func (c *Client) Search(ctx context.Context, query string) ([]Movie, *apierr.Error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil, apierr.BadRequest("search_query_required", "a search query is required")
	}
	if !c.Configured() {
		return nil, apierr.ServiceUnavailable("tmdb_not_configured",
			"the movie provider is not configured on this instance")
	}

	var movies searchPage
	if err := c.get(ctx, "/search/movie", searchQuery(trimmed), &movies); err != nil {
		return nil, err
	}

	unique := make(map[int]Movie, len(movies.Results))
	for _, raw := range movies.Results {
		c.addMovie(unique, raw)
	}

	var people personPage
	if err := c.get(ctx, "/search/person", searchQuery(trimmed), &people); err != nil {
		c.logger.Error("the person search failed, returning the movie results only",
			"code", err.Code, "error", err.Error())
	} else {
		for _, person := range people.Results {
			for _, credit := range person.KnownFor {
				if credit.MediaType == "movie" {
					c.addMovie(unique, credit.rawMovie)
				}
			}
		}
	}

	return sortByPopularity(unique), nil
}

// Details returns the metadata for one movie.
func (c *Client) Details(ctx context.Context, tmdbID int) (Details, *apierr.Error) {
	if tmdbID < 1 {
		return Details{}, apierr.BadRequest("invalid_tmdb_id",
			"the movie identifier must be a positive number")
	}
	if !c.Configured() {
		return Details{}, apierr.ServiceUnavailable("tmdb_not_configured",
			"the movie provider is not configured on this instance")
	}

	var raw rawDetails
	query := url.Values{"append_to_response": {"credits"}}
	if err := c.get(ctx, fmt.Sprintf("/movie/%d", tmdbID), query, &raw); err != nil {
		return Details{}, err
	}

	details := Details{
		TMDBID:      raw.ID,
		Title:       raw.Title,
		PosterURL:   c.PosterURL(raw.PosterPath),
		PosterPath:  raw.PosterPath,
		Overview:    raw.Overview,
		ReleaseDate: raw.ReleaseDate,
		Runtime:     raw.Runtime,
	}
	for _, genre := range raw.Genres {
		details.Genres = append(details.Genres, genre.Name)
	}
	if raw.Credits != nil {
		details.Director = raw.Credits.director()
		details.Actors = raw.Credits.actors()
	}
	return details, nil
}

// searchQuery builds the parameters shared by both searches.
func searchQuery(query string) url.Values {
	return url.Values{
		"query":         {query},
		"page":          {"1"},
		"include_adult": {"false"},
	}
}

// get performs a GET against the provider and decodes the answer into dst.
//
// The provider key travels in the query string, so the target URL is deliberately
// kept out of every error and log line.
func (c *Client) get(ctx context.Context, endpoint string, query url.Values, dst any) *apierr.Error {
	values := url.Values{}
	for key, entries := range query {
		for _, entry := range entries {
			values.Add(key, entry)
		}
	}
	values.Set("api_key", c.apiKey)
	values.Set("language", c.locale)

	target := c.baseURL + endpoint + "?" + values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return apierr.Internal("the request to the movie provider could not be built")
	}

	response, err := c.http.Do(req)
	if err != nil {
		// The request URL carries the API key, and *url.Error prints it, so only
		// the underlying cause is logged.
		c.logger.Error("the movie provider could not be reached", "endpoint", endpoint, "error", redactURLError(err))
		return apierr.ServiceUnavailable("tmdb_unreachable",
			"the movie provider could not be reached")
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode == http.StatusNotFound {
		return apierr.NotFound("movie_not_found", "the movie provider does not know that movie")
	}
	if response.StatusCode != http.StatusOK {
		c.logger.Error("the movie provider refused the request",
			"endpoint", endpoint, "status", response.StatusCode)
		return apierr.ServiceUnavailable("tmdb_error",
			fmt.Sprintf("the movie provider answered %d", response.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes))
	if err != nil {
		return apierr.ServiceUnavailable("tmdb_unreachable",
			"the movie provider answer could not be read")
	}
	if err := json.Unmarshal(body, dst); err != nil {
		c.logger.Error("the movie provider answer could not be parsed",
			"endpoint", endpoint, "error", err.Error())
		return apierr.Internal("the movie provider answer could not be parsed")
	}
	return nil
}

// redactURLError describes a transport failure without the request URL.
func redactURLError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Op + ": " + urlErr.Err.Error()
	}
	return err.Error()
}

// PosterURL turns a relative poster path into an absolute URL.
//
// Only a single-slash relative path is accepted, so a value coming from the
// provider can never turn into a different scheme, host or protocol-relative
// location.
func (c *Client) PosterURL(path string) string {
	if path == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return ""
	}
	return strings.TrimRight(c.imageBase, "/") + path
}

// addMovie records a provider movie unless it is already present.
func (c *Client) addMovie(into map[int]Movie, raw rawMovie) {
	title := strings.TrimSpace(raw.Title)
	if raw.ID < 1 || title == "" {
		return
	}
	if _, seen := into[raw.ID]; seen {
		return
	}
	into[raw.ID] = Movie{
		TMDBID:      raw.ID,
		Title:       title,
		PosterPath:  raw.PosterPath,
		PosterURL:   c.PosterURL(raw.PosterPath),
		Overview:    raw.Overview,
		ReleaseDate: raw.ReleaseDate,
		Popularity:  raw.Popularity,
	}
}

// sortByPopularity orders the merged results, falling back to the identifier so
// the answer is stable between calls.
func sortByPopularity(from map[int]Movie) []Movie {
	out := make([]Movie, 0, len(from))
	for _, movie := range from {
		out = append(out, movie)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Popularity != out[j].Popularity {
			return out[i].Popularity > out[j].Popularity
		}
		return out[i].TMDBID < out[j].TMDBID
	})
	return out
}

// searchPage is one page of provider results.
type searchPage struct {
	// Results holds the movies on the page.
	Results []rawMovie `json:"results"`
}

// rawMovie is the provider's movie shape, trimmed to the fields used.
type rawMovie struct {
	// ID is the provider identifier.
	ID int `json:"id"`
	// Title is the display title.
	Title string `json:"title"`
	// PosterPath is the relative poster path.
	PosterPath string `json:"poster_path"`
	// Overview is the synopsis.
	Overview string `json:"overview"`
	// ReleaseDate is the release date.
	ReleaseDate string `json:"release_date"`
	// Popularity orders the results.
	Popularity float64 `json:"popularity"`
}

// personPage is one page of provider people.
type personPage struct {
	// Results holds the people on the page.
	Results []rawPerson `json:"results"`
}

// rawPerson carries only the filmography a search merges.
type rawPerson struct {
	// KnownFor lists the titles the person is known for.
	KnownFor []rawCredit `json:"known_for"`
}

// rawCredit is one title in a person's filmography, carrying the media type so
// the television entries can be dropped.
type rawCredit struct {
	// MediaType distinguishes a movie from a television series.
	MediaType string `json:"media_type"`

	rawMovie
}

// rawDetails is the provider's movie shape plus the appended credits.
type rawDetails struct {
	// ID is the provider identifier.
	ID int `json:"id"`
	// Title is the display title.
	Title string `json:"title"`
	// PosterPath is the relative poster path.
	PosterPath string `json:"poster_path"`
	// Overview is the synopsis.
	Overview string `json:"overview"`
	// ReleaseDate is the release date.
	ReleaseDate string `json:"release_date"`
	// Runtime is the running time in minutes.
	Runtime int `json:"runtime"`
	// Genres lists the genres.
	Genres []rawGenre `json:"genres"`
	// Credits holds the cast and crew, present only when appended.
	Credits *rawCredits `json:"credits"`
}

// rawGenre is one genre name.
type rawGenre struct {
	// Name is the genre as written in the configured locale.
	Name string `json:"name"`
}

// rawCredits holds the cast and crew of a movie.
type rawCredits struct {
	// Cast lists the billed actors, in billing order.
	Cast []rawCreditPerson `json:"cast"`
	// Crew lists the crew, including the director.
	Crew []rawCreditPerson `json:"crew"`
}

// rawCreditPerson is one credited person.
type rawCreditPerson struct {
	// Name is the credited name.
	Name string `json:"name"`
	// Job is the crew role, empty for a cast member.
	Job string `json:"job"`
}

// director returns the credited director, or the empty string when the provider
// lists none.
func (c *rawCredits) director() string {
	for _, person := range c.Crew {
		if person.Job == "Director" {
			return person.Name
		}
	}
	return ""
}

// actors returns the top-billed cast, capped so the answer stays small.
func (c *rawCredits) actors() []string {
	if len(c.Cast) > creditCast {
		c.Cast = c.Cast[:creditCast]
	}

	names := make([]string, 0, len(c.Cast))
	for _, person := range c.Cast {
		if name := strings.TrimSpace(person.Name); name != "" {
			names = append(names, name)
		}
	}
	return names
}
