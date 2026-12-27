package sdk

// ActionFromStrings maps terraform's `change.actions` array onto the single
// Action tfui models. Combinations terraform does not define collapse to
// ActionNoOp: an action we cannot name is not a change we can describe.
func ActionFromStrings(actions []string) Action {
	switch len(actions) {
	case 1:
		switch Action(actions[0]) {
		case ActionCreate, ActionRead, ActionUpdate, ActionDelete, ActionNoOp, ActionForget:
			return Action(actions[0])
		}
	case 2:
		switch {
		case actions[0] == string(ActionDelete) && actions[1] == string(ActionCreate):
			return ActionDeleteThenCreate
		case actions[0] == string(ActionCreate) && actions[1] == string(ActionDelete):
			return ActionCreateThenDelete
		}
	}
	return ActionNoOp
}
