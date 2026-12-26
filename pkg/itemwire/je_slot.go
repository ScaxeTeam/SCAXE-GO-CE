package itemwire

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/scaxe/scaxe-go/pkg/item"
)

// ReadJEItem 读取 JE 1.7.10 ItemStack，并把 NBT 转成 Android 0.14 语义。
// 物品 ID 映射仍由兼容层负责。
func ReadJEItem(reader io.Reader) (item.Item, error) {
	var id int16
	if err := binary.Read(reader, binary.BigEndian, &id); err != nil {
		return item.Item{}, err
	}
	if id == -1 {
		return item.Air(), nil
	}
	if id <= 0 {
		return item.Item{}, fmt.Errorf("invalid JE 1.7.10 item id: %d", id)
	}

	var count int8
	if err := binary.Read(reader, binary.BigEndian, &count); err != nil {
		return item.Item{}, err
	}
	if count <= 0 {
		return item.Item{}, fmt.Errorf("invalid JE 1.7.10 item count: %d", count)
	}

	var damage int16
	if err := binary.Read(reader, binary.BigEndian, &damage); err != nil {
		return item.Item{}, err
	}
	if damage < 0 {
		return item.Item{}, fmt.Errorf("invalid JE 1.7.10 item damage: %d", damage)
	}

	var nbtLength int16
	if err := binary.Read(reader, binary.BigEndian, &nbtLength); err != nil {
		return item.Item{}, err
	}
	if nbtLength == 0 || nbtLength < -1 {
		return item.Item{}, fmt.Errorf("invalid JE 1.7.10 NBT length: %d", nbtLength)
	}

	out := item.NewItem(int(id), int(damage), int(count))
	if nbtLength == -1 {
		return out, nil
	}
	compressed := make([]byte, int(nbtLength))
	if _, err := io.ReadFull(reader, compressed); err != nil {
		return item.Item{}, err
	}
	root, err := DecodeJENBT(compressed)
	if err != nil {
		return item.Item{}, err
	}
	root, err = canonicalizeJENBT(int(id), root)
	if err != nil {
		return item.Item{}, fmt.Errorf("canonicalize JE 1.7.10 item NBT: %w", err)
	}
	// JE 的解压预算大于 Android 单槽上限。必须在调用方提交库存镜像或
	// 实体可见状态之前，先证明转换后的树能完整写进 Android 0.14.3；
	// 否则 void 的 PE 发送接口只能事后丢包，内部状态会领先于客户端。
	if _, err := EncodePENBT(root); err != nil {
		return item.Item{}, fmt.Errorf("JE 1.7.10 item NBT is not representable on Android 0.14.3: %w", err)
	}
	// root 是本次解码独占的新树，直接转移所有权，避免 S30 的每个槽位再深拷贝一次。
	out.NBTData = root
	return out, nil
}

// WriteJEItem 写出 JE 1.7.10 ItemStack。输入 NBT 必须采用 Android 0.14
// 的内部语义；函数会在副本上转换，不修改调用方物品。
func WriteJEItem(writer io.Writer, it item.Item) error {
	var wire bytes.Buffer
	if it.ID == 0 {
		if it.Count != 0 || it.Meta != 0 || it.HasNBT() {
			return fmt.Errorf("JE 1.7.10 air item carries fields or NBT")
		}
		if err := binary.Write(&wire, binary.BigEndian, int16(-1)); err != nil {
			return err
		}
		_, err := writer.Write(wire.Bytes())
		return err
	}
	if err := validateItemFields(it, "JE 1.7.10"); err != nil {
		return err
	}

	root, err := canonicalTag(it)
	if err != nil {
		return fmt.Errorf("resolve item NBT: %w", err)
	}
	var compressed []byte
	if root != nil {
		root, err = prepareJENBT(it.ID, root)
		if err != nil {
			return fmt.Errorf("prepare JE 1.7.10 item NBT: %w", err)
		}
		compressed, err = EncodeJENBT(root)
		if err != nil {
			return err
		}
	}

	if err := binary.Write(&wire, binary.BigEndian, int16(it.ID)); err != nil {
		return err
	}
	if err := binary.Write(&wire, binary.BigEndian, int8(it.Count)); err != nil {
		return err
	}
	if err := binary.Write(&wire, binary.BigEndian, int16(it.Meta)); err != nil {
		return err
	}
	if compressed == nil {
		if err := binary.Write(&wire, binary.BigEndian, int16(-1)); err != nil {
			return err
		}
	} else {
		if err := binary.Write(&wire, binary.BigEndian, int16(len(compressed))); err != nil {
			return err
		}
		if _, err := wire.Write(compressed); err != nil {
			return err
		}
	}
	_, err = writer.Write(wire.Bytes())
	return err
}

// ValidateJEItem 验证采用 Android 内部语义的物品能否完整表示为 JE 1.7.10
// 槽位。它不修改物品，也不向网络写入；用于在状态提交前区分本地不兼容与
// 真正的连接写失败。
func ValidateJEItem(it item.Item) error {
	return WriteJEItem(io.Discard, it)
}

func validateItemFields(it item.Item, protocolName string) error {
	if it.ID <= 0 || it.ID > 32767 {
		return fmt.Errorf("%s item id is out of range: %d", protocolName, it.ID)
	}
	if it.Count <= 0 || it.Count > 127 {
		return fmt.Errorf("%s item count is out of range: %d", protocolName, it.Count)
	}
	if it.Meta < 0 || it.Meta > 32767 {
		return fmt.Errorf("%s item meta is out of range: %d", protocolName, it.Meta)
	}
	return nil
}
