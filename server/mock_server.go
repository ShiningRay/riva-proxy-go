package server

import (
	"context"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"strings"
	"time"

	"google.golang.org/grpc"
	pb "riva-proxy-go/proto"
)

// MockRivaServer implements the RivaSpeechRecognition service for testing
type MockRivaServer struct {
	pb.UnimplementedRivaSpeechRecognitionServer
	responses []string // Predefined responses for testing
}

// NewMockRivaServer creates a new mock server instance
func NewMockRivaServer() *MockRivaServer {
	return &MockRivaServer{
		responses: []string{
			"Hello world",
			"This is a test",
			"Speech recognition is working",
			"Mock server response",
			"Artificial intelligence",
			"Natural language processing",
			"Voice to text conversion",
			"Automatic speech recognition",
		},
	}
}

// AddResponse adds a custom response to the mock server
func (s *MockRivaServer) AddResponse(response string) {
	s.responses = append(s.responses, response)
}

// SetResponses sets custom responses for the mock server
func (s *MockRivaServer) SetResponses(responses []string) {
	s.responses = responses
}

// Recognize implements non-streaming speech recognition
func (s *MockRivaServer) Recognize(ctx context.Context, req *pb.RecognizeRequest) (*pb.RecognizeResponse, error) {
	log.Printf("Received recognition request with %d bytes of audio", len(req.Audio))

	// Simulate processing delay
	time.Sleep(100 * time.Millisecond)

	// Generate mock response
	transcript := s.getRandomResponse()
	confidence := 0.85 + rand.Float32()*0.15 // Random confidence between 0.85-1.0

	// Create word info for the transcript
	words := strings.Fields(transcript)
	wordInfos := make([]*pb.WordInfo, len(words))
	currentTime := float32(0.0)

	for i, word := range words {
		wordDuration := float32(len(word)) * 0.1 // Approximate duration based on word length
		wordInfos[i] = &pb.WordInfo{
			Word:       word,
			StartTime:  currentTime,
			EndTime:    currentTime + wordDuration,
			Confidence: confidence,
			SpeakerTag: 1, // Default speaker
		}
		currentTime += wordDuration + 0.1 // Add small gap between words
	}

	alternative := &pb.SpeechRecognitionAlternative{
		Transcript: transcript,
		Confidence: confidence,
		Words:      wordInfos,
	}

	result := &pb.SpeechRecognitionResult{
		Alternatives:     []*pb.SpeechRecognitionAlternative{alternative},
		ChannelTag:       1,
		AudioProcessed:   fmt.Sprintf("%.2f seconds", currentTime),
	}

	response := &pb.RecognizeResponse{
		Results: []*pb.SpeechRecognitionResult{result},
	}

	log.Printf("Returning transcript: %s (confidence: %.2f)", transcript, confidence)
	return response, nil
}

// StreamingRecognize implements streaming speech recognition
func (s *MockRivaServer) StreamingRecognize(stream pb.RivaSpeechRecognition_StreamingRecognizeServer) error {
	log.Println("Started streaming recognition session")

	var config *pb.StreamingRecognitionConfig
	var audioBuffer []byte
	var wordCount int

	for {
		req, err := stream.Recv()
		if err == io.EOF {
			log.Println("Streaming session ended")
			return nil
		}
		if err != nil {
			log.Printf("Error receiving stream: %v", err)
			return err
		}

		switch x := req.StreamingRequest.(type) {
		case *pb.StreamingRecognizeRequest_StreamingConfig:
			config = x.StreamingConfig
			log.Printf("Received streaming config: interim_results=%t, max_alternatives=%d",
				config.InterimResults, config.MaxAlternatives)

		case *pb.StreamingRecognizeRequest_AudioContent:
			audioBuffer = append(audioBuffer, x.AudioContent...)
			log.Printf("Received %d bytes of audio data (total: %d bytes)", 
				len(x.AudioContent), len(audioBuffer))

			// Simulate processing audio chunks
			if len(audioBuffer) >= 1024 { // Process every 1KB of audio
				wordCount++
				
				// Send interim results if enabled
				if config != nil && config.InterimResults {
					interimResponse := s.createStreamingResponse(false, wordCount, config)
					if err := stream.Send(interimResponse); err != nil {
						log.Printf("Error sending interim response: %v", err)
						return err
					}
				}

				// Send final result every few chunks
				if wordCount%3 == 0 {
					finalResponse := s.createStreamingResponse(true, wordCount, config)
					if err := stream.Send(finalResponse); err != nil {
						log.Printf("Error sending final response: %v", err)
						return err
					}
					wordCount = 0 // Reset for next phrase
				}

				// Reset buffer to simulate continuous processing
				audioBuffer = audioBuffer[:0]
			}
		}
	}
}

