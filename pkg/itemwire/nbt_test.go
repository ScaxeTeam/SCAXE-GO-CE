package itemwire

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

func TestPENBTLittleEndianGolden(t *testing.T) {
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewIntTag("i", 0x01020304))
	root.Set(nbt.NewStringTag("s", "A\x00中"))

	got, err := EncodePENBT(root)
	if err != nil {
		t.Fatalf("EncodePENBT() error = %v", err)
	}
	want := []byte{
		nbt.TagCompound, 0x00, 0x00,
		nbt.TagInt, 0x01, 0x00, 'i', 0x04, 0x03, 0x02, 0x01,
		nbt.TagString, 0x01, 0x00, 's', 0x05, 0x00, 'A', 0x00, 0xe4, 0xb8, 0xad,
		nbt.TagEnd,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("EncodePENBT() = % x, want Android 0.14.3 little-endian golden % x", got, want)
	}

	decoded, err := DecodePENBT(got)
	if err != nil {
		t.Fatalf("DecodePENBT() error = %v", err)
	}
	requireItemwireNBTEqual(t, decoded, root)
}

func TestDecodePENBTNormalizesAndroidItemRootTag(t *testing.T) {
	root := nbt.NewCompoundTag("tag")
	display := nbt.NewCompoundTag("display")
	display.Set(nbt.NewStringTag("Name", "Diamond SwordX"))
	root.Set(display)
	root.Set(nbt.NewIntTag("RepairCost", 1))

	wire, err := nbt.EncodeCompound(root, peNBTOptions)
	if err != nil {
		t.Fatalf("encode Android named-root fixture error = %v", err)
	}
	wantPrefix := []byte{nbt.TagCompound, 0x03, 0x00, 't', 'a', 'g'}
	if !bytes.HasPrefix(wire, wantPrefix) {
		t.Fatalf("named-root fixture prefix = % x, want % x", wire[:len(wantPrefix)], wantPrefix)
	}

	decoded, err := DecodePENBT(wire)
	if err != nil {
		t.Fatalf("DecodePENBT(named root tag) error = %v", err)
	}
	if decoded.Name() != "" {
		t.Fatalf("normalized Android item root name = %q, want empty", decoded.Name())
	}
	if got := decoded.GetCompound("display").GetString("Name"); got != "Diamond SwordX" {
		t.Fatalf("normalized custom name = %q, want Diamond SwordX", got)
	}
	if got := decoded.GetInt("RepairCost"); got != 1 {
		t.Fatalf("normalized RepairCost = %d, want 1", got)
	}

	canonical, err := EncodePENBT(decoded)
	if err != nil {
		t.Fatalf("EncodePENBT(normalized root) error = %v", err)
	}
	if !bytes.HasPrefix(canonical, []byte{nbt.TagCompound, 0x00, 0x00}) {
		t.Fatalf("canonical Android item root prefix = % x, want empty root name", canonical[:3])
	}
}

func TestDecodePENBTRejectsUnknownNamedItemRoot(t *testing.T) {
	root := nbt.NewCompoundTag("other")
	wire, err := nbt.EncodeCompound(root, peNBTOptions)
	if err != nil {
		t.Fatalf("encode unknown named-root fixture error = %v", err)
	}

	_, err = DecodePENBT(wire)
	requireItemwireError(t, err, `must be empty or "tag"`)
}

func TestDecodeJENBTStillRejectsNamedItemRoot(t *testing.T) {
	root := nbt.NewCompoundTag("tag")
	raw, err := nbt.EncodeCompound(root, jeNBTOptions)
	if err != nil {
		t.Fatalf("encode JE named-root fixture error = %v", err)
	}

	_, err = DecodeJENBT(gzipItemwireFixture(t, raw))
	requireItemwireError(t, err, "JE 1.7.10 item NBT root name must be empty")
}

