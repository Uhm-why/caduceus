package mcp

import "encoding/json"

// StdioRequest represents an incoming MCP JSON-RPC request read from stdin.
type StdioRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// StdioResponse represents an outgoing MCP JSON-RPC response written to stdout.
type StdioResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

// PropertyDefinition defines a property in an MCP tool input schema.
type PropertyDefinition struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

// ToolInputSchema describes the JSON schema required for invoking an MCP tool.
type ToolInputSchema struct {
	Type       string                        `json:"type"`
	Properties map[string]PropertyDefinition `json:"properties"`
	Required   []string                      `json:"required,omitempty"`
}

// ToolDescriptor defines an MCP tool advertised to the client.
type ToolDescriptor struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema ToolInputSchema `json:"inputSchema"`
}

// ServerInfo identifies the MCP server implementation and version.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ServerCapes advertises supported MCP server capabilities.
type ServerCapes struct {
	Tools map[string]any `json:"tools"`
}

// ServerMetaData contains protocol version and capabilities returned during MCP initialization.
type ServerMetaData struct {
	ProtocolVersion   string      `json:"protocolVersion"`
	Capabilities      ServerCapes `json:"capabilities"`
	ServerInformation ServerInfo  `json:"serverInfo"`
}
