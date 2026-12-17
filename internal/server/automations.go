package server

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	operator "github.com/qualithm/operator-go"
)

// ListAutomationsInput lists automations for the token's team.
type ListAutomationsInput struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"the nextCursor from the previous page; empty for the first page"`
	Limit  int    `json:"limit,omitempty" jsonschema:"page size, 1 to 100; 0 uses the server default"`
}

// CreateAutomationInput creates an automation from a full payload, or from a
// catalogue template the platform expands. Omit scopeId for a team-wide
// automation.
type CreateAutomationInput struct {
	Name     string          `json:"name" jsonschema:"automation name"`
	ScopeID  string          `json:"scopeId,omitempty" jsonschema:"id of the scope to limit the automation to; omit for team-wide"`
	Payload  json.RawMessage `json:"payload,omitempty" jsonschema:"automation document: trigger plus ordered condition/action chain; exclusive with template"`
	Template string          `json:"template,omitempty" jsonschema:"id of the catalogue template to expand; exclusive with payload"`
	Params   json.RawMessage `json:"params,omitempty" jsonschema:"template slot values, used with template"`
	DryRun   bool            `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

// GetAutomationInput fetches a single automation.
type GetAutomationInput struct {
	AutomationID string `json:"automationId" jsonschema:"id of the automation to fetch"`
}

