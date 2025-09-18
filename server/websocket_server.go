package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	pb "riva-proxy-go/proto"
	"riva-proxy-go/client"
)

// WebSocketServer represents the WebSocket server that bridges frontend and gRPC
type WebSocketServer struct {
	upgrader    websocket.Upgrader
	rivaClient  *client.RivaClient
	connections map[*websocket.Conn]*ConnectionSession
	sessions    map[string]*ConnectionSession
	mutex       sync.RWMutex
	config      WebSocketConfig
}

// WebSocketConfig holds configuration for the WebSocket server
type WebSocketConfig struct {
	Port            int    `json:"port"`
	GRPCServerAddr  string `json:"grpc_server_addr"`
	UseTLS          bool   `json:"use_tls"`
	AllowedOrigins  []string `json:"allowed_origins"`
	MaxConnections  int    `json:"max_connections"`
}

// ConnectionSession represents a WebSocket connection session
type ConnectionSession struct {
	conn            *websocket.Conn
	streamingSession *client.StreamingSession
	isStreaming     bool
	mutex           sync.RWMutex
	lastActivity    time.Time
}

// Message types for WebSocket communication
type MessageType string

const (
	MessageTypeConfig     MessageType = "config"
	MessageTypeAudioData  MessageType = "audio_data"
	MessageTypeStartStream MessageType = "start_stream"
	MessageTypeStopStream MessageType = "stop_stream"
	MessageTypeRecognize  MessageType = "recognize"
	MessageTypeResponse   MessageType = "response"
	MessageTypeError      MessageType = "error"
	MessageTypeStatus     MessageType = "status"
)

// WebSocketMessage represents a message sent over WebSocket
type WebSocketMessage struct {
	Type      MessageType     `json:"type"`
	Data      json.RawMessage `json:"data,omitempty"`
	Timestamp time.Time       `json:"timestamp"`
	SessionID string          `json:"session_id,omitempty"`
}

// ConfigMessage represents configuration for recognition
type ConfigMessage struct {
	Encoding            string  `json:"encoding"`
	SampleRateHertz     int32   `json:"sample_rate_hertz"`
	LanguageCode        string  `json:"language_code"`
	MaxAlternatives     int32   `json:"max_alternatives"`
	EnableWordTimeOffsets bool  `json:"enable_word_time_offsets"`
	EnableAutomaticPunctuation bool `json:"enable_automatic_punctuation"`
	InterimResults      bool    `json:"interim_results"`
}

// AudioDataMessage represents audio data
type AudioDataMessage struct {
	Data   []byte `json:"data"`
	Format string `json:"format"`
}

// ResponseMessage represents a recognition response
type ResponseMessage struct {
	Results interface{} `json:"results"`
	IsFinal bool        `json:"is_final"`
}

// ErrorMessage represents error response
type ErrorMessage struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// StatusMessage represents status information
type StatusMessage struct {
	Status      string `json:"status"`
	Connections int    `json:"connections"`
	Message     string `json:"message,omitempty"`
}

// NewWebSocketServer creates a new WebSocket server
func NewWebSocketServer(config WebSocketConfig, rivaClient *client.RivaClient) *WebSocketServer {
	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			if len(config.AllowedOrigins) == 0 {
				return true // Allow all origins if none specified
			}
			origin := r.Header.Get("Origin")
			for _, allowed := range config.AllowedOrigins {
				if origin == allowed || allowed == "*" {
					return true
				}
			}
			return false
		},
		ReadBufferSize:  1024 * 4,
		WriteBufferSize: 1024 * 4,
	}

	return &WebSocketServer{
		upgrader:    upgrader,
		rivaClient:  rivaClient,
		connections: make(map[*websocket.Conn]*ConnectionSession),
		sessions:    make(map[string]*ConnectionSession),
		config:      config,
	}
}

