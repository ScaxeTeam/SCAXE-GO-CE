package nbt

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

func testCodecOptions(endian Endianness, encoding StringEncoding) CodecOptions {
	return CodecOptions{
		Endian:         endian,
		StringEncoding: encoding,
		MaxBytes:       1 << 20,
		MaxDepth:       16,
		MaxTags:        256,
		MaxStringBytes: math.MaxUint16,
	}
}

func requireCodecError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", want)
	}
	if want != "" && !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want substring %q", err, want)
	}
}

func requireCompoundRoundTrip(t *testing.T, root *CompoundTag, options CodecOptions) ([]byte, *CompoundTag) {
	t.Helper()
	encoded, err := EncodeCompound(root, options)
	if err != nil {
		t.Fatalf("EncodeCompound() error = %v", err)
	}
	decoded, err := DecodeCompound(encoded, options)
	if err != nil {
		t.Fatalf("DecodeCompound() error = %v", err)
	}
	if !Equal(root, decoded) {
		t.Fatalf("round-trip value mismatch:\noriginal: %s\ndecoded:  %s", root, decoded)
	}
	return encoded, decoded
}

func allTagTypesCompound() *CompoundTag {
	root := NewCompoundTag("根😀")
	root.Set(NewByteTag("byte", -7))
	root.Set(NewShortTag("short", -1234))
	root.Set(NewIntTag("int", -12345678))
	root.Set(NewLongTag("long", -1234567890123456789))
	root.Set(NewFloatTag("float", 12.5))
	root.Set(NewDoubleTag("double", -9876.25))
	root.Set(NewByteArrayTag("bytes", []byte{0x00, 0x7f, 0x80, 0xff}))
	root.Set(NewStringTag("string", "生存斧\x00😀"))

	list := NewListTag("list", TagInt)
	list.Add(NewIntTag("ignored-name-1", 11))
	list.Add(NewIntTag("ignored-name-2", -22))
	root.Set(list)

	compound := NewCompoundTag("compound")
	compound.Set(NewStringTag("child", "值"))
	root.Set(compound)
	root.Set(NewIntArrayTag("ints", []int32{math.MinInt32, 0, math.MaxInt32}))
	return root
}

func TestCodecRoundTripAllTagTypes(t *testing.T) {
	tests := []struct {
		name     string
		endian   Endianness
		encoding StringEncoding
	}{
		{name: "PE little-endian UTF-8", endian: LittleEndian, encoding: StringUTF8},
		{name: "JE big-endian Modified UTF-8", endian: BigEndian, encoding: StringModifiedUTF8},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := allTagTypesCompound()
			_, decoded := requireCompoundRoundTrip(t, root, testCodecOptions(test.endian, test.encoding))
			if decoded.Name() != root.Name() {
				t.Fatalf("root name = %q, want %q", decoded.Name(), root.Name())
			}

			wantTypes := map[string]byte{
				"byte":     TagByte,
				"short":    TagShort,
				"int":      TagInt,
				"long":     TagLong,
				"float":    TagFloat,
				"double":   TagDouble,
				"bytes":    TagByteArray,
				"string":   TagString,
				"list":     TagList,
				"compound": TagCompound,
				"ints":     TagIntArray,
			}
			for name, wantType := range wantTypes {
				tag := decoded.Get(name)
				if tag == nil {
					t.Fatalf("decoded tag %q is missing", name)
				}
				if tag.Type() != wantType {
					t.Fatalf("decoded tag %q type = %d, want %d", name, tag.Type(), wantType)
				}
			}
		})
	}
}

func TestCodecLittleEndianUTF8WireBytes(t *testing.T) {
	root := NewCompoundTag("")
	root.Set(NewStringTag("s", "中\x00😀"))

	got, _ := requireCompoundRoundTrip(t, root, testCodecOptions(LittleEndian, StringUTF8))
	want := []byte{
		TagCompound, 0x00, 0x00,
		TagString, 0x01, 0x00, 's',
		0x08, 0x00,
		0xe4, 0xb8, 0xad,
		0x00,
		0xf0, 0x9f, 0x98, 0x80,
		TagEnd,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("little-endian UTF-8 bytes = % x, want % x", got, want)
	}
}

