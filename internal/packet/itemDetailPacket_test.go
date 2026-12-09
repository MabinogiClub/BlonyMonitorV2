package packet

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestParseItemDetailPacket(t *testing.T) {
	publicData := make([]byte, 80)
	binary.LittleEndian.PutUint32(publicData[0:], 5)
	binary.LittleEndian.PutUint32(publicData[4:], 2230031)
	binary.LittleEndian.PutUint32(publicData[8:], 0x112233)
	binary.LittleEndian.PutUint16(publicData[36:], 1)
	extendedData := make([]byte, 144)
	binary.LittleEndian.PutUint32(extendedData[0:], 53)
	binary.LittleEndian.PutUint32(extendedData[16:], 19120)
	binary.LittleEndian.PutUint32(extendedData[20:], 20000)
	binary.LittleEndian.PutUint32(extendedData[40:], 9)
	binary.LittleEndian.PutUint32(extendedData[44:], 3)
	msg := Message{
		NewMessageElemLong(99),
		NewMessageElemByte(2),
		NewMessageElemBin(publicData),
		NewMessageElemBin(extendedData),
		NewMessageElemString("QUAL:4:100;IMRC:4:4;IMRBV:f:8.8;MTWR:1:3;UPR1:s:20013,321,1,1000,1;OWNER:s:黑羊黯蚀;MDEF:f:9;MPROT:f:7;IMSIUV180:4:6;"),
		NewMessageElemByte(1),
		NewMessageElemBin(sampleOptionBlock(7, 15, 25, 2002002)),
	}

	details := ParseItemDetailPacket(msg)
	if len(details) != 1 {
		t.Fatalf("ParseItemDetailPacket() returned %d details, want 1", len(details))
	}
	detail := details[0]
	if detail.InstanceID != 99 || detail.Item.ItemId != 2230031 {
		t.Fatalf("unexpected identity: %#v", detail)
	}
	if detail.DurabilityMax == nil || *detail.DurabilityMax != 20 || detail.DurabilityValue < 19 || detail.DurabilityValue > 20 {
		t.Fatalf("durability not parsed from points: value=%v max=%v", detail.DurabilityValue, detail.DurabilityMax)
	}
	if detail.Defense == nil || *detail.Defense != 9 || detail.Protection == nil || *detail.Protection != 3 {
		t.Fatalf("defense/protection missing: %#v", detail)
	}
	if detail.OwnerName != "黑羊黯蚀" || len(detail.EgoEntries) != 1 || len(detail.ReforgeEntries) != 1 {
		t.Fatalf("attributes were not classified: %#v", detail)
	}
	if len(detail.Options) != 1 || len(detail.EnchantEntries) == 0 || detail.Options[0].OptionID != 2002002 {
		t.Fatalf("options were not parsed: %#v", detail)
	}
}

func TestParseItemDetailPacketVariantWithMidStringAndOverflow(t *testing.T) {
	publicData := make([]byte, 80)
	binary.LittleEndian.PutUint32(publicData[0:], 8)
	binary.LittleEndian.PutUint32(publicData[4:], 2210005)
	extendedData := make([]byte, 144)
	binary.LittleEndian.PutUint32(extendedData[16:], 20000)
	binary.LittleEndian.PutUint32(extendedData[20:], 20000)
	msg := Message{
		NewMessageElemLong(4503599627431010),
		NewMessageElemLong(22518913258883849),
		NewMessageElemByte(2),
		NewMessageElemBin(publicData),
		NewMessageElemString(""),
		NewMessageElemBin(extendedData),
		NewMessageElemString("OWNER:s:Veyr;MDEF:f:14;MPROT:f:11;IMRBV:f:16.8;"),
		NewMessageElemString("ATTMIN:2:40;"),
		NewMessageElemByte(0),
	}

	details := ParseItemDetailPacket(msg)
	if len(details) != 1 {
		t.Fatalf("ParseItemDetailPacket() returned %d details, want 1", len(details))
	}
	detail := details[0]
	if detail.InstanceID != 22518913258883849 || detail.Item.ItemId != 2210005 {
		t.Fatalf("unexpected identity: %#v", detail)
	}
	if detail.OwnerName != "Veyr" || detail.AttackMin == nil || *detail.AttackMin != 40 {
		t.Fatalf("overflow attributes were not merged: %#v", detail)
	}
	if detail.DurabilityMax == nil || *detail.DurabilityMax != 20 || detail.DurabilityValue != 20 {
		t.Fatalf("durability max missing: %#v", detail)
	}
}

