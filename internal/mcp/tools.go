package mcp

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

var agentAuthVerifyTool = ToolDescriptor{
	Name:        "agent_auth_verify",
	Description: "Verify a human-in-the-loop OTP authorization token for a greylisted task or action. Transitions the authorization state to approved so the task can execute. Check agent_peer_inbox or node logs for the challenge details.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertyDefinition{
			"task_id": {
				Type:        "string",
				Description: "The unique task or challenge identifier to authorize",
			},
			"token": {
				Type:        "string",
				Description: "The one-time authorization password (OTP) token string",
			},
		},
		Required: []string{"task_id", "token"},
	},
}
