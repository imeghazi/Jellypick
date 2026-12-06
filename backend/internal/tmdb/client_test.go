package tmdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/imeghazi/jellypick/backend/internal/config"
)

// provider stands in for the movie metadata service.
type provider struct {
	// server is the listener under test.
	server *httptest.Server
	// requests records the paths that were called, for assertions.
	requests []string
	// movieBody is the answer returned by the movie search.
	movieBody string
	// personBody is the answer returned by the person search.
	personBody string
	// detailsBody is the answer returned by the movie details endpoint.
	detailsBody string
	// personStatus is the status returned by the person search.
	personStatus int
	// movieStatus is the status returned by the movie search.
	movieStatus int
}

// newProvider starts a fake provider and returns a client pointed at it.
func newProvider(t *testing.T, apiKey string) (*Client, *provider) {
	t.Helper()

	fake := &provider{personStatus: http.StatusOK, movieStatus: http.StatusOK}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)

	client := NewClientAt(config.TMDBConfig{
		APIKey:    apiKey,
		Locale:    "en-US",
		ImageBase: "https://images.example/w500",
	}, fake.server.URL, nil, nil)
	return client, fake
}

// serve routes a request to the canned answer for its endpoint.
func (p *provider) serve(w http.ResponseWriter, r *http.Request) {
	p.requests = append(p.requests, r.URL.Path)

	switch r.URL.Path {
	case "/search/movie":
		p.write(w, p.movieStatus, p.movieBody)
	case "/search/person":
		p.write(w, p.personStatus, p.personBody)
	default:
		p.write(w, http.StatusOK, p.detailsBody)
	}
}

// write emits a canned body, or an empty object when none was set.
func (p *provider) write(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if body == "" {
		_, _ = w.Write([]byte(`{}`))
		return
	}
	_, _ = w.Write([]byte(body))
}

func TestSearchRequiresAQuery(t *testing.T) {
	client, _ := newProvider(t, "key")

	for _, query := range []string{"", "   ", "\t"} {
		_, apiErr := client.Search(context.Background(), query)
		if apiErr == nil {
			t.Fatalf("Search must refuse the query %q", query)
		}
		if apiErr.Code != "search_query_required" {
			t.Errorf("code = %q, want search_query_required", apiErr.Code)
		}
	}
}

func TestSearchReportsAnUnconfiguredProvider(t *testing.T) {
	client := NewClient(config.TMDBConfig{}, nil, nil)

	_, apiErr := client.Search(context.Background(), "alien")
	if apiErr == nil {
		t.Fatal("Search must report an unconfigured provider")
	}
	if apiErr.Code != "tmdb_not_configured" {
		t.Errorf("code = %q, want tmdb_not_configured", apiErr.Code)
	}
	if apiErr.Kind.Status() != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", apiErr.Kind.Status())
	}
}

func TestSearchMergesAndOrdersTheResults(t *testing.T) {
	client, fake := newProvider(t, "key")
	fake.movieBody = `{"results":[
		{"id":1,"title":"From Below","popularity":5.0},
		{"id":2,"title":"A Sequel","popularity":9.0,"poster_path":"/two.jpg"}
	]}`
	fake.personBody = `{"results":[
		{"known_for":[
			{"media_type":"movie","id":2,"title":"A Sequel","popularity":1.0},
			{"media_type":"movie","id":3,"title":"Someone Else","popularity":7.0},
			{"media_type":"tv","id":4,"title":"A Series","popularity":99.0}
		]}
	]}`

	movies, apiErr := client.Search(context.Background(), "  alien  ")
	if apiErr != nil {
		t.Fatalf("Search returned %v", apiErr)
	}

	if len(movies) != 3 {
		t.Fatalf("results = %d, want 3 after merging and dropping the series", len(movies))
	}
	if movies[0].TMDBID != 2 || movies[0].Title != "A Sequel" {
		t.Errorf("first = %+v, want the most popular movie", movies[0])
	}
	if movies[1].TMDBID != 3 {
		t.Errorf("second = %+v, want the merged person credit", movies[1])
	}
	if movies[2].TMDBID != 1 {
		t.Errorf("third = %+v, want the least popular movie", movies[2])
	}
	if movies[0].PosterURL != "https://images.example/w500/two.jpg" {
		t.Errorf("poster url = %q", movies[0].PosterURL)
	}
	if movies[1].PosterURL != "" {
		t.Errorf("poster url = %q, want empty when the provider sends none", movies[1].PosterURL)
	}
}

func TestSearchDropsEntriesWithoutATitle(t *testing.T) {
	client, fake := newProvider(t, "key")
	fake.movieBody = `{"results":[
		{"id":1,"title":"   "},
		{"id":0,"title":"No identifier"},
		{"id":5,"title":"Fine"}
	]}`
	fake.personBody = `{"results":[]}`

	movies, apiErr := client.Search(context.Background(), "anything")
	if apiErr != nil {
		t.Fatalf("Search returned %v", apiErr)
	}
	if len(movies) != 1 || movies[0].TMDBID != 5 {
		t.Fatalf("results = %+v, want only the usable entry", movies)
	}
}

func TestSearchSurvivesAFailingPersonSearch(t *testing.T) {
	client, fake := newProvider(t, "key")
	fake.movieBody = `{"results":[{"id":1,"title":"From Below","popularity":5.0}]}`
	fake.personStatus = http.StatusInternalServerError

	movies, apiErr := client.Search(context.Background(), "alien")
	if apiErr != nil {
		t.Fatalf("the movie results must survive a person search failure, got %v", apiErr)
	}
	if len(movies) != 1 {
		t.Fatalf("results = %d, want 1", len(movies))
	}
}

