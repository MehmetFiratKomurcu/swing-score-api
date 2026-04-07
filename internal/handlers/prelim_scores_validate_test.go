package handlers

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizePrelimJudgeVotesFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want string
	}{
		{"follow", "follow"},
		{"lead", "lead"},
		{"", "lead"},
		{"anything", "lead"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			if got := normalizePrelimJudgeVotesFor(tt.in); got != tt.want {
				t.Fatalf("normalizePrelimJudgeVotesFor(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestValidateRandomPartnerPrelimVote(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		compRole    string
		judgeVotes  string
		wantErr     bool
		wantErrIs   error
		wantSubstr  string
	}{
		{
			name:       "lead judge lead competitor",
			compRole:   "lead",
			judgeVotes: "lead",
		},
		{
			name:       "follow judge follow competitor",
			compRole:   "follow",
			judgeVotes: "follow",
		},
		{
			name:       "lead judge follow competitor",
			compRole:   "follow",
			judgeVotes: "lead",
			wantErr:    true,
			wantSubstr: "leads only",
		},
		{
			name:       "follow judge lead competitor",
			compRole:   "lead",
			judgeVotes: "follow",
			wantErr:    true,
			wantSubstr: "follows only",
		},
		{
			name:       "solo role",
			compRole:   "solo",
			judgeVotes: "lead",
			wantErr:    true,
			wantErrIs:  errMixMatchCompetitorRole,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateRandomPartnerPrelimVote(tt.compRole, tt.judgeVotes)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
					t.Fatalf("errors.Is: got %v, want %v", err, tt.wantErrIs)
				}
				if tt.wantSubstr != "" && err.Error() == "" {
					t.Fatal("empty error message")
				}
				if tt.wantSubstr != "" && !strings.Contains(err.Error(), tt.wantSubstr) {
					t.Fatalf("error %q should contain %q", err.Error(), tt.wantSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