func TestPENBTByteLimitBoundary(t *testing.T) {
	probe := nbt.NewCompoundTag("")
	probe.Set(nbt.NewByteArrayTag("x", nil))
	probeBytes, err := EncodePENBT(probe)
	if err != nil {
		t.Fatalf("EncodePENBT(empty byte array) error = %v", err)
	}

	payloadBytes := MaxPENBTBytes - len(probeBytes)
	if payloadBytes <= 0 {
		t.Fatalf("calculated PE payload boundary = %d", payloadBytes)
	}
	exact := nbt.NewCompoundTag("")
	exact.Set(nbt.NewByteArrayTag("x", make([]byte, payloadBytes)))

	encoded, err := EncodePENBT(exact)
	if err != nil {
		t.Fatalf("EncodePENBT(%d-byte boundary) error = %v", MaxPENBTBytes, err)
	}
	if len(encoded) != MaxPENBTBytes {
		t.Fatalf("EncodePENBT() length = %d, want %d", len(encoded), MaxPENBTBytes)
	}
	decoded, err := DecodePENBT(encoded)
	if err != nil {
		t.Fatalf("DecodePENBT(%d-byte boundary) error = %v", MaxPENBTBytes, err)
	}
	if got := len(decoded.GetByteArray("x")); got != payloadBytes {
		t.Fatalf("decoded byte array length = %d, want %d", got, payloadBytes)
	}

	tooLarge := nbt.NewCompoundTag("")
	tooLarge.Set(nbt.NewByteArrayTag("x", make([]byte, payloadBytes+1)))
	_, err = EncodePENBT(tooLarge)
	requireItemwireError(t, err, "byte limit")

	oversizedWire := append(append([]byte(nil), encoded...), 0)
	_, err = DecodePENBT(oversizedWire)
	requireItemwireError(t, err, "too large")
}

func TestPENBTStringLimitBoundary(t *testing.T) {
	exactValue := strings.Repeat("x", peNBTOptions.MaxStringBytes)
	exact := nbt.NewCompoundTag("")
	exact.Set(nbt.NewStringTag("s", exactValue))

	encoded, err := EncodePENBT(exact)
	if err != nil {
		t.Fatalf("EncodePENBT(%d-byte string) error = %v", peNBTOptions.MaxStringBytes, err)
	}
	decoded, err := DecodePENBT(encoded)
	if err != nil {
		t.Fatalf("DecodePENBT(%d-byte string) error = %v", peNBTOptions.MaxStringBytes, err)
	}
	if got := decoded.GetString("s"); got != exactValue {
		t.Fatalf("decoded boundary string length = %d, want %d", len(got), len(exactValue))
	}

	tooLongValue := strings.Repeat("x", peNBTOptions.MaxStringBytes+1)
	tooLong := nbt.NewCompoundTag("")
	tooLong.Set(nbt.NewStringTag("s", tooLongValue))
	_, err = EncodePENBT(tooLong)
	requireItemwireError(t, err, "string is too large")

	permissive := peNBTOptions
	permissive.MaxStringBytes = 65535
	tooLongWire, err := nbt.EncodeCompound(tooLong, permissive)
	if err != nil {
		t.Fatalf("encode over-boundary fixture error = %v", err)
	}
	_, err = DecodePENBT(tooLongWire)
	requireItemwireError(t, err, "string is too large")
}

func TestJENBTBigEndianModifiedUTF8Golden(t *testing.T) {
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewIntTag("i", 0x01020304))
	root.Set(nbt.NewStringTag("s", "\x00😀"))

	compressed, err := EncodeJENBT(root)
	if err != nil {
		t.Fatalf("EncodeJENBT() error = %v", err)
	}
	raw := gunzipItemwireFixture(t, compressed)
	wantRaw := []byte{
		nbt.TagCompound, 0x00, 0x00,
		nbt.TagInt, 0x00, 0x01, 'i', 0x01, 0x02, 0x03, 0x04,
		nbt.TagString, 0x00, 0x01, 's', 0x00, 0x08,
		0xc0, 0x80,
		0xed, 0xa0, 0xbd,
		0xed, 0xb8, 0x80,
		nbt.TagEnd,
	}
	if !bytes.Equal(raw, wantRaw) {
		t.Fatalf("uncompressed JE NBT = % x, want big-endian Modified UTF-8 golden % x", raw, wantRaw)
	}

	decoded, err := DecodeJENBT(compressed)
	if err != nil {
		t.Fatalf("DecodeJENBT() error = %v", err)
	}
	requireItemwireNBTEqual(t, decoded, root)
}

func TestNBTDecodersRejectEveryTruncation(t *testing.T) {
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewStringTag("payload", "截断\x00😀"))

	peData, err := EncodePENBT(root)
	if err != nil {
		t.Fatalf("EncodePENBT() error = %v", err)
	}
	for cut := 0; cut < len(peData); cut++ {
		if _, err := DecodePENBT(peData[:cut]); err == nil {
			t.Fatalf("DecodePENBT() accepted payload truncated to %d of %d bytes", cut, len(peData))
		}
	}

	jeData, err := EncodeJENBT(root)
	if err != nil {
		t.Fatalf("EncodeJENBT() error = %v", err)
	}
	for cut := 0; cut < len(jeData); cut++ {
		if _, err := DecodeJENBT(jeData[:cut]); err == nil {
			t.Fatalf("DecodeJENBT() accepted payload truncated to %d of %d bytes", cut, len(jeData))
		}
	}
}

