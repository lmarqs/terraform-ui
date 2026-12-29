package config

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/zclconf/go-cty/cty"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const riskPolicyAttribute = "risk_policy"

// RiskPolicySelection retains the declaration origin even when a selector is inherited.
// An empty Path selects the complete built-in policy.
type RiskPolicySelection struct {
	Path   string
	Origin string
}

// ResolveRiskPolicy rereads policy configuration independently of execution settings:
// callers can retain usable Plan settings while reporting unavailable risk.
func ResolveRiskPolicy(projectDir, chdirDir, workspace string) (RiskPolicySelection, error) {
	project, err := filepath.Abs(projectDir)
	if err != nil {
		return RiskPolicySelection{}, sdk.ErrorConfigurationInvalid
	}
	chdir, err := filepath.Abs(chdirDir)
	if err != nil {
		return RiskPolicySelection{}, sdk.ErrorConfigurationInvalid
	}
	settings, err := Load(project, chdir, nil)
	if err != nil {
		return RiskPolicySelection{}, sdk.ErrorConfigurationInvalid
	}
	var declared []*PolicySelector
	if settings.Root != nil {
		declared = append(declared, settings.Root.Defaults.RiskPolicy)
	}
	if child := settings.Member; child != nil {
		declared = append(declared, child.RiskPolicy)
		if workspace != "" {
			if ws := matchWorkspace(child.Workspaces, workspace); ws != nil {
				declared = append(declared, ws.RiskPolicy)
			}
		}
	}
	// An invalid declaration fails even when a later layer overrides it, so it
	// never silently falls back to another layer's policy.
	for _, selector := range declared {
		if selector != nil && selector.Invalid {
			return RiskPolicySelection{}, sdk.ErrorConfigurationInvalid
		}
	}
	return selectionFor(settings.Resolve(workspace).RiskPolicy()), nil
}

func selectionFor(selector *PolicySelector) RiskPolicySelection {
	if selector == nil {
		return RiskPolicySelection{}
	}
	if selector.Value == "" {
		return RiskPolicySelection{Origin: selector.Origin}
	}
	path := selector.Value
	if !filepath.IsAbs(path) {
		path = filepath.Join(selector.Origin, path)
	}
	return RiskPolicySelection{Path: filepath.Clean(path), Origin: selector.Origin}
}

// riskPolicy reads the risk_policy in attrs. One that is given twice is invalid and no
// error of the file, so that Plan stays available.
func (f *configFile) riskPolicy(attrs hcl.Attributes) *PolicySelector {
	attr, ok := attrs[riskPolicyAttribute]
	if !ok {
		return nil
	}
	selector := &PolicySelector{Origin: f.dir, Invalid: true}
	// HCL names the place of the first one in the error of the second.
	redefined := slices.ContainsFunc(f.redefined, func(diag *hcl.Diagnostic) bool {
		return strings.Contains(diag.Detail, attr.NameRange.String())
	})
	value, diags := attr.Expr.Value(nil)
	if redefined || diags.HasErrors() || value.IsNull() || value.Type() != cty.String {
		return selector
	}
	path := value.AsString()
	if path != "" && (strings.TrimSpace(path) == "" || strings.Contains(path, "://")) {
		return selector
	}
	return &PolicySelector{Value: path, Origin: f.dir}
}