func TestCodecBigEndianModifiedUTF8WireBytes(t *testing.T) {
	root := NewCompoundTag("")
	root.Set(NewStringTag("s", "中\x00😀"))

	got, _ := requireCompoundRoundTrip(t, root, testCodecOptions(BigEndian, StringModifiedUTF8))
	want := []byte{
		TagCompound, 0x00, 0x00,
		TagString, 0x00, 0x01, 's',
		0x00, 0x0b,
		0xe4, 0xb8, 0xad,
		0xc0, 0x80,
		0xed, 0xa0, 0xbd,
		0xed, 0xb8, 0x80,
		TagEnd,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("big-endian Modified UTF-8 bytes = % x, want % x", got, want)
	}
}

func TestCodecDeterministicCompoundOrder(t *testing.T) {
	first := NewCompoundTag("")
	first.Set(NewIntTag("中", 3))
	first.Set(NewIntTag("z", 2))
	first.Set(NewIntTag("a", 1))

	second := NewCompoundTag("")
	second.Set(NewIntTag("a", 1))
	second.Set(NewIntTag("中", 3))
	second.Set(NewIntTag("z", 2))

	options := testCodecOptions(LittleEndian, StringUTF8)
	firstBytes, firstDecoded := requireCompoundRoundTrip(t, first, options)
	secondBytes, secondDecoded := requireCompoundRoundTrip(t, second, options)
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Fatalf("deterministic encodings differ:\nfirst:  % x\nsecond: % x", firstBytes, secondBytes)
	}
	if !Equal(firstDecoded, secondDecoded) {
		t.Fatal("compounds with the same key/value pairs should be semantically equal")
	}

	tags := firstDecoded.Tags()
	wantOrder := []string{"a", "z", "中"}
	if len(tags) != len(wantOrder) {
		t.Fatalf("decoded tag count = %d, want %d", len(tags), len(wantOrder))
	}
	for index, want := range wantOrder {
		if tags[index].Name() != want {
			t.Fatalf("decoded tag %d name = %q, want %q", index, tags[index].Name(), want)
		}
	}
}

func TestEqualSemanticValues(t *testing.T) {
	if !Equal(nil, nil) {
		t.Fatal("nil should equal nil")
	}
	if Equal(nil, NewCompoundTag("")) {
		t.Fatal("nil NBT must not equal an empty CompoundTag")
	}

	left := NewCompoundTag("left-root-name")
	left.Set(NewIntTag("number", 7))
	leftList := NewListTag("list", TagString)
	leftList.Add(NewStringTag("left-element-name", "one"))
	left.Set(leftList)

	right := NewCompoundTag("right-root-name")
	rightList := NewListTag("list", TagString)
	rightList.Add(NewStringTag("right-element-name", "one"))
	right.Set(rightList)
	right.Set(NewIntTag("number", 7))

	if !Equal(left, right) {
		t.Fatal("root name, compound insertion order and list element names must not affect equality")
	}
	if Equal(NewByteTag("", 1), NewShortTag("", 1)) {
		t.Fatal("different primitive tag types must not compare equal")
	}

	reordered := NewListTag("list", TagString)
	reordered.Add(NewStringTag("", "two"))
	if Equal(leftList, reordered) {
		t.Fatal("different list values must not compare equal")
	}

	if !Equal(NewByteArrayTag("", []byte{0, 1, 2}), NewByteArrayTag("", []byte{0, 1, 2})) {
		t.Fatal("equal byte arrays should compare equal")
	}
	if Equal(NewIntArrayTag("", []int32{1, 2}), NewIntArrayTag("", []int32{2, 1})) {
		t.Fatal("int array order must affect equality")
	}
}

