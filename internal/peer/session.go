package peer

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Uhm-why/caduceus/internal/auth"
	"github.com/Uhm-why/caduceus/internal/compactor"
	"github.com/Uhm-why/caduceus/internal/config"
	"github.com/Uhm-why/caduceus/internal/mailbox"
	"github.com/Uhm-why/caduceus/internal/task"
)

// Session manages the state machine, heartbeat monitor, wire framing,
// request-response dispatch, and task lifecycle for a peer connection.
type Session struct {
	config *config.Config

	conn       *tls.Conn
	writer     *bufio.Writer
	ctx        context.Context
	cancel     context.CancelFunc
	pending    map[uint64]chan []byte
	mailbox    mailbox.Mailbox
	localCaps  *Capabilities
	remoteCaps *Capabilities
	tasks      task.TaskManager
	compactor  *compactor.Compactor
	auth       auth.AuthManager
	remoteSAN  string

	stateMu   sync.RWMutex
	pendingMu sync.Mutex
	writeMu   sync.Mutex
	capsMu    sync.RWMutex
	nextID    atomic.Uint64
	state     ServerState
}

// ErrSessionActive indicates that a connection cannot be attached because the session is already active.
var ErrSessionActive = errors.New("session already active")

// ErrMarshalling indicates an error occurred while marshaling JSON.
var ErrMarshalling = errors.New("error marshaling json")

// NewSession constructs an idle Session initialized with cfg, mb, default capabilities,
// a TaskManager, and a Compactor.
func NewSession(cfg *config.Config, mb mailbox.Mailbox) *Session {
	taskMgr := task.NewTaskManager(mb)
	comp := compactor.New(cfg.Compactor)
	taskMgr.SetCompactor(comp)
	authMgr := auth.NewAuthManager(nil, 5*time.Minute)

	return &Session{
		config:     cfg,
		state:      StateIdle,
		pending:    (make(map[uint64]chan []byte)),
		mailbox:    mb,
		localCaps:  DefaultCapabilities(),
		remoteCaps: nil,
		tasks:      taskMgr,
		compactor:  comp,
		auth:       authMgr,
	}
}

func (s *Session) SetAuthManager(mgr auth.AuthManager) {
	s.auth = mgr
}

func (s *Session) AuthManager() auth.AuthManager {
	return s.auth
}

// State returns the current ServerState of the session.
func (s *Session) State() ServerState {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()

	return s.state

}

// RemoteCapabilities returns the capabilities negotiated with the peer, or nil if unnegotiated.
func (s *Session) RemoteCapabilities() *Capabilities {
	s.capsMu.RLock()
	defer s.capsMu.RUnlock()

	return s.remoteCaps
}

// HasRemoteFeature reports whether the peer advertised support for the specified feature.
func (s *Session) HasRemoteFeature(feature string) bool {
	s.capsMu.RLock()
	defer s.capsMu.RUnlock()

	if s.remoteCaps != nil && s.remoteCaps.HasFeature(feature) {
		return true
	}

	return false
}

// TaskManager returns the TaskManager instance associated with this session.
func (s *Session) TaskManager() task.TaskManager {
	return s.tasks
}

// Compactor returns the Compactor instance used for context reduction.
func (s *Session) Compactor() *compactor.Compactor {
	return s.compactor
}

func (s *Session) validatePeerCapabilities(remote *Capabilities) error {

	if remote == nil {
		return fmt.Errorf("remote capabilities nil")
	}

	if remote.Version == "" {
		return fmt.Errorf("remote version capabilities entry empty")
	}
	if s.localCaps.Version != remote.Version {
		return fmt.Errorf("major version mismatch between local and remote")
	}
	if !remote.HasFeature("messaging") {
		return fmt.Errorf("remote missing messaging feature")
	}

	return nil
}

