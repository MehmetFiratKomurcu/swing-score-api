package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Competition struct {
	ID                   uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	EventID              uuid.UUID `gorm:"type:uuid;not null" json:"event_id"`
	Name                 string    `gorm:"type:text;not null" json:"name"`
	DivisionType         string    `gorm:"type:text;not null" json:"division_type"`         // random_partner, fixed_partner, solo
	NumberAssignmentMode string    `gorm:"type:text;not null;default:auto" json:"number_assignment_mode"` // manual, auto
	CreatedAt            time.Time `gorm:"not null;autoCreateTime" json:"created_at"`
	UpdatedAt            time.Time `gorm:"not null;autoUpdateTime" json:"updated_at"`
}

func (Competition) TableName() string {
	return "competitions"
}

func (c *Competition) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