func TestEqualDetectsDifferencesForEveryTagType(t *testing.T) {
	compoundA := NewCompoundTag("")
	compoundA.Set(NewIntTag("x", 1))
	compoundB := NewCompoundTag("")
	compoundB.Set(NewIntTag("x", 2))

	listA := NewListTag("", TagInt)
	listA.Add(NewIntTag("", 1))
	listB := NewListTag("", TagInt)
	listB.Add(NewIntTag("", 2))

	tests := []struct {
		name      string
		equalA    Tag
		equalB    Tag
		different Tag
	}{
		{name: "Byte", equalA: NewByteTag("", 1), equalB: NewByteTag("ignored", 1), different: NewByteTag("", 2)},
		{name: "Short", equalA: NewShortTag("", 1), equalB: NewShortTag("ignored", 1), different: NewShortTag("", 2)},
		{name: "Int", equalA: NewIntTag("", 1), equalB: NewIntTag("ignored", 1), different: NewIntTag("", 2)},
		{name: "Long", equalA: NewLongTag("", 1), equalB: NewLongTag("ignored", 1), different: NewLongTag("", 2)},
		{name: "Float", equalA: NewFloatTag("", 1), equalB: NewFloatTag("ignored", 1), different: NewFloatTag("", 2)},
		{name: "Double", equalA: NewDoubleTag("", 1), equalB: NewDoubleTag("ignored", 1), different: NewDoubleTag("", 2)},
		{name: "ByteArray", equalA: NewByteArrayTag("", []byte{1}), equalB: NewByteArrayTag("ignored", []byte{1}), different: NewByteArrayTag("", []byte{2})},
		{name: "String", equalA: NewStringTag("", "a"), equalB: NewStringTag("ignored", "a"), different: NewStringTag("", "b")},
		{name: "List", equalA: listA, equalB: listA.Clone(), different: listB},
		{name: "Compound", equalA: compoundA, equalB: compoundA.Clone(), different: compoundB},
		{name: "IntArray", equalA: NewIntArrayTag("", []int32{1}), equalB: NewIntArrayTag("ignored", []int32{1}), different: NewIntArrayTag("", []int32{2})},
	}

	if !Equal(NewEndTag(), NewEndTag()) {
		t.Fatal("EndTag should equal EndTag")
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !Equal(test.equalA, test.equalB) {
				t.Fatalf("equal %s tags were reported unequal", test.name)
			}
			if Equal(test.equalA, test.different) {
				t.Fatalf("different %s tags were reported equal", test.name)
			}
		})
	}
}

func TestEqualFloatUsesJEValueSemantics(t *testing.T) {
	positiveZero32 := NewFloatTag("", 0)
	negativeZero32 := NewFloatTag("", math.Float32frombits(1<<31))
	if !Equal(positiveZero32, negativeZero32) {
		t.Fatal("JE FloatTag equality treats +0 and -0 as equal")
	}

	nan32 := NewFloatTag("", math.Float32frombits(0x7fc00001))
	if Equal(nan32, NewFloatTag("", math.Float32frombits(0x7fc00001))) {
		t.Fatal("JE FloatTag equality treats NaN as unequal")
	}

	positiveZero64 := NewDoubleTag("", 0)
	negativeZero64 := NewDoubleTag("", math.Float64frombits(1<<63))
	if !Equal(positiveZero64, negativeZero64) {
		t.Fatal("JE DoubleTag equality treats +0 and -0 as equal")
	}

	nan64 := NewDoubleTag("", math.Float64frombits(0x7ff8000000000001))
	if Equal(nan64, NewDoubleTag("", math.Float64frombits(0x7ff8000000000001))) {
		t.Fatal("JE DoubleTag equality treats NaN as unequal")
	}
}

func TestEqualNullEmptyCompoundAndEmptyListType(t *testing.T) {
	emptyA := NewCompoundTag("a")
	emptyB := NewCompoundTag("b")
	if !Equal(emptyA, emptyB) {
		t.Fatal("empty compounds should be equal regardless of root name")
	}
	if Equal(nil, emptyA) {
		t.Fatal("nil and empty compound must remain distinct")
	}

	emptyIntList := NewListTag("", TagInt)
	anotherEmptyIntList := NewListTag("ignored", TagInt)
	emptyByteList := NewListTag("", TagByte)
	if !Equal(emptyIntList, anotherEmptyIntList) {
		t.Fatal("empty lists with the same declared type should be equal")
	}
	if Equal(emptyIntList, emptyByteList) {
		t.Fatal("empty list declared element type must affect equality")
	}

	options := testCodecOptions(LittleEndian, StringUTF8)
	root := NewCompoundTag("")
	root.Set(emptyIntList)
	_, decoded := requireCompoundRoundTrip(t, root, options)
	if got := decoded.GetList(""); got == nil || got.TagType() != TagInt || got.Len() != 0 {
		t.Fatalf("decoded empty list = %#v, want empty TagInt list", got)
	}
}

