package authz

import (
	"errors"

	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

// EventOwnedByUser returns the event if it exists and belongs to the user (or user_id matches legacy NULL after backfill — only matching non-nil user_id).
func EventOwnedByUser(db *gorm.DB, userID uuid.UUID, eventID uuid.UUID) (*models.Event, error) {
	var event models.Event
	if err := db.First(&event, "id = ?", eventID).Error; err != nil {
		return nil, err
	}
	if event.UserID == nil || *event.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	return &event, nil
}

// CompetitionOwnedByUser returns the competition if its parent event belongs to userID.
func CompetitionOwnedByUser(db *gorm.DB, userID uuid.UUID, competitionID uuid.UUID) (*models.Competition, error) {
	var comp models.Competition
	if err := db.First(&comp, "id = ?", competitionID).Error; err != nil {
		return nil, err
	}
	var event models.Event
	if err := db.First(&event, "id = ?", comp.EventID).Error; err != nil {
		return nil, err
	}
	if event.UserID == nil || *event.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	return &comp, nil
}

// ErrNotOwned is returned when a resource ID is valid but not owned by the current user (optional use).
var ErrNotOwned = errors.New("not owned")
