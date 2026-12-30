package risk

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Input carries command output options independently of policy evaluation.
type Input struct {
	JSON      bool
	Threshold *string
	Project   *string
	Chdir     string
}

func (e *Plugin) configureReport(cfg map[string]interface{}) error {
	e.configured = nil
	value, set := cfg["threshold"]
	if !set {
		return nil
	}
	name, _ := value.(string)
	threshold, valid := parseThreshold(name)
	if !valid {
		return errors.New("threshold must be off, none, low, medium, high or critical")
	}
	e.configured = threshold
	return nil
}

// parseThreshold reads a threshold name; off, a nil level, disables the comparison.
func parseThreshold(name string) (*sdk.RiskLevel, bool) {
	if name == "off" {
		return nil, true
	}
	level, valid := sdk.ParseRiskLevel(name)
	return &level, valid
}

func thresholdName(threshold *sdk.RiskLevel) string {
	if threshold == nil {
		return "off"
	}
	return threshold.String()
}

// thresholdResult is how a usable assessment's overall level compares with the threshold.
type thresholdResult int

const (
	thresholdNotApplicable thresholdResult = iota
	thresholdDisabled
	thresholdBelow
	thresholdMet
)

// String is the result's v1 report value.
func (r thresholdResult) String() string {
	return [...]string{"not_applicable", "disabled", "below", "met"}[r]
}

func compareThreshold(a sdk.PolicyAssessment, threshold *sdk.RiskLevel) thresholdResult {
	switch {
	case a.Status == sdk.AssessmentEmpty:
		return thresholdNotApplicable
	case threshold == nil:
		return thresholdDisabled
	case *a.OverallLevel >= *threshold:
		return thresholdMet
	}
	return thresholdBelow
}

func sortedRows(a sdk.PolicyAssessment) []sdk.PolicyResourceAssessment {
	rows := slices.Clone(a.Resources)
	slices.SortFunc(rows, func(a, b sdk.PolicyResourceAssessment) int {
		return sdk.InstanceKey{Address: a.Address, Deposed: a.Deposed}.Compare(sdk.InstanceKey{Address: b.Address, Deposed: b.Deposed})
	})
	return rows
}

// failureDiagnostic names why an assessment is unusable: its global code,
// else its first failed row by address, else its status.
func failureDiagnostic(a sdk.PolicyAssessment) string {
	if a.ErrorCode != "" {
		return string(a.ErrorCode)
	}
	for _, row := range sortedRows(a) {
		if row.ErrorCode != "" {
			return string(row.ErrorCode) + " for " + instanceLabel(row.Address, row.Deposed)
		}
	}
	if a.Status != "" {
		return string(a.Status)
	}
	return "assessment unusable"
}

type reportContext struct {
	Project   *string `json:"project"`
	Chdir     string  `json:"chdir"`
	Workspace string  `json:"workspace"`
}

// reportedContext is the Context the assessment was requested in, with the
// command's chdir in place of the selected one when it gave one.
func (e *Plugin) reportedContext() reportContext {
	c := reportContext{Project: e.input.Project, Chdir: e.input.Chdir, Workspace: e.requested.Workspace.String()}
	if c.Chdir == "" {
		c.Chdir = e.requested.Chdir.String()
	}
	if c.Chdir == "" {
		c.Chdir = "."
	}
	return c
}

type reportReason struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Paths   [][]any `json:"paths"`
}

type reportResource struct {
	Address   string             `json:"address"`
	Deposed   *string            `json:"deposed"`
	Actions   []string           `json:"actions"`
	Status    sdk.ResourceStatus `json:"status"`
	Level     *string            `json:"level,omitempty"`
	Reasons   *[]reportReason    `json:"reasons,omitempty"`
	Exclusion sdk.Exclusion      `json:"exclusion,omitempty"`
}

type riskReport struct {
	SchemaVersion      string `json:"schema_version"`
	InputSchemaVersion string `json:"input_schema_version"`
	Policy             struct {
		Kind   string `json:"kind"`
		ID     string `json:"id"`
		Digest string `json:"digest"`
	} `json:"policy"`
	Context      reportContext        `json:"context"`
	PlanID       string               `json:"plan_id"`
	Status       sdk.AssessmentStatus `json:"status"`
	OverallLevel *string              `json:"overall_level"`
	Counts       struct {
		Eligible    int `json:"eligible"`
		Classified  int `json:"classified"`
		NotAssessed int `json:"not_assessed"`
	} `json:"counts"`
	Levels    map[string]int `json:"levels"`
	Threshold struct {
		Level  *string `json:"level"`
		Result string  `json:"result"`
	} `json:"threshold"`
	Resources []reportResource `json:"resources"`
}