func TestCodecEmptyCompoundAndNilRoot(t *testing.T) {
	options := testCodecOptions(LittleEndian, StringUTF8)
	encoded, decoded := requireCompoundRoundTrip(t, NewCompoundTag(""), options)
	if want := []byte{TagCompound, 0x00, 0x00, TagEnd}; !bytes.Equal(encoded, want) {
		t.Fatalf("empty compound bytes = % x, want % x", encoded, want)
	}
	if decoded.Count() != 0 {
		t.Fatalf("decoded empty compound count = %d, want 0", decoded.Count())
	}
	_, err := EncodeCompound(nil, options)
	requireCodecError(t, err, "root is nil")
}

func TestCodecRejectsUnknownTypes(t *testing.T) {
	options := testCodecOptions(BigEndian, StringUTF8)

	_, err := DecodeCompound([]byte{12, 0x00, 0x00}, options)
	requireCodecError(t, err, "unknown NBT tag type")

	unknownListType := []byte{
		TagCompound, 0x00, 0x00,
		TagList, 0x00, 0x01, 'x',
		12, 0x00, 0x00, 0x00, 0x00,
		TagEnd,
	}
	_, err = DecodeCompound(unknownListType, options)
	requireCodecError(t, err, "unknown NBT list element type")
}

func TestCodecRequiresCompoundRoot(t *testing.T) {
	options := testCodecOptions(BigEndian, StringUTF8)
	tests := []struct {
		name string
		data []byte
	}{
		{name: "End root", data: []byte{TagEnd}},
		{name: "primitive root", data: []byte{TagByte, 0x00, 0x00, 0x01}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := DecodeCompound(test.data, options)
			requireCodecError(t, err, "root must be CompoundTag")
		})
	}
}

func TestCodecRejectsDuplicateCompoundKey(t *testing.T) {
	data := []byte{
		TagCompound, 0x00, 0x00,
		TagByte, 0x01, 0x00, 'x', 0x01,
		TagByte, 0x01, 0x00, 'x', 0x02,
		TagEnd,
	}
	_, err := DecodeCompound(data, testCodecOptions(LittleEndian, StringUTF8))
	requireCodecError(t, err, "duplicate NBT compound key")
}

func TestCodecRejectsNegativeCollectionLengths(t *testing.T) {
	tests := []struct {
		name     string
		tagType  byte
		typeTail []byte
		want     string
	}{
		{name: "byte array", tagType: TagByteArray, want: "negative NBT byte array length"},
		{name: "int array", tagType: TagIntArray, want: "negative NBT int array length"},
		{name: "list", tagType: TagList, typeTail: []byte{TagByte}, want: "negative NBT list length"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := []byte{
				TagCompound, 0x00, 0x00,
				test.tagType, 0x00, 0x01, 'x',
			}
			data = append(data, test.typeTail...)
			data = append(data, 0xff, 0xff, 0xff, 0xff, TagEnd)
			_, err := DecodeCompound(data, testCodecOptions(BigEndian, StringUTF8))
			requireCodecError(t, err, test.want)
		})
	}
}

func TestCodecRejectsNonEmptyEndList(t *testing.T) {
	data := []byte{
		TagCompound, 0x00, 0x00,
		TagList, 0x00, 0x01, 'x',
		TagEnd, 0x00, 0x00, 0x00, 0x01,
		TagEnd,
	}
	options := testCodecOptions(BigEndian, StringUTF8)
	_, err := DecodeCompound(data, options)
	requireCodecError(t, err, "list with End elements must be empty")

	root := NewCompoundTag("")
	list := NewListTag("x", TagEnd)
	list.Add(NewEndTag())
	root.Set(list)
	_, err = EncodeCompound(root, options)
	requireCodecError(t, err, "list with End elements must be empty")
}