func TestParseItemDetailPacketAcceptsR143PublicBlock(t *testing.T) {
	// Captured from 0x5bd4 after R143: public item blob grew from 80 to 84 bytes.
	publicData, err := hex.DecodeString("08000000d6b82100ff330000ffffffffffffffff000000002179b3002798f700ebe2fd0000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000ffff")
	if err != nil {
		t.Fatal(err)
	}
	extendedData := make([]byte, 144)
	binary.LittleEndian.PutUint32(extendedData[16:], 20000)
	binary.LittleEndian.PutUint32(extendedData[20:], 20000)
	details := ParseItemDetailPacket(Message{
		NewMessageElemLong(99),
		NewMessageElemByte(2),
		NewMessageElemBin(publicData),
		NewMessageElemBin(extendedData),
		NewMessageElemString("OWNER:s:Flandre;"),
	})
	if len(details) != 1 || details[0].Item.ItemId != 2210006 || details[0].Item.PocketType != 8 {
		t.Fatalf("details = %#v", details)
	}
}

func TestParseItemDetailPacketAcceptsR149ExtendedBlock(t *testing.T) {
	// Captured from 0x59e0 after R149: the extended item blob grew from 144
	// to 176 bytes.
	raw, err := hex.DecodeString("190004005000d4824b494d010207005406000000773f2300d0a09e00902d2e007c505f0000000000d1e2fb00b0c354005d4e700000000000000000000000000000000000000010000000000000000000000000000000000000000000000000000000ffff0700b035000000a086010010270000000000000e4e0000204e0000684200000000000000000000000000000a000000070000000000000000000004000000006451e8790000000000000000ffffffff000000000000000000000000000000000000000000000000174f01000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000600994d4445463a663a373b4d4b4e414d453a733a466c616e6472653b4d4b534c563a323a31383b4d50524f543a663a343b4d5457523a313a333b4e4d41433a313a333b4e4d5457523a623a747275653b4f574e45523a733a466c616e6472653b5155414c3a343a39303b53495f5052323a343a353b494d52433a343a353b494d5242543a313a343b494d5242563a663a31362e3739393939393b0006000100010e0700280000000000000000190000009900000000000000000000000a000000000000000a0000000000000007002800000000000000000000000010000a0000000000000000000a000000000000000e000000da59000c0700280000000000000000000000001000050000000000000000000a000000000000000e000000da5900090700280000000000000000000000001300030000000000000000000a000000000000000e000000db5900070700280000000000000000000000001300050000000000000000000a000000000000000a000000000000000700280100000000000000190000009900000000000000000000000a000000000000000a000000000000000700280100000000000000000000000300280000000000000000000a000000000000000a000000000000000700280100000000000000000000001300050000000000000000000a000000000000000e0000002c27000f07002801000000000000000000000005001e0000000000000000000a000000000000000e0000003127000f0700280100000000000000000000000b000f0000000000000000000a000000000000000e0000002427000a07002801000000000000000000000010000f0000000000000000000a000000000000000e0000001f27000f0700280700000000000000200000009b000400f9a70500000000000a000000000000000a000000499d41000700280700000000000000200000009b0014000a520100000000000a000000000000000a000000e90b20000700280700000000000000200000000a000b0000000000000000000a000000000000000a0000000100000004000000000000000001000100040010000000ac5cbc")
	if err != nil {
		t.Fatal(err)
	}
	msg, err := NewMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	details := ParseItemDetailPacket(msg)
	if len(details) != 1 {
		t.Fatalf("ParseItemDetailPacket() returned %d details, want 1", len(details))
	}
	detail := details[0]
	if detail.InstanceID != 22518910855891277 || detail.Item.ItemId != 2310007 || detail.Item.PocketType != 6 {
		t.Fatalf("unexpected identity: %#v", detail)
	}
	if detail.DurabilityMax == nil || *detail.DurabilityMax != 20 || detail.DurabilityRaw != 19982 || detail.OwnerName != "Flandre" {
		t.Fatalf("durability = %v/%v raw %d owner %q", detail.DurabilityValue, detail.DurabilityMax, detail.DurabilityRaw, detail.OwnerName)
	}
}

func sampleOptionBlock(applyType uint32, statID, statValue int16, optionID uint32) []byte {
	data := make([]byte, 40)
	binary.LittleEndian.PutUint32(data[0:], applyType)
	binary.LittleEndian.PutUint16(data[12:], uint16(statID))
	binary.LittleEndian.PutUint16(data[14:], uint16(statValue))
	binary.LittleEndian.PutUint32(data[36:], optionID)
	return data
}