func (e *Plugin) report() riskReport {
	a := e.assessment
	r := riskReport{SchemaVersion: "tfui.risk.report/v1", InputSchemaVersion: "tfui.risk.input/v1", Context: e.reportedContext(), PlanID: a.PlanID, Status: a.Status, Levels: map[string]int{"none": 0, "low": 0, "medium": 0, "high": 0, "critical": 0}, Resources: []reportResource{}}
	r.Policy.Kind, r.Policy.ID, r.Policy.Digest = a.Policy.Kind, a.Policy.ID, a.Policy.Digest
	if a.OverallLevel != nil {
		level := a.OverallLevel.String()
		r.OverallLevel = &level
	}
	if e.threshold != nil {
		level := e.threshold.String()
		r.Threshold.Level = &level
	}
	r.Threshold.Result = compareThreshold(*a, e.threshold).String()
	counts := countRows(a)
	r.Counts.Eligible, r.Counts.Classified, r.Counts.NotAssessed = counts.classified, counts.classified, counts.notAssessed
	for _, row := range sortedRows(*a) {
		resource := reportResource{Address: row.Address, Actions: row.Actions, Status: row.Status, Exclusion: row.Exclusion}
		if row.Deposed != "" {
			resource.Deposed = &row.Deposed
		}
		if row.Status == sdk.ResourceClassified {
			level := row.Level.String()
			resource.Level = &level
			r.Levels[level]++
			reasons := []reportReason{}
			for _, reason := range row.Reasons {
				paths := reason.Paths
				if paths == nil {
					paths = [][]any{}
				}
				reasons = append(reasons, reportReason{Code: reason.Code, Message: reason.Message, Paths: paths})
			}
			resource.Reasons = &reasons
		}
		r.Resources = append(r.Resources, resource)
	}
	return r
}

// Stdout emits only a complete or empty versioned assessment report.
func (e *Plugin) Stdout() ([]byte, error) {
	if e.outcome.kind != outcomeDone {
		return nil, nil
	}
	if e.input.JSON {
		data, err := json.MarshalIndent(e.report(), "", "  ")
		return append(data, '\n'), err
	}
	a := e.assessment
	counts := countRows(a)
	var out strings.Builder
	if a.Status == sdk.AssessmentEmpty {
		fmt.Fprintf(&out, "No eligible mutations (%d changes not assessed).\n", counts.notAssessed)
	} else {
		fmt.Fprintf(&out, "Risk: %s\n", a.OverallLevel.String())
	}
	fmt.Fprintf(&out, "Policy: %s\nMutations: %d eligible, %d classified; %d changes not assessed\nThreshold: %s (%s)\n", a.Policy.ID, counts.classified, counts.classified, counts.notAssessed, thresholdName(e.threshold), compareThreshold(*a, e.threshold))
	rows := sortedRows(*a)
	for _, row := range rows {
		if row.Status != sdk.ResourceClassified {
			continue
		}
		fmt.Fprintf(&out, "%s %s: %s\n", strings.Join(row.Actions, "/"), instanceLabel(row.Address, row.Deposed), row.Level.String())
		for _, reason := range row.Reasons {
			fmt.Fprintf(&out, "  %s: %s", reason.Code, reason.Message)
			if len(reason.Paths) > 0 {
				// Assessment paths contain only validated JSON strings and integer indexes.
				paths, _ := json.Marshal(reason.Paths)
				fmt.Fprintf(&out, " [paths: %s]", paths)
			}
			out.WriteByte('\n')
		}
	}
	for _, row := range rows {
		if row.Status == sdk.ResourceNotAssessed {
			fmt.Fprintf(&out, "%s %s: not assessed (%s)\n", strings.Join(row.Actions, "/"), instanceLabel(row.Address, row.Deposed), row.Exclusion)
		}
	}
	return []byte(out.String()), nil
}

func instanceLabel(address, deposed string) string {
	label := sdk.Printable(address)
	if deposed != "" {
		label += " (deposed " + sdk.Printable(deposed) + ")"
	}
	return label
}

func (e *Plugin) Stderr() []byte {
	var out []byte
	if e.planErrored() {
		out = []byte(sdk.ErroredPlanNotice + "\n")
	}
	if e.thresholdMet() {
		return fmt.Appendf(out, "risk threshold met: %s >= %s\n", e.assessment.OverallLevel.String(), thresholdName(e.threshold))
	}
	if e.outcome.diagnostic != "" {
		out = append(out, e.outcome.diagnostic+"\n"...)
	}
	return out
}

// planErrored reports an assessed plan that failed, so it holds only part of its changes.
func (e *Plugin) planErrored() bool {
	return e.assessment != nil && e.summary != nil && e.summary.Errored
}

func (e *Plugin) ExitCode() int {
	switch {
	case e.planErrored(), e.Status() == sdk.StatusError:
		return 1
	case e.thresholdMet():
		return 3
	}
	return 0
}

// thresholdMet reports a done run whose overall level reached the threshold.
func (e *Plugin) thresholdMet() bool {
	return e.outcome.kind == outcomeDone && compareThreshold(*e.assessment, e.threshold) == thresholdMet
}
