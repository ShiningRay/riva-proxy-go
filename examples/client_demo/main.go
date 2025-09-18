package main

import (
	"context"
	"log"
	"time"

	"riva-proxy-go/client"
	pb "riva-proxy-go/proto"
)

func main() {
	// Create client configuration
	config := client.ClientConfig{
		ServerAddress: "localhost:50052",
		UseTLS:        false,
		Timeout:       30 * time.Second,
	}

	// Create client
	rivaClient, err := client.NewRivaClient(config)
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}
	defer rivaClient.Close()

	ctx := context.Background()

	// Example 1: Non-streaming recognition
	log.Println("=== Non-streaming Recognition Example ===")
	nonStreamingExample(ctx, rivaClient)

	// Example 2: Streaming recognition
	log.Println("\n=== Streaming Recognition Example ===")
	streamingExample(ctx, rivaClient)
}

func nonStreamingExample(ctx context.Context, rivaClient *client.RivaClient) {
	// Create recognition configuration
	recognitionConfig := client.NewBasicRecognitionConfig(
		pb.RecognitionConfig_LINEAR_PCM,
		16000, // 16kHz sample rate
		"en-US",
	)

	// Enable additional features
	recognitionConfig.EnableAutomaticPunctuation = true
	recognitionConfig.EnableWordTimeOffsets = true
	recognitionConfig.MaxAlternatives = 3

	// Simulate audio data (in real usage, this would be actual audio bytes)
	audioData := make([]byte, 1024) // Mock audio data
	for i := range audioData {
		audioData[i] = byte(i % 256)
	}

	log.Printf("Sending %d bytes of audio for recognition...", len(audioData))

	// Perform recognition
	resp, err := rivaClient.Recognize(ctx, recognitionConfig, audioData)
	if err != nil {
		log.Printf("Recognition failed: %v", err)
		return
	}

	// Process results
	log.Printf("Received %d recognition results", len(resp.Results))
	for i, result := range resp.Results {
		log.Printf("Result %d:", i+1)
		log.Printf("  Channel: %d", result.ChannelTag)
		log.Printf("  Audio processed: %s", result.AudioProcessed)
		
		for j, alternative := range result.Alternatives {
			log.Printf("  Alternative %d:", j+1)
			log.Printf("    Transcript: %s", alternative.Transcript)
			log.Printf("    Confidence: %.2f", alternative.Confidence)
			
			if len(alternative.Words) > 0 {
				log.Printf("    Word details:")
				for _, word := range alternative.Words {
					log.Printf("      '%s': %.2f-%.2fs (confidence: %.2f, speaker: %d)",
						word.Word, word.StartTime, word.EndTime, word.Confidence, word.SpeakerTag)
				}
			}
		}
	}
}

func streamingExample(ctx context.Context, rivaClient *client.RivaClient) {
	// Create recognition configuration
	recognitionConfig := client.NewBasicRecognitionConfig(
		pb.RecognitionConfig_LINEAR_PCM,
		16000,
		"en-US",
	)

	// Create streaming configuration
	streamingConfig := client.NewStreamingRecognitionConfig(recognitionConfig, true)
	streamingConfig.EnableAutomaticPunctuation = true
	streamingConfig.EnableWordTimeOffsets = true

	log.Println("Starting streaming recognition session...")

	// Start streaming session
	session, err := rivaClient.StreamingRecognize(ctx, streamingConfig)
	if err != nil {
		log.Printf("Failed to create streaming session: %v", err)
		return
	}
	defer session.Close()

	// Simulate sending audio data in chunks
	go func() {
		for i := 0; i < 5; i++ {
			// Simulate audio chunks
			audioChunk := make([]byte, 512)
			for j := range audioChunk {
				audioChunk[j] = byte((i*512 + j) % 256)
			}

			log.Printf("Sending audio chunk %d (%d bytes)", i+1, len(audioChunk))
			if err := session.SendAudio(audioChunk); err != nil {
				log.Printf("Failed to send audio chunk: %v", err)
				return
			}

			// Wait between chunks to simulate real-time audio
			time.Sleep(500 * time.Millisecond)
		}

		log.Println("Finished sending audio chunks")
		session.Close()
	}()

	// Receive and process streaming responses
	responseCount := 0
	err = session.ReceiveAll(func(resp *pb.StreamingRecognizeResponse) error {
		responseCount++
		
		if resp.Error != "" {
			log.Printf("Received error: %s", resp.Error)
			return nil
		}

		log.Printf("Streaming response %d:", responseCount)
		for i, result := range resp.Results {
			log.Printf("  Result %d:", i+1)
			log.Printf("    Is final: %t", result.IsFinal)
			log.Printf("    Stability: %.2f", result.Stability)
			log.Printf("    Channel: %d", result.ChannelTag)
			log.Printf("    Audio processed: %s", result.AudioProcessed)

			for j, alternative := range result.Alternatives {
				log.Printf("    Alternative %d:", j+1)
				log.Printf("      Transcript: %s", alternative.Transcript)
				log.Printf("      Confidence: %.2f", alternative.Confidence)

				if len(alternative.Words) > 0 && result.IsFinal {
					log.Printf("      Word timing:")
					for _, word := range alternative.Words {
						log.Printf("        '%s': %.2f-%.2fs", 
							word.Word, word.StartTime, word.EndTime)
					}
				}
			}
		}
		return nil
	})

	if err != nil {
		log.Printf("Error receiving streaming responses: %v", err)
	} else {
		log.Printf("Streaming session completed. Received %d responses.", responseCount)
	}
}