// Start starts the WebSocket server
func (ws *WebSocketServer) Start() error {
	http.HandleFunc("/ws", ws.HandleWebSocket)
	http.HandleFunc("/health", ws.HandleHealth)
	http.HandleFunc("/status", ws.HandleStatus)
	
	// Serve static files for testing
	http.Handle("/", http.FileServer(http.Dir("./web/")))

	log.Printf("WebSocket server starting on port %d", ws.config.Port)
	log.Printf("gRPC backend: %s", ws.config.GRPCServerAddr)
	log.Printf("WebSocket endpoint: ws://localhost:%d/ws", ws.config.Port)
	log.Printf("Health check: http://localhost:%d/health", ws.config.Port)
	log.Printf("Status endpoint: http://localhost:%d/status", ws.config.Port)

	return http.ListenAndServe(fmt.Sprintf(":%d", ws.config.Port), nil)
}

// handleWebSocket handles WebSocket connections
func (ws *WebSocketServer) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Check connection limit
	ws.mutex.RLock()
	connectionCount := len(ws.connections)
	ws.mutex.RUnlock()

	if ws.config.MaxConnections > 0 && connectionCount >= ws.config.MaxConnections {
		http.Error(w, "Maximum connections reached", http.StatusTooManyRequests)
		return
	}

	conn, err := ws.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}

	session := &ConnectionSession{
		conn:         conn,
		isStreaming:  false,
		lastActivity: time.Now(),
	}

	ws.mutex.Lock()
	ws.connections[conn] = session
	ws.mutex.Unlock()

	log.Printf("New WebSocket connection established. Total connections: %d", len(ws.connections))

	// Send welcome message
	ws.sendMessage(conn, MessageTypeStatus, StatusMessage{
		Status:  "connected",
		Message: "WebSocket connection established",
	})

	// Handle connection
	go ws.handleConnection(session)
}

// handleConnection handles a single WebSocket connection
func (ws *WebSocketServer) handleConnection(session *ConnectionSession) {
	defer func() {
		ws.cleanupConnection(session)
	}()

	conn := session.conn
	
	// Set read deadline
	conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	// Start ping ticker
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	go func() {
		for {
			select {
			case <-ticker.C:
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	for {
		var msg WebSocketMessage
		err := conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		session.mutex.Lock()
		session.lastActivity = time.Now()
		session.mutex.Unlock()

		// Reset read deadline
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))

		// Handle message
		if err := ws.handleMessage(session, &msg); err != nil {
			log.Printf("Error handling message: %v", err)
			ws.sendError(conn, 500, "Internal server error", err.Error())
		}
	}
}

// handleMessage handles different types of WebSocket messages
func (ws *WebSocketServer) handleMessage(session *ConnectionSession, msg *WebSocketMessage) error {
	switch msg.Type {
	case MessageTypeConfig:
		return ws.handleConfigMessage(session, msg.Data)
	case MessageTypeStartStream:
		return ws.handleStartStream(session, msg.Data)
	case MessageTypeStopStream:
		return ws.handleStopStream(session)
	case MessageTypeAudioData:
		return ws.handleAudioData(session, msg.Data)
	case MessageTypeRecognize:
		return ws.handleRecognize(session, msg.Data)
	default:
		return ws.sendError(session.conn, 400, "Unknown message type", string(msg.Type))
	}
}

// cleanupConnection cleans up a WebSocket connection
func (ws *WebSocketServer) cleanupConnection(session *ConnectionSession) {
	session.mutex.Lock()
	if session.streamingSession != nil {
		session.streamingSession.Close()
	}
	session.mutex.Unlock()

	ws.mutex.Lock()
	delete(ws.connections, session.conn)
	connectionCount := len(ws.connections)
	ws.mutex.Unlock()

	session.conn.Close()
	log.Printf("WebSocket connection closed. Remaining connections: %d", connectionCount)
}

// sendMessage sends a message over WebSocket
func (ws *WebSocketServer) sendMessage(conn *websocket.Conn, msgType MessageType, data interface{}) error {
	dataBytes, err := json.Marshal(data)
	if err != nil {
		return err
	}

	msg := WebSocketMessage{
		Type:      msgType,
		Data:      dataBytes,
		Timestamp: time.Now(),
	}

	return conn.WriteJSON(msg)
}

// sendError sends an error message over WebSocket
func (ws *WebSocketServer) sendError(conn *websocket.Conn, code int, message, details string) error {
	return ws.sendMessage(conn, MessageTypeError, ErrorMessage{
		Code:    code,
		Message: message,
		Details: details,
	})
}

// removeSession removes a session from the server
func (ws *WebSocketServer) removeSession(sessionID string) {
	ws.mutex.Lock()
	defer ws.mutex.Unlock()
	
	if session, exists := ws.sessions[sessionID]; exists {
		// Clean up streaming session if active
		if session.isStreaming && session.streamingSession != nil {
			session.streamingSession.Close()
		}
		delete(ws.sessions, sessionID)
		log.Printf("Session %s removed", sessionID)
	}
}

// generateSessionID generates a unique session ID
func (ws *WebSocketServer) generateSessionID() string {
	return fmt.Sprintf("session_%d", time.Now().UnixNano())
}

// handleHealth handles health check requests
func (ws *WebSocketServer) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	
	status := map[string]interface{}{
		"status":      "healthy",
		"timestamp":   time.Now(),
		"connections": len(ws.connections),
		"grpc_backend": ws.config.GRPCServerAddr,
	}
	
	json.NewEncoder(w).Encode(status)
}

