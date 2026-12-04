package lxp

import (
	"bytes"
	"testing"
)

func TestReadRequestRoundTrip(t *testing.T) {
	pkt, err := BuildReadRequest("BA12345678", "1234567890", DevFuncReadInput, 0, 40)
	if err != nil {
		t.Fatal(err)
	}
	f, n, err := ParseFrame(pkt)
	if err != nil || f == nil {
		t.Fatalf("parse: %v (frame=%v)", err, f)
	}
	if n != len(pkt) {
		t.Fatalf("consumed %d of %d bytes", n, len(pkt))
	}
	if f.TCPFunction != FuncTranslatedData || f.DatalogSerial != "BA12345678" {
		t.Fatalf("bad frame: %+v", f)
	}
	td, err := f.ParseTranslatedData()
	if err != nil {
		t.Fatal(err)
	}
	if !td.CRCOK {
		t.Fatal("crc mismatch on our own frame")
	}
	if td.InverterSerial != "1234567890" || td.Register != 0 || td.DeviceFunction != DevFuncReadInput {
		t.Fatalf("bad translated data: %+v", td)
	}
}

func TestPartialFrameReturnsNil(t *testing.T) {
	pkt, _ := BuildReadRequest("BA12345678", "1234567890", DevFuncReadHold, 12, 1)
	f, n, err := ParseFrame(pkt[:8])
	if f != nil || n != 0 || err != nil {
		t.Fatalf("partial frame should be (nil,0,nil), got (%v,%d,%v)", f, n, err)
	}
}

func TestWriteRequestRefused(t *testing.T) {
	if _, err := BuildReadRequest("BA12345678", "1234567890", DevFuncWriteSingle, 0, 1); err == nil {
		t.Fatal("write device function must be refused (fail-closed)")
	}
}

func TestHeartbeatAckParses(t *testing.T) {
	pkt := BuildHeartbeatAck(2, "BA12345678")
	f, n, err := ParseFrame(pkt)
	if err != nil || f == nil || n != len(pkt) {
		t.Fatalf("parse: %v", err)
	}
	if f.TCPFunction != FuncHeartbeat {
		t.Fatalf("expected heartbeat, got %s", f.FunctionName())
	}
}

// Live FlexBoss21 responses set AddressAction=0x00 and prefix the register
// bytes with a value-length byte; the old parser only skipped it when
// AddressAction&0x01 was set, shifting every register one byte left (CB-2).
func TestResponseValueLengthByteSkipped(t *testing.T) {
	regs := []byte{
		0x08, 0x00, // r0 status = 8
		0xa2, 0x0b, // r1 vpv1 = 2978 (297.8 V)
		0x38, 0x0e, // r2 vpv2 = 3640
		0xad, 0x0c, // r3 vpv3 = 3245
		0x11, 0x02, // r4 vbat = 529 (52.9 V)
		0x2a, 0x64, // r5 soc=42 soh=100
	}
	df := []byte{0x00, DevFuncReadInput} // AddressAction=0 (live response)
	df = append(df, []byte("1234567890")...)
	df = append(df, 0x00, 0x00)      // start register 0
	df = append(df, byte(len(regs))) // value-length byte
	df = append(df, regs...)
	crc := CRC16(df)
	payload := append([]byte{0x00, 0x00}, df...) // protocol>=2 data-length stub
	payload = append(payload, byte(crc), byte(crc>>8))

	f := &Frame{Protocol: 2, TCPFunction: FuncTranslatedData, Payload: payload}
	td, err := f.ParseTranslatedData()
	if err != nil {
		t.Fatal(err)
	}
	if !td.CRCOK {
		t.Fatal("crc mismatch on constructed frame")
	}
	if len(td.Values) != len(regs) {
		t.Fatalf("values = %d bytes, want %d (length byte not skipped?)", len(td.Values), len(regs))
	}
	b0, err := DecodeInputBank0(append(td.Values, make([]byte, 24-len(regs)%24)...))
	if err == nil {
		if b0.SOC != 42 || b0.SOH != 100 || b0.VBat != 52.9 || b0.VPV2 != 364.0 {
			t.Fatalf("decode mismatch: %+v", b0)
		}
	}
	r := td.Registers()
	if r[0] != 8 || r[1] != 2978 || r[4] != 529 {
		t.Fatalf("registers mismatch: %v", r[:6])
	}
}

func TestCRC16KnownVector(t *testing.T) {
	// Modbus reference vector: 01 04 00 00 00 02 -> CRC bytes 71 CB (0xCB71)
	got := CRC16([]byte{0x01, 0x04, 0x00, 0x00, 0x00, 0x02})
	if got != 0xCB71 {
		t.Fatalf("crc = 0x%04X, want 0xCB71", got)
	}
	if !bytes.Equal([]byte{byte(got), byte(got >> 8)}, []byte{0x71, 0xCB}) {
		t.Fatal("byte order check failed")
	}
}
