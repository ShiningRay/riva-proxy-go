# Riva WebSocket Client Example

这是一个完整的前端WebSocket客户端示例，用于连接到Riva WebSocket代理服务器进行语音识别。

## 功能特性

- 🎤 实时音频流式识别
- 🔊 单次音频识别
- 📊 音频音量可视化
- ⚙️ 可配置的识别参数
- 🌐 支持多种语言
- 📱 响应式Web界面

## 使用方法

### 1. 启动WebSocket服务器

首先确保WebSocket服务器正在运行：

```bash
cd riva-proxy-go
go run examples/websocket_server/main.go
```

服务器将在 `http://localhost:8080` 启动。

### 2. 打开客户端

在浏览器中打开 `index.html` 文件，或者通过HTTP服务器提供：

```bash
# 使用Python简单HTTP服务器
cd examples/websocket_client
python3 -m http.server 3000

# 然后在浏览器中访问 http://localhost:3000
```

### 3. 配置和连接

1. 确认WebSocket URL设置正确（默认：`ws://localhost:8080/ws`）
2. 选择语言、采样率、编码等参数
3. 点击"Connect"按钮连接到服务器

### 4. 开始识别

- **流式识别**：点击"Start Streaming"开始实时语音识别
- **单次识别**：点击"Single Recognition"进行一次性录音识别

## 配置选项

- **Language Code**: 识别语言（en-US, zh-CN等）
- **Sample Rate**: 音频采样率（16000, 22050, 44100, 48000 Hz）
- **Encoding**: 音频编码格式（LINEAR_PCM, FLAC等）
- **Interim Results**: 是否显示中间识别结果
- **Word Time Offsets**: 是否包含单词时间偏移
- **Automatic Punctuation**: 是否自动添加标点符号

## WebSocket消息格式

### 客户端发送的消息类型

1. **配置消息** (`config`)
```json
{
  "type": "config",
  "data": {
    "encoding": "LINEAR_PCM",
    "sample_rate_hertz": 16000,
    "language_code": "en-US",
    "interim_results": true
  }
}
```

2. **开始流式识别** (`start_stream`)
```json
{
  "type": "start_stream",
  "data": {}
}
```

3. **音频数据** (`audio_data`)
```json
{
  "type": "audio_data",
  "data": {
    "data": "base64_encoded_audio_data",
    "format": "webm"
  }
}
```

4. **停止流式识别** (`stop_stream`)
```json
{
  "type": "stop_stream",
  "data": {}
}
```

### 服务器响应的消息类型

1. **识别结果** (`response`)
```json
{
  "type": "response",
  "data": {
    "results": [...],
    "is_final": true
  }
}
```

2. **错误消息** (`error`)
```json
{
  "type": "error",
  "data": {
    "code": 500,
    "message": "Error description"
  }
}
```

3. **状态消息** (`status`)
```json
{
  "type": "status",
  "data": {
    "status": "connected",
    "connections": 1
  }
}
```

## 浏览器兼容性

- Chrome/Chromium 60+
- Firefox 55+
- Safari 11+
- Edge 79+

需要支持：
- WebSocket API
- MediaRecorder API
- Web Audio API
- getUserMedia API

## 故障排除

1. **无法连接到WebSocket服务器**
   - 确认服务器正在运行
   - 检查URL是否正确
   - 确认防火墙设置

2. **无法访问麦克风**
   - 确认浏览器权限设置
   - 使用HTTPS（某些浏览器要求）
   - 检查麦克风硬件

3. **音频质量问题**
   - 调整采样率设置
   - 检查麦克风质量
   - 确认网络连接稳定

## 开发说明

客户端使用原生JavaScript编写，无需额外依赖。主要组件：

- `RivaWebSocketClient`: 主要客户端类
- WebSocket连接管理
- 音频捕获和处理
- UI状态管理
- 消息协议处理