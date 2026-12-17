package server

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ListAPITokensInput lists member API tokens.
type ListAPITokensInput struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"the nextCursor from the previous page; empty for the first page"`
	Limit  int    `json:"limit,omitempty" jsonschema:"page size, 1 to 100; 0 uses the server default"`
}

// RevokeAPITokenInput revokes a member API token.
type RevokeAPITokenInput struct {
	TokenID string `json:"tokenId" jsonschema:"id of the API token to revoke"`
	DryRun  bool   `json:"dryRun,omitempty" jsonschema:"plan the mutation without applying it"`
}

func (s *Server) registerTokens(srv *mcp.Server) {
	addTool(s, srv, &mcp.Tool{
		Name:        "list_api_tokens",
		Description: "List member API tokens for the token's team (metadata only; secrets are never listed). Pass the result's nextCursor back as cursor for the next page; it is null on the last page.",
	}, s.listAPITokens, false)
	addTool(s, srv, &mcp.Tool{
		Name:        "revoke_api_token",
		Description: "Revoke a member API token by id.",
	}, s.revokeAPIToken, true)
}

func (s *Server) listAPITokens(ctx context.Context, _ *mcp.CallToolRequest, in ListAPITokensInput) (*mcp.CallToolResult, Result, error) {
	if err := checkLimit(in.Limit); err != nil {
		return fail(err)
	}
	c, err := s.newClient(false)
	if err != nil {
		return fail(err)
	}
	page, err := c.ListAPITokens(ctx, in.Cursor, in.Limit)
	if err != nil {
		return fail(err)
	}
	return ok(page)
}

func (s *Server) revokeAPIToken(ctx context.Context, _ *mcp.CallToolRequest, in RevokeAPITokenInput) (*mcp.CallToolResult, Result, error) {
	c, err := s.newClient(in.DryRun)
	if err != nil {
		return fail(err)
	}
	if err := c.RevokeAPIToken(ctx, in.TokenID); err != nil {
		return fail(err)
	}
	return ok(nil)
}
