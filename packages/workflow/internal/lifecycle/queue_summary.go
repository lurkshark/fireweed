package lifecycle

import (
	"path/filepath"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func QueueSummary(root string) (model.QueueCounts, error) {
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return model.QueueCounts{}, err
	}
	queue, err := project.Queue(repo.Root)
	if err != nil {
		return model.QueueCounts{}, err
	}
	entries, err := queuedStatus(repo.Root, queue)
	if err != nil {
		return model.QueueCounts{}, err
	}
	return summarizeQueue(repo, entries)
}

func summarizeQueue(repo gitstore.Repository, entries []model.StatusEntry) (model.QueueCounts, error) {
	var counts model.QueueCounts
	if len(entries) == 0 {
		return counts, nil
	}
	claims, err := refs(repo.Root, claimsPrefix)
	if err != nil {
		return counts, coded("P02", "", err)
	}
	byName := make(map[string]ref, len(claims))
	for _, claimRef := range claims {
		byName[claimRef.name] = claimRef
	}

	for _, entry := range entries {
		if entry.Blocked != "" {
			counts.Blocked++
			continue
		}
		active := false
		if claimRef, found := byName[claimsPrefix+entry.Slug]; found {
			held, err := readClaim(repo.Root, claimRef)
			if err != nil {
				return model.QueueCounts{}, err
			}
			if held.Path == entry.Path {
				owner, err := filepath.EvalSymlinks(held.Worktree)
				active = err == nil && registeredWorktree(owner, repo.CommonDir)
			}
		}
		switch {
		case active:
			counts.Active++
		case entry.WaitingOn != "":
			counts.Waiting++
		default:
			counts.Eligible++
		}
	}
	counts.Total = counts.Blocked + counts.Active + counts.Waiting + counts.Eligible
	return counts, nil
}
