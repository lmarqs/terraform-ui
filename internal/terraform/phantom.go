package terraform

import "encoding/json"

// DetectPhantomChanges marks as phantom the updates whose values differ only in null
// against an absent field. It mutates the IsPhantom field on each qualifying change
// and returns aggregate results.
func DetectPhantomChanges(changes []PlanChange) PhantomResult {
	result := PhantomResult{
		PhantomAddresses: make([]string, 0),
	}

	for i := range changes {
		if changes[i].Action != ActionUpdate {
			continue
		}

		if IsPhantomChange(&changes[i]) {
			result.PhantomCount++
			result.PhantomAddresses = append(result.PhantomAddresses, changes[i].Resource.Address)
			changes[i].IsPhantom = true
		} else {
			result.RealCount++
		}
	}

	return result
}

// IsPhantomChange reports whether a change is an update whose attribute values are all
// equal once null object fields are dropped.
func IsPhantomChange(change *PlanChange) bool {
	if change.Action != ActionUpdate {
		return false
	}

	for _, diff := range change.AttributeDiffs {
		oldNorm := normalizeJSON(diff.OldValue)
		newNorm := normalizeJSON(diff.NewValue)
		if oldNorm != newNorm {
			return false
		}
	}

	return len(change.AttributeDiffs) > 0
}

func normalizeJSON(s string) string {
	var v interface{}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	dropNullFields(v)
	// json.Marshal cannot fail here: v holds only what json.Unmarshal produces.
	b, _ := json.Marshal(v)
	return string(b)
}

func dropNullFields(v interface{}) {
	switch val := v.(type) {
	case map[string]interface{}:
		for k, child := range val {
			if child == nil {
				delete(val, k)
				continue
			}
			dropNullFields(child)
		}
	case []interface{}:
		for _, child := range val {
			dropNullFields(child)
		}
	}
}
