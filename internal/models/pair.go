package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Pair struct {
	ID                 uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CompetitionID      uuid.UUID `gorm:"type:uuid;not null" json:"competition_id"`
	LeadCompetitorID   uuid.UUID `gorm:"type:uuid;not null" json:"lead_competitor_id"`
	FollowCompetitorID uuid.UUID `gorm:"type:uuid;not null" json:"follow_competitor_id"`
	Round              string    `gorm:"type:text;not null" json:"round"` // prelim, final
	CreatedAt          time.Time `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (Pair) TableName() string {
	return "pairs"
}

func (p *Pair) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
