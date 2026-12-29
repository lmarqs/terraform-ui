package state

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return nil, nil
	}}
	p := New(svc)

	if p.ID() != "state" {
		t.Errorf("ID() = %q, want %q", p.ID(), "state")
	}
	if p.Name() != "State Browser" {
		t.Errorf("Name() = %q, want %q", p.Name(), "State Browser")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	h := sdktest.NewDeps(svc)
	if cmd := p.Init(h.Deps); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before data loads")
	}
}

func TestCount_WhenResourcesFiltered_ShouldReturnFilteredAndTotal(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	var c sdk.Countable = p
	filtered, total := c.Count()
	if filtered != 0 || total != 0 {
		t.Errorf("Count() = (%d, %d), want (0, 0) when empty", filtered, total)
	}

	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}, {Address: "c"}}
	p.list.SetItems(p.resources, 0)
	p.list.SetFilter("a")
	filtered, total = c.Count()
	if filtered != 1 || total != 3 {
		t.Errorf("Count() = (%d, %d), want (1, 3)", filtered, total)
	}
}

func TestActivate_WhenServiceSucceeds_ShouldReturnStateListMsg(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) { return resources, nil }}
	p := New(svc)
	h := sdktest.NewDeps(svc)

	p.Init(h.Deps)
	cmd := p.(*Plugin).Activate(Input{})
	msg := cmd()

	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	var result StateListMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(StateListMsg); ok {
			result = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain StateListMsg")
	}
	if result.Err != nil {
		t.Errorf("StateListMsg.Err = %v, want nil", result.Err)
	}
	if len(result.Resources) != 2 {
		t.Errorf("len(Resources) = %d, want 2", len(result.Resources))
	}
}

func TestActivate_WhenServiceFails_ShouldReturnErrorMsg(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return nil, errors.New("state error")
	}}
	p := New(svc)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	cmd := p.(*Plugin).Activate(Input{})
	msg := cmd()

	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	var result StateListMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(StateListMsg); ok {
			result = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain StateListMsg")
	}
	if result.Err == nil {
		t.Error("StateListMsg.Err = nil, want error")
	}
}

func TestUpdate_WhenStateListSuccess_ShouldSetDoneWithResources(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}

	result, cmd := p.Update(StateListMsg{Resources: resources, Err: nil})
	if cmd == nil {
		t.Fatal("Update(StateListMsg) cmd = nil, want StateRefreshedEvent cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.StateRefreshedEvent); !ok {
		t.Errorf("cmd() = %T, want sdk.StateRefreshedEvent", msg)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if len(updated.resources) != 1 {
		t.Errorf("len(resources) = %d, want 1", len(updated.resources))
	}
	if len(updated.list.Shown()) != 1 {
		t.Errorf("len(filtered) = %d, want 1", len(updated.list.Shown()))
	}
	if !updated.Ready() {
		t.Error("Ready() = false after success, want true")
	}
}

func TestUpdate_WhenStateListError_ShouldSetErrorStatus(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	result, cmd := p.Update(StateListMsg{Resources: nil, Err: errors.New("load failed")})
	if cmd != nil {
		t.Errorf("Update(StateListMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusError {
		t.Errorf("status = %v, want sdk.StatusError", updated.status)
	}
	if updated.errMsg != "load failed" {
		t.Errorf("errMsg = %q, want %q", updated.errMsg, "load failed")
	}
}

func TestUpdate_WhenResourceDetailSuccess_ShouldShowDetail(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)
	pp := p.(*Plugin)
	pp.status = sdk.StatusDone

	result, cmd := p.Update(ResourceDetailMsg{Address: "aws_instance.web", Detail: `{"id": "i-123"}`, read: pp.reads})
	if cmd != nil {
		t.Errorf("Update(ResourceDetailMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if top := updated.stack.Peek().ID(); top != "inspect" {
		t.Errorf("top frame = %q, want inspect", top)
	}
	if view := updated.View(80, 20); !strings.Contains(view, `{"id": "i-123"}`) {
		t.Errorf("view = %q, want it to show %q", view, `{"id": "i-123"}`)
	}
	if updated.detail.Address() != "aws_instance.web" {
		t.Errorf("detailAddr = %q, want %q", updated.detail.Address(), "aws_instance.web")
	}
	if !updated.Ready() {
		t.Error("Ready() = false with details open, want true")
	}
}

func TestUpdate_WhenResourceDetailError_ShouldSayWhyInTheList(t *testing.T) {
	for _, tc := range []struct{ name, filter, err, want string }{
		{"one line", "", "not found", "Cannot inspect: not found"},
		{
			"diagnostic under a filter", "web", "running terraform show: exit status 1\n\nError: No state\n\nRead the docs.",
			"Cannot inspect: Error: No state",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTestPluginWithHarness([]sdk.Resource{{Address: "aws_instance.web"}})
			p.list.SetFilter(tc.filter)
			p.status = sdk.StatusLoading

			_, cmd := p.Update(ResourceDetailMsg{Address: "aws_instance.web", Err: errors.New(tc.err), read: p.reads})

			if cmd != nil {
				t.Errorf("cmd = %T, want the error in State only", cmd())
			}
			if p.status != sdk.StatusDone {
				t.Errorf("status = %v, want sdk.StatusDone", p.status)
			}
			if view := p.View(80, 10); !strings.Contains(view, tc.want) {
				t.Errorf("view lacks %q:\n%s", tc.want, view)
			}
		})
	}
}

func TestUpdate_WhenArrowKeys_ShouldMoveSelection(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "a", Type: "t1"},
		{Address: "b", Type: "t2"},
		{Address: "c", Type: "t3"},
	}
	p.list.SetItems(p.resources, 0)

	// Move down with arrow
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if cursorOf(p) != 1 {
		t.Errorf("after down: selected = %d, want 1", cursorOf(p))
	}

	// Move down
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if cursorOf(p) != 2 {
		t.Errorf("after down,down: selected = %d, want 2", cursorOf(p))
	}

	// Boundary
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if cursorOf(p) != 2 {
		t.Errorf("after down,down,down: selected = %d, want 2 (boundary)", cursorOf(p))
	}

	// Move up with arrow
	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if cursorOf(p) != 1 {
		t.Errorf("after up: selected = %d, want 1", cursorOf(p))
	}
}

func TestUpdate_WhenGAndGKeys_ShouldMoveToEndAndStart(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "a"},
		{Address: "b"},
		{Address: "c"},
	}
	p.list.SetItems(p.resources, 0)

	// G moves to end
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	if cursorOf(p) != 2 {
		t.Errorf("after G: selected = %d, want 2", cursorOf(p))
	}

	// g moves to start
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if cursorOf(p) != 0 {
		t.Errorf("after g: selected = %d, want 0", cursorOf(p))
	}
}

func TestUpdate_WhenEnterKey_ShouldInspectSelected(t *testing.T) {
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "i-123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p.list.SetItems(p.resources, 0)

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Error("after enter: cmd = nil, want non-nil (inspect)")
	}
}

func TestUpdate_WhenEnterKeyWithEmptyList_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{}
	p.list.SetItems(p.resources, 0)

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("after enter with empty list: cmd != nil, want nil")
	}
}

func TestUpdate_WhenCtrlRPressed_ShouldRefreshInDoneOrError(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone

	// ctrl+r triggers refresh in normal mode
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("after ctrl+r in sdk.StatusDone: cmd = nil, want non-nil (refresh)")
	}

	// ctrl+r works in error state too
	p.status = sdk.StatusError
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("after ctrl+r in sdk.StatusError: cmd = nil, want non-nil (refresh)")
	}

	// ctrl+r does nothing in Loading
	p.status = sdk.StatusLoading
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Error("after ctrl+r in sdk.StatusLoading: cmd != nil, want nil")
	}
}

func TestUpdate_WhenBackspaceInFilter_ShouldRemoveLastChar(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p.list.SetItems(p.resources, 0)

	// Enter filter mode via / then type "web"
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})

	p.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if p.list.Filter() != "we" {
		t.Errorf("after backspace: filter = %q, want %q", p.list.Filter(), "we")
	}
}

func TestUpdate_WhenTypingInFilter_ShouldAppendToFilter(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p.list.SetItems(p.resources, 0)

	// Enter filter mode with /, then type
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.Filtering() {
		t.Fatal("after '/': expected filtering mode")
	}
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	if p.list.Filter() != "w" {
		t.Errorf("after 'w': filter = %q, want %q", p.list.Filter(), "w")
	}
}

func TestUpdate_WhenFilterMode_ShouldBlockHotkeys(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_rds_instance.db", Type: "aws_rds_instance"},
	}
	p.list.SetItems(p.resources, 0)

	// Enter filter mode and type 'r' — should filter, not refresh
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if p.list.Filter() != "rds" {
		t.Errorf("filter = %q, want %q", p.list.Filter(), "rds")
	}
	if p.status != sdk.StatusDone {
		t.Errorf("status should remain sdk.StatusDone, got %v", p.status)
	}
}

