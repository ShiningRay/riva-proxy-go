class RivaWebSocketClient {
    constructor() {
        this.ws = null;
        this.isConnected = false;
        this.isStreaming = false;
        this.sessionId = null;
        this.mediaRecorder = null;
        this.audioContext = null;
        this.analyser = null;
        this.microphone = null;
        this.dataArray = null;
        
        this.initializeElements();
        this.attachEventListeners();
    }

    initializeElements() {
        this.elements = {
            status: document.getElementById('status'),
            wsUrl: document.getElementById('wsUrl'),
            languageCode: document.getElementById('languageCode'),
            sampleRate: document.getElementById('sampleRate'),
            encoding: document.getElementById('encoding'),
            interimResults: document.getElementById('interimResults'),
            wordTimeOffsets: document.getElementById('wordTimeOffsets'),
            automaticPunctuation: document.getElementById('automaticPunctuation'),
            connectBtn: document.getElementById('connectBtn'),
            disconnectBtn: document.getElementById('disconnectBtn'),
            startStreamBtn: document.getElementById('startStreamBtn'),
            stopStreamBtn: document.getElementById('stopStreamBtn'),
            recognizeBtn: document.getElementById('recognizeBtn'),
            clearBtn: document.getElementById('clearBtn'),
            results: document.getElementById('results'),
            volumeBar: document.getElementById('volumeBar'),
            volumeText: document.getElementById('volumeText')
        };
    }

    attachEventListeners() {
        this.elements.connectBtn.addEventListener('click', () => this.connect());
        this.elements.disconnectBtn.addEventListener('click', () => this.disconnect());
        this.elements.startStreamBtn.addEventListener('click', () => this.startStreaming());
        this.elements.stopStreamBtn.addEventListener('click', () => this.stopStreaming());
        this.elements.recognizeBtn.addEventListener('click', () => this.singleRecognition());
        this.elements.clearBtn.addEventListener('click', () => this.clearResults());
    }

    updateStatus(status, className) {
        this.elements.status.textContent = `Status: ${status}`;
        this.elements.status.className = `status ${className}`;
    }

    updateButtons() {
        this.elements.connectBtn.disabled = this.isConnected;
        this.elements.disconnectBtn.disabled = !this.isConnected;
        this.elements.startStreamBtn.disabled = !this.isConnected || this.isStreaming;
        this.elements.stopStreamBtn.disabled = !this.isConnected || !this.isStreaming;
        this.elements.recognizeBtn.disabled = !this.isConnected || this.isStreaming;
    }

    async connect() {
        try {
            const wsUrl = this.elements.wsUrl.value;
            this.ws = new WebSocket(wsUrl);

            this.ws.onopen = () => {
                this.isConnected = true;
                this.updateStatus('Connected', 'connected');
                this.updateButtons();
                this.addResult('Connected to WebSocket server', 'info');
                
                // Send configuration
                this.sendConfiguration();
            };

            this.ws.onmessage = (event) => {
                this.handleMessage(JSON.parse(event.data));
            };

            this.ws.onclose = () => {
                this.isConnected = false;
                this.isStreaming = false;
                this.updateStatus('Disconnected', 'disconnected');
                this.updateButtons();
                this.addResult('Disconnected from WebSocket server', 'info');
            };

            this.ws.onerror = (error) => {
                console.error('WebSocket error:', error);
                this.addResult(`WebSocket error: ${error.message || 'Unknown error'}`, 'error');
            };

        } catch (error) {
            console.error('Connection error:', error);
            this.addResult(`Connection error: ${error.message}`, 'error');
        }
    }

    disconnect() {
        if (this.ws) {
            this.ws.close();
        }
        this.stopAudioCapture();
    }

    sendConfiguration() {
        const config = {
            encoding: this.elements.encoding.value,
            sample_rate_hertz: parseInt(this.elements.sampleRate.value),
            language_code: this.elements.languageCode.value,
            max_alternatives: 3,
            enable_word_time_offsets: this.elements.wordTimeOffsets.checked,
            enable_automatic_punctuation: this.elements.automaticPunctuation.checked,
            interim_results: this.elements.interimResults.checked
        };

        this.sendMessage('config', config);
    }

    sendMessage(type, data) {
        if (this.ws && this.ws.readyState === WebSocket.OPEN) {
            const message = {
                type: type,
                data: data,
                timestamp: new Date().toISOString(),
                session_id: this.sessionId
            };
            this.ws.send(JSON.stringify(message));
        }
    }

    handleMessage(message) {
        console.log('Received message:', message);

        switch (message.type) {
            case 'response':
                this.handleRecognitionResponse(message.data);
                break;
            case 'error':
                this.handleError(message.data);
                break;
            case 'status':
                this.handleStatus(message.data);
                break;
            default:
                console.log('Unknown message type:', message.type);
        }

        if (message.session_id) {
            this.sessionId = message.session_id;
        }
    }

    handleRecognitionResponse(data) {
        if (data.results && Array.isArray(data.results)) {
            data.results.forEach(result => {
                if (result.alternatives && result.alternatives.length > 0) {
                    const transcript = result.alternatives[0].transcript;
                    const confidence = result.alternatives[0].confidence || 0;
                    const isFinal = result.is_final || data.is_final;
                    
                    this.addResult(
                        `${transcript} (confidence: ${(confidence * 100).toFixed(1)}%)`,
                        isFinal ? 'final' : 'interim'
                    );
                }
            });
        } else if (typeof data.results === 'string') {
            // Handle simple string response
            this.addResult(data.results, data.is_final ? 'final' : 'interim');
        }
    }

    handleError(error) {
        this.addResult(`Error: ${error.message || error}`, 'error');
    }

    handleStatus(status) {
        this.addResult(`Status: ${status.status} - ${status.message || ''}`, 'info');
    }

    async startStreaming() {
        try {
            await this.initializeAudioCapture();
            this.isStreaming = true;
            this.updateStatus('Streaming', 'streaming');
            this.updateButtons();
            this.sendMessage('start_stream', {});
            this.addResult('Started streaming audio...', 'info');
        } catch (error) {
            console.error('Error starting streaming:', error);
            this.addResult(`Error starting streaming: ${error.message}`, 'error');
        }
    }

    stopStreaming() {
        this.isStreaming = false;
        this.updateStatus('Connected', 'connected');
        this.updateButtons();
        this.sendMessage('stop_stream', {});
        this.stopAudioCapture();
        this.addResult('Stopped streaming audio', 'info');
    }

    async singleRecognition() {
        try {
            await this.initializeAudioCapture();
            this.addResult('Recording for single recognition...', 'info');
            
            // Record for 3 seconds
            setTimeout(() => {
                this.stopAudioCapture();
                this.addResult('Single recognition completed', 'info');
            }, 3000);
            
        } catch (error) {
            console.error('Error in single recognition:', error);
            this.addResult(`Error in single recognition: ${error.message}`, 'error');
        }
    }

    async initializeAudioCapture() {
        try {
            const stream = await navigator.mediaDevices.getUserMedia({ 
                audio: {
                    sampleRate: parseInt(this.elements.sampleRate.value),
                    channelCount: 1,
                    echoCancellation: true,
                    noiseSuppression: true
                } 
            });

            this.audioContext = new (window.AudioContext || window.webkitAudioContext)({
                sampleRate: parseInt(this.elements.sampleRate.value)
            });
            
            this.analyser = this.audioContext.createAnalyser();
            this.analyser.fftSize = 256;
            this.dataArray = new Uint8Array(this.analyser.frequencyBinCount);
            
            this.microphone = this.audioContext.createMediaStreamSource(stream);
            this.microphone.connect(this.analyser);

            // Start volume monitoring
            this.startVolumeMonitoring();

            // Setup MediaRecorder for audio data
            this.mediaRecorder = new MediaRecorder(stream, {
                mimeType: 'audio/webm;codecs=opus'
            });

            this.mediaRecorder.ondataavailable = (event) => {
                if (event.data.size > 0 && this.isStreaming) {
                    this.sendAudioData(event.data);
                }
            };

            this.mediaRecorder.start(100); // Send data every 100ms

        } catch (error) {
            throw new Error(`Failed to access microphone: ${error.message}`);
        }
    }

    startVolumeMonitoring() {
        const updateVolume = () => {
            if (this.analyser && this.dataArray) {
                this.analyser.getByteFrequencyData(this.dataArray);
                
                let sum = 0;
                for (let i = 0; i < this.dataArray.length; i++) {
                    sum += this.dataArray[i];
                }
                
                const average = sum / this.dataArray.length;
                const percentage = Math.min(100, (average / 255) * 100);
                
                this.elements.volumeBar.style.width = `${percentage}%`;
                this.elements.volumeText.textContent = `${Math.round(percentage)}%`;
            }
            
            if (this.audioContext && this.audioContext.state !== 'closed') {
                requestAnimationFrame(updateVolume);
            }
        };
        
        updateVolume();
    }

    async sendAudioData(audioBlob) {
        try {
            const arrayBuffer = await audioBlob.arrayBuffer();
            const uint8Array = new Uint8Array(arrayBuffer);
            
            // Convert to base64 for JSON transmission
            const base64Audio = btoa(String.fromCharCode.apply(null, uint8Array));
            
            this.sendMessage('audio_data', {
                data: base64Audio,
                format: 'webm'
            });
        } catch (error) {
            console.error('Error sending audio data:', error);
        }
    }

    stopAudioCapture() {
        if (this.mediaRecorder && this.mediaRecorder.state !== 'inactive') {
            this.mediaRecorder.stop();
        }
        
        if (this.audioContext && this.audioContext.state !== 'closed') {
            this.audioContext.close();
        }
        
        this.mediaRecorder = null;
        this.audioContext = null;
        this.analyser = null;
        this.microphone = null;
        this.dataArray = null;
    }

    addResult(text, type = 'info') {
        const resultDiv = document.createElement('div');
        resultDiv.className = `result-item ${type}`;
        
        const timestamp = document.createElement('div');
        timestamp.className = 'timestamp';
        timestamp.textContent = new Date().toLocaleTimeString();
        
        const content = document.createElement('div');
        content.textContent = text;
        
        resultDiv.appendChild(timestamp);
        resultDiv.appendChild(content);
        
        this.elements.results.appendChild(resultDiv);
        this.elements.results.scrollTop = this.elements.results.scrollHeight;
    }

    clearResults() {
        this.elements.results.innerHTML = 'Ready to start recognition...';
    }
}

// Initialize the client when the page loads
document.addEventListener('DOMContentLoaded', () => {
    window.rivaClient = new RivaWebSocketClient();
});