func TestCodecRejectsMismatchedListElementType(t *testing.T) {
	root := NewCompoundTag("")
	list := NewListTag("x", TagInt)
	list.Add(NewByteTag("", 1))
	root.Set(list)

	_, err := EncodeCompound(root, testCodecOptions(LittleEndian, StringUTF8))
	requireCodecError(t, err, "has type 1, want 3")
}

func TestCodecRejectsNilAndEndChildren(t *testing.T) {
	options := testCodecOptions(LittleEndian, StringUTF8)

	nilCompoundChild := NewCompoundTag("")
	nilCompoundChild.value["nil"] = nil
	nilCompoundChild.order = append(nilCompoundChild.order, "nil")
	_, err := EncodeCompound(nilCompoundChild, options)
	requireCodecError(t, err, "nil NBT compound tag")

	endCompoundChild := NewCompoundTag("")
	end := NewEndTag()
	end.SetName("end")
	endCompoundChild.Set(end)
	_, err = EncodeCompound(endCompoundChild, options)
	requireCodecError(t, err, "contains EndTag")

	nilListChild := NewCompoundTag("")
	list := NewListTag("list", TagInt)
	list.value = append(list.value, nil)
	nilListChild.Set(list)
	_, err = EncodeCompound(nilListChild, options)
	requireCodecError(t, err, "nil NBT list element")
}

func TestCodecRejectsTruncatedAndTrailingData(t *testing.T) {
	root := NewCompoundTag("")
	root.Set(NewStringTag("s", "payload"))
	options := testCodecOptions(LittleEndian, StringUTF8)
	valid, err := EncodeCompound(root, options)
	if err != nil {
		t.Fatalf("EncodeCompound() error = %v", err)
	}

	for cut := 0; cut < len(valid); cut++ {
		if _, err := DecodeCompound(valid[:cut], options); err == nil {
			t.Fatalf("DecodeCompound() accepted payload truncated to %d of %d bytes", cut, len(valid))
		}
	}

	withTrailing := append(append([]byte(nil), valid...), 0x00)
	_, err = DecodeCompound(withTrailing, options)
	requireCodecError(t, err, "trailing bytes")
}

func TestCodecLimits(t *testing.T) {
	root := NewCompoundTag("")
	root.Set(NewStringTag("s", "中文"))
	root.Set(NewByteTag("b", 1))
	generous := testCodecOptions(LittleEndian, StringUTF8)
	valid, err := EncodeCompound(root, generous)
	if err != nil {
		t.Fatalf("EncodeCompound() error = %v", err)
	}

	t.Run("byte limit", func(t *testing.T) {
		exact := generous
		exact.MaxBytes = len(valid)
		requireCompoundRoundTrip(t, root, exact)

		tooSmall := exact
		tooSmall.MaxBytes--
		_, err := EncodeCompound(root, tooSmall)
		requireCodecError(t, err, "exceeds byte limit")
		_, err = DecodeCompound(valid, tooSmall)
		requireCodecError(t, err, "payload is too large")
	})

	t.Run("string limit", func(t *testing.T) {
		tooSmall := generous
		tooSmall.MaxStringBytes = 5
		_, err := EncodeCompound(root, tooSmall)
		requireCodecError(t, err, "string is too large")
		_, err = DecodeCompound(valid, tooSmall)
		requireCodecError(t, err, "string is too large")
	})

	t.Run("tag limit", func(t *testing.T) {
		tooSmall := generous
		tooSmall.MaxTags = 2
		_, err := EncodeCompound(root, tooSmall)
		requireCodecError(t, err, "tag count exceeds limit")
		_, err = DecodeCompound(valid, tooSmall)
		requireCodecError(t, err, "tag count exceeds limit")

		emptyOnly := tooSmall
		emptyOnly.MaxTags = 1
		requireCompoundRoundTrip(t, NewCompoundTag(""), emptyOnly)
	})

	t.Run("list tag preflight", func(t *testing.T) {
		listRoot := NewCompoundTag("")
		list := NewListTag("list", TagByte)
		list.Add(NewByteTag("", 1))
		list.Add(NewByteTag("", 2))
		listRoot.Set(list)
		listBytes, err := EncodeCompound(listRoot, generous)
		if err != nil {
			t.Fatalf("EncodeCompound() error = %v", err)
		}

		tooSmall := generous
		tooSmall.MaxTags = 3
		_, err = EncodeCompound(listRoot, tooSmall)
		requireCodecError(t, err, "list length exceeds remaining tag limit")
		_, err = DecodeCompound(listBytes, tooSmall)
		requireCodecError(t, err, "list length exceeds remaining tag limit")
	})

	t.Run("depth limit", func(t *testing.T) {
		nestedRoot := NewCompoundTag("")
		nestedRoot.Set(NewCompoundTag("nested"))
		nestedBytes, err := EncodeCompound(nestedRoot, generous)
		if err != nil {
			t.Fatalf("EncodeCompound() error = %v", err)
		}

		rootOnly := generous
		rootOnly.MaxDepth = 0
		_, err = EncodeCompound(nestedRoot, rootOnly)
		requireCodecError(t, err, "container depth exceeds limit")
		_, err = DecodeCompound(nestedBytes, rootOnly)
		requireCodecError(t, err, "container depth exceeds limit")
		requireCompoundRoundTrip(t, NewCompoundTag(""), rootOnly)
	})
}