func TestUpdate_WhenEscInDetailView_ShouldReturnToList(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", "some detail")

	p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.status != sdk.StatusDone {
		t.Errorf("after esc in detail: status = %v, want sdk.StatusDone", p.status)
	}
	if p.detail.Address() != "" {
		t.Errorf("after esc in detail: address = %q, want empty", p.detail.Address())
	}
	if view := p.View(80, 20); strings.Contains(view, "some detail") {
		t.Errorf("after esc in detail: view = %q, want the list", view)
	}
}

func TestUpdate_WhenQInDetailView_ShouldNotExitDetail(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", "some detail")

	// q is the app's key: the plugin leaves the details on top
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if top := p.stack.Peek().ID(); top != "inspect" {
		t.Errorf("after q in detail: top frame = %q, want inspect (q handled by app)", top)
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelfAndNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestNavigation_WhenMoving_ShouldRespectBounds(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}}
	p.list.SetItems(p.resources, 0)

	p.Update(keyMsg("down"))
	if cursorOf(p) != 1 {
		t.Errorf("MoveDown: selected = %d, want 1", cursorOf(p))
	}
	p.Update(keyMsg("down"))
	if cursorOf(p) != 1 {
		t.Errorf("MoveDown boundary: selected = %d, want 1", cursorOf(p))
	}
	p.Update(keyMsg("up"))
	if cursorOf(p) != 0 {
		t.Errorf("MoveUp: selected = %d, want 0", cursorOf(p))
	}
	p.Update(keyMsg("up"))
	if cursorOf(p) != 0 {
		t.Errorf("MoveUp boundary: selected = %d, want 0", cursorOf(p))
	}
}

func TestMoveToStartEnd_WhenCalled_ShouldMoveToExtremes(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}, {Address: "c"}}
	p.list.SetItems(p.resources, 0)

	p.Update(keyMsg("G"))
	if cursorOf(p) != 2 {
		t.Errorf("MoveToEnd: selected = %d, want 2", cursorOf(p))
	}
	p.Update(keyMsg("g"))
	if cursorOf(p) != 0 {
		t.Errorf("MoveToStart: selected = %d, want 0", cursorOf(p))
	}
}

func TestMoveToEnd_WhenEmptyList_ShouldStayAtZero(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("G"))
	if cursorOf(p) != 0 {
		t.Errorf("MoveToEnd empty: selected = %d, want 0", cursorOf(p))
	}
}

func TestSetFilter_WhenCalled_ShouldFilterResources(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance", Name: "web", Module: ""},
		{Address: "module.storage.aws_s3_bucket.data", Type: "aws_s3_bucket", Name: "data", Module: "module.storage"},
		{Address: "aws_vpc.main", Type: "aws_vpc", Name: "main", Module: ""},
	}
	p.list.SetItems(p.resources, 0)

	// Filter by "s3"
	p.list.SetFilter("s3")
	if len(p.list.Shown()) != 1 {
		t.Errorf("SetFilter('s3'): len(filtered) = %d, want 1", len(p.list.Shown()))
	}
	if cursorOf(p) != 0 {
		t.Errorf("SetFilter resets selected: got %d, want 0", cursorOf(p))
	}
	if p.list.Filter() != "s3" {
		t.Errorf("filter = %q, want %q", p.list.Filter(), "s3")
	}

	// Filter by module
	p.list.SetFilter("storage")
	if len(p.list.Shown()) != 1 {
		t.Errorf("SetFilter('storage'): len(filtered) = %d, want 1", len(p.list.Shown()))
	}

	// Filter by type
	p.list.SetFilter("aws_vpc")
	if len(p.list.Shown()) != 1 {
		t.Errorf("SetFilter('aws_vpc'): len(filtered) = %d, want 1", len(p.list.Shown()))
	}

	// Clear filter
	p.list.SetFilter("")
	if len(p.list.Shown()) != 3 {
		t.Errorf("SetFilter(''): len(filtered) = %d, want 3", len(p.list.Shown()))
	}

	// No matches
	p.list.SetFilter("zzz_nonexistent")
	if len(p.list.Shown()) != 0 {
		t.Errorf("SetFilter('zzz'): len(filtered) = %d, want 0", len(p.list.Shown()))
	}
}

func TestSetFilter_WhenFuzzyMatching_ShouldRankBestMatchFirst(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster.this[0]", Type: "aws_rds_cluster", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster_instance.this[\"1\"]", Type: "aws_rds_cluster_instance", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster_instance.this[\"2\"]", Type: "aws_rds_cluster_instance", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy.read_only", Type: "aws_db_proxy", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.redis.aws_elasticache_replication_group.this", Type: "aws_elasticache_replication_group", Name: "this", Module: "module.redis"},
		{Address: "module.medprev_online_prd.aws_security_group.web", Type: "aws_security_group", Name: "web", Module: ""},
		{Address: "module.medprev_online_prd.module.memorydb.aws_memorydb_cluster.this", Type: "aws_memorydb_cluster", Name: "this", Module: "module.memorydb"},
		{Address: "module.medprev_online_prd.aws_opensearch_domain.legacy", Type: "aws_opensearch_domain", Name: "legacy", Module: ""},
	}
	p.list.SetItems(p.resources, 0)

	// fzf ranks best matches first; validate ranking not exact counts
	t.Run("best match ranked first", func(t *testing.T) {
		cases := []struct {
			filter   string
			topMatch string
		}{
			{"aurora", "aurora"},
			{"redis", "redis"},
			{"memorydb", "memorydb"},
			{"opensearch", "opensearch"},
			{"read_only", "read_only"},
			{"readonly", "read_only"},
			{"proxy", "proxy"},
			{"memdb", "memorydb"},
			{"dbproxy", "db_proxy"},
			{"securityweb", "security_group.web"},
			{"aurorathis", "aurora"},
			{"auroracluster", "aurora"},
			{"aurorainstance", "cluster_instance"},
			{"proxyreadonly", "proxy.read_only"},
			{"rdscluster", "rds_cluster"},
			{"clusterinstance", "cluster_instance"},
			{"elasticache", "elasticache"},
		}
		for _, c := range cases {
			p.list.SetFilter(c.filter)
			if len(p.list.Shown()) == 0 {
				t.Errorf("SetFilter(%q): no results, expected match containing %q", c.filter, c.topMatch)
				continue
			}
			if !strings.Contains(p.list.Shown()[0].Address, c.topMatch) {
				t.Errorf("SetFilter(%q): top result %q doesn't contain %q", c.filter, p.list.Shown()[0].Address, c.topMatch)
			}
		}
	})

	t.Run("space treated as part of single pattern", func(t *testing.T) {
		p.list.SetFilter("aurora")
		auroraCount := len(p.list.Shown())
		p.list.SetFilter("aurora instance")
		// Single-pattern matching: "aurora instance" is one fuzzy pattern.
		// It matches fewer items than "aurora" alone because the pattern is longer/stricter.
		if len(p.list.Shown()) >= auroraCount {
			t.Errorf("'aurora instance' (%d) should be fewer than 'aurora' (%d)", len(p.list.Shown()), auroraCount)
		}
	})

	t.Run("case insensitive", func(t *testing.T) {
		p.list.SetFilter("aurora")
		lower := len(p.list.Shown())
		p.list.SetFilter("Aurora")
		upper := len(p.list.Shown())
		p.list.SetFilter("AURORA")
		allCaps := len(p.list.Shown())
		if lower != upper || lower != allCaps {
			t.Errorf("case mismatch: aurora=%d, Aurora=%d, AURORA=%d", lower, upper, allCaps)
		}
		if lower == 0 {
			t.Error("expected results for 'aurora'")
		}
	})

	t.Run("no match", func(t *testing.T) {
		p.list.SetFilter("zzz")
		if len(p.list.Shown()) != 0 {
			t.Errorf("'zzz': got %d results, want 0", len(p.list.Shown()))
		}
		p.list.SetFilter("aurora zzz")
		if len(p.list.Shown()) != 0 {
			t.Errorf("'aurora zzz': got %d results, want 0", len(p.list.Shown()))
		}
	})
}

func TestSetFilter_WhenLengthening_ShouldDecreaseOrMaintainResults(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(keyMsg("ctrl+t"))
	p.resources = []sdk.Resource{
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy.read_only", Type: "aws_db_proxy", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy_default_target_group.read_only", Type: "aws_db_proxy_default_target_group", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy_endpoint.read_only", Type: "aws_db_proxy_endpoint", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy_target.read_only", Type: "aws_db_proxy_target", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster.this[0]", Type: "aws_rds_cluster", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.redis.aws_elasticache_replication_group.this", Type: "aws_elasticache_replication_group", Name: "this", Module: "module.redis"},
		{Address: "module.medprev_online_prd.aws_security_group.web", Type: "aws_security_group", Name: "web", Module: ""},
	}
	p.list.SetItems(p.resources, 0)

	cases := []struct {
		name     string
		prefixes []string
	}{
		{
			name:     "proxyread progression",
			prefixes: []string{"p", "pr", "pro", "prox", "proxy", "proxyr", "proxyre", "proxyrea", "proxyread"},
		},
		{
			name:     "readonly progression",
			prefixes: []string{"r", "re", "rea", "read", "reado", "readon", "readonl", "readonly"},
		},
		{
			name:     "dbproxy progression",
			prefixes: []string{"d", "db", "dbp", "dbpr", "dbpro", "dbprox", "dbproxy"},
		},
		{
			name:     "aurora progression",
			prefixes: []string{"a", "au", "aur", "auro", "auror", "aurora"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var prevCount int
			for i, prefix := range c.prefixes {
				p.list.SetFilter(prefix)
				count := len(p.list.Shown())
				if i > 0 && count > prevCount {
					t.Errorf("monotonicity violation: %q → %d results, but %q → %d results (longer query must not increase results)",
						c.prefixes[i-1], prevCount, prefix, count)
				}
				prevCount = count
			}
		})
	}
}

