package itemwire

import (
	"fmt"

	"github.com/scaxe/scaxe-go/pkg/item"
)

// PreparePEItem 验证物品的全部 Android 0.14.3 槽位字段，并返回已经编码好的
// 小端 NBT。调用方可直接写入结果，避免校验后再次遍历同一棵标签树。
func PreparePEItem(it item.Item) ([]byte, error) {
	if it.ID == 0 {
		if it.Count != 0 || it.Meta != 0 || it.HasNBT() {
			return nil, fmt.Errorf("Android 0.14.3 air item carries fields or NBT")
		}
		return nil, nil
	}
	if it.ID < 0 || it.ID > 511 {
		return nil, fmt.Errorf("Android 0.14.3 item id is out of range: %d", it.ID)
	}
	if it.Count <= 0 || it.Count > 255 {
		return nil, fmt.Errorf("Android 0.14.3 item count is out of range: %d", it.Count)
	}
	if it.Meta < 0 || it.Meta > 32767 {
		return nil, fmt.Errorf("Android 0.14.3 item meta is out of range: %d", it.Meta)
	}
	return EncodeItemPENBT(it)
}

// ValidatePEItem 证明物品可完整写入 Android 0.14.3 槽位，但不保留编码结果。
func ValidatePEItem(it item.Item) error {
	_, err := PreparePEItem(it)
	return err
}