func TestCodecRejectsInvalidOptions(t *testing.T) {
	valid := testCodecOptions(LittleEndian, StringUTF8)
	tests := []struct {
		name   string
		mutate func(*CodecOptions)
		want   string
	}{
		{name: "endianness", mutate: func(o *CodecOptions) { o.Endian = Endianness(99) }, want: "endianness"},
		{name: "string encoding", mutate: func(o *CodecOptions) { o.StringEncoding = StringEncoding(99) }, want: "string encoding"},
		{name: "byte limit", mutate: func(o *CodecOptions) { o.MaxBytes = 0 }, want: "byte limit"},
		{name: "depth limit", mutate: func(o *CodecOptions) { o.MaxDepth = -1 }, want: "depth limit"},
		{name: "tag limit", mutate: func(o *CodecOptions) { o.MaxTags = 0 }, want: "tag limit"},
		{name: "string byte limit zero", mutate: func(o *CodecOptions) { o.MaxStringBytes = 0 }, want: "string byte limit"},
		{name: "string byte limit overflow", mutate: func(o *CodecOptions) { o.MaxStringBytes = math.MaxUint16 + 1 }, want: "string byte limit"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := valid
			test.mutate(&options)
			_, err := EncodeCompound(NewCompoundTag(""), options)
			requireCodecError(t, err, test.want)
			_, err = DecodeCompound([]byte{TagCompound, 0, 0, TagEnd}, options)
			requireCodecError(t, err, test.want)
		})
	}
}

func TestCodecRejectsInvalidUTF8(t *testing.T) {
	options := testCodecOptions(LittleEndian, StringUTF8)
	root := NewCompoundTag("")
	root.Set(NewStringTag("s", string([]byte{0xff})))
	_, err := EncodeCompound(root, options)
	requireCodecError(t, err, "not valid UTF-8")

	data := []byte{
		TagCompound, 0x00, 0x00,
		TagString, 0x01, 0x00, 's',
		0x01, 0x00, 0xff,
		TagEnd,
	}
	_, err = DecodeCompound(data, options)
	requireCodecError(t, err, "not valid UTF-8")
}

func TestCodecModifiedUTF8LimitUsesEncodedLength(t *testing.T) {
	root := NewCompoundTag("")
	root.Set(NewStringTag("s", "😀"))

	modified := testCodecOptions(BigEndian, StringModifiedUTF8)
	modified.MaxStringBytes = 5
	_, err := EncodeCompound(root, modified)
	requireCodecError(t, err, "6 > 5 bytes")

	generousModified := testCodecOptions(BigEndian, StringModifiedUTF8)
	data, err := EncodeCompound(root, generousModified)
	if err != nil {
		t.Fatalf("EncodeCompound() error = %v", err)
	}
	_, err = DecodeCompound(data, modified)
	requireCodecError(t, err, "6 > 5 bytes")

	plainUTF8 := testCodecOptions(LittleEndian, StringUTF8)
	plainUTF8.MaxStringBytes = 4
	requireCompoundRoundTrip(t, root, plainUTF8)
}
