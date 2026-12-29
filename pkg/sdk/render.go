package sdk

// ActionSymbol returns a styled symbol representing the terraform action.
func ActionSymbol(action Action) string {
	switch action {
	case ActionCreate:
		return StyleCreate.Render("+")
	case ActionUpdate:
		return StyleUpdate.Render("~")
	case ActionDelete:
		return StyleDelete.Render("-")
	case ActionCreateThenDelete:
		return StyleReplace.Render("+/-")
	case ActionDeleteThenCreate:
		return StyleReplace.Render("-/+")
	case ActionRead:
		return StyleFaint.Render("<=")
	case ActionForget:
		return StyleUpdate.Render(".") // terraform's own marker
	case ActionMove:
		return StyleKey.Render("~.")
	case ActionImport:
		return StyleKey.Render("+.")
	default:
		return " "
	}
}

// RiskBadge returns a styled badge representing the risk level.
func RiskBadge(risk RiskLevel) string {
	switch risk {
	case RiskLow:
		return StyleRiskLow.Render("[low]")
	case RiskMedium:
		return StyleRiskMedium.Render("[medium]")
	case RiskHigh:
		return StyleRiskHigh.Render("[HIGH]")
	case RiskCritical:
		return StyleRiskCritical.Render("[CRITICAL]")
	default:
		return ""
	}
}
