package lifecycle

import (
	"errors"

	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func SavedChallenge(root, change string) (model.Challenge, error) {
	return model.Challenge{}, errors.New("saved challenge lookup is not implemented")
}