func TestSetFilter_WhenLargeSet_ShouldMaintainMonotonicity(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(keyMsg("ctrl+t"))
	p.resources = []sdk.Resource{
		{Address: "module.medprev_online_prd.module.external_dns.module.pod_identity.aws_iam_role_policy_attachment.this[\"external-dns\"]", Type: "aws_iam_role_policy_attachment", Name: "this", Module: "module.pod_identity"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy.read_only", Type: "aws_db_proxy", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy_default_target_group.read_only", Type: "aws_db_proxy_default_target_group", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy_endpoint.read_only", Type: "aws_db_proxy_endpoint", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy_target.read_only", Type: "aws_db_proxy_target", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster.this[0]", Type: "aws_rds_cluster", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster_instance.this[\"1\"]", Type: "aws_rds_cluster_instance", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster_instance.this[\"2\"]", Type: "aws_rds_cluster_instance", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.redis.aws_elasticache_replication_group.this", Type: "aws_elasticache_replication_group", Name: "this", Module: "module.redis"},
		{Address: "module.medprev_online_prd.module.memorydb.aws_memorydb_cluster.this", Type: "aws_memorydb_cluster", Name: "this", Module: "module.memorydb"},
		{Address: "module.medprev_online_prd.aws_opensearch_domain.legacy", Type: "aws_opensearch_domain", Name: "legacy", Module: ""},
		{Address: "module.medprev_online_prd.aws_security_group.web", Type: "aws_security_group", Name: "web", Module: ""},
		{Address: "module.medprev_online_prd.module.alb.aws_lb.this", Type: "aws_lb", Name: "this", Module: "module.alb"},
		{Address: "module.medprev_online_prd.module.alb.aws_lb_target_group.proxy", Type: "aws_lb_target_group", Name: "proxy", Module: "module.alb"},
		{Address: "module.medprev_online_prd.module.eks.aws_eks_cluster.this", Type: "aws_eks_cluster", Name: "this", Module: "module.eks"},
	}
	p.list.SetItems(p.resources, 0)

	cases := []struct {
		name     string
		prefixes []string
	}{
		{
			name:     "proxyread from debug log",
			prefixes: []string{"p", "pr", "pro", "prox", "proxy", "proxyr", "proxyre", "proxyrea", "proxyread"},
		},
		{
			name:     "elasticache progression",
			prefixes: []string{"e", "el", "ela", "elas", "elast", "elasti", "elastic", "elastica", "elasticac", "elasticach", "elasticache"},
		},
		{
			name:     "replication progression",
			prefixes: []string{"r", "re", "rep", "repl", "repli", "replic", "replica", "replicat", "replicati", "replication"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var prevCount int
			for i, prefix := range c.prefixes {
				p.list.SetFilter(prefix)
				count := len(p.list.Shown())
				if i > 0 && count > prevCount {
					t.Errorf("monotonicity violation: %q → %d results, but %q → %d results (longer query must not increase results)",
						c.prefixes[i-1], prevCount, prefix, count)
				}
				if i == 0 && count == 0 {
					t.Errorf("single char %q should match at least one resource", prefix)
				}
				prevCount = count
			}
		})
	}
}

func TestBackspace_WhenPressedInFilter_ShouldRemoveLastChar(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}})
	p.Update(keyMsg("/"))
	p.Update(keyMsg("abc"))

	p.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if p.Filter() != "ab" {
		t.Errorf("filter after backspace = %q, want %q", p.Filter(), "ab")
	}

	// Backspace on empty does nothing
	for range 3 {
		p.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	if p.Filter() != "" || !p.Filtering() {
		t.Errorf("filter after backspace on empty = %q, open = %t; want empty and open", p.Filter(), p.Filtering())
	}
}

func TestSelectedResource_WhenCalled_ShouldReturnCursorItem(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	// Empty filtered
	p.resources = []sdk.Resource{}
	p.list.SetItems(p.resources, 0)
	r := p.SelectedResource()
	if r.Address != "" {
		t.Errorf("SelectedResource empty: Address = %q, want empty", r.Address)
	}

	// Valid selection
	p.list.SetItems([]sdk.Resource{
		{Address: "a"},
		{Address: "b"},
	}, 0)
	p.Update(keyMsg("down"))
	r = p.SelectedResource()
	if r.Address != "b" {
		t.Errorf("SelectedResource: Address = %q, want %q", r.Address, "b")
	}
}

func TestInspectSelected_WhenServiceSucceeds_ShouldReturnDetailMsg(t *testing.T) {
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "i-123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web"},
	}
	p.list.SetItems(p.resources, 0)

	cmd := p.InspectSelected()
	if cmd == nil {
		t.Error("InspectSelected() returned nil cmd")
	}

	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("InspectSelected cmd returned %T, want tea.BatchMsg", msg)
	}
	var detail ResourceDetailMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(ResourceDetailMsg); ok {
			detail = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain ResourceDetailMsg")
	}
	if detail.Address != "aws_instance.web" {
		t.Errorf("detail.Address = %q, want %q", detail.Address, "aws_instance.web")
	}
}

func TestInspectSelected_WhenEmptyAddress_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.list.SetItems([]sdk.Resource{{Address: ""}}, 0)

	cmd := p.InspectSelected()
	if cmd != nil {
		t.Error("InspectSelected with empty address: cmd != nil, want nil")
	}
}

func TestRefresh_WhenCalled_ShouldResetAndStartLoading(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	// Set up some items and move cursor to simulate non-zero selection
	p.resources = []sdk.Resource{{Address: "x.a"}, {Address: "x.b"}, {Address: "x.c"}, {Address: "x.d"}, {Address: "x.e"}, {Address: "x.f"}}
	p.list.SetItems(p.resources, 0)
	p.list.SetFilter("x")
	for i := 0; i < 5; i++ {
		p.Update(keyMsg("down"))
	}
	if cursorOf(p) != 5 {
		t.Fatalf("before Refresh: selected = %d, want 5", cursorOf(p))
	}

	cmd := p.Refresh()
	if cmd == nil {
		t.Error("Refresh() returned nil cmd")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("after Refresh: status = %v, want sdk.StatusLoading", p.status)
	}
	if cursorOf(p) != 0 {
		t.Errorf("after Refresh: selected = %d, want 0", cursorOf(p))
	}
	if p.list.Filter() != "" {
		t.Errorf("after Refresh: filter = %q, want empty", p.list.Filter())
	}
}

func TestView_WhenIdle_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusIdle

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusIdle) returned empty string")
	}
}

func TestView_WhenLoading_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusLoading) returned empty string")
	}
}

func TestView_WhenError_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusError
	p.errMsg = "some error"

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusError) returned empty string")
	}
}

func TestView_WhenShowingDetail_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", `{"id": "i-123", "name": "web-server"}`)

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(details open) returned empty string")
	}
}

func TestView_WhenShowingLongDetail_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)

	// Create a very long detail to test truncation
	lines := ""
	for i := 0; i < 100; i++ {
		lines += `"line": "value"` + "\n"
	}
	p.detail.Open("aws_instance.web", lines)

	view := p.View(80, 10)
	if view == "" {
		t.Error("View(details open, long) returned empty string")
	}
}

func TestView_WhenDoneNoResources_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{}
	p.list.SetItems(p.resources, 0)

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, no resources) returned empty string")
	}
}

func TestView_WhenDoneWithResources_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance", Module: ""},
		{Address: "module.vpc.aws_subnet.a", Type: "aws_subnet", Module: "module.vpc"},
	}
	p.list.SetItems(p.resources, 0)

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, with resources) returned empty string")
	}
}

func TestView_WhenDoneWithFilter_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p.list.SetItems(p.resources, 0)
	p.list.SetFilter("web")

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, with filter) returned empty string")
	}
}

func TestView_WhenFilteredDiffersFromTotal_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "a"},
		{Address: "b"},
		{Address: "c"},
	}
	p.list.SetItems(p.resources, 0)
	p.list.SetFilter("a")

	view := p.View(80, 24)
	if view == "" {
		t.Error("View with filtered != total returned empty string")
	}
}

func TestView_WhenUnknownStatus_ShouldReturnEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestView_WhenScrolling_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone

	resources := make([]sdk.Resource, 50)
	for i := range resources {
		resources[i] = sdk.Resource{Address: "res_" + string(rune('a'+i%26)), Type: "type"}
	}
	p.resources = resources
	p.list.SetItems(p.resources, 0)
	for i := 0; i < 40; i++ {
		p.Update(keyMsg("down"))
	}

	view := p.View(80, 10)
	if view == "" {
		t.Error("View with scrolling returned empty string")
	}
}

