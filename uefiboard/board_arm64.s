// cloud-boot UEFI board — arm64 helpers.
//
// Reading CNTPCT_EL0 and CNTFRQ_EL0 directly so the board doesn't
// need to import the TamaGo framework's arm64 package (which would
// drag in its `Init` → `cpu.InitMMU()` linkname'd as Hwinit0). The
// Generic Timer registers are unconditionally available at EL1
// under UEFI without any prior init.

#include "textflag.h"

// func rdcntpct() uint64
TEXT ·rdcntpct(SB),NOSPLIT,$0-8
	MRS	CNTPCT_EL0, R0
	MOVD	R0, ret+0(FP)
	RET

// func rndrPresent() bool
// ID_AA64ISAR0_EL1.RNDR (bits 63:60) != 0 means FEAT_RNG: RNDR is readable.
TEXT ·rndrPresent(SB),NOSPLIT,$0-1
	MRS	ID_AA64ISAR0_EL1, R0
	LSR	$60, R0, R0
	CMP	$0, R0
	CSET	NE, R0
	MOVB	R0, ret+0(FP)
	RET

// func rdrndr() (v uint64, ok bool)
// MRS X0, RNDR (S3_3_C2_C4_0, encoding 0xD53B2400); on failure the
// instruction returns 0 and sets NZCV.Z, so ok = NE.
TEXT ·rdrndr(SB),NOSPLIT,$0-16
	WORD	$0xD53B2400
	CSET	NE, R1
	MOVD	R0, v+0(FP)
	MOVB	R1, ok+8(FP)
	RET

// func rdcntfrq() uint64
TEXT ·rdcntfrq(SB),NOSPLIT,$0-8
	MRS	CNTFRQ_EL0, R0
	MOVD	R0, ret+0(FP)
	RET
