// cloud-boot UEFI board — arm64 framework import.

//go:build tamago && arm64 && keepmmu

package uefiboard

// Provides runtime/goos.Hwinit0 (FP/SIMD only, firmware MMU kept).
// cpuinit_arm64.s still allocates RAM through Boot Services.
import _ "github.com/usbarmory/tamago/arm64"