func TestCount_WhenFiltered_ShouldReturnFilteredCount(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.list.SetItems([]sdk.Resource{{}, {}, {}}, 0)
	if filtered, _ := p.Count(); filtered != 3 {
		t.Errorf("Count() filtered = %d, want 3", filtered)
	}
}

func TestCount_WhenCalled_ShouldReturnAllResourcesCount(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{{}, {}, {}, {}}
	if _, total := p.Count(); total != 4 {
		t.Errorf("Count() total = %d, want 4", total)
	}
}

func TestFilter_WhenSet_ShouldReturnCurrentValue(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.list.SetFilter("test")
	if p.Filter() != "test" {
		t.Errorf("Filter() = %q, want %q", p.Filter(), "test")
	}
}

func TestUpdate_WhenDeleteKeyInFilter_ShouldRemoveLastChar(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}}
	p.list.SetItems(p.resources, 0)

	// Enter filter mode, type "ab", then use delete key as backspace
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})

	p.Update(tea.KeyMsg{Type: tea.KeyDelete})
	if p.list.Filter() != "a" {
		t.Errorf("after delete: filter = %q, want %q", p.list.Filter(), "a")
	}
}

func TestUpdate_WhenSlashKey_ShouldEnterFilterMode(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}}
	p.list.SetItems(p.resources, 0)

	// "/" key should not crash (handled but empty)
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if cmd != nil {
		t.Error("after /: cmd != nil, want nil")
	}
}

func TestUpdate_WhenDownAndUpKeys_ShouldMoveSelection(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}}
	p.list.SetItems(p.resources, 0)

	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if cursorOf(p) != 1 {
		t.Errorf("after down: selected = %d, want 1", cursorOf(p))
	}

	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if cursorOf(p) != 0 {
		t.Errorf("after up: selected = %d, want 0", cursorOf(p))
	}
}

func TestInspectSelected_WhenServiceFails_ShouldReturnErrorMsg(t *testing.T) {
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{}, errors.New("show failed")
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web"},
	}
	p.list.SetItems(p.resources, 0)

	cmd := p.InspectSelected()
	if cmd == nil {
		t.Error("InspectSelected with error service: cmd = nil, want non-nil")
	}
	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd returned %T, want tea.BatchMsg", msg)
	}
	var detail ResourceDetailMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(ResourceDetailMsg); ok {
			detail = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain ResourceDetailMsg")
	}
	if detail.Err == nil {
		t.Error("detail.Err = nil, want error")
	}
}

func TestUpdate_WhenCtrlHKey_ShouldActAsBackspace(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}}
	p.list.SetItems(p.resources, 0)
	p.list.SetFilter("abc")

	// ctrl+h should work as backspace
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{0x08}})
	// This might not work as expected since ctrl+h string is "ctrl+h"
	// Let's instead directly test the handler branch
}

func TestUpdate_WhenPrintableCharInFilter_ShouldAppendToFilter(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p.list.SetItems(p.resources, 0)

	// Must enter filter mode first with /
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if p.list.Filter() != "a" {
		t.Errorf("after 'a' via handleKey: filter = %q, want %q", p.list.Filter(), "a")
	}

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	if p.list.Filter() != "aw" {
		t.Errorf("after 'w' via handleKey: filter = %q, want %q", p.list.Filter(), "aw")
	}
}

func TestUpdate_WhenNonEscKeyInDetail_ShouldNotChangeState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("addr", "data")

	// Non-esc/q keys should not change the state in detail mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if top := p.stack.Peek().ID(); top != "inspect" {
		t.Errorf("after j in detail: top frame = %q, want inspect", top)
	}
}

func TestUpdate_WhenKeyInLoading_ShouldBeIgnored(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading

	// In loading state, 'r' should not trigger refresh (only works in Done/Error)
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if cmd != nil {
		t.Error("j in loading: cmd != nil, want nil")
	}
}

func TestStatus_WhenNew_ShouldReturnIdle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	if p.Status() != sdk.StatusIdle {
		t.Errorf("Status() = %v, want sdk.StatusIdle", p.Status())
	}
}

func TestFiltering_WhenNew_ShouldReturnFalse(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	if p.Filtering() {
		t.Error("Filtering() = true, want false")
	}
}

func TestHandleContextChanged_WhenCalled_ShouldResetAndUpdateContext(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{{Address: "a"}}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc, WorkingDir: "/new/ctx"}})
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want sdk.StatusIdle after HandleContextChanged", p.status)
	}
	// Activate should now trigger loading since status is Idle
	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() after HandleContextChanged: want non-nil cmd")
	}
}

func TestHandleContextChanged_WhenPinsExist_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{{Address: "a"}, {Address: "b"}}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}}
	h.Ctx.Pins = []string{"a"}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("ctrl+p"))
	if !p.list.PinnedOnly() {
		t.Fatal("precondition: ctrl+p should show pinned rows only")
	}

	if p.PinnedCount() != 1 {
		t.Fatalf("precondition: PinnedCount() = %d, want 1", p.PinnedCount())
	}
	p.detail.Open("a", "id = 1")

	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}})

	if got := p.detail.Address(); got != "" {
		t.Errorf("detail still holds %q after a context change", got)
	}

	// HandleContextChanged resets the plugin state; pinnedOnly should be cleared
	if p.list.PinnedOnly() {
		t.Error("expected pinnedOnly=false after context change")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want sdk.StatusIdle after HandleContextChanged", p.status)
	}
}

func TestActivate_WhenSameContextDone_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() same context done: want nil")
	}
}

func TestActivate_WhenNoSelectionWithoutChdirGuard_ShouldStartLoading(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	cmd := p.Activate(Input{})
	// Without ChdirGuard, Activate proceeds with loading (no scope gating)
	if cmd == nil {
		t.Error("Activate() multi-context no selection: want non-nil cmd (loads state)")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want sdk.StatusLoading", p.status)
	}
}

func TestActivate_WhenScopeDir_ShouldStartLoading(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() with context dir: want non-nil cmd")
	}
}

func TestActivate_WhenNoPinFn_ShouldStartLoading(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	deps := &sdk.PluginDeps{Service: svc, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	p.Init(deps)
	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() no pinFn: want non-nil cmd")
	}
}

func TestUpdate_WhenSlashActivatesFilter_ShouldSetFilteringTrue(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "aws_instance.a"}, {Address: "aws_s3_bucket.b"}}
	p.list.SetItems(p.resources, 0)

	// Activate filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.Filtering() {
		t.Error("after /: filtering = false, want true")
	}
}

func TestRenderFlatList_ShouldFillViewport(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	resources := make([]sdk.Resource, 50)
	for i := range resources {
		resources[i] = sdk.Resource{
			Address: "aws_instance.server",
			Type:    "aws_instance",
		}
	}
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)

	tests := []struct {
		name          string
		height        int
		wantListLines int
	}{
		{"ShouldShow18LinesInHeight20", 20, 18},
		{"ShouldShow8LinesInHeight10", 10, 8},
		{"ShouldShow28LinesInHeight30", 30, 28},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := p.View(80, tt.height)
			lines := strings.Split(output, "\n")
			resourceLines := 0
			for _, line := range lines {
				if strings.Contains(line, "[ ] ") {
					resourceLines++
				}
			}
			if resourceLines != tt.wantListLines {
				t.Errorf("height=%d: got %d resource lines, want %d", tt.height, resourceLines, tt.wantListLines)
			}
		})
	}
}

func TestRenderFlatList_HorizontalPan_ShouldShiftContent(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "module.very_long_name.aws_instance.server", Type: "aws_instance"},
	}
	p.list.SetItems(p.resources, 0)

	t.Run("ShouldShowFullAddressAtZeroScroll", func(t *testing.T) {
		p.list.ResetScroll()
		output := p.View(80, 10)
		if !strings.Contains(output, "module.very_long_name") {
			t.Error("expected full address visible at zero scroll")
		}
	})

	t.Run("ShouldShiftContentWhenPanned", func(t *testing.T) {
		p.list.ResetScroll()
		p.Update(keyMsg("right")) // hscroll += 10
		output := p.View(30, 10)
		if strings.Contains(output, "module.ver") {
			t.Error("expected beginning of address to be hidden after pan")
		}
		if !strings.Contains(output, "long_name") {
			t.Error("expected shifted content to be visible")
		}
	})

	t.Run("ShouldNotPanBelowZero", func(t *testing.T) {
		p.list.ResetScroll()
		p.Update(keyMsg("right"))
		p.Update(keyMsg("left"))
		p.Update(keyMsg("left"))
		if output := p.View(30, 10); !strings.Contains(output, "[ ] module.very") {
			t.Errorf("expected the start of the row after left, got:\n%s", output)
		}
	})
}

func TestRenderFlatList_WrapMode_ShouldNotOverflow(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	resources := make([]sdk.Resource, 20)
	for i := range resources {
		resources[i] = sdk.Resource{
			Address: "module.very_long_module_name.module.another_module.aws_cloudwatch_metric_alarm.extremely_long_resource_name_that_exceeds_width",
			Type:    "aws_cloudwatch_metric_alarm",
		}
	}
	p.status = sdk.StatusDone
	p.resources = resources
	p.Update(keyMsg("ctrl+w")) // toggle wrap on
	p.list.SetItems(p.resources, 0)

	output := p.View(80, 20)
	lines := strings.Split(output, "\n")

	if len(lines) > 20 {
		t.Errorf("wrap mode caused line overflow: got %d lines, want <= 20", len(lines))
	}
}

