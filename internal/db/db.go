package db

import (
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func Connect(databaseURL string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	// Schema is applied via SQL migrations; no AutoMigrate here.
	_ = models.Event{}
	_ = models.Competition{}
	_ = models.Competitor{}
	_ = models.Judge{}
	_ = models.CompetitionJudge{}
	_ = models.Pair{}
	_ = models.PrelimConfig{}
	_ = models.Heat{}
	_ = models.HeatSlot{}
	_ = models.PrelimScore{}
	_ = models.AdvancedToFinal{}
	_ = models.FinalScore{}
	_ = models.User{}
	_ = models.PasswordResetToken{}
	return db, nil
}
