package syncstate

import (
	"errors"
	"sort"
)

const maxPlanEntries = 4096

// Conflict records two different contents advertised for the same
// file, writer and logical version.
type Conflict struct {
	Local  Versioned
	Remote Versioned
}

// PlanResult separates normal remote winners from equivocation records.
type PlanResult struct {
	Downloads []Versioned
	Conflicts []Conflict
}

// Plan retains the original behaviour: it returns an error on equivocation.
func Plan(local, remote []Versioned) ([]Versioned, error) {
	result, err := PlanWithConflicts(local, remote)
	if err != nil {
		return nil, err
	}
	if len(result.Conflicts) > 0 {
		return nil, ErrEquivocation
	}
	return result.Downloads, nil
}

// PlanWithConflicts returns remote winners and equivocations separately.
// Neither input is modified. Both result lists are sorted by file name.
func PlanWithConflicts(local, remote []Versioned) (PlanResult, error) {
	if len(local) > maxPlanEntries || len(remote) > maxPlanEntries {
		return PlanResult{}, errors.New("metadata plan exceeds entry limit")
	}

	localByName := make(map[string]Versioned, len(local))
	for _, item := range local {
		if err := validateVersioned(item); err != nil {
			return PlanResult{}, err
		}
		if _, exists := localByName[item.Name]; exists {
			return PlanResult{}, errors.New("duplicate local file name")
		}
		localByName[item.Name] = item
	}

	seenRemote := make(map[string]bool, len(remote))
	result := PlanResult{
		Downloads: make([]Versioned, 0),
		Conflicts: make([]Conflict, 0),
	}

	for _, item := range remote {
		if err := validateVersioned(item); err != nil {
			return PlanResult{}, err
		}
		if seenRemote[item.Name] {
			return PlanResult{}, errors.New("duplicate remote file name")
		}
		seenRemote[item.Name] = true

		current, exists := localByName[item.Name]
		if !exists {
			result.Downloads = append(result.Downloads, item)
			continue
		}

		order, err := Compare(item, current)
		if errors.Is(err, ErrEquivocation) {
			result.Conflicts = append(result.Conflicts, Conflict{
				Local:  current,
				Remote: item,
			})
			continue
		}
		if err != nil {
			return PlanResult{}, err
		}
		if order > 0 {
			result.Downloads = append(result.Downloads, item)
		}
	}

	sort.Slice(result.Downloads, func(i, j int) bool {
		return result.Downloads[i].Name < result.Downloads[j].Name
	})
	sort.Slice(result.Conflicts, func(i, j int) bool {
		return result.Conflicts[i].Local.Name < result.Conflicts[j].Local.Name
	})

	return result, nil
}