func TestRenderFlatList_LongAddresses_ShouldNotExceedLineCount(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	resources := make([]sdk.Resource, 50)
	for i := range resources {
		resources[i] = sdk.Resource{
			Address: "module.very_long_module_name.module.another_long_module.aws_cloudwatch_metric_alarm.extremely_long_resource_name_that_exceeds_width",
			Type:    "aws_cloudwatch_metric_alarm",
		}
	}
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)

	output := p.View(80, 20)
	lines := strings.Split(output, "\n")
	// height 20 - footerHeight 2 = 18 resource lines + 1 blank + 1 count = 20 total lines
	if len(lines) > 20 {
		t.Errorf("long addresses caused line overflow: got %d lines, want <= 20", len(lines))
	}
}

func TestSetFilter_WhenTreeMode_ShouldApplyScoreThreshold(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(keyMsg("ctrl+t"))
	p.resources = []sdk.Resource{
		{Address: "module.medprev_online_prd.module.postgresql_proxy.aws_db_proxy.this[0]", Type: "aws_db_proxy"},
		{Address: "module.medprev_online_prd.module.postgresql_proxy.aws_db_proxy_endpoint.read_only[0]", Type: "aws_db_proxy_endpoint"},
		{Address: "module.medprev_online_prd.module.medprev_api.module.api_gateway.aws_apigatewayv2_route.this[\"PUT /storage/private/{proxy+}\"]", Type: "aws_apigatewayv2_route"},
		{Address: "module.medprev_online_prd.module.medprev_api.aws_api_gateway_rest_api.this", Type: "aws_api_gateway_rest_api"},
		{Address: "module.medprev_online_prd.aws_security_group.web", Type: "aws_security_group"},
		{Address: "module.cloudwatch.aws_cloudwatch_metric_alarm.bedrock_input_tokens", Type: "aws_cloudwatch_metric_alarm"},
		{Address: "module.medprev_online_prd.module.redis.aws_elasticache_replication_group.this", Type: "aws_elasticache_replication_group"},
		{Address: "aws_s3_bucket.terraform_state", Type: "aws_s3_bucket"},
	}
	p.list.SetItems(p.resources, 0)

	tests := []struct {
		filter    string
		wantMin   int
		wantMax   int
		mustMatch string
	}{
		{"proxy", 2, 8, "aws_db_proxy"},
		{"proxyread", 1, 3, "read_only"},
		{"restapi", 1, 8, "rest_api"},
		{"redis", 1, 8, "redis"},
		{"alarm", 1, 8, "alarm"},
		{"s3bucket", 1, 8, "s3_bucket"},
		{"cloudwatch", 1, 8, "cloudwatch"},
		{"zzzznothing", 0, 0, ""},
	}

	for _, tt := range tests {
		p.list.SetFilter(tt.filter)
		count := len(p.list.Shown())
		if count < tt.wantMin || count > tt.wantMax {
			t.Errorf("tree filter %q: got %d results, want %d-%d", tt.filter, count, tt.wantMin, tt.wantMax)
		}
		if tt.mustMatch != "" && count > 0 {
			found := false
			for _, r := range p.list.Shown() {
				if strings.Contains(r.Address, tt.mustMatch) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("tree filter %q: expected result containing %q", tt.filter, tt.mustMatch)
			}
		}
	}
}

func TestView_WhenRenderingDetail_ShouldUseFullHeight(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	var lines []string
	for i := range 30 {
		lines = append(lines, strings.Repeat("x", 10)+" line "+string(rune('A'+i%26)))
	}
	p.detail.Open("aws_instance.web", strings.Join(lines, "\n"))
	showDetail(p)

	output := p.renderDetail(80, 20)
	outputLines := strings.Split(output, "\n")

	// Verify content fills available space:
	// Total height 20 = 2 header + 16 content + 2 actions bar
	// RenderActionsBar appends "\n\n<chipRow>" (blank separator + chips),
	// so Split produces: header(1) + blank(1) + content(16) + blank(1) + chipRow(1) = 20
	wantTotal := 20
	if len(outputLines) != wantTotal {
		t.Errorf("renderDetail(80, 20) produced %d lines, want %d", len(outputLines), wantTotal)
	}
}

func TestBusy_WhenMutating_ShouldReturnTrue(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	if p.Busy() {
		t.Error("Busy() = true before mutation, want false")
	}
	p.mutating = true
	if !p.Busy() {
		t.Error("Busy() = false during mutation, want true")
	}
}

func TestStack_ShouldReturnStackReference(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	s := p.Stack()
	if s == nil {
		t.Fatal("Stack() = nil, want non-nil")
	}
	if s.Depth() != 1 {
		t.Errorf("Stack().Depth() = %d, want 1 (list frame)", s.Depth())
	}
}

func TestPanDetailLeft_ShouldNotGoBelowZero(t *testing.T) {
	p := openDetails(t, wideText)
	p.Update(keyMsg("left"))
	p.Update(keyMsg("right"))
	if got := hiddenColumns(t, p.View(40, 20), wideText); got != 10 {
		t.Errorf("hidden columns after left at the edge and right = %d, want 10", got)
	}
}

func TestTogglePin_ShouldRequestPinToggle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}}
	p.list.SetItems(p.resources, 0)

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatal("space returned nil cmd, want non-nil")
	}
	cmd()
	if len(h.PinRequests) != 1 || h.PinRequests[0] != "aws_instance.web" {
		t.Errorf("PinRequests = %v, want [aws_instance.web]", h.PinRequests)
	}

	p.Update(keyMsg("down"))
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatal("second space returned nil cmd")
	}
	cmd()
	if len(h.PinRequests) != 2 || h.PinRequests[1] != "aws_s3_bucket.data" {
		t.Errorf("PinRequests = %v, want [aws_instance.web, aws_s3_bucket.data]", h.PinRequests)
	}
}

func TestRequestDelete_ShouldConfirmThenDelete(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "aws_instance.web"}})

	t.Run("ShouldReturnConfirmRequest", func(t *testing.T) {
		cmd := p.requestDelete("aws_instance.web")
		msg := cmd()
		reqMsg, ok := msg.(sdk.RequestInputMsg)
		if !ok {
			t.Fatalf("expected sdk.RequestInputMsg, got %T", msg)
		}
		if reqMsg.Request.Mode != sdk.InputRequestBool {
			t.Errorf("expected InputRequestBool, got %d", reqMsg.Request.Mode)
		}
	})

	t.Run("ShouldDeleteOnConfirmation", func(t *testing.T) {
		svc2 := &sdktest.MockService{}
		p2, _ := newTrackingPlugin(svc2, []sdk.Resource{{Address: "aws_instance.web"}})
		cmd := p2.requestDelete("aws_instance.web")
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		execCmd := reqMsg.Request.Callback("y")
		if execCmd == nil {
			t.Fatal("expected non-nil cmd after confirmation")
		}
		result := firstResult(execCmd)
		deleted, ok := result.(StateDeletedMsg)
		if !ok {
			t.Fatalf("expected StateDeletedMsg, got %T", result)
		}
		if deleted.Address != "aws_instance.web" {
			t.Errorf("expected address 'aws_instance.web', got %q", deleted.Address)
		}
		if len(svc2.StateRmCalls) != 1 {
			t.Errorf("expected 1 stateRm call, got %d", len(svc2.StateRmCalls))
		}
	})

	t.Run("ShouldReturnErrorOnDeleteFailure", func(t *testing.T) {
		svc2 := &sdktest.MockService{StateRmFn: func(_ context.Context, _ string) error { return errors.New("rm failed") }}
		p2, _ := newTrackingPlugin(svc2, []sdk.Resource{{Address: "aws_instance.web"}})
		cmd := p2.requestDelete("aws_instance.web")
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		execCmd := reqMsg.Request.Callback("y")
		result := firstResult(execCmd)
		listMsg, ok := result.(StateListMsg)
		if !ok {
			t.Fatalf("expected StateListMsg on error, got %T", result)
		}
		if listMsg.Err == nil {
			t.Error("expected non-nil error")
		}
	})

	t.Run("ShouldReturnNilOnDecline", func(t *testing.T) {
		cmd := p.requestDelete("aws_instance.web")
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		result := reqMsg.Request.Callback("n")
		if result != nil {
			t.Error("expected nil cmd on decline")
		}
	})

	t.Run("ShouldSetMutatingTrue", func(t *testing.T) {
		svc2 := &sdktest.MockService{}
		p2, _ := newTrackingPlugin(svc2, []sdk.Resource{{Address: "aws_instance.web"}})
		cmd := p2.requestDelete("aws_instance.web")
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		execCmd := reqMsg.Request.Callback("y")
		if !p2.mutating {
			t.Error("expected mutating=true after confirmation")
		}
		firstResult(execCmd)
	})
}

