package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Both calls are explicit. Search must not fetch details for every hit.
type Provider interface {
	Search(context.Context, string) ([]Candidate, error)
	Fetch(context.Context, string) (Candidate, error)
}
type failure struct {
	permanent bool
	until     time.Time
}

func (f failure) Error() string { return "metadata request failed" }
func httpFailure(r *http.Response) error {
	code := r.StatusCode
	f := failure{permanent: code >= 400 && code < 500 && code != 429 && code != 408}
	v := r.Header.Get("Retry-After")
	if seconds, err := strconv.ParseUint(v, 10, 32); err == nil {
		f.until = time.Now().Add(time.Duration(seconds) * time.Second)
	} else {
		f.until, _ = http.ParseTime(v)
	}
	return f
}
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

type gateKey struct{}

func beforeCall(ctx context.Context) error {
	if gate, ok := ctx.Value(gateKey{}).(func() error); ok {
		return gate()
	}
	return ctx.Err()
}

// Credentials stay outside jobs, cache entries, URLs and logs. A replaced
// bearer token is picked up on the next explicit request.
type IGDB struct {
	clientID, tokenFile string
	http                *http.Client
}

func Providers(demo bool) map[string]Provider {
	if demo {
		return map[string]Provider{"wikidata": Fixture("wikidata"), "igdb": Fixture("igdb")}
	}
	p := map[string]Provider{"wikidata": New()}
	id, file := os.Getenv("ARCADE_IGDB_CLIENT_ID"), os.Getenv("ARCADE_IGDB_TOKEN_FILE")
	if id != "" && file != "" {
		p["igdb"] = &IGDB{id, file, &http.Client{Timeout: 10 * time.Second, CheckRedirect: noRedirect}}
	}
	return p
}

type igGame struct {
	ID            int
	Name, Summary string
	Release       int64 `json:"first_release_date"`
	Genres        []struct{ Name string }
	Companies     []struct {
		Developer, Publisher bool
		Company              struct{ Name string }
	} `json:"involved_companies"`
	Rating *float64
	Count  *int `json:"rating_count"`
}

func (c *IGDB) request(ctx context.Context, query string) ([]Candidate, error) {
	info, err := os.Lstat(c.tokenFile)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 4096 {
		return nil, failure{permanent: true}
	}
	token, err := os.ReadFile(c.tokenFile)
	if err != nil || len(strings.TrimSpace(string(token))) == 0 {
		return nil, failure{permanent: true}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.igdb.com/v4/games", strings.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Client-ID", c.clientID)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "text/plain")
	if err = beforeCall(ctx); err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, httpFailure(resp)
	}
	var games []igGame
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&games); err != nil || games == nil {
		return nil, errors.New("invalid IGDB response")
	}
	hits := []Candidate{}
	for _, g := range games {
		if g.ID <= 0 || g.Name == "" {
			return nil, errors.New("invalid identity")
		}
		hit := Candidate{Source: "igdb", Title: g.Name, ExternalID: strconv.Itoa(g.ID), Description: g.Summary}
		if g.Release > 0 {
			year := time.Unix(g.Release, 0).UTC().Year()
			if year <= 2100 {
				hit.Year = &year
			}
		}
		if g.Rating != nil && *g.Rating >= 0 && *g.Rating <= 100 {
			rating := *g.Rating / 10
			hit.Rating = &rating
			hit.VoteCount = g.Count
		}
		for _, co := range g.Companies {
			if co.Developer && hit.Developer == "" {
				hit.Developer = co.Company.Name
			}
			if co.Publisher && hit.Publisher == "" {
				hit.Publisher = co.Company.Name
			}
		}
		if len(g.Genres) > 0 {
			hit.Genre = g.Genres[0].Name
		}
		hits = append(hits, hit)
	}
	return hits, nil
}
func (c *IGDB) Search(ctx context.Context, q string) ([]Candidate, error) {
	return c.request(ctx, "fields name,first_release_date; search "+strconv.Quote(q)+"; limit 5;")
}
func (c *IGDB) Fetch(ctx context.Context, id string) (Candidate, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return Candidate{}, failure{permanent: true}
	}
	hits, err := c.request(ctx, fmt.Sprintf("fields name,first_release_date,summary,genres.name,involved_companies.company.name,involved_companies.developer,involved_companies.publisher,rating,rating_count; where id = %d; limit 1;", n))
	if err != nil {
		return Candidate{}, err
	}
	if len(hits) != 1 || hits[0].ExternalID != id {
		return Candidate{}, failure{permanent: true}
	}
	return hits[0], nil
}

// Fixture keeps demo sessions and browser tests entirely offline.
type Fixture string

func fixtureYear(name string, i int) int {
	years := map[string]int{"Alpine Signal": 2021, "Orbital Drift": 2022, "Neon Circuit": 2020, "Tidal Depths": 2019, "Pine Hollow": 2023, "Dune Relay": 2018, "Civilization II": 1996}
	if y, ok := years[name]; ok {
		return y + i
	}
	return 2000 + i
}
func (f Fixture) Search(ctx context.Context, q string) ([]Candidate, error) {
	if err := beforeCall(ctx); err != nil {
		return nil, err
	}
	if strings.EqualFold(q, "no match") {
		return []Candidate{}, nil
	}
	hits := []Candidate{}
	for i := range 5 {
		year := fixtureYear(q, i)
		hits = append(hits, Candidate{Source: string(f), Title: q, Year: &year, ExternalID: fmt.Sprintf("%d:%s", i, q), Description: fmt.Sprintf("Sample edition %d", year)})
	}
	return hits, nil
}
func (f Fixture) Fetch(ctx context.Context, id string) (Candidate, error) {
	if err := beforeCall(ctx); err != nil {
		return Candidate{}, err
	}
	i, name, _ := strings.Cut(id, ":")
	n, _ := strconv.Atoi(i)
	year := fixtureYear(name, n)
	hit := Candidate{Title: name, Source: string(f), ExternalID: id, Year: &year, Description: "Synthetic catalog description for " + name, Developer: "Example studio"}
	if f == "wikidata" {
		hit.Genre = "Adventure"
		hit.Publisher = "Example publisher"
	}
	return hit, nil
}
