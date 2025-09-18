package client

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	pb "riva-proxy-go/proto"
)

// RivaClient wraps the gRPC client for Riva ASR service
type RivaClient struct {
	conn   *grpc.ClientConn
	client pb.RivaSpeechRecognitionClient
}

// ClientConfig holds configuration for the Riva client
type ClientConfig struct {
	ServerAddress string
	UseTLS        bool
	Timeout       time.Duration
}

// NewRivaClient creates a new Riva ASR client
func NewRivaClient(config ClientConfig) (*RivaClient, error) {
	var opts []grpc.DialOption

	if config.UseTLS {
		// Use TLS credentials
		creds := credentials.NewTLS(&tls.Config{})
		opts = append(opts, grpc.WithTransportCredentials(creds))
	} else {
		// Use insecure connection
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	// Set timeout
	if config.Timeout > 0 {
		opts = append(opts, grpc.WithTimeout(config.Timeout))
	}

	conn, err := grpc.Dial(config.ServerAddress, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to server: %v", err)
	}

	client := pb.NewRivaSpeechRecognitionClient(conn)

	return &RivaClient{
		conn:   conn,
		client: client,
	}, nil
}

// Close closes the client connection
func (c *RivaClient) Close() error {
	return c.conn.Close()
}

// Recognize performs non-streaming speech recognition
func (c *RivaClient) Recognize(ctx context.Context, config *pb.RecognitionConfig, audioData []byte) (*pb.RecognizeResponse, error) {
	req := &pb.RecognizeRequest{
		Config: config,
		Audio:  audioData,
	}

	resp, err := c.client.Recognize(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("recognition failed: %v", err)
	}

	return resp, nil
}

// StreamingRecognize performs streaming speech recognition
func (c *RivaClient) StreamingRecognize(ctx context.Context, config *pb.StreamingRecognitionConfig) (*StreamingSession, error) {
	stream, err := c.client.StreamingRecognize(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create streaming session: %v", err)
	}

	// Send initial config
	configReq := &pb.StreamingRecognizeRequest{
		StreamingRequest: &pb.StreamingRecognizeRequest_StreamingConfig{
			StreamingConfig: config,
		},
	}

	if err := stream.Send(configReq); err != nil {
		return nil, fmt.Errorf("failed to send config: %v", err)
	}

	return &StreamingSession{
		stream: stream,
	}, nil
}

// StreamingSession represents an active streaming recognition session
type StreamingSession struct {
	stream pb.RivaSpeechRecognition_StreamingRecognizeClient
}

// SendAudio sends audio data to the streaming session
func (s *StreamingSession) SendAudio(audioData []byte) error {
	req := &pb.StreamingRecognizeRequest{
		StreamingRequest: &pb.StreamingRecognizeRequest_AudioContent{
			AudioContent: audioData,
		},
	}

	return s.stream.Send(req)
}

// Receive receives a response from the streaming session
func (s *StreamingSession) Receive() (*pb.StreamingRecognizeResponse, error) {
	return s.stream.Recv()
}

// Close closes the streaming session
func (s *StreamingSession) Close() error {
	return s.stream.CloseSend()
}

// ReceiveAll receives all responses from the streaming session until it's closed
func (s *StreamingSession) ReceiveAll(callback func(*pb.StreamingRecognizeResponse) error) error {
	for {
		resp, err := s.stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to receive response: %v", err)
		}

		if callback != nil {
			if err := callback(resp); err != nil {
				return err
			}
		}
	}
	return nil
}

// Helper functions for creating common configurations

// NewBasicRecognitionConfig creates a basic recognition configuration
func NewBasicRecognitionConfig(encoding pb.RecognitionConfig_Encoding, sampleRate int32, languageCode string) *pb.RecognitionConfig {
	return &pb.RecognitionConfig{
		Encoding:         encoding,
		SampleRateHertz:  sampleRate,
		LanguageCode:     languageCode,
		MaxAlternatives:  1,
		AudioChannelCount: 1,
	}
}

// NewStreamingRecognitionConfig creates a basic streaming recognition configuration
func NewStreamingRecognitionConfig(config *pb.RecognitionConfig, interimResults bool) *pb.StreamingRecognitionConfig {
	return &pb.StreamingRecognitionConfig{
		Config:         config,
		InterimResults: interimResults,
		MaxAlternatives: 1,
		EnableWordTimeOffsets: true,
		EnableAutomaticPunctuation: true,
	}
}

// Example usage function
func ExampleUsage() {
	// Create client
	config := ClientConfig{
		ServerAddress: "localhost:50051",
		UseTLS:        false,
		Timeout:       30 * time.Second,
	}

	client, err := NewRivaClient(config)
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	// Example 1: Non-streaming recognition
	recognitionConfig := NewBasicRecognitionConfig(
		pb.RecognitionConfig_LINEAR_PCM,
		16000,
		"en-US",
	)

	// Assuming you have audio data
	var audioData []byte // Load your audio data here

	resp, err := client.Recognize(ctx, recognitionConfig, audioData)
	if err != nil {
		log.Printf("Recognition failed: %v", err)
	} else {
		for _, result := range resp.Results {
			for _, alternative := range result.Alternatives {
				fmt.Printf("Transcript: %s (Confidence: %.2f)\n", 
					alternative.Transcript, alternative.Confidence)
			}
		}
	}

	// Example 2: Streaming recognition
	streamingConfig := NewStreamingRecognitionConfig(recognitionConfig, true)
	
	session, err := client.StreamingRecognize(ctx, streamingConfig)
	if err != nil {
		log.Fatalf("Failed to create streaming session: %v", err)
	}
	defer session.Close()

	// Send audio data in chunks
	// session.SendAudio(audioChunk)

	// Receive responses
	session.ReceiveAll(func(resp *pb.StreamingRecognizeResponse) error {
		for _, result := range resp.Results {
			for _, alternative := range result.Alternatives {
				fmt.Printf("Streaming result: %s (Final: %t)\n", 
					alternative.Transcript, result.IsFinal)
			}
		}
		return nil
	})
}