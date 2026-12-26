package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/scaxe/scaxe-go/pkg/logger"
)

func TestProtocolDebugLogsOmitStringContents(t *testing.T) {
	const (
		sentinel        = "DGN10_SECRET_CHAT_COMMAND"
		rawUUIDSentinel = "DGN10RAWUUIDTEST"
		numericSentinel = int64(9223372036854770007)
	)

	t.Chdir(t.TempDir())
	var output bytes.Buffer
	logger.Init(&output, false)
	logger.SetDebugPacket(true)
	if !logger.StartProxyCapture(time.Minute, 1<<20) {
		t.Fatal("无法启用有限协议 capture")
	}
	defer func() {
		logger.StopProxyCapture()
		logger.SetDebugPacket(false)
		logger.Close()
	}()

	loginData := NewBinaryStream()
	loginData.WriteString16("DGN10User")
	loginData.WriteInt(70)
	loginData.WriteInt(70)
	loginData.WriteLong(numericSentinel)
	loginData.WriteBytes(make([]byte, 16))
	loginData.WriteString16("127.0.0.1:19132")
	loginData.WriteString16(sentinel)
	loginData.WriteString16("Standard_Custom")
	loginData.WriteString16("skin-bytes")

	login := NewLoginPacket()
	if err := login.Decode(NewBinaryStreamFromBytes(loginData.Bytes())); err != nil {
		t.Fatalf("LoginPacket.Decode 失败：%v", err)
	}

	text := NewTextPacket()
	text.TextType = TextTypeChat
	text.SourceName = sentinel
	text.Message = "/login " + sentinel
	if err := text.Encode(NewBinaryStream()); err != nil {
		t.Fatalf("TextPacket.Encode 失败：%v", err)
	}

	disconnect := NewDisconnectPacket()
	disconnect.Message = sentinel
	if err := disconnect.Encode(NewBinaryStream()); err != nil {
		t.Fatalf("DisconnectPacket.Encode 失败：%v", err)
	}

	addPlayer := NewAddPlayerPacket()
	addPlayer.RawUUID = []byte(rawUUIDSentinel)
	addPlayer.Username = sentinel
	if err := addPlayer.Encode(NewBinaryStream()); err != nil {
		t.Fatalf("AddPlayerPacket.Encode 失败：%v", err)
	}

	playerList := NewPlayerListPacket()
	playerList.Type = PlayerListTypeAdd
	playerList.Entries = []PlayerListEntry{{
		UUID:     sentinel,
		Username: sentinel,
		SkinName: sentinel,
		SkinData: sentinel,
	}}
	if err := playerList.Encode(NewBinaryStream()); err != nil {
		t.Fatalf("PlayerListPacket.Encode 失败：%v", err)
	}

	generic := NewBinaryStream()
	generic.WriteString(sentinel)
	if _, err := NewBinaryStreamFromBytes(generic.Bytes()).ReadString(); err != nil {
		t.Fatalf("BinaryStream.ReadString 失败：%v", err)
	}

	logger.Close()
	logger.SetDebugPacket(false)
	logged := output.String()
	matches, err := filepath.Glob(filepath.Join("logs", "server_*.log"))
	if err != nil {
		t.Fatalf("查找日志失败：%v", err)
	}
	if len(matches) == 0 {
		t.Fatal("没有创建 server 日志，隐私断言无法成立")
	}
	for _, path := range matches {
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("读取日志 %s 失败：%v", path, readErr)
		}
		logged += string(data)
	}
	if !strings.Contains(logged, "[PACKET] LoginPacket.Decode start=true") {
		t.Fatalf("协议诊断路径没有执行：\n%s", logged)
	}

	numericBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(numericBytes, uint64(numericSentinel))
	for _, forbidden := range []string{
		sentinel,
		rawUUIDSentinel,
		strings.ToLower(hex.EncodeToString([]byte(sentinel))),
		strings.ToLower(hex.EncodeToString([]byte(rawUUIDSentinel))),
		strconv.FormatInt(numericSentinel, 10),
		strings.ToLower(hex.EncodeToString(numericBytes)),
	} {
		if strings.Contains(strings.ToLower(logged), strings.ToLower(forbidden)) {
			t.Fatalf("协议诊断日志泄漏敏感哨兵 %q：\n%s", forbidden, logged)
		}
	}
}