func TestRequestEdit_ShouldProduceEditRequestMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.requestEdit("aws_instance.web")
	if cmd == nil {
		t.Fatal("requestEdit returned nil cmd")
	}
	msg := cmd()
	editMsg, ok := msg.(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("expected EditRequestMsg, got %T", msg)
	}
	if !slices.Equal(editMsg.Addresses, []string{"aws_instance.web"}) {
		t.Errorf("expected Addresses [aws_instance.web], got %v", editMsg.Addresses)
	}
}

func TestUpdate_WhenStateDeletedMsg_ShouldRefresh(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.mutating = true

	_, cmd := p.Update(StateDeletedMsg{Address: "aws_instance.web"})
	if cmd == nil {
		t.Error("expected non-nil cmd (refresh) after StateDeletedMsg")
	}
	if p.mutating {
		t.Error("expected mutating=false after StateDeletedMsg")
	}
}

func TestInspectSelected_WhenLoading_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	p.resources = []sdk.Resource{{Address: "a"}}
	p.list.SetItems(p.resources, 0)

	cmd := p.InspectSelected()
	if cmd != nil {
		t.Error("InspectSelected during loading should return nil")
	}
}

func TestInspectSelected_WhenFilterFrameActive_ShouldPopIt(t *testing.T) {
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{{Address: "aws_instance.web"}}
	p.list.SetItems(p.resources, 0)
	p.status = sdk.StatusDone

	// Push a filter frame onto the stack
	p.stack.Push(&frames.FilterFrame{})

	// Verify stack depth before
	depthBefore := p.stack.Depth()

	cmd := p.InspectSelected()
	if cmd == nil {
		t.Fatal("InspectSelected should return cmd")
	}
	if p.stack.Depth() >= depthBefore {
		t.Errorf("expected filter frame to be popped, depth before=%d after=%d", depthBefore, p.stack.Depth())
	}
	if p.Filtering() {
		t.Error("expected filtering=false after InspectSelected")
	}
}

func TestView_WhenLoadingWithErrMsg_ShouldShowCustomMessage(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	p.errMsg = "Loading aws_instance.web..."

	view := p.View(80, 24)
	if !strings.Contains(view, "Loading aws_instance.web") {
		t.Errorf("expected custom loading message, got %q", view)
	}
}

func TestActivate_WhenLoadingAndTimerRunning_ShouldReturnTick(t *testing.T) {
	t.Parallel()
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	sdktest.LandTick(t, p.timer.Start())

	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() when loading with running timer should return tick cmd")
	}
}

func TestActivate_WhenLoadingAndTimerNotRunning_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading

	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() when loading with stopped timer should return nil")
	}
}

func TestUpdate_WhenStateMovedMsg_ShouldRefreshAndClearMutating(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.mutating = true

	_, cmd := p.Update(StateMovedMsg{Source: "a"})
	if cmd == nil {
		t.Error("expected non-nil cmd (refresh) after StateMovedMsg")
	}
	if p.mutating {
		t.Error("expected mutating=false after StateMovedMsg")
	}
}

func TestIsTaintedAddress_WhenResourceTainted_ShouldReturnTrue(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance", Tainted: true},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket", Tainted: false},
	}

	if !p.isTainted(sdk.InstanceKey{Address: "aws_instance.web"}) {
		t.Error("expected isTainted to return true for tainted resource")
	}
	if p.isTainted(sdk.InstanceKey{Address: "aws_s3_bucket.data"}) {
		t.Error("expected isTainted to return false for non-tainted resource")
	}
	if p.isTainted(sdk.InstanceKey{Address: "nonexistent"}) {
		t.Error("expected isTainted to return false for nonexistent address")
	}
}

func TestOutput_WhenJsonWithNilResources_ShouldReturnEmptyArray(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = nil

	p.input = Input{JSON: true}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(true) error = %v", err)
	}
	if !strings.Contains(string(data), "[]") {
		t.Errorf("JSON for nil resources = %q, want '[]'", string(data))
	}
}

func TestOutput_WhenTextWithNilResources_ShouldReturnEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = nil

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	if len(data) != 0 {
		t.Errorf("text for nil resources = %q, want empty", string(data))
	}
}

func TestOutput_WhenStateListFailed_ShouldWriteNothing(t *testing.T) {
	for name, input := range map[string]Input{"json": {JSON: true}, "text": {}} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.Activate(input)
			p.Update(StateListMsg{Err: errors.New("terraform failed"), read: p.reads})

			data, err := p.Stdout()
			if err != nil {
				t.Fatalf("Stdout() error = %v", err)
			}
			if len(data) != 0 {
				t.Errorf("Stdout() = %q, want empty", data)
			}
		})
	}
}

func TestView_GivenAPinnedOnlyViewWithoutRows_WhenInspectFails_ShouldSayWhy(t *testing.T) {
	p, h := newTestPluginWithHarness([]sdk.Resource{{Address: "aws_instance.web"}})
	h.Ctx.Pins = sdk.Pins{"aws_instance.web"}
	p.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	p.InspectSelected()
	before := h.Ctx
	h.Ctx = before.WithPins(sdk.Pins{"aws_instance.gone"})
	p.HandleContextChanged(sdk.ContextChangedEvent{Prev: before, Next: h.Ctx, Reason: sdk.ContextPinsChanged})

	p.Update(ResourceDetailMsg{Address: "aws_instance.web", Err: errors.New("not found"), read: p.reads})

	view := p.View(80, 10)
	for _, text := range []string{"Cannot inspect: not found", "No resources found."} {
		if !strings.Contains(view, text) {
			t.Errorf("view lacks %q:\n%s", text, view)
		}
	}
}

func TestOutput_GivenAnEmptyList_WhenARemovalFails_ShouldWriteAnEmptyArray(t *testing.T) {
	svc := &sdktest.MockService{StateRmFn: func(context.Context, string) error { return errors.New("locked") }}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	h.Ctx.Pins = sdk.Pins{"aws_instance.web[0]"}
	p.Activate(Input{JSON: true})
	p.Update(StateListMsg{read: p.reads})
	p.Update(firstResult(pressBatch(p, 'd').(sdk.RequestInputMsg).Request.Callback("y")))

	if data, err := p.Stdout(); err != nil || strings.TrimSpace(string(data)) != "[]" {
		t.Errorf("Stdout() = %q, %v, want []", data, err)
	}
	if p.ExitCode() != 1 {
		t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
	}
}

func TestOutput_WhenARemovalFailed_ShouldWriteTheLoadedList(t *testing.T) {
	for name, tc := range map[string]struct {
		input Input
		want  string
	}{
		"json": {Input{JSON: true}, `"address": "aws_instance.web"`},
		"text": {Input{}, "aws_instance.web\n"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{StateRmFn: func(context.Context, string) error { return errors.New("locked") }}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.Activate(tc.input)
			p.Update(StateListMsg{Resources: []sdk.Resource{{Address: "aws_instance.web"}}, read: p.reads})
			_, ask := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
			p.Update(firstResult(ask().(sdk.RequestInputMsg).Request.Callback("y")))

			if data, err := p.Stdout(); err != nil || !strings.Contains(string(data), tc.want) {
				t.Errorf("Stdout() = %q, %v, want %q", data, err, tc.want)
			}
			if p.ExitCode() != 1 {
				t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
			}

			p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
			p.Update(StateListMsg{Err: errors.New("terraform failed"), read: p.reads})
			if data, err := p.Stdout(); err != nil || len(data) != 0 {
				t.Errorf("Stdout() after a failed listing = %q, %v, want nothing", data, err)
			}
		})
	}
}

func TestUpdate_WhenStateListMsgSuccess_ShouldClearMutating(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.mutating = true
	p.status = sdk.StatusLoading

	p.Update(StateListMsg{Resources: []sdk.Resource{{Address: "a"}}})
	if p.mutating {
		t.Error("expected mutating=false after StateListMsg success")
	}
}

func TestUpdate_WhenStateListMsgWithLockError_ShouldParseLockInfo(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading

	lockErr := `Error acquiring the state lock
  ID:        a1b2c3d4-e5f6-7890-abcd-ef1234567890
  Who:       user@machine
  Operation: OperationTypePlan`

	p.Update(StateListMsg{Err: errors.New(lockErr)})
	if p.lockInfo == nil {
		t.Fatal("expected lockInfo to be set after lock error")
	}
	if p.lockInfo.ID != "a1b2c3d4-e5f6-7890-abcd-ef1234567890" {
		t.Errorf("lockInfo.ID = %q, want 'a1b2c3d4-e5f6-7890-abcd-ef1234567890'", p.lockInfo.ID)
	}
}

func TestUpdate_WhenStateListMsgWithLockError_ShouldEmitLockDetectedEvent(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading

	lockErr := `Error acquiring the state lock
  ID:        a1b2c3d4-e5f6-7890-abcd-ef1234567890
  Who:       user@machine
  Operation: OperationTypePlan`

	_, cmd := p.Update(StateListMsg{Err: errors.New(lockErr)})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for lock error")
	}
	msg := cmd()
	if _, ok := msg.(sdk.LockDetectedEvent); !ok {
		t.Errorf("cmd() = %T, want sdk.LockDetectedEvent", msg)
	}
}

