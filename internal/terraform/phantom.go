package terraform

import "encoding/json"

// DetectPhantomChanges marks as phantom the updates whose values differ only in null
// against an absent field.
func DetectPhantomChanges(changes []PlanChange) {
	for i := range changes {
		if IsPhantomChange(&changes[i]) {
			changes[i].IsPhantom = true
		}
	}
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
