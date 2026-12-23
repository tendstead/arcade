// Package metadata implements opt-in, explicit-request metadata lookup.
// Provider requests use titles, language and provider identifiers.
// Access is disabled by default. Tests use synthetic responses.
package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Candidate is a previewable match. Nothing is applied until the owner
// confirms the chosen identity. Existing manual fields are preserved.
type Candidate struct {
	Source      string   `json:"source"`
	ExternalID  string   `json:"external_id,omitempty"`
	Title       string   `json:"title,omitempty"`
	Year        *int     `json:"year,omitempty"`
	Developer   string   `json:"developer,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	Genre       string   `json:"genre,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	CoverURL    string   `json:"cover_url,omitempty"`
	Rating      *float64 `json:"rating,omitempty"`
	VoteCount   *int     `json:"vote_count,omitempty"`
}

// Client talks to the fixed Wikidata public endpoint (injectable base
// URL for tests). No other host is ever contacted.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New() *Client {
	return &Client{BaseURL: "https://www.wikidata.org/w/api.php", HTTP: &http.Client{Timeout: 10 * time.Second, CheckRedirect: noRedirect}}
}

func (c *Client) get(ctx context.Context, params url.Values) ([]byte, error) {
	params.Set("format", "json")
	params.Set("maxlag", "5")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Tendstead-Arcade/1.0 (https://github.com/tendstead/arcade)")
	if err := beforeCall(ctx); err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("metadata request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpFailure(resp)
	}
	var out struct {
		Error *struct {
			Info string `json:"info"`
		} `json:"error"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, httpFailure(resp)
	}
	return body, nil
}

// Search returns title matches for the explicit query only.
func (c *Client) Search(ctx context.Context, query string) ([]Candidate, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("search query is required")
	}
	body, err := c.get(ctx, url.Values{
		"action": {"wbsearchentities"}, "search": {query}, "language": {"en"},
		"type": {"item"}, "limit": {"5"},
	})
	if err != nil {
		return nil, err
	}
	var res struct {
		Search []struct {
			ID          string `json:"id"`
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"search"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("unexpected metadata response: %w", err)
	}
	if res.Search == nil {
		return nil, errors.New("missing search results")
	}
	out := make([]Candidate, 0, len(res.Search))
	for _, hit := range res.Search {
		if len(hit.ID) < 2 || !strings.HasPrefix(hit.ID, "Q") || strings.Trim(hit.ID[1:], "0123456789") != "" || hit.Label == "" {
			return nil, errors.New("invalid search identity")
		}
		out = append(out, Candidate{Source: "wikidata", ExternalID: hit.ID, Title: hit.Label, Description: hit.Description})
	}
	return out, nil
}

// Fetch enriches one Wikidata item with inception/developer/publisher/genre claims.
func (c *Client) Fetch(ctx context.Context, id string) (Candidate, error) {
	if len(id) < 2 || !strings.HasPrefix(id, "Q") || strings.Trim(id[1:], "0123456789") != "" {
		return Candidate{}, errors.New("invalid Wikidata item id")
	}
	body, err := c.get(ctx, url.Values{"action": {"wbgetentities"}, "ids": {id}, "props": {"labels|descriptions|claims"}, "languages": {"en"}})
	if err != nil {
		return Candidate{}, err
	}
	var res struct {
		Entities map[string]struct {
			Labels struct {
				En struct {
					Value string `json:"value"`
				} `json:"en"`
			} `json:"labels"`
			Descriptions struct {
				En struct {
					Value string `json:"value"`
				} `json:"en"`
			} `json:"descriptions"`
			Claims map[string][]struct {
				Mainsnak struct {
					Datavalue struct {
						Value json.RawMessage `json:"value"`
					} `json:"datavalue"`
				} `json:"mainsnak"`
			} `json:"claims"`
		} `json:"entities"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return Candidate{}, fmt.Errorf("unexpected metadata response: %w", err)
	}
	e, ok := res.Entities[id]
	if !ok {
		return Candidate{}, fmt.Errorf("no such Wikidata item %s", id)
	}
	cand := Candidate{Source: "wikidata", ExternalID: id, Title: e.Labels.En.Value, Description: e.Descriptions.En.Value}
	v := firstString(e.Claims, "P577")
	if v == "" {
		v = firstString(e.Claims, "P571")
	}
	if len(v) >= 4 {
		if y, err := strconv.Atoi(v[:4]); err == nil && y >= 1950 && y <= 2100 {
			cand.Year = &y
		}
	}
	// Resolve entity-valued claims (developer/publisher/genre) to labels.
	ids := []string{}
	for _, p := range []string{"P178", "P123", "P136"} {
		if v := firstString(e.Claims, p); strings.HasPrefix(v, "Q") {
			ids = append(ids, v)
		}
	}
	labels := map[string]string{}
	if len(ids) > 0 {
		lb, err := c.get(ctx, url.Values{"action": {"wbgetentities"}, "ids": {strings.Join(ids, "|")}, "props": {"labels"}, "languages": {"en"}})
		if err != nil {
			return Candidate{}, err
		}
		var lr struct {
			Entities map[string]struct {
				Labels struct {
					En struct {
						Value string `json:"value"`
					} `json:"en"`
				} `json:"labels"`
			} `json:"entities"`
		}
		if err = json.Unmarshal(lb, &lr); err != nil {
			return Candidate{}, err
		}
		for id, ent := range lr.Entities {
			labels[id] = ent.Labels.En.Value
		}
	}
	resolve := func(p string) string {
		v := firstString(e.Claims, p)
		if l, ok := labels[v]; ok && l != "" {
			return l
		}
		if strings.HasPrefix(v, "Q") {
			return ""
		}
		return v
	}
	cand.Developer = resolve("P178")
	cand.Publisher = resolve("P123")
	cand.Genre = resolve("P136")
	return cand, nil
}

type claimList []struct {
	Mainsnak struct {
		Datavalue struct {
			Value json.RawMessage `json:"value"`
		} `json:"datavalue"`
	} `json:"mainsnak"`
}

func firstString(claims map[string][]struct {
	Mainsnak struct {
		Datavalue struct {
			Value json.RawMessage `json:"value"`
		} `json:"datavalue"`
	} `json:"mainsnak"`
}, prop string) string {
	list, ok := claims[prop]
	if !ok || len(list) == 0 {
		return ""
	}
	raw := list[0].Mainsnak.Datavalue.Value
	var timeVal struct {
		Time string `json:"time"`
	}
	if json.Unmarshal(raw, &timeVal) == nil && strings.HasPrefix(timeVal.Time, "+") {
		return timeVal.Time[1:]
	}
	var entity struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &entity) == nil && entity.ID != "" {
		return entity.ID // entity ids only; labels need extra lookups, kept honest
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}
