// Package itemwire 负责 Android 0.14 与 JE 1.7.10 物品槽位中的 NBT 转换。
//
// 包内统一使用 Android 0.14 的语义：小端 NBT、普通 UTF-8、附魔键 ench，
// 并在 JE 边界显式转换 GZIP、大端、Modified UTF-8 及已知语义差异。
package itemwire

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

const (
	// MaxPENBTBytes 来自 Android 0.14.3 Item::readUserData 对长度的
	// unsigned-short 读取；65536 起发送端会回绕并破坏包边界。
	MaxPENBTBytes = 65535
	// MaxJENBTBytes 来自 JE 1.7.10 槽位有符号 short 的正数范围。
	MaxJENBTBytes = 32767
	// MaxDecodedJENBTBytes 取自 JE 1.7.10 NBTSizeTracker 的 2 MiB 安全预算。
	// 原版按估算分配量计费；Go 端额外采用更严格的解压字节硬上限，
	// 阻止压缩炸弹进入结构解析。
	MaxDecodedJENBTBytes = 2 * 1024 * 1024
	MaxNBTDepth          = 512
	MaxNBTTags           = 32767
)

var (
	peNBTOptions = nbt.CodecOptions{
		Endian:         nbt.LittleEndian,
		StringEncoding: nbt.StringUTF8,
		MaxBytes:       MaxPENBTBytes,
		MaxDepth:       MaxNBTDepth,
		MaxTags:        MaxNBTTags,
		// Android 0.14.3 对 32767 会少读一个字节，安全上限是 32766。
		MaxStringBytes: 32766,
	}
	jeNBTOptions = nbt.CodecOptions{
		Endian:         nbt.BigEndian,
		StringEncoding: nbt.StringModifiedUTF8,
		MaxBytes:       MaxDecodedJENBTBytes,
		MaxDepth:       MaxNBTDepth,
		MaxTags:        MaxNBTTags,
		MaxStringBytes: 65535,
	}
	jeGZIPWriterPool = sync.Pool{
		New: func() any {
			writer, err := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
			if err != nil {
				panic(err)
			}
			return writer
		},
	}
	jeGZIPReaderPool sync.Pool
)

// DecodePENBT 解码 Android 0.14 物品槽位中的原始小端 NBT。
func DecodePENBT(data []byte) (*nbt.CompoundTag, error) {
	root, err := nbt.DecodeCompound(data, peNBTOptions)
	if err != nil {
		return nil, fmt.Errorf("decode Android 0.14 item NBT: %w", err)
	}
	switch root.Name() {
	case "":
		return root, nil
	case "tag":
		// Android 0.14 Item::writeUserData 会写出 CompoundTag 的实际名称，
		// 铁砧本地结果使用 "tag"。内部模型仍统一为空根名；这里只改名称字段，
		// 不复制整棵 NBT，也不放宽其他命名根标签。
		root.SetName("")
		return root, nil
	default:
		return nil, fmt.Errorf(
			"Android 0.14 item NBT root name must be empty or %q, got %q",
			"tag",
			root.Name(),
		)
	}
}

// EncodePENBT 编码 Android 0.14 原始小端 NBT。
func EncodePENBT(root *nbt.CompoundTag) ([]byte, error) {
	if err := validateEmptyRoot(root); err != nil {
		return nil, err
	}
	data, err := nbt.EncodeCompound(root, peNBTOptions)
	if err != nil {
		return nil, fmt.Errorf("encode Android 0.14 item NBT: %w", err)
	}
	if len(data) > MaxPENBTBytes {
		return nil, fmt.Errorf("Android 0.14 item NBT exceeds wire limit: %d > %d", len(data), MaxPENBTBytes)
	}
	return data, nil
}

// EncodeItemPENBT 解析 Item 的兼容 RawNBT 表示，并统一写出 Android 0.14.3
// 的确定性小端 NBT。无 NBT 返回 nil。
func EncodeItemPENBT(it item.Item) ([]byte, error) {
	root, err := canonicalTag(it)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, nil
	}
	return EncodePENBT(root)
}

