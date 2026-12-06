// Package mcp provides the Model Context Protocol (MCP) server implementation over
// standard I/O (stdin/stdout), exposing Caduceus peer capabilities and task tools to host agents.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"github.com/Uhm-why/caduceus/internal/peer"
	"github.com/Uhm-why/caduceus/internal/task"
)

// Bridge exposes Caduceus peer capabilities and task tools as a Model Context
// Protocol (MCP) server over standard I/O (stdin/stdout).
type Bridge struct {
	session      *peer.Session
	dialer       *peer.Dialer
	stdoutWriter *bufio.Writer
	stdoutMu     sync.Mutex
	dialMu       sync.Mutex
}

// NewBridge creates a new MCP Bridge backed by session and dialer.
func NewBridge(s *peer.Session, d *peer.Dialer) *Bridge {
	return &Bridge{
		session:      s,
		dialer:       d,
		stdoutWriter: bufio.NewWriter(os.Stdout),
	}
}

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

func (b *Bridge) writeResponse(resp any) error {
	marshResp, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("marshalling json: %w", peer.ErrMarshalling)
	}
	b.stdoutMu.Lock()
	defer b.stdoutMu.Unlock()

	if _, err := b.stdoutWriter.Write(marshResp); err != nil {
		return err
	}

	if err := b.stdoutWriter.WriteByte('\n'); err != nil {
		return err
	}

	return b.stdoutWriter.Flush()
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

var agentPeerSendTool = ToolDescriptor{
	Name:        "agent_peer_send",
	Description: "Send an asynchronous message envelope directly to the connected peer agent's Maildir inbox. Fire-and-forget delivery; does not wait for a response or track execution. Use agent_peer_delegate instead when assigning work that requires status tracking.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"message": {
				Type:        "string",
				Description: "The message content or serialized payload to transmit to the peer inbox",
			},
		},
		Required: []string{"message"},
	},
}

var agentPeerStatusTool = ToolDescriptor{
	Name:        "agent_peer_status",
	Description: "Check active mTLS 1.3 transport connection state, physical latency, and peer identity. Read-only and non-mutating. Use to verify physical connectivity to the peer before delegating tasks or sending messages. Use agent_peer_task_status to check specific job progress.",
	InputSchema: ToolInputSchema{
		Type:       "object",
		Properties: map[string]PropertyDefinition{},
	},
}

var agentPeerInboxTool = ToolDescriptor{
	Name:        "agent_peer_inbox",
	Description: "Read and drain all pending messages, review requests, and task completion results from the local Maildir spool. Draining consumes and removes messages from the queue. Call periodically to check for incoming peer assignments or task replies.",
	InputSchema: ToolInputSchema{
		Type:       "object",
		Properties: map[string]PropertyDefinition{},
	},
}

var agentPeerCapabilitiesTool = ToolDescriptor{
	Name:        "agent_peer_capabilities",
	Description: "Inspect the negotiated feature set (messaging, consultative, tasks) and architecture metadata of the connected peer agent. Read-only inspection cached from the connection handshake. Use to verify peer feature support before requesting consultative review or task delegation.",
	InputSchema: ToolInputSchema{
		Type:       "object",
		Properties: map[string]PropertyDefinition{},
	},
}

var agentPeerConsultTool = ToolDescriptor{
	Name:        "agent_peer_consult",
	Description: "Request guidance or a second opinion from a peer agent on an architectural question or approach. Asynchronous request that generates a tracking ticket ID. The peer answers via agent_peer_reply and results arrive in agent_peer_inbox. Use agent_peer_review instead when submitting concrete files or code diffs.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"query": {
				Type:        "string",
				Description: "Specific advice, question, or guidance requested from the peer",
			},
			"context": {
				Type:        "string",
				Description: "Background constraints, code snippets, or system logs providing context",
			},
		},
		Required: []string{"query"},
	},
}

