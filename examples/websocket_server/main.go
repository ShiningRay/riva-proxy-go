package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"riva-proxy-go/client"
	"riva-proxy-go/server"
)

func main() {
	// Configuration
	rivaServerAddress := "localhost:50052" // Connect to our mock server
	websocketPort := ":8080"

	// Create Riva client
	rivaConfig := client.ClientConfig{
		ServerAddress: rivaServerAddress,
		UseTLS:        false,
		Timeout:       30 * time.Second,
	}

	rivaClient, err := client.NewRivaClient(rivaConfig)
	if err != nil {
		log.Fatalf("Failed to create Riva client: %v", err)
	}
	defer rivaClient.Close()

	// Create WebSocket server
	wsConfig := server.WebSocketConfig{
		Port:           8080,
		GRPCServerAddr: rivaServerAddress,
		UseTLS:         false,
		AllowedOrigins: []string{"*"},
		MaxConnections: 100,
	}

	wsServer := server.NewWebSocketServer(wsConfig, rivaClient)

	// Setup HTTP routes
	http.HandleFunc("/ws", wsServer.HandleWebSocket)
	http.HandleFunc("/health", wsServer.HandleHealth)
	http.HandleFunc("/status", wsServer.HandleStatus)

	// Serve static files for testing (optional)
	http.Handle("/", http.FileServer(http.Dir("./static/")))

	log.Printf("WebSocket server starting on port %s", websocketPort)
	log.Printf("WebSocket endpoint: ws://localhost%s/ws", websocketPort)
	log.Printf("Health check: http://localhost%s/health", websocketPort)
	log.Printf("Status endpoint: http://localhost%s/status", websocketPort)

	// Start server in a goroutine
	go func() {
		if err := http.ListenAndServe(websocketPort, nil); err != nil {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shutdown
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)

	log.Println("WebSocket server is running. Press Ctrl+C to stop.")
	<-c

	log.Println("Shutting down WebSocket server...")
}