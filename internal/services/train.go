package services

import (
	"context"
	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

type TrainService struct{ store storage.Store }

func NewTrainService(store storage.Store) *TrainService {
	return &TrainService{store: store}
}

func (s *TrainService) GetAllTrains(ctx context.Context) ([]models.Train, error) {
	return s.store.GetAllTrains(ctx)
}

func (s *TrainService) GetTrain(ctx context.Context, trainNumber string) (models.Train, bool, error) {
	return s.store.GetTrain(ctx, trainNumber)
}
