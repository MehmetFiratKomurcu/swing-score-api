package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PrelimConfig struct {
	CompetitionID     uuid.UUID `gorm:"type:uuid;primaryKey" json:"competition_id"`
	HeatCount         int       `gorm:"not null" json:"heat_count"`
	YesCount          int       `gorm:"not null" json:"yes_count"`
	AlternateCount    int       `gorm:"not null" json:"alternate_count"`
	AlternatesRanked  bool      `gorm:"not null;default:false" json:"alternates_ranked"`
	CreatedAt       time.Time `gorm:"not null;autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"not null;autoUpdateTime" json:"updated_at"`
}

func (PrelimConfig) TableName() string {
	return "prelim_config"
}

type Heat struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CompetitionID uuid.UUID `gorm:"type:uuid;not null" json:"competition_id"`
	Round         string    `gorm:"type:text;not null" json:"round"` // prelim, final
	HeatNumber    int       `gorm:"not null" json:"heat_number"`
	CreatedAt     time.Time `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (Heat) TableName() string {
	return "heats"
}

func (h *Heat) BeforeCreate(tx *gorm.DB) error {
	if h.ID == uuid.Nil {
		h.ID = uuid.New()
	}
	return nil
}

type HeatSlot struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	HeatID       uuid.UUID  `gorm:"type:uuid;not null" json:"heat_id"`
	SlotOrder    int        `gorm:"not null" json:"slot_order"`
	CompetitorID *uuid.UUID `gorm:"type:uuid" json:"competitor_id"`
	PairID       *uuid.UUID `gorm:"type:uuid" json:"pair_id"`
	CreatedAt    time.Time  `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (HeatSlot) TableName() string {
	return "heat_slots"
}

func (s *HeatSlot) BeforeCreate(tx *gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	return nil
}

type PrelimScore struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	JudgeID      uuid.UUID  `gorm:"type:uuid;not null" json:"judge_id"`
	HeatSlotID   uuid.UUID  `gorm:"type:uuid;not null" json:"heat_slot_id"`
	CompetitorID *uuid.UUID `gorm:"type:uuid" json:"competitor_id,omitempty"` // set for random_partner per-competitor vote
	IsYes        bool      `gorm:"not null" json:"is_yes"`
	AltRank      *int       `json:"alt_rank"`
	CreatedAt    time.Time  `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (PrelimScore) TableName() string {
	return "prelim_scores"
}

type AdvancedToFinal struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CompetitionID uuid.UUID  `gorm:"type:uuid;not null" json:"competition_id"`
	CompetitorID  *uuid.UUID `gorm:"type:uuid" json:"competitor_id"`
	PairID        *uuid.UUID `gorm:"type:uuid" json:"pair_id"`
	CreatedAt     time.Time  `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (AdvancedToFinal) TableName() string {
	return "advanced_to_final"
}

type FinalScore struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	JudgeID       uuid.UUID  `gorm:"type:uuid;not null" json:"judge_id"`
	Rank          int        `gorm:"not null" json:"rank"`
	CompetitorID  *uuid.UUID `gorm:"type:uuid" json:"competitor_id"`
	PairID        *uuid.UUID `gorm:"type:uuid" json:"pair_id"`
	CreatedAt     time.Time  `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (FinalScore) TableName() string {
	return "final_scores"
}