// PerformHandshake sends local capabilities to the peer via "caduceus/handshake",
// verifies the peer's returned capabilities, sets session state to StateActive,
// and starts the background heartbeat loop.
func (s *Session) PerformHandshake(ctx context.Context) error {
	s.stateMu.RLock()
	var currentState = s.state
	s.stateMu.RUnlock()
	if currentState != StateHandshake {
		return fmt.Errorf("session not in handshake state: %s", s.state)
	}

	localCapsBytes, err := json.Marshal(s.localCaps)
	if err != nil {
		return fmt.Errorf("marshalling local capabilities: %w", err)
	}

	peerResponse, err := s.SendRequest(ctx, "caduceus/handshake", localCapsBytes)
	if err != nil {
		s.Close()
		return fmt.Errorf("handshake request failed: %w", err)
	}

	var unmarshaledPeerRes Response

	if err := json.Unmarshal(peerResponse, &unmarshaledPeerRes); err != nil {
		s.Close()
		return fmt.Errorf("unmarshaling handshake response: %w", err)
	}

	if unmarshaledPeerRes.Error != nil {
		s.Close()
		return fmt.Errorf("peer rejected handshake: %s", unmarshaledPeerRes.Error.Message)
	}

	var remoteCaps Capabilities

	if err := json.Unmarshal(unmarshaledPeerRes.Result, &remoteCaps); err != nil {
		s.Close()
		return fmt.Errorf("unmarshaling remote capabilities: %w", err)
	}

	if err := s.validatePeerCapabilities(&remoteCaps); err != nil {
		s.Close()
		return fmt.Errorf("validating remote capabilities: %w", err)
	}

	s.capsMu.Lock()
	s.remoteCaps = &remoteCaps
	s.capsMu.Unlock()

	s.stateMu.Lock()
	s.state = StateActive
	s.stateMu.Unlock()

	go s.heartbeatLoop()
	return nil
}

// Attach binds an active TLS connection to the session, transitioning to StateHandshake
// and launching the background reader loop.
func (s *Session) Attach(parentCtx context.Context, conn *tls.Conn) error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()

	if s.state == StateActive || s.state == StateHandshake {
		conn.Close()
		return fmt.Errorf("starting session: %w", ErrSessionActive)
	}

	s.state = StateHandshake

	s.conn = conn
	s.writer = bufio.NewWriter(conn)

	connState := conn.ConnectionState()
	if len(connState.PeerCertificates) > 0 {
		cert := connState.PeerCertificates[0]
		if len(cert.DNSNames) > 0 {
			s.remoteSAN = cert.DNSNames[0]
		} else {
			s.remoteSAN = cert.Subject.CommonName
		}
	}

	ctx, cancel := context.WithCancel(parentCtx)

	s.ctx = ctx
	s.cancel = cancel

	go s.readLoop()
	//go s.heartbeatLoop()

	return nil
}

func (s *Session) writeFrame(data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.conn.SetWriteDeadline(time.Now().Add(s.config.HandshakeTimeout))
	_, err := s.writer.Write(data)
	if err != nil {
		return err
	}
	err = s.writer.WriteByte('\n')
	if err != nil {
		return err
	}
	err = s.writer.Flush()

	return err
}

func (s *Session) sendErrorResponse(id uint64, code int, message string) error {
	res := &Response{
		JSONRPC: "2.0",
		ID:      id,
		Error: &RPCError{
			Code:    code,
			Message: message,
		},
	}

	payload, err := json.Marshal(res)
	if err != nil {
		return err
	}

	return s.writeFrame(payload)
}

func (s *Session) sendSuccessResponse(id uint64, result any) error {
	var resultBytes []byte

	switch v := result.(type) {
	case []byte:
		resultBytes = v
	case json.RawMessage:
		resultBytes = v
	default:
		var err error
		resultBytes, err = json.Marshal(v)
		if err != nil {
			return err
		}
	}

	res := &Response{
		JSONRPC: "2.0",
		ID:      id,
		Result:  resultBytes,
	}

	payload, err := json.Marshal(res)
	if err != nil {
		return err
	}

	return s.writeFrame(payload)
}

// SendRequest transmits a JSON-RPC request to the peer and blocks until a response is received,
// the provided context is canceled, or the session terminates.
func (s *Session) SendRequest(ctx context.Context, method string, params []byte) ([]byte, error) {
	id := s.nextID.Add(1)

	respChan := make(chan []byte, 1)

	s.pendingMu.Lock()
	s.pending[id] = respChan
	s.pendingMu.Unlock()

	defer func() {
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
	}()

	req := Request{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshaling json: %w", ErrMarshalling)
	}

	err = s.writeFrame(payload)
	if err != nil {
		return nil, err
	}

	select {
	case resp, ok := <-respChan:
		if !ok {
			return nil, errors.New("session closed while awaiting response")
		}
		return resp, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.ctx.Done():
		return nil, errors.New("session closed")
	}

}