// UpdateAutomationInput updates an automation. template and payload are
// mutually exclusive: setting template re-expands the chain server-side.
type UpdateAutomationInput struct {
	AutomationID string          `json:"automationId" jsonschema:"id of the automation to update"`
	Name         string          `json:"name,omitempty" jsonschema:"new automation name"`
	Enabled      *bool           `json:"enabled,omitempty" jsonschema:"true so its trigger fires, false to pause it without deleting it"`
	ScopeID      string          `json:"scopeId,omitempty" jsonschema:"id of the new scope to limit the automation to"`
	Payload      json.RawMessage `json:"payload,omitempty" jsonschema:"new trigger+chain document"`
	Template     string          `json:"template,omitempty" jsonschema:"template id to re-expand the chain from"`
	Params       json.RawMessage `json:"params,omitempty" jsonschema:"template slot values, required with template"`
	DryRun       bool            `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

// DeleteAutomationInput deletes an automation.
type DeleteAutomationInput struct {
	AutomationID string `json:"automationId" jsonschema:"id of the automation to delete"`
	DryRun       bool   `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

// RunAutomationInput queues a manual run of an automation.
type RunAutomationInput struct {
	AutomationID string `json:"automationId" jsonschema:"id of the automation to run"`
	DryRun       bool   `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

// ListAutomationRunsInput lists execution summaries for an automation.
type ListAutomationRunsInput struct {
	AutomationID string `json:"automationId" jsonschema:"id of the automation to list runs for"`
	Cursor       string `json:"cursor,omitempty" jsonschema:"the nextCursor from the previous page; empty for the first page"`
	Limit        int    `json:"limit,omitempty" jsonschema:"page size, 1 to 100; 0 uses the server default"`
}

// ListAutomationTemplatesInput lists the template catalogue for a device.
type ListAutomationTemplatesInput struct {
	DeviceID string `json:"deviceId" jsonschema:"id of the device whose declared capabilities filter the catalogue"`
}

// ListTeamAutomationTemplatesInput lists the whole catalogue for the token's
// team; it takes no arguments.
type ListTeamAutomationTemplatesInput struct{}

// TriggerAutomationInput fires an automation's webhook trigger. secret is the
// trigger secret issued by create_automation_trigger_secret, not the member
// API token.
type TriggerAutomationInput struct {
	Secret  string          `json:"secret" jsonschema:"webhook trigger secret for the automation"`
	Context json.RawMessage `json:"context,omitempty" jsonschema:"optional context object passed to the chain"`
	DryRun  bool            `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

// TestAutomationInput tests an automation without running it: a saved one by
// automationId, or a draft (a payload or a template with params, as
// create_automation takes them). A test needs deviceId or sample unless the
// trigger names its device.
type TestAutomationInput struct {
	AutomationID string          `json:"automationId,omitempty" jsonschema:"id of the saved automation to test; omit to test a draft"`
	Name         string          `json:"name,omitempty" jsonschema:"draft only: automation name"`
	ScopeID      string          `json:"scopeId,omitempty" jsonschema:"draft only: id of the scope to limit it to; omit for team-wide"`
	Payload      json.RawMessage `json:"payload,omitempty" jsonschema:"draft only: trigger plus ordered condition/action chain; exclusive with template"`
	Template     string          `json:"template,omitempty" jsonschema:"draft only: id of the catalogue template to expand; exclusive with payload"`
	Params       json.RawMessage `json:"params,omitempty" jsonschema:"draft only: template slot values, used with template"`
	DeviceID     string          `json:"deviceId,omitempty" jsonschema:"device whose latest reading the test evaluates; the trigger's own device when absent"`
	Sample       json.RawMessage `json:"sample,omitempty" jsonschema:"a reading to test against instead of the device's latest: {metrics, topic, state}"`
	Notify       bool            `json:"notify,omitempty" jsonschema:"also send you alone a test notification, marked as a test, when one would fire"`
}

// CreateAutomationTriggerSecretInput issues a webhook trigger secret for an
// automation.
type CreateAutomationTriggerSecretInput struct {
	AutomationID string `json:"automationId" jsonschema:"id of the automation to issue a trigger secret for"`
	DryRun       bool   `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

func (s *Server) registerAutomations(srv *mcp.Server) {
	addTool(s, srv, &mcp.Tool{
		Name:        "list_automations",
		Description: "List automations for the token's team. Pass the result's nextCursor back as cursor for the next page; it is null on the last page.",
	}, s.listAutomations, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "create_automation",
		Description: "Create an automation from a full trigger and chain payload, or from a catalogue template with slot values.",
	}, s.createAutomation, true)
	addTool(s, srv, &mcp.Tool{
		Name:        "get_automation",
		Description: "Fetch a single automation by id, including its chain.",
	}, s.getAutomation, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "update_automation",
		Description: "Update an automation's name, scope, chain or template params, or enable or disable it.",
	}, s.updateAutomation, true)
	addTool(s, srv, &mcp.Tool{
		Name:        "delete_automation",
		Description: "Delete an automation by id.",
	}, s.deleteAutomation, true)
	addTool(s, srv, &mcp.Tool{
		Name:        "run_automation",
		Description: "Queue a manual run of an automation.",
	}, s.runAutomation, true)
	addTool(s, srv, &mcp.Tool{
		Name:        "list_automation_runs",
		Description: "List execution summaries for an automation. Pass the result's nextCursor back as cursor for the next page; it is null on the last page.",
	}, s.listAutomationRuns, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "list_automation_templates",
		Description: "List the automation template catalogue filtered to what a device declared it can do.",
	}, s.listAutomationTemplates, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "list_team_automation_templates",
		Description: "List every automation template for the token's team, each with what it needs (a reading, a device to command, a schedule or a webhook), whether any of the team's devices can use it, and which ones.",
	}, s.listTeamAutomationTemplates, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "trigger_automation",
		Description: "Fire an automation's webhook trigger, authenticated by its trigger secret.",
	}, s.triggerAutomation, true)
	addTool(s, srv, &mcp.Tool{
		Name:        "test_automation",
		Description: "Test a saved automation, or a draft before saving it, against a device's latest reading or a sample. Returns whether it would fire, why not, the values compared and the actions it would take. Nothing runs, is recorded or is counted.",
	}, s.testAutomation, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "create_automation_trigger_secret",
		Description: "Issue a webhook trigger secret for an automation. The URL and secret are returned once.",
	}, s.createAutomationTriggerSecret, true)
}

func (s *Server) listAutomations(ctx context.Context, _ *mcp.CallToolRequest, in ListAutomationsInput) (*mcp.CallToolResult, Result, error) {
	if err := checkLimit(in.Limit); err != nil {
		return fail(err)
	}
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	page, err := c.ListAutomations(ctx, in.Cursor, in.Limit)
	if err != nil {
		return fail(err)
	}
	return ok(page)
}

func (s *Server) createAutomation(ctx context.Context, _ *mcp.CallToolRequest, in CreateAutomationInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	if in.Template != "" {
		var params map[string]any
		if len(in.Params) > 0 {
			if err := json.Unmarshal(in.Params, &params); err != nil {
				return fail(err)
			}
		}
		a, err := c.CreateAutomationFromTemplate(ctx, operator.CreateAutomationFromTemplateInput{
			Name:     in.Name,
			Template: in.Template,
			Params:   params,
		})
		if err != nil {
			return fail(err)
		}
		return ok(a)
	}
	var scopeID *string
	if in.ScopeID != "" {
		scopeID = &in.ScopeID
	}
	var payload operator.AutomationPayload
	if len(in.Payload) > 0 {
		if err := json.Unmarshal(in.Payload, &payload); err != nil {
			return fail(err)
		}
	}
	a, err := c.CreateAutomation(ctx, operator.CreateAutomationInput{
		Name:    in.Name,
		ScopeID: scopeID,
		Payload: payload,
	})
	if err != nil {
		return fail(err)
	}
	return ok(a)
}

func (s *Server) getAutomation(ctx context.Context, _ *mcp.CallToolRequest, in GetAutomationInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	a, err := c.GetAutomation(ctx, in.AutomationID)
	if err != nil {
		return fail(err)
	}
	return ok(a)
}

func (s *Server) updateAutomation(ctx context.Context, _ *mcp.CallToolRequest, in UpdateAutomationInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	var scopeID *string
	if in.ScopeID != "" {
		scopeID = &in.ScopeID
	}
	upd := operator.UpdateAutomationInput{
		Name:     in.Name,
		Enabled:  in.Enabled,
		ScopeID:  scopeID,
		Template: in.Template,
	}
	if len(in.Payload) > 0 {
		var payload operator.AutomationPayload
		if err := json.Unmarshal(in.Payload, &payload); err != nil {
			return fail(err)
		}
		upd.Payload = &payload
	}
	if len(in.Params) > 0 {
		var params map[string]any
		if err := json.Unmarshal(in.Params, &params); err != nil {
			return fail(err)
		}
		upd.Params = params
	}
	if err := c.UpdateAutomation(ctx, in.AutomationID, upd); err != nil {
		return fail(err)
	}
	return ok(nil)
}

func (s *Server) deleteAutomation(ctx context.Context, _ *mcp.CallToolRequest, in DeleteAutomationInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	if err := c.DeleteAutomation(ctx, in.AutomationID); err != nil {
		return fail(err)
	}
	return ok(nil)
}

func (s *Server) runAutomation(ctx context.Context, _ *mcp.CallToolRequest, in RunAutomationInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	run, err := c.RunAutomation(ctx, in.AutomationID)
	if err != nil {
		return fail(err)
	}
	return ok(run)
}

func (s *Server) listAutomationRuns(ctx context.Context, _ *mcp.CallToolRequest, in ListAutomationRunsInput) (*mcp.CallToolResult, Result, error) {
	if err := checkLimit(in.Limit); err != nil {
		return fail(err)
	}
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	page, err := c.ListAutomationRuns(ctx, in.AutomationID, in.Cursor, in.Limit)
	if err != nil {
		return fail(err)
	}
	return ok(page)
}

func (s *Server) listAutomationTemplates(ctx context.Context, _ *mcp.CallToolRequest, in ListAutomationTemplatesInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	tmpls, err := c.ListAutomationTemplates(ctx, in.DeviceID)
	if err != nil {
		return fail(err)
	}
	return ok(tmpls)
}

func (s *Server) listTeamAutomationTemplates(ctx context.Context, _ *mcp.CallToolRequest, _ ListTeamAutomationTemplatesInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	tmpls, err := c.ListTeamAutomationTemplates(ctx)
	if err != nil {
		return fail(err)
	}
	return ok(tmpls)
}

func (s *Server) triggerAutomation(ctx context.Context, _ *mcp.CallToolRequest, in TriggerAutomationInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	var triggerContext map[string]any
	if len(in.Context) > 0 {
		if err := json.Unmarshal(in.Context, &triggerContext); err != nil {
			return fail(err)
		}
	}
	accepted, err := c.TriggerAutomation(ctx, in.Secret, triggerContext)
	if err != nil {
		return fail(err)
	}
	return ok(accepted)
}

func (s *Server) createAutomationTriggerSecret(ctx context.Context, _ *mcp.CallToolRequest, in CreateAutomationTriggerSecretInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	issued, err := c.CreateAutomationTriggerSecret(ctx, in.AutomationID)
	if err != nil {
		return fail(err)
	}
	return ok(issued)
}

func (s *Server) testAutomation(ctx context.Context, _ *mcp.CallToolRequest, in TestAutomationInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	opts := operator.AutomationTestOptions{DeviceID: in.DeviceID, Notify: in.Notify}
	if len(in.Sample) > 0 {
		var sample operator.AutomationTestSample
		if err := json.Unmarshal(in.Sample, &sample); err != nil {
			return fail(err)
		}
		opts.Sample = &sample
	}
	if in.AutomationID != "" {
		t, err := c.TestAutomation(ctx, in.AutomationID, opts)
		if err != nil {
			return fail(err)
		}
		return ok(t)
	}
	draft := operator.TestDraftAutomationInput{Name: in.Name, Template: in.Template, AutomationTestOptions: opts}
	if in.ScopeID != "" {
		draft.ScopeID = &in.ScopeID
	}
	if len(in.Payload) > 0 {
		var payload operator.AutomationPayload
		if err := json.Unmarshal(in.Payload, &payload); err != nil {
			return fail(err)
		}
		draft.Payload = &payload
	}
	if len(in.Params) > 0 {
		if err := json.Unmarshal(in.Params, &draft.Params); err != nil {
			return fail(err)
		}
	}
	t, err := c.TestDraftAutomation(ctx, draft)
	if err != nil {
		return fail(err)
	}
	return ok(t)
}
