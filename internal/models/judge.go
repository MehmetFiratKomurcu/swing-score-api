package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Judge struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	EventID   uuid.UUID `gorm:"type:uuid;not null" json:"event_id"`
	Name      string    `gorm:"type:text;not null" json:"name"`
	Email     string    `gorm:"type:text" json:"email"`
	CreatedAt time.Time `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (Judge) TableName() string {
	return "judges"
}

func (j *Judge) BeforeCreate(tx *gorm.DB) error {
	if j.ID == uuid.Nil {
		j.ID = uuid.New()
	}
	return nil
}

type CompetitionJudge struct {
	CompetitionID uuid.UUID `gorm:"type:uuid;primaryKey" json:"competition_id"`
	JudgeID       uuid.UUID `gorm:"type:uuid;primaryKey" json:"judge_id"`
	Round         string    `gorm:"type:text;primaryKey;not null;default:prelim" json:"round"` // "prelim" or "final"
	VotesFor      string    `gorm:"type:text;not null;default:lead" json:"votes_for"`         // "lead" or "follow"
}

func (CompetitionJudge) TableName() string {
	return "competition_judges"
}