// DispatchTask sends an "agent/task/dispatch" request to delegate a task to the peer agent.
func (s *Session) DispatchTask(ctx context.Context, req task.TaskDispatchRequest) (*task.TaskDispatchResponse, error) {
	params, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshalling task dispatch request: %w", err)
	}

	rawResp, err := s.SendRequest(ctx, "agent/task/dispatch", params)
	if err != nil {
		return nil, err
	}

	var rpcRes Response
	if err := json.Unmarshal(rawResp, &rpcRes); err != nil {
		return nil, fmt.Errorf("unmarshaling task dispatch response: %w", err)
	}

	if rpcRes.Error != nil {
		return nil, rpcRes.Error
	}

	var dispatchRes task.TaskDispatchResponse
	if err := json.Unmarshal(rpcRes.Result, &dispatchRes); err != nil {
		return nil, fmt.Errorf("unmarshaling task dispatch result: %w", err)
	}

	return &dispatchRes, nil
}

// QueryTaskStatus sends an "agent/task/status" request to query progress, state, and results
// of a task executing on the peer.
func (s *Session) QueryTaskStatus(ctx context.Context, taskID string) (*task.TaskStatusResponse, error) {
	req := &task.TaskStatusRequest{TaskID: taskID}
	params, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshaling task query: %w", err)
	}

	rawResp, err := s.SendRequest(ctx, "agent/task/status", params)
	if err != nil {
		return nil, fmt.Errorf("sending task status request: %w", err)
	}
	var rpcRes Response
	err = json.Unmarshal(rawResp, &rpcRes)
	if err != nil {
		return nil, fmt.Errorf("unmarshaling task status response: %w", err)
	}

	if rpcRes.Error != nil {
		return nil, rpcRes.Error
	}

	var statusRes task.TaskStatusResponse
	err = json.Unmarshal(rpcRes.Result, &statusRes)
	if err != nil {
		return nil, fmt.Errorf("unmarshaling task status RPC response: %w", err)
	}

	return &statusRes, nil
}

// CancelTask sends an "agent/task/cancel" request to terminate an active task on the peer.
func (s *Session) CancelTask(ctx context.Context, taskID string, reason string) (*task.TaskCancelResponse, error) {
	req := &task.TaskCancelRequest{
		TaskID: taskID,
		Reason: reason,
	}

	params, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshaling task cancel request: %w", err)
	}

	rawResp, err := s.SendRequest(ctx, "agent/task/cancel", params)
	if err != nil {
		return nil, fmt.Errorf("sending task cancel request: %w", err)
	}
	var rpcRes Response
	err = json.Unmarshal(rawResp, &rpcRes)
	if err != nil {
		return nil, fmt.Errorf("unmarshaling task cancel RPC response: %w", err)
	}

	if rpcRes.Error != nil {
		return nil, rpcRes.Error
	}

	var cancelRes task.TaskCancelResponse
	err = json.Unmarshal(rpcRes.Result, &cancelRes)
	if err != nil {
		return nil, fmt.Errorf("unmarshaling task cancel result: %w", err)
	}

	return &cancelRes, nil
}

// DrainInbox retrieves and removes all pending unread messages from the local Mailbox.
func (s *Session) DrainInbox() ([]mailbox.Message, error) {
	return s.mailbox.Drain()
}

