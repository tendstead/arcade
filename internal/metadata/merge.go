package metadata

import "arcade/internal/domain"

const (
	yearMask = 1 << iota
	developerMask
	publisherMask
	genreMask
	descriptionMask
	tagsMask
	ratingMask
)

// Clear protection is server-owned and survives edits and restarts.
func Protect(old domain.Game, g *domain.Game) {
	g.MetadataCleared = old.MetadataCleared
	if old.Year != nil && g.Year == nil {
		g.MetadataCleared |= yearMask
	}
	if old.Developer != "" && g.Developer == "" {
		g.MetadataCleared |= developerMask
	}
	if old.Publisher != "" && g.Publisher == "" {
		g.MetadataCleared |= publisherMask
	}
	if old.Genre != "" && g.Genre == "" {
		g.MetadataCleared |= genreMask
	}
	if old.Description != "" && g.Description == "" {
		g.MetadataCleared |= descriptionMask
	}
	if len(old.Tags) > 0 && len(g.Tags) == 0 {
		g.MetadataCleared |= tagsMask
	}
	if old.Rating != nil && g.Rating == nil {
		g.MetadataCleared |= ratingMask
	}
}

func project(g domain.Game, c Candidate) domain.Game {
	m := g.MetadataCleared
	if g.Year == nil && m&yearMask == 0 {
		g.Year = c.Year
	}
	if g.Developer == "" && m&developerMask == 0 {
		g.Developer = c.Developer
	}
	if g.Publisher == "" && m&publisherMask == 0 {
		g.Publisher = c.Publisher
	}
	if g.Genre == "" && m&genreMask == 0 {
		g.Genre = c.Genre
	}
	if g.Description == "" && m&descriptionMask == 0 {
		g.Description = c.Description
	}
	if len(g.Tags) == 0 && m&tagsMask == 0 {
		g.Tags = c.Tags
	}
	if g.Rating == nil && g.VoteCount == nil && m&ratingMask == 0 {
		g.Rating, g.VoteCount = c.Rating, c.VoteCount
	}
	return g
}
func complete(g domain.Game) bool {
	m := g.MetadataCleared
	return (g.Year != nil || m&yearMask != 0) && (g.Description != "" || m&descriptionMask != 0) && (g.Genre != "" || m&genreMask != 0) && (g.Developer != "" || m&developerMask != 0) && (g.Publisher != "" || m&publisherMask != 0)
}
