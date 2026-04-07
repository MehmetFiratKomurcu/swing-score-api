package handlers

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// normalizePrelimJudgeVotesFor matches prelim.go: only "follow" is special; everything else is lead.
func normalizePrelimJudgeVotesFor(v string) string {
	if v == "follow" {
		return "follow"
	}
	return "lead"
}

var (
	errMixMatchCompetitorIDRequired = errors.New("competitor_id is required for mix-and-match prelim scores")
	errMixMatchCompetitorNotFound   = errors.New("competitor not found in this competition")
	errMixMatchCompetitorRole       = errors.New("competitor must be lead or follow for mix-and-match prelim")
)

func validateRandomPartnerPrelimVote(competitorRole string, judgeVotesFor string) error {
	v := normalizePrelimJudgeVotesFor(judgeVotesFor)
	if competitorRole != "lead" && competitorRole != "follow" {
		return errMixMatchCompetitorRole
	}
	if competitorRole != v {
		if v == "lead" {
			return fmt.Errorf("this judge votes for leads only")
		}
		return fmt.Errorf("this judge votes for follows only")
	}
	return nil
}

func collectCompetitorIDsFromPrelimScores(scores []prelimScoreEntry) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{})
	var out []uuid.UUID
	for _, e := range scores {
		if e.CompetitorID == nil {
			continue
		}
		id := *e.CompetitorID
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
