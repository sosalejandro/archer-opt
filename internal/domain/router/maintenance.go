package router

import "fmt"

// planAutoUpdate emits a change only when the desired value is declared and differs.
func planAutoUpdate(current bool, desired *bool) []Change {
	if desired == nil || current == *desired {
		return nil
	}
	v := *desired
	return []Change{{
		Kind:        ChangeAutoUpdate,
		Description: fmt.Sprintf("Auto firmware update (%v -> %v)", current, v),
		BoolValue:   &v,
	}}
}
