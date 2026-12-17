package service

import (
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

const maxAliasResolutionHops = 5

type artistAliasIndex map[string]string
type trackAliasIndex map[string]string

func newArtistAliasIndex(artists []model.ArtistAlias) artistAliasIndex {
	idx := make(artistAliasIndex, len(artists))
	for _, item := range artists {
		from := artistAliasKey(item.From)
		to := strings.TrimSpace(item.To)
		if from != "" && to != "" {
			idx[from] = to
		}
	}
	return idx
}

func newTrackAliasIndex(tracks []model.TrackAlias, artistIdx artistAliasIndex) trackAliasIndex {
	idx := make(trackAliasIndex, len(tracks))
	for _, item := range tracks {
		canonicalArtist := artistIdx.resolve(item.Artist)
		idx[aliasKey(canonicalArtist, item.From)] = strings.TrimSpace(item.To)
	}
	return idx
}

func artistAliasKey(artist string) string {
	return strings.ToLower(strings.TrimSpace(artist))
}

func aliasKey(artist, title string) string {
	return strings.ToLower(strings.TrimSpace(artist)) + "\x00" + strings.ToLower(strings.TrimSpace(title))
}

func (idx artistAliasIndex) resolve(artist string) string {
	cleanArtist := strings.TrimSpace(artist)
	if len(idx) == 0 || cleanArtist == "" {
		return cleanArtist
	}

	current := cleanArtist
	for range maxAliasResolutionHops {
		next, found := idx[artistAliasKey(current)]
		if !found || strings.EqualFold(next, current) {
			break
		}
		current = next
	}

	return current
}

func (idx trackAliasIndex) resolve(canonicalArtist, title string) string {
	cleanTitle := strings.TrimSpace(title)
	if len(idx) == 0 || cleanTitle == "" {
		return cleanTitle
	}

	current := cleanTitle
	for range maxAliasResolutionHops {
		next, found := idx[aliasKey(canonicalArtist, current)]
		if !found || strings.EqualFold(next, current) {
			break
		}
		current = next
	}

	return current
}
