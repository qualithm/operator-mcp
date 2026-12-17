package server

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	operator "github.com/qualithm/operator-go"
)

// GetTelemetryInput reads bucketed readings for a device metric.
// From and To are RFC 3339 times.
type GetTelemetryInput struct {
	DeviceID string `json:"deviceId" jsonschema:"id of the device the readings come from"`
	Metric   string `json:"metric" jsonschema:"metric name to read"`
	From     string `json:"from" jsonschema:"range start, RFC 3339, inclusive"`
	To       string `json:"to" jsonschema:"range end, RFC 3339, exclusive"`
	Bucket   int    `json:"bucket,omitempty" jsonschema:"bucket width in seconds; 0 uses the server default"`
	Agg      string `json:"agg,omitempty" jsonschema:"bucket aggregate: avg, min, max, sum, count; default avg"`
	FillLOCF bool   `json:"fillLocf,omitempty" jsonschema:"carry the last observation forward across empty buckets"`
}

// StreamEventsInput reads a bounded batch from the team's live event stream.
// The stream never terminates on its own, so the read always ends: after
// limit events or after timeoutMs, whichever comes first.
type StreamEventsInput struct {
	Limit     int `json:"limit,omitempty" jsonschema:"maximum number of events to read; 0 reads a single event"`
	TimeoutMS int `json:"timeoutMs,omitempty" jsonschema:"give up after this many milliseconds; 0 uses a 5s default"`
}

// GetUsageInput reads the team's current usage against its plan limits.
type GetUsageInput struct{}

// GetAuditLogInput lists audit-trail events for the token's team.
type GetAuditLogInput struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"the nextCursor from the previous page; empty for the first page"`
	Limit  int    `json:"limit,omitempty" jsonschema:"page size, 1 to 100; 0 uses the server default"`
}

func (s *Server) registerObservability(srv *mcp.Server) {
	addTool(s, srv, &mcp.Tool{
		Name:        "get_telemetry",
		Description: "Read bucketed readings for a device metric over a time range.",
	}, s.getTelemetry, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "stream_events",
		Description: "Read a bounded batch from the team's live event stream; returns after limit events or the timeout.",
	}, s.streamEvents, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "get_usage",
		Description: "Read the team's current usage against its plan limits.",
	}, s.getUsage, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "get_audit_log",
		Description: "List audit-trail events for the token's team. Pass the result's nextCursor back as cursor for the next page; it is null on the last page.",
	}, s.getAuditLog, false)
}

func (s *Server) getTelemetry(ctx context.Context, _ *mcp.CallToolRequest, in GetTelemetryInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	// An empty bound goes upstream as no bound, so the platform says what it needs.
	from, err := optionalTime("from", in.From)
	if err != nil {
		return fail(err)
	}
	to, err := optionalTime("to", in.To)
	if err != nil {
		return fail(err)
	}
	pts, err := c.GetTelemetry(ctx, operator.GetTelemetryInput{
		DeviceID: in.DeviceID,
		Metric:   in.Metric,
		From:     deref(from),
		To:       deref(to),
		Bucket:   in.Bucket,
		Agg:      in.Agg,
		FillLOCF: in.FillLOCF,
	})
	if err != nil {
		return fail(err)
	}
	return ok(pts)
}

func (s *Server) streamEvents(ctx context.Context, _ *mcp.CallToolRequest, in StreamEventsInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	timeout := time.Duration(in.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	events, err := c.ReadEvents(ctx, in.Limit)
	if err != nil {
		return fail(err)
	}
	return ok(events)
}

func (s *Server) getUsage(ctx context.Context, _ *mcp.CallToolRequest, _ GetUsageInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	usage, err := c.GetUsage(ctx)
	if err != nil {
		return fail(err)
	}
	return ok(usage)
}

func (s *Server) getAuditLog(ctx context.Context, _ *mcp.CallToolRequest, in GetAuditLogInput) (*mcp.CallToolResult, Result, error) {
	if err := checkLimit(in.Limit); err != nil {
		return fail(err)
	}
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	page, err := c.GetAuditLog(ctx, in.Cursor, in.Limit)
	if err != nil {
		return fail(err)
	}
	return ok(page)
}