// handleConfigMessage handles configuration messages
func (ws *WebSocketServer) handleConfigMessage(session *ConnectionSession, data json.RawMessage) error {
	var config ConfigMessage
	if err := json.Unmarshal(data, &config); err != nil {
		return ws.sendError(session.conn, 400, "Invalid config format", err.Error())
	}

	// Store config in session for later use
	// For now, just acknowledge the config
	return ws.sendMessage(session.conn, MessageTypeStatus, StatusMessage{
		Status:  "config_received",
		Message: fmt.Sprintf("Configuration set: %s, %dHz, %s", config.Encoding, config.SampleRateHertz, config.LanguageCode),
	})
}

// handleStartStream handles start streaming messages
func (ws *WebSocketServer) handleStartStream(session *ConnectionSession, data json.RawMessage) error {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	if session.isStreaming {
		return ws.sendError(session.conn, 400, "Already streaming", "")
	}

	var config ConfigMessage
	if err := json.Unmarshal(data, &config); err != nil {
		return ws.sendError(session.conn, 400, "Invalid config format", err.Error())
	}

	// Create recognition config
	recognitionConfig := &pb.RecognitionConfig{
		Encoding:                   getEncodingFromString(config.Encoding),
		SampleRateHertz:           config.SampleRateHertz,
		LanguageCode:              config.LanguageCode,
		MaxAlternatives:           config.MaxAlternatives,
		EnableWordTimeOffsets:     config.EnableWordTimeOffsets,
		EnableAutomaticPunctuation: config.EnableAutomaticPunctuation,
	}

	// Create streaming config
	streamingConfig := &pb.StreamingRecognitionConfig{
		Config:         recognitionConfig,
		InterimResults: config.InterimResults,
	}

	// Start streaming session
	streamingSession, err := ws.rivaClient.StreamingRecognize(context.Background(), streamingConfig)
	if err != nil {
		return ws.sendError(session.conn, 500, "Failed to start streaming", err.Error())
	}

	session.streamingSession = streamingSession
	session.isStreaming = true

	// Start receiving responses
	go ws.handleStreamingResponses(session)

	return ws.sendMessage(session.conn, MessageTypeStatus, StatusMessage{
		Status:  "streaming_started",
		Message: "Streaming session started",
	})
}

// handleStopStream handles stop streaming messages
func (ws *WebSocketServer) handleStopStream(session *ConnectionSession) error {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	if !session.isStreaming {
		return ws.sendError(session.conn, 400, "Not streaming", "")
	}

	if session.streamingSession != nil {
		session.streamingSession.Close()
		session.streamingSession = nil
	}

	session.isStreaming = false

	return ws.sendMessage(session.conn, MessageTypeStatus, StatusMessage{
		Status:  "streaming_stopped",
		Message: "Streaming session stopped",
	})
}

