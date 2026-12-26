package inventory

import (
	"testing"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

func TestBaseInventoryOwnsItemNBTAtPublicBoundaries(t *testing.T) {
	inv := NewSimpleInventory("NBT ownership", 2)
	input := inventoryTaggedItem("original")
	if err := inv.SetItem(0, input); err != nil {
		t.Fatal(err)
	}

	input.SetCustomName("mutated input")
	requireInventoryItemName(t, inv.GetItem(0), "original")

	got := inv.GetItem(0)
	got.SetCustomName("mutated getter")
	requireInventoryItemName(t, inv.GetItem(0), "original")

	contents := inv.GetContents()
	fromContents := contents[0]
	fromContents.SetCustomName("mutated contents")
	contents[0] = fromContents
	requireInventoryItemName(t, inv.GetItem(0), "original")

	replacement := inventoryTaggedItem("replacement")
	inv.SetContents([]item.Item{replacement}, false)
	replacement.SetCustomName("mutated replacement")
	requireInventoryItemName(t, inv.GetItem(0), "replacement")
}

func TestBaseInventorySlotCallbackCannotMutateStoredNBT(t *testing.T) {
	inv := NewSimpleInventory("NBT callback ownership", 1)
	inv.OnSlotChangeFunc = func(_ int, changed item.Item) {
		changed.SetCustomName("callback mutation")
	}

	if err := inv.SetItem(0, inventoryTaggedItem("stored")); err != nil {
		t.Fatal(err)
	}
	requireInventoryItemName(t, inv.GetItem(0), "stored")
}

func inventoryTaggedItem(name string) item.Item {
	it := item.NewItem(item.DIAMOND_SWORD, 0, 1)
	root := nbt.NewCompoundTag("")
	display := nbt.NewCompoundTag("display")
	display.Set(nbt.NewStringTag("Name", name))
	root.Set(display)
	it.SetNBT(root)
	return it
}

func requireInventoryItemName(t *testing.T, it item.Item, want string) {
	t.Helper()
	if got := it.GetCustomName(); got != want {
		t.Fatalf("custom name = %q, want %q", got, want)
	}
}