func TestDecodeJENBTRejectsExpandedPayloadOverLimit(t *testing.T) {
	expanded := make([]byte, MaxDecodedJENBTBytes+1)
	compressed := gzipItemwireFixture(t, expanded)
	if len(compressed) > MaxJENBTBytes {
		t.Fatalf("compressed bomb fixture length = %d, want <= %d", len(compressed), MaxJENBTBytes)
	}

	_, err := DecodeJENBT(compressed)
	requireItemwireError(t, err, "decompressed NBT exceeds limit")
}

func TestEncodeItemPENBTRawNBTCompatibility(t *testing.T) {
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewStringTag("legacy", "RawNBT"))
	root.Set(nbt.NewIntTag("value", 42))
	raw, err := EncodePENBT(root)
	if err != nil {
		t.Fatalf("EncodePENBT() error = %v", err)
	}

	it := item.NewItem(1, 0, 1)
	it.RawNBT = append([]byte(nil), raw...)
	originalRaw := append([]byte(nil), it.RawNBT...)
	got, err := EncodeItemPENBT(it)
	if err != nil {
		t.Fatalf("EncodeItemPENBT(RawNBT) error = %v", err)
	}
	decoded, err := DecodePENBT(got)
	if err != nil {
		t.Fatalf("DecodePENBT(EncodeItemPENBT()) error = %v", err)
	}
	requireItemwireNBTEqual(t, decoded, root)
	if !bytes.Equal(it.RawNBT, originalRaw) || it.NBTData != nil {
		t.Fatal("EncodeItemPENBT() mutated the legacy RawNBT item")
	}

	empty := item.NewItem(1, 0, 1)
	got, err = EncodeItemPENBT(empty)
	if err != nil {
		t.Fatalf("EncodeItemPENBT(no NBT) error = %v", err)
	}
	if got != nil {
		t.Fatalf("EncodeItemPENBT(no NBT) = % x, want nil", got)
	}

	ambiguous := it
	ambiguous.NBTData = root.Clone().(*nbt.CompoundTag)
	_, err = EncodeItemPENBT(ambiguous)
	requireItemwireError(t, err, "both structured and raw NBT")

	malformed := item.NewItem(1, 0, 1)
	malformed.RawNBT = []byte{nbt.TagCompound, 0x00}
	_, err = EncodeItemPENBT(malformed)
	requireItemwireError(t, err, "decode Android 0.14 item NBT")
}

func TestJENBTGZIPPoolsAreConcurrentAndDeterministic(t *testing.T) {
	root := benchmarkTaggedItem().NBTData
	want, err := EncodeJENBT(root)
	if err != nil {
		t.Fatalf("EncodeJENBT() baseline error = %v", err)
	}

	const workers = 24
	const rounds = 100
	start := make(chan struct{})
	errs := make(chan error, workers)
	var group sync.WaitGroup
	group.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer group.Done()
			<-start
			for round := 0; round < rounds; round++ {
				encoded, err := EncodeJENBT(root)
				if err != nil {
					errs <- fmt.Errorf("worker %d round %d encode: %w", worker, round, err)
					return
				}
				if !bytes.Equal(encoded, want) {
					errs <- fmt.Errorf("worker %d round %d produced non-deterministic GZIP", worker, round)
					return
				}
				decoded, err := DecodeJENBT(encoded)
				if err != nil {
					errs <- fmt.Errorf("worker %d round %d decode: %w", worker, round, err)
					return
				}
				if !nbt.Equal(decoded, root) {
					errs <- fmt.Errorf("worker %d round %d changed NBT semantics", worker, round)
					return
				}
			}
		}(worker)
	}
	close(start)
	group.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func gzipItemwireFixture(t *testing.T, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	writer := gzip.NewWriter(&out)
	if _, err := writer.Write(data); err != nil {
		t.Fatalf("gzip fixture write error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("gzip fixture close error = %v", err)
	}
	return out.Bytes()
}

func gunzipItemwireFixture(t *testing.T, data []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open gzip fixture error = %v", err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read gzip fixture error = %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close gzip fixture error = %v", err)
	}
	return raw
}

func requireItemwireNBTEqual(t *testing.T, got, want nbt.Tag) {
	t.Helper()
	if !nbt.Equal(got, want) {
		t.Fatalf("NBT trees differ:\n got: %v\nwant: %v", got, want)
	}
}

func requireItemwireError(t *testing.T, err error, contains string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", contains)
	}
	if !strings.Contains(err.Error(), contains) {
		t.Fatalf("error = %q, want substring %q", err, contains)
	}
}