// handleAudioData handles audio data messages
func (ws *WebSocketServer) handleAudioData(session *ConnectionSession, data json.RawMessage) error {
	session.mutex.RLock()
	isStreaming := session.isStreaming
	streamingSession := session.streamingSession
	session.mutex.RUnlock()

	if !isStreaming || streamingSession == nil {
		return ws.sendError(session.conn, 400, "Not in streaming mode", "")
	}

	var audioData AudioDataMessage
	if err := json.Unmarshal(data, &audioData); err != nil {
		return ws.sendError(session.conn, 400, "Invalid audio data format", err.Error())
	}

	// Send audio data to gRPC stream
	if err := streamingSession.SendAudio(audioData.Data); err != nil {
		return ws.sendError(session.conn, 500, "Failed to send audio data", err.Error())
	}

	return nil
}

// handleRecognize handles non-streaming recognition messages
func (ws *WebSocketServer) handleRecognize(session *ConnectionSession, data json.RawMessage) error {
	var request struct {
		Config    ConfigMessage     `json:"config"`
		AudioData AudioDataMessage  `json:"audio_data"`
	}

	if err := json.Unmarshal(data, &request); err != nil {
		return ws.sendError(session.conn, 400, "Invalid request format", err.Error())
	}

	// Create recognition config
	recognitionConfig := &pb.RecognitionConfig{
		Encoding:                   getEncodingFromString(request.Config.Encoding),
		SampleRateHertz:           request.Config.SampleRateHertz,
		LanguageCode:              request.Config.LanguageCode,
		MaxAlternatives:           request.Config.MaxAlternatives,
		EnableWordTimeOffsets:     request.Config.EnableWordTimeOffsets,
		EnableAutomaticPunctuation: request.Config.EnableAutomaticPunctuation,
	}

	// Perform recognition
	response, err := ws.rivaClient.Recognize(context.Background(), recognitionConfig, request.AudioData.Data)
	if err != nil {
		return ws.sendError(session.conn, 500, "Recognition failed", err.Error())
	}

	// Send response
	return ws.sendMessage(session.conn, MessageTypeResponse, ResponseMessage{
		Results: response.Results,
		IsFinal: true,
	})
}

// handleStreamingResponses handles streaming responses from gRPC
func (ws *WebSocketServer) handleStreamingResponses(session *ConnectionSession) {
	session.streamingSession.ReceiveAll(func(resp *pb.StreamingRecognizeResponse) error {
		return ws.sendMessage(session.conn, MessageTypeResponse, ResponseMessage{
			Results: resp.Results,
			IsFinal: len(resp.Results) > 0 && resp.Results[0].IsFinal,
		})
	})
}

// getEncodingFromString converts string encoding to protobuf enum
func getEncodingFromString(encoding string) pb.RecognitionConfig_Encoding {
	switch encoding {
	case "LINEAR_PCM", "linear_pcm":
		return pb.RecognitionConfig_LINEAR_PCM
	case "FLAC", "flac":
		return pb.RecognitionConfig_FLAC
	case "MULAW", "mulaw":
		return pb.RecognitionConfig_MULAW
	case "ALAW", "alaw":
		return pb.RecognitionConfig_ALAW
	default:
		return pb.RecognitionConfig_LINEAR_PCM
	}
}

// handleStatus handles status requests
func (ws *WebSocketServer) HandleStatus(w http.ResponseWriter, r *http.Request) {
	ws.mutex.RLock()
	connectionCount := len(ws.connections)
	ws.mutex.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	
	status := StatusMessage{
		Status:      "running",
		Connections: connectionCount,
		Message:     fmt.Sprintf("WebSocket server running with %d active connections", connectionCount),
	}
	
	json.NewEncoder(w).Encode(status)
}