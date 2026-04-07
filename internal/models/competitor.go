package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Competitor struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CompetitionID  uuid.UUID `gorm:"type:uuid;not null" json:"competition_id"`
	Name           string    `gorm:"type:text;not null" json:"name"`
	Role           string    `gorm:"type:text;not null" json:"role"` // lead, follow, solo
	Email          string    `gorm:"type:text" json:"email"`
	Number         *int      `json:"number"`
	PartnerName    string    `gorm:"type:text" json:"partner_name"`
	CreatedAt      time.Time `gorm:"not null;autoCreateTime" json:"created_at"`
}

func (Competitor) TableName() string {
	return "competitors"
}

func (c *Competitor) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