var agentPeerReviewTool = ToolDescriptor{
	Name:        "agent_peer_review",
	Description: "Submit code diffs, configuration files, or architectural text to a peer agent for formal review against a rubric. Asynchronous request returning a correlation ticket ID. Replies arrive in agent_peer_inbox via agent_peer_reply. Use agent_peer_consult instead for open-ended questions without concrete artifacts.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"artifact": {
				Type:        "string",
				Description: "Code diff, configuration file, or architectural text to be reviewed",
			},
			"rubric": {
				Type:        "string",
				Description: "Review criteria or evaluation checklist (e.g. \"memory leaks\", \"security\", \"style\")",
			},
		},
		Required: []string{"artifact"},
	},
}

var agentPeerReplyTool = ToolDescriptor{
	Name:        "agent_peer_reply",
	Description: "Transmit an advisory answer or code review findings back to a peer agent for an open ticket. Call this tool only after receiving a consult or review request via agent_peer_inbox. Delivers the response to the peer's inbox and updates ticket lifecycle status.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"ticket_id": {
				Type:        "string",
				Description: "The correlation ticket ID from the original consult or review request",
			},
			"response": {
				Type:        "string",
				Description: "The synthesized advice, answer, or code review findings to deliver to the peer",
			},
			"status": {
				Type:        "string",
				Description: "Terminal status of the review: \"completed\", \"rejected\", or \"need_more_info\" (defaults to \"completed\")",
			},
		},
		Required: []string{"ticket_id", "response"},
	},
}

var agentPeerDelegateTool = ToolDescriptor{
	Name:        "agent_peer_delegate",
	Description: "Delegate an objective to the connected peer agent for autonomous background execution. Asynchronous dispatch that returns a task_id immediately. Inbound tasks are evaluated against the peer's authorization policy. Monitor execution progress using agent_peer_task_status.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"objective": {
				Type:        "string",
				Description: "The actionable task or job for the connected peer agent to execute",
			},
			"context": {
				Type:        "string",
				Description: "Background details, file paths, code snippets, or operational constraints",
			},
			"timeout_sec": {
				Type:        "integer",
				Description: "Timeout in seconds for remote task execution (defaults to 60)",
			},
			"task_id": {
				Type:        "string",
				Description: "Unique task identifier (auto-generated if omitted)",
			},
		},
		Required: []string{"objective"},
	},
}

var agentPeerTaskStatusTool = ToolDescriptor{
	Name:        "agent_peer_task_status",
	Description: "Query real-time execution status, progress notes, and produced artifacts for a delegated task. Read-only and side-effect free. Safe to poll periodically using the task_id returned by agent_peer_delegate. Use agent_peer_status instead to check physical network connection health.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"task_id": {
				Type:        "string",
				Description: "The unique task identifier returned by agent_peer_delegate to query",
			},
		},
		Required: []string{"task_id"},
	},
}

var agentPeerTaskCancelTool = ToolDescriptor{
	Name:        "agent_peer_task_cancel",
	Description: "Signal cancellation for an active delegated task running on the peer agent. Irreversible state transition; halts remote execution if the task has not already completed. Call agent_peer_task_status first to verify the task is still running.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"task_id": {
				Type:        "string",
				Description: "The unique task identifier of the active task to cancel",
			},
			"reason": {
				Type:        "string",
				Description: "Human-readable explanation for why the task is being aborted",
			},
		},
		Required: []string{"task_id"},
	},
}

var agentPeerTaskCompleteTool = ToolDescriptor{
	Name:        "agent_peer_task_complete",
	Description: "Mark an active delegated task as concluded, recording terminal results and optional artifact paths. Irreversible terminal transition that delivers the final result into the requesting agent's inbox. Must be called by the executing agent when finished.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"task_id": {
				Type:        "string",
				Description: "The unique task identifier to complete",
			},
			"result": {
				Type:        "string",
				Description: "The execution output, telemetry, or final result of the completed task",
			},
			"artifacts": {
				Type:        "array",
				Description: "Optional list of produced file paths or artifacts to report back",
			},
		},
		Required: []string{"task_id", "result"},
	},
}

var agentPeerTaskProgressTool = ToolDescriptor{
	Name:        "agent_peer_task_progress",
	Description: "Record intermediate progress notes or milestones on an active delegated task without changing its lifecycle state. Appends update notes so the delegating agent can inspect progress via agent_peer_task_status. Does not mark the task as complete.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"task_id": {
				Type:        "string",
				Description: "The unique task identifier to update",
			},
			"progress": {
				Type:        "string",
				Description: "Progress update message or milestone description",
			},
		},
		Required: []string{"task_id", "progress"},
	},
}

