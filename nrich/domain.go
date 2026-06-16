// Package nrich: kit Domain registration for nrich.maths.org.
//
// Import this package blank in a multi-domain host to enable the nrich:// driver:
//
//	import _ "github.com/tamnd/nrich-cli/nrich"
//
// The Domain also backs the standalone nrich binary (see cli.NewApp).
package nrich

import (
	"context"
	"net/url"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the NRICH driver. It carries no state.
type Domain struct{}

// Info describes the scheme, hostnames, and identity for the kit framework.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "nrich",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "nrich",
			Short:  "Search NRICH math problems (nrich.maths.org)",
			Long: `nrich turns nrich.maths.org into a fast, scriptable command line.

Search thousands of free K-12 mathematics problems from the University of
Cambridge, fetch full problem statements, browse by topic tag, or list the
latest publications - all without an account or API key.

Quick start:
  nrich search algebra                   search for algebra problems
  nrich search geometry --age 11-14      filter by age band
  nrich problem agile-algebra            fetch one problem in detail
  nrich latest -n 20 -o jsonl            20 newest problems as JSONL
  nrich browse properties-numbers        browse a topic tag`,
			Site: Host,
			Repo: "https://github.com/tamnd/nrich-cli",
		},
	}
}

// Register installs the client factory and all five NRICH operations onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "discover",
		Summary: "Search for problems by keyword",
		Args:    []kit.Arg{{Name: "query", Help: "keyword to search for"}},
	}, searchProblems)

	kit.Handle(app, kit.OpMeta{
		Name:     "problem",
		Group:    "fetch",
		Single:   true,
		Resolver: true,
		URIType:  "problem",
		Summary:  "Fetch a single problem by ID or slug",
		Args:     []kit.Arg{{Name: "id", Help: "node ID, slug, or URL"}},
	}, getProblem)

	kit.Handle(app, kit.OpMeta{
		Name:    "latest",
		Group:   "discover",
		Summary: "List recently published problems",
	}, latestProblems)

	kit.Handle(app, kit.OpMeta{
		Name:    "tags",
		Group:   "discover",
		Summary: "List available topic tags",
	}, listTags)

	kit.Handle(app, kit.OpMeta{
		Name:    "browse",
		Group:   "discover",
		Summary: "Browse problems under a topic tag",
		Args:    []kit.Arg{{Name: "tag", Help: "tag slug, e.g. algebra or properties-numbers"}},
	}, browseTag)
}

// newClient builds a Client from the resolved kit Config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	return NewClientConfig(c), nil
}

// --- input structs ---

type searchInput struct {
	Query      string  `kit:"arg" help:"keyword to search for"`
	Age        string  `kit:"flag" help:"age band: 5-7, 7-11, 11-14, 14-16, 16+"`
	Difficulty int     `kit:"flag" help:"difficulty 1-3 (stars)"`
	Limit      int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client     *Client `kit:"inject"`
}

type problemInput struct {
	ID     string  `kit:"arg" help:"node ID, slug, or URL"`
	Client *Client `kit:"inject"`
}

type latestInput struct {
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client *Client `kit:"inject"`
}

type tagsInput struct {
	Client *Client `kit:"inject"`
}

type browseInput struct {
	Tag    string  `kit:"arg" help:"tag slug, e.g. algebra or properties-numbers"`
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func searchProblems(ctx context.Context, in searchInput, emit func(SearchResult) error) error {
	results, err := in.Client.SearchProblems(ctx, in.Query, in.Age, in.Difficulty, in.Limit)
	if err != nil {
		return err
	}
	for _, r := range results {
		if err := emit(r); err != nil {
			return err
		}
	}
	return nil
}

func getProblem(ctx context.Context, in problemInput, emit func(*Problem) error) error {
	p, err := in.Client.GetProblem(ctx, in.ID)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

func latestProblems(ctx context.Context, in latestInput, emit func(SearchResult) error) error {
	results, err := in.Client.LatestProblems(ctx, in.Limit)
	if err != nil {
		return err
	}
	for _, r := range results {
		if err := emit(r); err != nil {
			return err
		}
	}
	return nil
}

func listTags(ctx context.Context, in tagsInput, emit func(Tag) error) error {
	tags, err := in.Client.ListTags(ctx)
	if err != nil {
		return err
	}
	for _, t := range tags {
		if err := emit(t); err != nil {
			return err
		}
	}
	return nil
}

func browseTag(ctx context.Context, in browseInput, emit func(SearchResult) error) error {
	results, err := in.Client.BrowseTag(ctx, in.Tag, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, r := range results {
		if err := emit(r); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns any accepted input into the canonical (uriType, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("nrich: empty input")
	}
	// Full URL
	if u, err2 := url.Parse(input); err2 == nil && (u.Scheme == "http" || u.Scheme == "https") {
		slug := extractSlug(input)
		if slug == "" {
			return "", "", errs.Usage("nrich: cannot parse URL: %q", input)
		}
		return "problem", slug, nil
	}
	// Numeric node ID
	if isNumeric(input) {
		return "problem", input, nil
	}
	// Slug
	slug := strings.TrimPrefix(input, "problems/")
	slug = strings.Trim(slug, "/")
	if slug != "" {
		return "problem", slug, nil
	}
	return "", "", errs.Usage("nrich: unrecognized reference: %q", input)
}

// Locate returns the canonical NRICH URL for a (uriType, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "problem":
		if isNumeric(id) {
			return BaseURL + "/node/" + id, nil
		}
		return BaseURL + "/problems/" + id, nil
	default:
		return "", errs.Usage("nrich has no resource type %q", uriType)
	}
}

// mapErr translates library errors into kit error kinds with appropriate exit codes.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if err == ErrNotFound {
		return errs.NotFound("%s", err.Error())
	}
	return err
}