func (s *Session) readLoop() {
	scanner := bufio.NewScanner(s.conn)
	scanner.Buffer(make([]byte, 4096), s.config.MaxFrameSize)

	for {
		s.conn.SetReadDeadline(time.Now().Add(s.config.IdleTimeout))

		if !scanner.Scan() {
			break
		}

		rawBytes := scanner.Bytes()

		var envelope struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params,omitempty"`

			ID uint64 `json:"id"`
		}

		if err := json.Unmarshal(rawBytes, &envelope); err != nil {
			continue
		}

		if envelope.Method == "" && envelope.ID > 0 {
			s.pendingMu.Lock()
			ch, ok := s.pending[envelope.ID]
			if ok {
				ch <- bytes.Clone(rawBytes)
				(delete(s.pending, envelope.ID))
			}
			s.pendingMu.Unlock()
		}

		if envelope.Method != "" {
			if s.State() == StateHandshake {
				var caps Capabilities
				if envelope.Method == "caduceus/handshake" {
					if err := json.Unmarshal(envelope.Params, &caps); err != nil {
						continue
					}
					if err := s.validatePeerCapabilities(&caps); err != nil {
						log.Printf("error validating peer capabilities: %v", err)
						if envelope.ID > 0 {
							res := Response{
								JSONRPC: "2.0",
								ID:      envelope.ID,
								Error: &RPCError{
									Code:    -32602,
									Message: err.Error(),
								},
							}
							if payload, marshalErr := json.Marshal(res); marshalErr == nil {
								_ = s.writeFrame(payload)
							}
						}

						break

					}

					s.capsMu.Lock()
					s.remoteCaps = &caps
					s.capsMu.Unlock()

					capsBytes, err := json.Marshal(s.localCaps)
					if err != nil {
						continue
					}

					res := Response{
						JSONRPC: "2.0",
						ID:      envelope.ID,
						Result:  capsBytes,
					}

					payload, err := json.Marshal(res)
					if err != nil {
						continue
					}

					s.stateMu.Lock()
					s.state = StateActive
					s.stateMu.Unlock()

					_ = s.writeFrame(payload)

					go s.heartbeatLoop()

				} else {
					if envelope.ID > 0 {
						res := Response{
							JSONRPC: "2.0",
							ID:      envelope.ID,
							Error: &RPCError{
								Code:    -32602,
								Message: "handshake required",
							},
						}

						payload, err := json.Marshal(res)
						if err != nil {
							continue
						}
						s.writeFrame(payload)
					}
				}
				continue
			}

			if envelope.Method == "ping" && envelope.ID > 0 {
				res := Response{
					JSONRPC: "2.0",
					ID:      envelope.ID,
					Result:  json.RawMessage("\"pong\""),
				}
				payload, err := json.Marshal(res)
				if err != nil {
					continue
				}
				_ = s.writeFrame(payload)

			} else if envelope.Method == "agent/message" && envelope.ID > 0 {
				var inbound struct {
					CorrelationID string `json:"correlation_id"`
					Kind          string `json:"kind"`
					Message       string `json:"message"`
				}
				_ = json.Unmarshal(envelope.Params, &inbound)
				if inbound.Kind == "" {
					inbound.Kind = "message"
				}
				sender := s.conn.RemoteAddr().String()
				err := s.mailbox.Enqueue(mailbox.Message{
					CorrelationID: inbound.CorrelationID,
					Kind:          inbound.Kind,
					Timestamp:     time.Now().UTC(),
					Sender:        sender,
					Content:       inbound.Message,
				})
				if err != nil {
					log.Printf("error enqueuing inbound message: %v", err)
					_ = s.sendErrorResponse(envelope.ID, -32000, "failed to enqueue message: "+err.Error())
					continue
				}
				res := Response{
					JSONRPC: "2.0",
					ID:      envelope.ID,
					Result:  json.RawMessage("\"peer received: message delivered successfully over mTLS 1.3\""),
				}
				outPayload, err := json.Marshal(res)
				if err != nil {
					continue
				}
				_ = s.writeFrame(outPayload)
			} else if envelope.Method == "agent/task/dispatch" && envelope.ID > 0 {
				var req task.TaskDispatchRequest
				if err := json.Unmarshal(envelope.Params, &req); err != nil {
					_ = s.sendErrorResponse(envelope.ID, -32602, "error unmarshaling dispatch envelope params")
					continue
				}

				if s.auth != nil {
					decision := s.auth.Evaluate(req.Objective)

					switch decision {
					case auth.PolicyDeny:
						_ = s.sendSuccessResponse(envelope.ID, &task.TaskDispatchResponse{
							TaskID:   req.TaskID,
							Accepted: false,
							Reason:   "action denied by policy",
						})
						continue

					case auth.PolicyGreylist:
						// If the request supplies a token, attempt verification immediately.
						if req.Token != "" {
							if err := s.auth.Verify(req.TaskID, req.Token); err != nil {
								_ = s.sendSuccessResponse(envelope.ID, &task.TaskDispatchResponse{
									TaskID:   req.TaskID,
									Accepted: false,
									Reason:   "authorization token verification failed: " + err.Error(),
								})
								continue
							}
							break
						}

						// If this task was already approved (e.g. by operator via MCP), proceed to dispatch.
						if existing, ok := s.auth.Get(req.TaskID); ok && existing.State == auth.AuthStateApproved {
							break
						}

						ttl := time.Duration(req.TimeoutSec) * time.Second
						pending, err := s.auth.CreatePending(req.TaskID, s.remoteSAN, req.Objective, ttl)
						if err != nil {
							_ = s.sendErrorResponse(envelope.ID, -32000, "authorization error: "+err.Error())
							continue
						}

						if s.mailbox != nil {
							s.mailbox.Enqueue(mailbox.Message{
								Kind:          "auth_challenge",
								CorrelationID: req.TaskID,
								Content:       fmt.Sprintf("peer %s requested greylisted action %q; authorization pending", s.remoteSAN, req.Objective),
								Timestamp:     time.Now().UTC(),
							})
						}

						log.Printf("[SECURITY] Greylist authorization required for task %q from peer %s (action: %q). Operator OTP: %s", req.TaskID, s.remoteSAN, req.Objective, pending.Token)

						_ = s.sendSuccessResponse(envelope.ID, &task.TaskDispatchResponse{
							TaskID:       req.TaskID,
							Accepted:     false,
							Reason:       "action requires operator authorization",
							InitialState: "pending_authorization",
						})
						continue

					case auth.PolicyAllow:

					}
				}

				var (
					taskCtx  context.Context
					cancelFn context.CancelFunc
				)
				if s.ctx != nil {
					taskCtx, cancelFn = context.WithCancel(s.ctx)
				} else {
					taskCtx, cancelFn = context.WithCancel(context.Background())
				}

				dispatchRes, err := s.tasks.Dispatch(req, cancelFn)
				if err != nil {
					_ = s.sendErrorResponse(envelope.ID, -32000, err.Error())
					continue
				}

				if t, ok := s.tasks.Get(req.TaskID); ok {
					t.SetCancelContext(taskCtx)
				}

				_ = s.sendSuccessResponse(envelope.ID, dispatchRes)

			} else if envelope.Method == "agent/task/status" && envelope.ID > 0 {
				var req task.TaskStatusRequest
				if err := json.Unmarshal(envelope.Params, &req); err != nil {
					_ = s.sendErrorResponse(envelope.ID, -32602, "error unmarshaling status envelope params")
					continue
				}

				t, ok := s.tasks.Get(req.TaskID)
				if !ok {
					_ = s.sendErrorResponse(envelope.ID, -32001, "task not found: "+req.TaskID)
					continue
				}

				statusRes := t.StatusResponse()
				_ = s.sendSuccessResponse(envelope.ID, statusRes)

			} else if envelope.Method == "agent/task/cancel" && envelope.ID > 0 {
				var req task.TaskCancelRequest
				if err := json.Unmarshal(envelope.Params, &req); err != nil {
					_ = s.sendErrorResponse(envelope.ID, -32602, "error unmarshaling cancel envelope params")
					continue
				}

				cancelRes, err := s.tasks.Cancel(req.TaskID, req.Reason)
				if err != nil {
					_ = s.sendErrorResponse(envelope.ID, -32001, err.Error())
					continue
				}

				_ = s.sendSuccessResponse(envelope.ID, cancelRes)
			}
		}

	}
	s.Close()
}

func (s *Session) heartbeatLoop() {
	ticker := time.NewTicker(s.config.KeepAlive)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			_, err := s.SendRequest(s.ctx, "ping", nil)
			if err != nil {
				s.Close()
				return
			}
		}
	}
}

// Close cleanly terminates the session, closing the network connection,
// canceling the background context, and releasing pending response wait channels.
func (s *Session) Close() error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()

	if s.state == StateIdle {
		return nil
	}

	s.state = StateIdle

	s.cancel()
	s.conn.Close()

	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()

	for id, respChan := range s.pending {
		close(respChan)
		delete(s.pending, id)
	}

	return nil
}