// DecodeJENBT 解码 JE 1.7.10 槽位中的 GZIP 大端 NBT。
func DecodeJENBT(compressed []byte) (*nbt.CompoundTag, error) {
	if len(compressed) == 0 || len(compressed) > MaxJENBTBytes {
		return nil, fmt.Errorf("invalid JE 1.7.10 compressed NBT length: %d", len(compressed))
	}
	compressedReader := bytes.NewReader(compressed)
	var reader *gzip.Reader
	if pooled := jeGZIPReaderPool.Get(); pooled != nil {
		reader = pooled.(*gzip.Reader)
		err := reader.Reset(compressedReader)
		if err != nil {
			return nil, fmt.Errorf("open JE 1.7.10 GZIP NBT: %w", err)
		}
	} else {
		var err error
		reader, err = gzip.NewReader(compressedReader)
		if err != nil {
			return nil, fmt.Errorf("open JE 1.7.10 GZIP NBT: %w", err)
		}
	}
	reader.Multistream(false)
	data, readErr := io.ReadAll(io.LimitReader(reader, MaxDecodedJENBTBytes+1))
	closeErr := reader.Close()
	jeGZIPReaderPool.Put(reader)
	if readErr != nil {
		return nil, fmt.Errorf("decompress JE 1.7.10 NBT: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close JE 1.7.10 GZIP NBT: %w", closeErr)
	}
	if len(data) > MaxDecodedJENBTBytes {
		return nil, fmt.Errorf("JE 1.7.10 decompressed NBT exceeds limit: %d > %d", len(data), MaxDecodedJENBTBytes)
	}
	root, err := nbt.DecodeCompound(data, jeNBTOptions)
	if err != nil {
		return nil, fmt.Errorf("decode JE 1.7.10 item NBT: %w", err)
	}
	if root.Name() != "" {
		return nil, fmt.Errorf("JE 1.7.10 item NBT root name must be empty, got %q", root.Name())
	}
	return root, nil
}

// EncodeJENBT 编码 JE 1.7.10 槽位使用的 GZIP 大端 NBT。
func EncodeJENBT(root *nbt.CompoundTag) ([]byte, error) {
	if err := validateEmptyRoot(root); err != nil {
		return nil, err
	}
	raw, err := nbt.EncodeCompound(root, jeNBTOptions)
	if err != nil {
		return nil, fmt.Errorf("encode JE 1.7.10 item NBT: %w", err)
	}

	var compressed bytes.Buffer
	writer := jeGZIPWriterPool.Get().(*gzip.Writer)
	writer.Reset(&compressed)
	defer func() {
		writer.Reset(io.Discard)
		jeGZIPWriterPool.Put(writer)
	}()
	// 固定头字段，令同一棵 NBT 在测试和构建间产生稳定输出。
	writer.Header = gzip.Header{ModTime: time.Unix(0, 0), OS: 255}
	if _, err := writer.Write(raw); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("compress JE 1.7.10 item NBT: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("finish JE 1.7.10 item NBT: %w", err)
	}
	if compressed.Len() > MaxJENBTBytes {
		return nil, fmt.Errorf("JE 1.7.10 compressed NBT exceeds wire limit: %d > %d", compressed.Len(), MaxJENBTBytes)
	}
	return append([]byte(nil), compressed.Bytes()...), nil
}

func cloneEmptyRoot(root *nbt.CompoundTag) (*nbt.CompoundTag, error) {
	if err := validateEmptyRoot(root); err != nil {
		return nil, err
	}
	clone := root.Clone().(*nbt.CompoundTag)
	clone.SetName("")
	return clone, nil
}

func validateEmptyRoot(root *nbt.CompoundTag) error {
	if root == nil {
		return fmt.Errorf("item NBT root is nil")
	}
	if root.Name() != "" {
		return fmt.Errorf("item NBT root name must be empty, got %q", root.Name())
	}
	return nil
}

func canonicalTag(it item.Item) (*nbt.CompoundTag, error) {
	switch {
	case it.NBTData != nil && len(it.RawNBT) != 0:
		return nil, fmt.Errorf("item has both structured and raw NBT")
	case it.NBTData != nil:
		if err := validateEmptyRoot(it.NBTData); err != nil {
			return nil, err
		}
		return it.NBTData, nil
	case len(it.RawNBT) != 0:
		return DecodePENBT(it.RawNBT)
	default:
		return nil, nil
	}
}
