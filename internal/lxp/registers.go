package lxp

import "fmt"

// Input bank 0 offsets VERIFIED 2026-12-04 against a live FlexBoss21
// (fw FAAB-2021, serial 44240E0080) by cross-checking every field against
// the cloud portal's getInverterRuntime for the same instant (CB-2):
// vpv1/2/3, vBat, SOC/SOH, vacr/s/t, fac, pf and vepsr matched exactly.
// Layout follows lxp-bridge's ReadInput1 packing. NOTE: this map is for
// inverters (FlexBoss/LXP family); the GridBoss midbox serves a different
// register map — use the cloud midbox endpoint for GridBoss decode.

// InputBank0 is a partial decode of input registers 0..23 (bank 0).
type InputBank0 struct {
	Status uint16
	VPV1   float64 // V
	VPV2   float64 // V
	VPV3   float64 // V
	VBat   float64 // V
	SOC    uint8   // %
	SOH    uint8   // %
	// Reg6 did NOT match the cloud faultCode (read 0x2400 while cloud said 0)
	// — purpose unverified, exposed raw.
	Reg6       uint16
	PPV1       uint16  // W
	PPV2       uint16  // W
	PPV3       uint16  // W
	PCharge    uint16  // W
	PDischarge uint16  // W
	VacR       float64 // V
	VacS       float64 // V
	VacT       float64 // V
	Fac        float64 // Hz
	PF         float64 // power factor
	VepsR      float64 // V
	VepsS      float64 // V
	VepsT      float64 // V
	Feps       float64 // Hz
}

// DecodeInputBank0 decodes the leading fields of an input-register bank 0
// response. Requires at least 24 bytes (12 registers); AC/EPS fields are
// filled when the response carries at least 48 bytes (24 registers).
func DecodeInputBank0(vals []byte) (*InputBank0, error) {
	if len(vals) < 24 {
		return nil, fmt.Errorf("need >=24 bytes of register data, got %d", len(vals))
	}
	u16 := func(off int) uint16 { return uint16(vals[off]) | uint16(vals[off+1])<<8 }
	b := &InputBank0{
		Status:     u16(0),               // r0
		VPV1:       float64(u16(2)) / 10, // r1
		VPV2:       float64(u16(4)) / 10, // r2
		VPV3:       float64(u16(6)) / 10, // r3
		VBat:       float64(u16(8)) / 10, // r4
		SOC:        vals[10],             // r5 lo
		SOH:        vals[11],             // r5 hi
		Reg6:       u16(12),              // r6
		PPV1:       u16(14),              // r7
		PPV2:       u16(16),              // r8
		PPV3:       u16(18),              // r9
		PCharge:    u16(20),              // r10
		PDischarge: u16(22),              // r11
	}
	if len(vals) >= 48 {
		b.VacR = float64(u16(24)) / 10  // r12
		b.VacS = float64(u16(26)) / 10  // r13
		b.VacT = float64(u16(28)) / 10  // r14
		b.Fac = float64(u16(30)) / 100  // r15
		b.PF = float64(u16(38)) / 1000  // r19
		b.VepsR = float64(u16(40)) / 10 // r20
		b.VepsS = float64(u16(42)) / 10 // r21
		b.VepsT = float64(u16(44)) / 10 // r22
		b.Feps = float64(u16(46)) / 100 // r23
	}
	return b, nil
}
