package main

import (
	"log"
	"math/rand"
	"time"

	"riva-proxy-go/server"
)

func main() {
	// Initialize random seed for mock responses
	rand.Seed(time.Now().UnixNano())

	// Create server configuration
	config := server.ServerConfig{
		Port:   50052,
		UseTLS: false,
		// For TLS, you would set:
		// UseTLS:   true,
		// CertFile: "path/to/cert.pem",
		// KeyFile:  "path/to/key.pem",
	}

	log.Println("Starting Riva ASR Mock Server...")
	log.Printf("Server will listen on port %d", config.Port)
	log.Println("Press Ctrl+C to stop the server")

	// Start the mock server
	if err := server.StartMockServer(config); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}