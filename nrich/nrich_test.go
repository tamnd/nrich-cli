package nrich

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func newTestClient(srv *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	return NewClientConfig(cfg)
}

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("load fixture %s: %v", name, err)
	}
	return b
}

func TestSearchProblems(t *testing.T) {
	fixture := loadFixture(t, "search_algebra.html")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent header")
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.SearchProblems(context.Background(), "algebra", "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result")
	}
	got := results[0]
	if got.Title != "Agile Algebra" {
		t.Errorf("title = %q, want %q", got.Title, "Agile Algebra")
	}
	if got.Slug != "agile-algebra" {
		t.Errorf("slug = %q, want %q", got.Slug, "agile-algebra")
	}
	if got.Age != "16 to 18" {
		t.Errorf("age = %q, want %q", got.Age, "16 to 18")
	}
	if got.Difficulty != 2 {
		t.Errorf("difficulty = %d, want 2", got.Difficulty)
	}
	if got.ID != 64942 {
		t.Errorf("id = %d, want 64942", got.ID)
	}
}

func TestGetProblem(t *testing.T) {
	fixture := loadFixture(t, "problem_agile_algebra.html")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	p, err := c.GetProblem(context.Background(), "agile-algebra")
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Agile Algebra" {
		t.Errorf("title = %q, want %q", p.Title, "Agile Algebra")
	}
	if p.ID != 64942 {
		t.Errorf("id = %d, want 64942", p.ID)
	}
	if p.Age != "16 to 18" {
		t.Errorf("age = %q, want %q", p.Age, "16 to 18")
	}
	if p.Difficulty != 2 {
		t.Errorf("difficulty = %d, want 2", p.Difficulty)
	}
	if p.Body == "" {
		t.Error("body should not be empty")
	}
	if p.SolutionURL == "" {
		t.Error("solution_url should not be empty (solutions tab exists)")
	}
}

func TestLatestProblems(t *testing.T) {
	fixture := loadFixture(t, "search_algebra.html")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.LatestProblems(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result")
	}
}

func TestListTags(t *testing.T) {
	fixture := loadFixture(t, "search_algebra.html")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	tags, err := c.ListTags(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) == 0 {
		t.Fatal("expected at least one tag")
	}
	found := false
	for _, tg := range tags {
		if tg.Slug == "properties-numbers" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected tag properties-numbers in results, got %v", tags)
	}
}

func TestGetProblemNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.GetProblem(context.Background(), "nonexistent-slug")
	if err != ErrNotFound {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

func TestStripHTML(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"<p>Hello <b>world</b></p>", "Hello world"},
		{"  <div>  spaces  </div>  ", "spaces"},
		{"plain text", "plain text"},
	}
	for _, c := range cases {
		got := stripHTML(c.in)
		if got != c.want {
			t.Errorf("stripHTML(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