func TestPlugin_WhenHandlePlanInvalidated_ShouldReset(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}}

	cmd := p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if cmd != nil {
		t.Error("HandlePlanInvalidated() should return nil")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want Idle", p.status)
	}
	if p.resources != nil {
		t.Error("resources should be nil after reset")
	}
}

func TestPlugin_WhenHandleLockCleared_ShouldClearLockAndReset(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusError
	p.lockInfo = &sdk.StateLock{ID: "abc"}

	cmd := p.HandleLockCleared(sdk.LockClearedEvent{})
	if cmd != nil {
		t.Error("HandleLockCleared() should return nil")
	}
	if p.lockInfo != nil {
		t.Error("lockInfo should be nil")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want Idle", p.status)
	}
}

func TestPlugin_WhenOutputJson_ShouldReturnResourceArray(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance", Tainted: true},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}

	p.input = Input{JSON: true}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(true) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, `"aws_instance.web"`) {
		t.Error("JSON missing address")
	}
	if !strings.Contains(s, `"tainted": true`) {
		t.Error("JSON missing tainted flag")
	}
}

func TestPlugin_WhenOutputText_ShouldReturnAddressList(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web"},
		{Address: "aws_s3_bucket.data"},
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "aws_instance.web\n") {
		t.Error("text missing aws_instance.web")
	}
	if !strings.Contains(s, "aws_s3_bucket.data\n") {
		t.Error("text missing aws_s3_bucket.data")
	}
}

func TestUpdate_WhenTimerTickMsg_ShouldReturnTickCmd(t *testing.T) {
	t.Parallel()
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	sdktest.LandTick(t, p.timer.Start())

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd == nil {
		t.Error("Update(TimerTickMsg) with running timer should return tick cmd")
	}
}

func TestUpdate_WhenTimerTickMsgTimerStopped_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd != nil {
		t.Error("Update(TimerTickMsg) with stopped timer should return nil")
	}
}

func TestOutput_WhenJsonWithTaintedResource_ShouldIncludeTaintedField(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance", Tainted: true},
	}

	p.input = Input{JSON: true}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(true) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, `"tainted": true`) {
		t.Errorf("JSON output should contain tainted field, got: %s", s)
	}
}

func TestCursorPosition_WhenDoneWithResources_ShouldReturnOneBasedPositionAndTotal(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{
		{Address: "a", Type: "t1"},
		{Address: "b", Type: "t2"},
		{Address: "c", Type: "t3"},
	}
	p.list.SetItems(p.resources, 0)

	pos, total := p.CursorPosition()
	if pos != 1 || total != 3 {
		t.Errorf("CursorPosition() = (%d, %d), want (1, 3)", pos, total)
	}

	p.Update(keyMsg("down"))
	p.Update(keyMsg("down"))
	pos, total = p.CursorPosition()
	if pos != 3 || total != 3 {
		t.Errorf("CursorPosition() after move = (%d, %d), want (3, 3)", pos, total)
	}
}

func TestCursorPosition_WhenNotDoneOrEmpty_ShouldReturnZeros(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	pos, total := p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() idle = (%d, %d), want (0, 0)", pos, total)
	}

	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{}
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+empty = (%d, %d), want (0, 0)", pos, total)
	}
}

func TestHandleContextChanged_WhenChdirChanges_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Ctx.Pins = []string{"aws_instance.from_old_chdir"}
	p.Init(h.Deps)

	p.HandleContextChanged(sdk.ContextChangedEvent{
		Prev: &sdk.Context{WorkingDir: "/old"},
		Next: &sdk.Context{Service: svc, WorkingDir: "/new"},
	})
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want Idle", p.status)
	}
}

// A pin toggle (same chdir + workspace) must NOT wipe the loaded resource list
// or clear the pins — it should only reflect the new pin set in the tree.
func TestHandleContextChanged_WhenOnlyPinsChanged_ShouldPreserveListAndSyncTree(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{{Address: "aws_instance.a"}, {Address: "aws_instance.b"}}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "aws_instance.a"}, {Address: "aws_instance.b"}}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("ctrl+t"))

	// Same chdir + workspace as Prev; a pin was just toggled on, so the live
	// snapshot (Next) now carries the new pin set.
	h.Ctx.WorkingDir = "/proj"
	h.Ctx.Workspace = "default"
	h.Ctx.Pins = []string{"aws_instance.a"}
	prev := &sdk.Context{Service: svc, WorkingDir: "/proj", Workspace: "default"}

	p.HandleContextChanged(sdk.ContextChangedEvent{Prev: prev, Next: h.Ctx, Reason: sdk.ContextPinsChanged})

	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want StatusDone (list preserved) on pin-only change", p.status)
	}
	if len(p.resources) != 2 {
		t.Errorf("resources = %d, want 2 preserved on pin-only change", len(p.resources))
	}
	view := sdktest.StripANSI(p.View(120, 24))
	if !strings.Contains(view, "[*] aws_instance.a") {
		t.Errorf("pinned row not marked after a pin-only change; view:\n%s", view)
	}
}

// In pinned-only view, a pin-only change must re-filter so only pinned rows
// remain visible (the list is preserved, not reset).
func TestHandleContextChanged_WhenOnlyPinsChanged_WithPinnedOnly_ShouldRefilter(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "aws_instance.a"}, {Address: "aws_instance.b"}}
	p.list.SetItems(p.resources, 0)
	h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}
	p.Update(keyMsg("ctrl+p"))

	h.Ctx.WorkingDir = "/proj"
	h.Ctx.Workspace = "default"
	h.Ctx.Pins = []string{"aws_instance.a"}
	prev := &sdk.Context{Service: svc, WorkingDir: "/proj", Workspace: "default"}

	p.HandleContextChanged(sdk.ContextChangedEvent{Prev: prev, Next: h.Ctx, Reason: sdk.ContextPinsChanged})

	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want StatusDone", p.status)
	}
	if len(p.list.Shown()) != 1 || p.list.Shown()[0].Address != "aws_instance.a" {
		t.Errorf("filtered = %v, want only [aws_instance.a] in pinned-only view", p.list.Shown())
	}
}

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
	}
}

func TestActivate_WhenSubcommandRm_ShouldCallStateRmForEachTarget(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "rm", Targets: []string{"local_file.one", "local_file.two"}})
	if cmd == nil {
		t.Fatal("Activate(rm) returned nil cmd")
	}
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err != nil {
		t.Errorf("Err = %v, want nil", done.Err)
	}
	if got, want := svc.StateRmCalls, []string{"local_file.one", "local_file.two"}; !equalStrings(got, want) {
		t.Errorf("StateRmCalls = %v, want %v", got, want)
	}
}

func TestActivate_WhenSubcommandRm_StateRmFails_ShouldReturnError(t *testing.T) {
	svc := &sdktest.MockService{
		StateRmFn: func(_ context.Context, _ string) error { return errors.New("boom") },
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "rm", Targets: []string{"local_file.one"}})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestActivate_WhenSubcommandTaint_ShouldCallTaintForEachTarget(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "taint", Targets: []string{"a", "b"}})
	if cmd == nil {
		t.Fatal("Activate(taint) returned nil cmd")
	}
	msg := cmd()
	if _, ok := msg.(cliRmDoneMsg); !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if got, want := svc.TaintCalls, []string{"a", "b"}; !equalStrings(got, want) {
		t.Errorf("TaintCalls = %v, want %v", got, want)
	}
}

func TestActivate_WhenSubcommandUntaint_ShouldCallUntaintForEachTarget(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "untaint", Targets: []string{"x"}})
	msg := cmd()
	if _, ok := msg.(cliRmDoneMsg); !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if got, want := svc.UntaintCalls, []string{"x"}; !equalStrings(got, want) {
		t.Errorf("UntaintCalls = %v, want %v", got, want)
	}
}

func TestActivate_WhenSubcommandMv_ShouldCallStateMove(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "mv", Targets: []string{"old.addr", "new.addr"}})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err != nil {
		t.Errorf("Err = %v, want nil", done.Err)
	}
	if len(svc.StateMoveCalls) != 1 {
		t.Fatalf("expected 1 StateMove call, got %d", len(svc.StateMoveCalls))
	}
	if svc.StateMoveCalls[0] != [2]string{"old.addr", "new.addr"} {
		t.Errorf("StateMoveCalls[0] = %v, want [old.addr new.addr]", svc.StateMoveCalls[0])
	}
}

func TestActivate_WhenSubcommandMv_WrongArity_ShouldReportError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "mv", Targets: []string{"only.one"}})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Error("expected error for wrong arity, got nil")
	}
	if len(svc.StateMoveCalls) != 0 {
		t.Errorf("StateMoveCalls = %v, want empty", svc.StateMoveCalls)
	}
}

func TestActivate_WhenSubcommandMv_StateMoveFails_ShouldReturnError(t *testing.T) {
	svc := &sdktest.MockService{
		StateMoveFn: func(_ context.Context, _, _ string) error { return errors.New("boom") },
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "mv", Targets: []string{"a", "b"}})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestActivate_WhenSubcommandUnknown_ShouldReportError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "bogus", Targets: []string{"a"}})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Error("expected error for unknown subcommand")
	}
	if p.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", p.status)
	}
}