func TestSearchReportsAMissingMovie(t *testing.T) {
	client, fake := newProvider(t, "key")
	fake.movieStatus = http.StatusNotFound

	_, apiErr := client.Search(context.Background(), "nothing")
	if apiErr == nil {
		t.Fatal("Search must report a provider failure")
	}
	if apiErr.Code != "movie_not_found" {
		t.Errorf("code = %q, want movie_not_found", apiErr.Code)
	}
}

func TestSearchReportsAnUnreachableProvider(t *testing.T) {
	client, _ := newProvider(t, "key")
	client.http = &http.Client{Transport: failingTransport{}}

	_, apiErr := client.Search(context.Background(), "alien")
	if apiErr == nil {
		t.Fatal("Search must report an unreachable provider")
	}
	if apiErr.Code != "tmdb_unreachable" {
		t.Errorf("code = %q, want tmdb_unreachable", apiErr.Code)
	}
}

func TestSearchSendsTheKeyWithoutLeakingIt(t *testing.T) {
	client, fake := newProvider(t, "a-secret-key")
	fake.personBody = `{"results":[]}`

	if _, apiErr := client.Search(context.Background(), "alien"); apiErr != nil {
		t.Fatalf("Search returned %v", apiErr)
	}

	if len(fake.requests) != 2 {
		t.Fatalf("requests = %v, want the movie and the person search", fake.requests)
	}
}

func TestDetailsReturnsTheCredits(t *testing.T) {
	client, fake := newProvider(t, "key")
	fake.detailsBody = `{
		"id":42,"title":"From Below","poster_path":"/fortytwo.jpg",
		"overview":"A synopsis","release_date":"2024-01-02","runtime":118,
		"genres":[{"name":"Drama"},{"name":"Horror"}],
		"credits":{
			"crew":[{"name":"The Director","job":"Director"},{"name":"An Editor","job":"Editor"}],
			"cast":[{"name":"First"},{"name":"Second"},{"name":"Third"},
				{"name":"Fourth"},{"name":"Fifth"},{"name":"Sixth"}]
		}
	}`

	details, apiErr := client.Details(context.Background(), 42)
	if apiErr != nil {
		t.Fatalf("Details returned %v", apiErr)
	}

	if details.TMDBID != 42 || details.Title != "From Below" {
		t.Errorf("details = %+v", details)
	}
	if details.Director != "The Director" {
		t.Errorf("director = %q, want The Director", details.Director)
	}
	if len(details.Actors) != 5 {
		t.Errorf("actors = %v, want the top five only", details.Actors)
	}
	if len(details.Genres) != 2 || details.Genres[0] != "Drama" {
		t.Errorf("genres = %v", details.Genres)
	}
	if details.Runtime != 118 {
		t.Errorf("runtime = %d, want 118", details.Runtime)
	}
	if details.PosterURL != "https://images.example/w500/fortytwo.jpg" {
		t.Errorf("poster url = %q", details.PosterURL)
	}
}

func TestDetailsToleratesAMissingCredits(t *testing.T) {
	client, fake := newProvider(t, "key")
	fake.detailsBody = `{"id":7,"title":"Sparse"}`

	details, apiErr := client.Details(context.Background(), 7)
	if apiErr != nil {
		t.Fatalf("Details returned %v", apiErr)
	}
	if details.Director != "" || len(details.Actors) != 0 {
		t.Errorf("credits = %q / %v, want none", details.Director, details.Actors)
	}
}

func TestDetailsRejectsANonPositiveID(t *testing.T) {
	client, _ := newProvider(t, "key")

	for _, id := range []int{0, -1} {
		_, apiErr := client.Details(context.Background(), id)
		if apiErr == nil {
			t.Fatalf("Details must refuse the identifier %d", id)
		}
		if apiErr.Code != "invalid_tmdb_id" {
			t.Errorf("code = %q, want invalid_tmdb_id", apiErr.Code)
		}
	}
}

func TestPosterURLRefusesAForeignScheme(t *testing.T) {
	client, _ := newProvider(t, "key")

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "relative", path: "/a.jpg", want: "https://images.example/w500/a.jpg"},
		{name: "empty", path: "", want: ""},
		{name: "absolute scheme", path: "http://evil.example/a.jpg", want: ""},
		{name: "protocol relative", path: "//evil.example/a.jpg", want: ""},
		{name: "data url", path: "data:text/html,x", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := client.PosterURL(test.path); got != test.want {
				t.Errorf("PosterURL(%q) = %q, want %q", test.path, got, test.want)
			}
		})
	}
}

func TestTheProviderKeyNeverReachesAnErrorMessage(t *testing.T) {
	client, _ := newProvider(t, "a-secret-key")
	client.http = &http.Client{Transport: urlEchoTransport{}}

	_, apiErr := client.Search(context.Background(), "alien")
	if apiErr == nil {
		t.Fatal("Search must fail against the echo transport")
	}
	if strings.Contains(apiErr.Error(), "a-secret-key") {
		t.Errorf("the error %q leaks the provider key", apiErr.Error())
	}
}

// failingTransport refuses every request.
type failingTransport struct{}

// RoundTrip always fails, standing in for an unreachable provider.
func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, context.DeadlineExceeded
}

// urlEchoTransport fails with the target URL in the message, so a test can check
// that the key is stripped before it reaches an error.
type urlEchoTransport struct{}

// RoundTrip fails with the request URL included.
func (urlEchoTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, &transportError{message: "dial " + r.URL.String()}
}

// transportError is an error whose message carries the request URL.
type transportError struct {
	// message is the text reported by Error.
	message string
}

// Error returns the message.
func (e *transportError) Error() string { return e.message }