// createStreamingResponse creates a streaming recognition response
func (s *MockRivaServer) createStreamingResponse(isFinal bool, wordCount int, config *pb.StreamingRecognitionConfig) *pb.StreamingRecognizeResponse {
	var transcript string
	var stability float32

	if isFinal {
		transcript = s.getRandomResponse()
		stability = 1.0
	} else {
		// Create partial transcript for interim results
		words := strings.Fields(s.getRandomResponse())
		if wordCount < len(words) {
			transcript = strings.Join(words[:wordCount+1], " ")
		} else {
			transcript = strings.Join(words, " ")
		}
		stability = 0.5 + rand.Float32()*0.4 // Random stability between 0.5-0.9
	}

	confidence := 0.8 + rand.Float32()*0.2 // Random confidence between 0.8-1.0

	// Create word info
	words := strings.Fields(transcript)
	wordInfos := make([]*pb.WordInfo, len(words))
	currentTime := float32(0.0)

	for i, word := range words {
		wordDuration := float32(len(word)) * 0.1
		wordInfos[i] = &pb.WordInfo{
			Word:       word,
			StartTime:  currentTime,
			EndTime:    currentTime + wordDuration,
			Confidence: confidence,
			SpeakerTag: 1,
		}
		currentTime += wordDuration + 0.1
	}

	alternative := &pb.SpeechRecognitionAlternative{
		Transcript: transcript,
		Confidence: confidence,
		Words:      wordInfos,
	}

	result := &pb.StreamingRecognitionResult{
		Alternatives:    []*pb.SpeechRecognitionAlternative{alternative},
		IsFinal:         isFinal,
		Stability:       stability,
		ChannelTag:      1,
		AudioProcessed:  fmt.Sprintf("%.2f seconds", currentTime),
	}

	response := &pb.StreamingRecognizeResponse{
		Results: []*pb.StreamingRecognitionResult{result},
	}

	log.Printf("Sending %s result: %s (confidence: %.2f, stability: %.2f)",
		map[bool]string{true: "final", false: "interim"}[isFinal],
		transcript, confidence, stability)

	return response
}

// getRandomResponse returns a random response from the predefined list
func (s *MockRivaServer) getRandomResponse() string {
	if len(s.responses) == 0 {
		return "Default mock response"
	}
	return s.responses[rand.Intn(len(s.responses))]
}

// ServerConfig holds configuration for the mock server
type ServerConfig struct {
	Port     int
	UseTLS   bool
	CertFile string
	KeyFile  string
}

// StartMockServer starts the mock gRPC server
func StartMockServer(config ServerConfig) error {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", config.Port))
	if err != nil {
		return fmt.Errorf("failed to listen on port %d: %v", config.Port, err)
	}

	var opts []grpc.ServerOption

	// Add TLS if configured
	if config.UseTLS {
		// For production, you would load actual certificates
		// creds, err := credentials.NewServerTLSFromFile(config.CertFile, config.KeyFile)
		// if err != nil {
		//     return fmt.Errorf("failed to load TLS credentials: %v", err)
		// }
		// opts = append(opts, grpc.Creds(creds))
		log.Println("TLS support not implemented in this mock server")
	}

	s := grpc.NewServer(opts...)
	mockServer := NewMockRivaServer()

	pb.RegisterRivaSpeechRecognitionServer(s, mockServer)

	log.Printf("Mock Riva ASR server starting on port %d", config.Port)
	log.Printf("Server address: localhost:%d", config.Port)

	return s.Serve(lis)
}

// Example usage
func ExampleMockServer() {
	// Initialize random seed
	rand.Seed(time.Now().UnixNano())

	config := ServerConfig{
		Port:   50051,
		UseTLS: false,
	}

	log.Println("Starting mock Riva ASR server...")
	if err := StartMockServer(config); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}