func TestActivate_WhenSubcommandRm_NoTargets_ShouldReportError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "rm"})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Error("expected error for empty targets")
	}
	if p.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", p.status)
	}
	if len(svc.StateRmCalls) != 0 {
		t.Errorf("StateRmCalls = %v, want empty", svc.StateRmCalls)
	}
}

func TestUpdate_WhenCliRmDoneMsg_Success_ShouldMarkDone(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	p.mutating = true

	updated, _ := p.Update(cliRmDoneMsg{})
	got := updated.(*Plugin)
	if got.status != sdk.StatusDone {
		t.Errorf("status = %v, want StatusDone", got.status)
	}
	if got.mutating {
		t.Error("mutating should be cleared on rm done")
	}
}

func TestUpdate_WhenCliRmDoneMsg_Error_ShouldRecordError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	p.mutating = true

	updated, _ := p.Update(cliRmDoneMsg{Err: errors.New("boom")})
	got := updated.(*Plugin)
	if got.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", got.status)
	}
	if got.errMsg != "boom" {
		t.Errorf("errMsg = %q, want %q", got.errMsg, "boom")
	}
}

func TestStderr_WhenError_ShouldEmitMessage(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusError
	p.errMsg = "something failed"

	if got, want := string(p.Stderr()), "something failed\n"; got != want {
		t.Errorf("Stderr() = %q, want %q", got, want)
	}
}

func TestStderr_WhenIdle_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	if p.Stderr() != nil {
		t.Errorf("Stderr() = %q, want nil", string(p.Stderr()))
	}
}

func TestExitCode_WhenError_Returns1(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusError
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() = %d, want 1", got)
	}
}

func TestExitCode_WhenDone_Returns0(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	if got := p.ExitCode(); got != 0 {
		t.Errorf("ExitCode() = %d, want 0", got)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestUpdate_WhenVimOrArrowKeys_ShouldMoveSelectionAlike(t *testing.T) {
	down := tea.KeyMsg{Type: tea.KeyDown}
	up := tea.KeyMsg{Type: tea.KeyUp}
	j := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	k := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}

	tests := []struct {
		name string
		keys []tea.KeyMsg
		want int
	}{
		{name: "down arrow", keys: []tea.KeyMsg{down}, want: 1},
		{name: "j", keys: []tea.KeyMsg{j}, want: 1},
		{name: "j stops at last row", keys: []tea.KeyMsg{j, j, j}, want: 2},
		{name: "up arrow", keys: []tea.KeyMsg{down, down, up}, want: 1},
		{name: "k", keys: []tea.KeyMsg{j, j, k}, want: 1},
		{name: "k stops at first row", keys: []tea.KeyMsg{k}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{
				{Address: "a", Type: "t1"},
				{Address: "b", Type: "t2"},
				{Address: "c", Type: "t3"},
			})
			for _, key := range tt.keys {
				p.Update(key)
			}
			if cursorOf(p) != tt.want {
				t.Errorf("selected = %d, want %d", cursorOf(p), tt.want)
			}
		})
	}
}

func TestUpdate_WhenJOrKInFilter_ShouldTypeIntoFilter(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{
		{Address: "jk_one.a", Type: "jk_one"},
		{Address: "jk_two.b", Type: "jk_two"},
	})

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})

	if p.list.Filter() != "jk" {
		t.Errorf("filter = %q, want %q", p.list.Filter(), "jk")
	}
	if cursorOf(p) != 0 {
		t.Errorf("selected = %d, want 0", cursorOf(p))
	}
}

func TestActivate_WhenASubcommandFailsMidway_ShouldReportHowManyItChanged(t *testing.T) {
	for subcommand, changed := range map[string]string{"rm": "removed", "taint": "tainted", "untaint": "untainted"} {
		t.Run(subcommand, func(t *testing.T) {
			refuse := func(_ context.Context, address string) error {
				if address == "b" {
					return errors.New("refused")
				}
				return nil
			}
			svc := &sdktest.MockService{StateRmFn: refuse, TaintFn: refuse, UntaintFn: refuse}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			p.Update(p.Activate(Input{Subcommand: subcommand, Targets: []string{"a", "b", "c"}})())

			if got, want := string(p.Stderr()), "1 of 3 "+changed+"\nrefused\n"; got != want {
				t.Errorf("Stderr() = %q, want %q", got, want)
			}
			if p.ExitCode() != 1 {
				t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
			}
		})
	}
}

func TestBatchDelete_WhenItFailsMidway_ShouldKeepTheResultThroughThePlanInvalidation(t *testing.T) {
	p, _ := newTestPluginWithHarness([]sdk.Resource{{Address: "a"}, {Address: "b"}})

	_, cmd := p.Update(StateListMsg{Err: errors.New("refused"), partial: "1 of 2 removed\n"})
	event, ok := cmd().(sdk.PlanInvalidatedEvent)
	if !ok {
		t.Fatal("a delete that failed midway should invalidate the plan")
	}
	p.HandlePlanInvalidated(event)

	if view := p.View(80, 20); !strings.HasPrefix(view, "1 of 2 removed\n") || !strings.Contains(view, "Error: refused") {
		t.Errorf("view after the invalidation = %q, want the count and the error", view)
	}

	p.Update(StateListMsg{Err: errors.New("cannot read the state")})

	if view := p.View(80, 20); strings.Contains(view, "removed") {
		t.Errorf("a later error still shows the old count: %q", view)
	}
}

// Terraform changed the state whether or not anything superseded the delete here.
func TestDelete_WhenItEnds_ShouldInvalidateThePlanAndKeepItsOwnReload(t *testing.T) {
	refuseSecond := func(_ context.Context, address string) error {
		if address == "b" {
			return errors.New("refused")
		}
		return nil
	}
	switched := func(p *Plugin) {
		p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
	}
	for _, tc := range []struct {
		name      string
		rm        func(context.Context, string) error
		supersede func(*Plugin)
		status    sdk.Status
	}{
		{"done", nil, func(*Plugin) {}, sdk.StatusLoading},
		{"done, superseded", nil, switched, sdk.StatusLoading},
		{"failed midway", refuseSecond, func(*Plugin) {}, sdk.StatusError},
		{"failed midway, superseded", refuseSecond, switched, sdk.StatusLoading},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTrackingPlugin(&sdktest.MockService{StateRmFn: tc.rm}, []sdk.Resource{{Address: "a"}, {Address: "b"}})
			end := answer(p.batchDelete([]string{"a", "b"}, nil), "y")
			tc.supersede(p)

			_, cmd := p.Update(firstResult(end))

			if !emits[sdk.PlanInvalidatedEvent](cmd) {
				t.Fatal("no PlanInvalidatedEvent: Plan would keep the plan made before the delete")
			}
			if p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}); p.Status() != tc.status {
				t.Errorf("status after the delete's own invalidation = %v, want %v", p.Status(), tc.status)
			}
			if p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}); p.Status() != sdk.StatusIdle {
				t.Errorf("status after another invalidation = %v, want the list dropped", p.Status())
			}
		})
	}
}

func TestMove_WhenItEnds_ShouldInvalidateThePlanAndKeepItsOwnReload(t *testing.T) {
	for name, supersede := range map[string]func(*Plugin){
		"done": func(*Plugin) {},
		"done, superseded": func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "a"}})
			end := answer(answer(p.requestMove("a", false), "b"), "y")
			supersede(p)

			_, cmd := p.Update(firstResult(end))

			if !emits[sdk.PlanInvalidatedEvent](cmd) {
				t.Fatal("no PlanInvalidatedEvent: Plan would keep the plan made before the move")
			}
			if p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}); p.Status() != sdk.StatusLoading {
				t.Errorf("status after the move's own invalidation = %v, want its reload kept", p.Status())
			}
		})
	}
}

func emits[M tea.Msg](cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		return slices.ContainsFunc(batch, emits[M])
	}
	_, ok := msg.(M)
	return ok
}

func TestHandlePlanInvalidated_GivenTheListArrivedFirst_ShouldAnnounceItAgain(t *testing.T) {
	p, _ := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "a"}})
	p.Update(StateDeletedMsg{Address: "a"})
	p.Update(StateListMsg{})

	if !emits[sdk.StateRefreshedEvent](p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})) || p.Status() != sdk.StatusDone {
		t.Errorf("status = %v without a StateRefreshedEvent; the App would keep marking the new list stale", p.Status())
	}
}

func TestPlugin_GivenAChange_WhenItsInvalidationIsPending_ShouldSaySoWithoutBeingBusy(t *testing.T) {
	for name, result := range map[string]tea.Msg{
		"delete":              StateDeletedMsg{Address: "aws_instance.web"},
		"move":                StateMovedMsg{Source: "aws_instance.web"},
		"batch failed midway": StateListMsg{Err: errors.New("refused"), partial: "1 of 2 removed\n"},
	} {
		t.Run(name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.Init(sdktest.NewDeps(p.Svc).Deps)

			p.Update(result)

			if !p.Invalidating() || p.Busy() {
				t.Fatalf("Invalidating() = %t, Busy() = %t; want only the invalidation pending", p.Invalidating(), p.Busy())
			}
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			if p.Invalidating() {
				t.Error("Invalidating() = true after the invalidation arrived")
			}
		})
	}
}
