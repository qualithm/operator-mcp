package server

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	operator "github.com/qualithm/operator-go"
)

// ListAuthoritiesInput lists certificate authorities.
type ListAuthoritiesInput struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"the nextCursor from the previous page; empty for the first page"`
	Limit  int    `json:"limit,omitempty" jsonschema:"page size, 1 to 100; 0 uses the server default"`
}

// CreateAuthorityInput creates a certificate authority that Qualithm
// generates and holds.
type CreateAuthorityInput struct {
	Name   string `json:"name" jsonschema:"human-readable authority name"`
	Kind   string `json:"kind,omitempty" jsonschema:"platform, the only kind and the default: Qualithm generates the authority and holds its key"`
	DryRun bool   `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

// RevokeAuthorityInput revokes a certificate authority.
type RevokeAuthorityInput struct {
	AuthorityID string `json:"authorityId" jsonschema:"id of the authority to revoke"`
	DryRun      bool   `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

func (s *Server) registerAuthorities(srv *mcp.Server) {
	addTool(s, srv, &mcp.Tool{
		Name:        "list_authorities",
		Description: "List device certificate authorities for the token's team. Pass the result's nextCursor back as cursor for the next page; it is null on the last page.",
	}, s.listAuthorities, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "create_authority",
		Description: "Create a device certificate authority that Qualithm generates and holds.",
	}, s.createAuthority, true)
	addTool(s, srv, &mcp.Tool{
		Name:        "revoke_authority",
		Description: "Revoke a device certificate authority by id.",
	}, s.revokeAuthority, true)
}

func (s *Server) listAuthorities(ctx context.Context, _ *mcp.CallToolRequest, in ListAuthoritiesInput) (*mcp.CallToolResult, Result, error) {
	if err := checkLimit(in.Limit); err != nil {
		return fail(err)
	}
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	page, err := c.ListAuthorities(ctx, in.Cursor, in.Limit)
	if err != nil {
		return fail(err)
	}
	return ok(page)
}

func (s *Server) createAuthority(ctx context.Context, _ *mcp.CallToolRequest, in CreateAuthorityInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	kind := in.Kind
	if kind == "" {
		kind = "platform"
	}
	a, err := c.CreateAuthority(ctx, operator.CreateAuthorityInput{Name: in.Name, Kind: kind})
	if err != nil {
		return fail(err)
	}
	return ok(a)
}

func (s *Server) revokeAuthority(ctx context.Context, _ *mcp.CallToolRequest, in RevokeAuthorityInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	if err := c.RevokeAuthority(ctx, in.AuthorityID); err != nil {
		return fail(err)
	}
	return ok(nil)
}
