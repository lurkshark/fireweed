package challenge

import (
	"context"
	"errors"

	"github.com/lurkshark/fireweed/packages/runner/model"
)

func Review(context.Context, model.ReviewChallengeRequest) (model.ReviewChallengeResult, error) {
	return model.ReviewChallengeResult{}, errors.New("challenge review is not implemented")
}