func (b *Bridge) ensureConnected(ctx context.Context) error {
	b.dialMu.Lock()
	defer b.dialMu.Unlock()
	if b.session.State() != peer.StateIdle {
		return nil
	}

	if b.dialer.Config.PeerAddress == "" {
		return errors.New("no peer address configured (use -ip <host:port>) and no inbound peer has connected")
	}

	conn, err := b.dialer.Dial(ctx)
	if err != nil {
		return err
	}

	if err := b.session.Attach(ctx, conn); err != nil && !errors.Is(err, peer.ErrSessionActive) {
		return err
	}

	if errors.Is(err, peer.ErrSessionActive) {
		return nil
	}

	if err := b.session.PerformHandshake(ctx); err != nil {
		return err
	}

	return nil

}

// Serve reads newline-delimited MCP JSON-RPC requests from standard input and
// writes responses to standard output until EOF is reached or ctx is canceled.
// Serve starts the stdio JSON-RPC loop reading from os.Stdin and writing to os.Stdout.
func (b *Bridge) Serve(ctx context.Context) error {
	return b.ServeStream(ctx, os.Stdin, os.Stdout)
}

// ServeStream runs the JSON-RPC loop over custom input/output streams.
func (b *Bridge) ServeStream(ctx context.Context, in io.Reader, out io.Writer) error {
	b.stdoutMu.Lock()
	b.stdoutWriter = bufio.NewWriter(out)
	b.stdoutMu.Unlock()

	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 10485760)

	for scanner.Scan() {
		line := scanner.Bytes()
		var req StdioRequest

		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}

		switch req.Method {
		case "initialize":
			initData := ServerMetaData{
				ProtocolVersion: "2024-11-05",
				Capabilities: ServerCapes{
					Tools: map[string]any{},
				},
				ServerInformation: ServerInfo{
					Name:    "caduceus",
					Version: "1.0.0",
				},
			}

			b.writeResponse(StdioResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result:  initData,
			})
		case "notifications/initialized":

		case "tools/list":
			b.writeResponse(StdioResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"tools": []ToolDescriptor{
						agentPeerSendTool,
						agentPeerStatusTool,
						agentPeerInboxTool,
						agentPeerCapabilitiesTool,
						agentPeerConsultTool,
						agentPeerReviewTool,
						agentPeerReplyTool,
						agentPeerDelegateTool,
						agentPeerTaskStatusTool,
						agentPeerTaskCancelTool,
						agentPeerTaskCompleteTool,
						agentPeerTaskProgressTool,
					},
				},
			})

		case "tools/call":
			var callParams struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}

			_ = json.Unmarshal(req.Params, &callParams)

			if callParams.Name == "agent_peer_status" {
				statusText := fmt.Sprintf("Session status: %s", b.session.State().String())

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": statusText},
						},
					},
				})
			}

			if callParams.Name == "agent_peer_send" {
				if b.session.State() == peer.StateIdle {
					if err := b.ensureConnected(ctx); err != nil {
						b.writeResponse(StdioResponse{
							JSONRPC: "2.0",
							ID:      req.ID,
							Result: map[string]any{
								"isError": true,
								"content": []map[string]any{
									{"type": "text", "text": fmt.Sprintf("Connection failed: %v", err)},
								},
							},
						})
						break
					}
				}

				if !b.session.HasRemoteFeature("messaging") {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Peer does not support the 'messaging' capability"},
							},
						},
					})
					break
				}

				res, err := b.session.SendRequest(ctx, "agent/message", callParams.Arguments)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Send error: %v", err)},
							},
						},
					})
					break
				}
				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": string(res)},
						},
					},
				})
			}

			if callParams.Name == "agent_peer_inbox" {
				messages, err := b.session.DrainInbox()
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Error draining inbox: %v", err)},
							},
						},
					})
					break
				}

				if b.session.Compactor() != nil {
					for i := range messages {
						if compacted, err := b.session.Compactor().Compact(messages[i].Content, messages[i].ID); err == nil {
							messages[i].Content = compacted
						}
					}
				}

				data, err := json.MarshalIndent(messages, "", "  ")

				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Error marshalling inbox: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": string(data)},
						},
					},
				})
			}

			if callParams.Name == "agent_peer_capabilities" {
				if b.session.State() == peer.StateIdle {
					if err := b.ensureConnected(ctx); err != nil {
						b.writeResponse(StdioResponse{
							JSONRPC: "2.0",
							ID:      req.ID,
							Result: map[string]any{
								"isError": true,
								"content": []map[string]any{
									{"type": "text", "text": fmt.Sprintf("Session StateIdle and failed to connect: %v", err)},
								},
							},
						})
						break
					}
				}

				if b.session.State() != peer.StateActive {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Peer connection not active (current state: %s)", b.session.State().String())},
							},
						},
					})
					break
				}

				caps := b.session.RemoteCapabilities()

				if caps == nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"content": []map[string]any{
								{"type": "text", "text": string("No remote capabilities negotiated")},
							},
						},
					})
					break
				}

				data, err := json.MarshalIndent(caps, "", "  ")

				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Marshalling capabilities: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": string(data)},
						},
					},
				})

			}
			if callParams.Name == "agent_peer_consult" {
				if err := b.ensureConnected(ctx); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Failed to connect: %v", err)},
							},
						},
					})
					break
				}

				if !b.session.HasRemoteFeature("consultative") {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Peer agent does not have consultative capability"},
							},
						},
					})
					break
				}

				var inboundArgs struct {
					Query   string `json:"query"`
					Context string `json:"context,omitempty"`
				}
				var peerSessionInbound struct {
					CorrelationID string `json:"correlation_id"`
					Kind          string `json:"kind"`
					Message       string `json:"message"`
				}

				_ = json.Unmarshal(callParams.Arguments, &inboundArgs)

				if inboundArgs.Query == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Query is a required value"},
							},
						},
					})
					break
				}

				peerSessionInbound.CorrelationID = fmt.Sprintf("tkt-%d-%d", time.Now().UTC().UnixNano(), rand.Int())
				peerSessionInbound.Kind = "consult_request"

				if inboundArgs.Context != "" {
					peerSessionInbound.Message = fmt.Sprintf("%s\n%s", inboundArgs.Query, inboundArgs.Context)
				} else {
					peerSessionInbound.Message = inboundArgs.Query
				}

				payloadBytes, err := json.Marshal(peerSessionInbound)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("error marshalling json: %v", err)},
							},
						},
					})
					break
				}

				_, err = b.session.SendRequest(ctx, "agent/message", payloadBytes)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("failed to send consultation: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": fmt.Sprintf("Consultation enqueued to peer. Check agent_peer_inbox for matching ticket id. Ticket ID: %s.", peerSessionInbound.CorrelationID)},
						},
					},
				})
			}

			if callParams.Name == "agent_peer_review" {
				if err := b.ensureConnected(ctx); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Failed to connect: %v", err)},
							},
						},
					})
					break
				}

				if !b.session.HasRemoteFeature("consultative") {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Peer agent does not have consultative capability"},
							},
						},
					})
					break
				}

				var inboundArgs struct {
					Artifact string `json:"artifact"`
					Rubric   string `json:"rubric,omitempty"`
				}

				_ = json.Unmarshal(callParams.Arguments, &inboundArgs)

				if inboundArgs.Artifact == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Artifact is a required value"},
							},
						},
					})
					break
				}

				var peerSessionInbound struct {
					CorrelationID string `json:"correlation_id"`
					Kind          string `json:"kind"`
					Message       string `json:"message"`
				}

				peerSessionInbound.CorrelationID = fmt.Sprintf("tkt-%d-%d", time.Now().UTC().UnixNano(), rand.Int())
				peerSessionInbound.Kind = "review_request"
				if inboundArgs.Rubric != "" {
					peerSessionInbound.Message = fmt.Sprintf("%s\n\nRubric:\n%s", inboundArgs.Artifact, inboundArgs.Rubric)
				} else {
					peerSessionInbound.Message = inboundArgs.Artifact
				}

				payloadBytes, err := json.Marshal(peerSessionInbound)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("error marshalling json: %v", err)},
							},
						},
					})
					break
				}

				_, err = b.session.SendRequest(ctx, "agent/message", payloadBytes)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("failed to send review request: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": fmt.Sprintf("Review Request enqueued to peer. Check agent_peer_inbox for matching ticket id. Ticket ID: %s.", peerSessionInbound.CorrelationID)},
						},
					},
				})

			}

			if callParams.Name == "agent_peer_reply" {
				if err := b.ensureConnected(ctx); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Failed to connect: %v", err)},
							},
						},
					})
					break
				}

				if !b.session.HasRemoteFeature("consultative") {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Peer agent does not have consultative capability"},
							},
						},
					})
					break
				}

				var inboundArgs struct {
					TicketID string `json:"ticket_id"`
					Response string `json:"response"`
					Status   string `json:"status,omitempty"`
				}

				_ = json.Unmarshal(callParams.Arguments, &inboundArgs)

				if inboundArgs.TicketID == "" || inboundArgs.Response == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Ticket ID and Response are required values"},
							},
						},
					})
					break
				}

				var peerSessionInbound struct {
					Status        string `json:"status"`
					CorrelationID string `json:"correlation_id"`
					Kind          string `json:"kind"`
					Message       string `json:"message"`
				}

				if inboundArgs.Status == "" {
					peerSessionInbound.Status = "completed"
				} else {
					peerSessionInbound.Status = inboundArgs.Status
				}

				peerSessionInbound.CorrelationID = inboundArgs.TicketID
				peerSessionInbound.Kind = "reply"
				peerSessionInbound.Message = fmt.Sprintf("[%s] %s", peerSessionInbound.Status, inboundArgs.Response)

				payloadBytes, err := json.Marshal(peerSessionInbound)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("error marshalling json: %v", err)},
							},
						},
					})
					break
				}

				_, err = b.session.SendRequest(ctx, "agent/message", payloadBytes)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("failed to send reply: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": fmt.Sprintf("Reply enqueued to peer. Check agent_peer_inbox for matching ticket id. Ticket ID: %s.", peerSessionInbound.CorrelationID)},
						},
					},
				})

			}

			if callParams.Name == "agent_peer_delegate" {
				if err := b.ensureConnected(ctx); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Failed to connect: %v", err)},
							},
						},
					})
					break
				}

				if !b.session.HasRemoteFeature("tasks") {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Peer agent does not have tasks capability"},
							},
						},
					})
					break
				}

				var taskArgs struct {
					TaskID     string `json:"task_id"`
					Objective  string `json:"objective"`
					Context    string `json:"context,omitempty"`
					TimeoutSec int    `json:"timeout_sec,omitempty"`
				}

				_ = json.Unmarshal(callParams.Arguments, &taskArgs)

				if taskArgs.Objective == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Objective is a required value"},
							},
						},
					})
					break
				}

				if taskArgs.TaskID == "" {
					taskArgs.TaskID = fmt.Sprintf("task-%d-%d", time.Now().UTC().UnixNano(), rand.Int())
				}

				if taskArgs.TimeoutSec <= 0 {
					taskArgs.TimeoutSec = 60
				}

				dispatchRes, err := b.session.DispatchTask(ctx, task.TaskDispatchRequest{
					TaskID:     taskArgs.TaskID,
					Objective:  taskArgs.Objective,
					Context:    taskArgs.Context,
					TimeoutSec: taskArgs.TimeoutSec,
				})
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Error dispatching task: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": fmt.Sprintf("Task delegated to peer. Task ID: %s, Accepted: %t, Initial State: %s. Use agent_peer_task_status to monitor progress.", dispatchRes.TaskID, dispatchRes.Accepted, dispatchRes.InitialState)},
						},
					},
				})

			}

			if callParams.Name == "agent_peer_task_status" {
				if err := b.ensureConnected(ctx); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Failed to connect: %v", err)},
							},
						},
					})
					break
				}

				if !b.session.HasRemoteFeature("tasks") {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Peer agent does not have tasks capability"},
							},
						},
					})
					break
				}

				var statusArgs struct {
					TaskID string `json:"task_id"`
				}

				_ = json.Unmarshal(callParams.Arguments, &statusArgs)

				if statusArgs.TaskID == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Task ID is a required value"},
							},
						},
					})
					break
				}

				statusRes, err := b.session.QueryTaskStatus(ctx, statusArgs.TaskID)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Error querying task status: %v", err)},
							},
						},
					})
					break
				}

				displayResult := statusRes.Result
				if b.session.Compactor() != nil && displayResult != "" {
					if compacted, err := b.session.Compactor().Compact(displayResult, statusRes.TaskID); err == nil {
						displayResult = compacted
					}
				}

				statusText := fmt.Sprintf("Task ID: %s\nState: %s\nProgress: %s\nResult: %s\nArtifacts: %v\nError: %s\nElapsed: %ds",
					statusRes.TaskID,
					statusRes.State,
					statusRes.Progress,
					displayResult,
					statusRes.Artifacts,
					statusRes.Error,
					statusRes.ElapsedSec,
				)

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": statusText},
						},
					},
				})

			}

			if callParams.Name == "agent_peer_task_cancel" {
				if err := b.ensureConnected(ctx); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Failed to connect: %v", err)},
							},
						},
					})
					break
				}

				if !b.session.HasRemoteFeature("tasks") {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Peer agent does not have tasks capability"},
							},
						},
					})
					break
				}

				var cancelArgs struct {
					TaskID string `json:"task_id"`
					Reason string `json:"reason,omitempty"`
				}

				_ = json.Unmarshal(callParams.Arguments, &cancelArgs)

				if cancelArgs.TaskID == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "Task ID is a required value"},
							},
						},
					})
					break
				}

				cancelRes, err := b.session.CancelTask(ctx, cancelArgs.TaskID, cancelArgs.Reason)
				if err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Error canceling task: %v", err)},
							},
						},
					})
					break
				}

				cancelText := fmt.Sprintf("Task ID: %s, Canceled: %t, Final State: %s",
					cancelRes.TaskID,
					cancelRes.Canceled,
					cancelRes.FinalState,
				)

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": cancelText},
						},
					},
				})

			}

			if callParams.Name == "agent_peer_task_progress" {
				var progressArgs struct {
					TaskID   string `json:"task_id"`
					Progress string `json:"progress"`
				}

				_ = json.Unmarshal(callParams.Arguments, &progressArgs)

				if progressArgs.TaskID == "" || progressArgs.Progress == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "task_id and progress are required values"},
							},
						},
					})
					break
				}

				if err := b.session.TaskManager().UpdateProgress(progressArgs.TaskID, progressArgs.Progress); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Error updating progress: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": fmt.Sprintf("Task %s progress updated: %s", progressArgs.TaskID, progressArgs.Progress)},
						},
					},
				})
			}

			if callParams.Name == "agent_peer_task_complete" {
				var completeArgs struct {
					TaskID    string   `json:"task_id"`
					Result    string   `json:"result"`
					Artifacts []string `json:"artifacts,omitempty"`
				}

				_ = json.Unmarshal(callParams.Arguments, &completeArgs)

				if completeArgs.TaskID == "" || completeArgs.Result == "" {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": "task_id and result are required values"},
							},
						},
					})
					break
				}

				if err := b.session.TaskManager().Complete(completeArgs.TaskID, completeArgs.Result, completeArgs.Artifacts); err != nil {
					b.writeResponse(StdioResponse{
						JSONRPC: "2.0",
						ID:      req.ID,
						Result: map[string]any{
							"isError": true,
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("Error completing task: %v", err)},
							},
						},
					})
					break
				}

				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result: map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": fmt.Sprintf("Task %s successfully marked as completed", completeArgs.TaskID)},
						},
					},
				})
			}

		default:
			if req.ID != nil {
				b.writeResponse(StdioResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Error: map[string]any{
						"code":    -32601,
						"message": "method not found",
					},
				})
			}
		}

	}

	return scanner.Err()
}
