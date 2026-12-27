package sdk

import "errors"

// DiagnosticError is a fixed failure code with a hint on how to resolve it.
type DiagnosticError struct {
	Code ErrorCode
	Hint string
}

// Error renders the code, followed by the hint when there is one.
func (e DiagnosticError) Error() string {
	if e.Hint == "" {
		return string(e.Code)
	}
	return string(e.Code) + "\n\nhint: " + e.Hint
}

// Unwrap exposes the code, so errors.Is matches it.
func (e DiagnosticError) Unwrap() error { return e.Code }

// DiagnosticHint returns the hint err carries, or "" when it carries none.
func DiagnosticHint(err error) string {
	var diagnostic DiagnosticError
	if errors.As(err, &diagnostic) {
		return diagnostic.Hint
	}
	return ""
}

// OptionError is the option a plugin's Configure rejects, and why.
type OptionError struct {
	Option string
	Err    error
}

func (e *OptionError) Error() string { return e.Err.Error() }

func (e *OptionError) Unwrap() error { return e.Err }

// RiskSettingsError validates the comparison settings of the risk plugin block.
func RiskSettingsError(cfg map[string]interface{}) error {
	if _, exists := cfg["level"]; exists {
		return newRiskOptionError("level", "is unsupported; use threshold")
	}
	if value, exists := cfg["threshold"]; exists {
		name, _ := value.(string)
		if _, valid := ParseRiskLevel(name); name != "off" && !valid {
			return newRiskOptionError("threshold", "must be off, none, low, medium, high or critical")
		}
	}
	return nil
}

func newRiskOptionError(option, problem string) error {
	return &OptionError{
		Option: option,
		Err:    DiagnosticError{Code: ErrorConfigurationInvalid, Hint: "risk setting " + option + " " + problem},
	}
}
