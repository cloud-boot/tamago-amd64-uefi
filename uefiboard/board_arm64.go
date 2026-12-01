// cloud-boot UEFI board — arm64-specific Go hooks.
//
// Imports the TamaGo framework's arm64 package built with the `keepmmu`
// tag (see board_arm64_keepmmu.go): its Hwinit0 then only enables
// FP/SIMD and keeps the firmware's page tables, which already map RAM
// Normal/Cacheable and MMIO as Device. Without the tag the framework
// rebuilds the MMU, which under UEFI hangs bring-up.
//
// Nanotime reads CNTPCT_EL0 directly (Generic Timer "physical count" CSR)
// and rescales by CNTFRQ_EL0 (counter frequency); both are available at
// EL1 under UEFI without any timer-side initialisation.

//go:build tamago && arm64

package uefiboard

import (
	"unsafe"
)

// RamSize: 128 MiB. cpuinit_arm64.s passes (RamSize >> 12) as the page
// count to gBS->AllocatePages, and points goos.RamStart / goos.Bloc at
// the returned base. 128 MiB safely fits in QEMU virt -m 4096 and is
// sized for the M8.3 Linux-EFI-stub kernel-boot path: the siderolabs
// `boot/vmlinuz` arm64 image is ~53 MiB uncompressed, the gzipped
// layer is ~22 MiB compressed; holding both in the Go heap
// simultaneously during the synchronous gunzip+tar extract (see
// `extractVmlinuzFromTarGz` in phase2_oci_kernel_boot.go — chosen
// over the io.Pipe path because TamaGo+UEFI has no async preemption
// and the producer goroutine cannot be scheduled while the consumer
// blocks on Read; R-M8.3b) needs ~75 MiB of heap. 128 MiB gives a
// ~50 MiB working-margin (TLS buffers, ministack queues, the OCI
// client's manifest/index/token strings, the SHA-256 verifier's
// running state). A real loader will reconcile against the UEFI
// memory map post-World instead of hard-coding this.
//
//go:linkname ramSize runtime/goos.RamSize
var ramSize uint64 = 0x08000000

// Framework arm64 has no RamStackOffset linkname; declare it here. 1 MiB
// stack window matches the amd64 default.
//
//go:linkname ramStackOffset runtime/goos.RamStackOffset
var ramStackOffset uint64 = 0x100000

// rdcntpct reads CNTPCT_EL0 (Generic Timer Physical Count). Defined in
// board_arm64.s.
func rdcntpct() uint64

// rdcntfrq reads CNTFRQ_EL0 (Generic Timer Counter Frequency, in Hz).
// Defined in board_arm64.s.
func rdcntfrq() uint64

//go:linkname hwinit1 runtime/goos.Hwinit1
func hwinit1() {
	// No-op under UEFI: firmware installed its own exception vectors
	// and we're not yet ready to take over from them (no idle governor,
	// no interrupt routing). A real loader fills this in after
	// ExitBootServices.
}

//go:linkname nanotime runtime/goos.Nanotime
func nanotime() int64 {
	freq := rdcntfrq()
	if freq == 0 {
		return 0
	}
	cnt := rdcntpct()
	// nanoseconds = cnt * 1e9 / freq. Split as (cnt / freq) * 1e9 +
	// ((cnt % freq) * 1e9) / freq to avoid uint64 overflow at high
	// counter values (cnt * 1e9 wraps for cnt > ~18.4 G ticks =
	// ~308s @ 60 MHz QEMU virt counter).
	secs := cnt / freq
	rem := cnt % freq
	return int64(secs*1_000_000_000 + (rem*1_000_000_000)/freq)
}

// bootDRBG serves the runtime's random bytes (hash seeds etc.). It is
// seeded once in initRNG from EFI_RNG_PROTOCOL.GetRNG while boot services
// are alive; see rng_drbg.go.
var bootDRBG chachaDRBG

// efiRNGGetRNGOffset is the offset of GetRNG in EFI_RNG_PROTOCOL
// : { GetInfo (0), GetRNG (8) } (edk2-stable202408
// MdePkg/Include/Protocol/Rng.h:146-149).
const efiRNGGetRNGOffset = 8

func rngRefuse(why string) {
	const tail = "\nrefusing to start: boot without a firmware RNG would seed the Go runtime with a predictable value.\n" +
		"QEMU: add `-device virtio-rng-pci` (edk2 VirtioRngDxe then publishes EFI_RNG_PROTOCOL).\n"
	for _, s := range [...]string{"tamago-uefi: no usable EFI_RNG_PROTOCOL: ", why, tail} {
		for i := 0; i < len(s); i++ {
			printk(s[i])
		}
	}
	_ = ExitImage(uintptr(imageHandle), uintptr(efiUnsupported))
	for {
	}
}

// initRNG seeds bootDRBG from the firmware. The runtime calls it before
// any Go allocation, so it uses only the stack and efiCall. The protocol
// is found with gBS->LocateProtocol (§7.3.16) and read with
// GetRNG(This, NULL /* default algorithm */, 32, buf). If the protocol is
// absent, GetRNG fails, or the seed is all zero, the image exits back to
// the firmware instead of running on a predictable seed.
//
//go:linkname initRNG runtime/goos.InitRNG
func initRNG() {
	bs := getBootServices()
	if bs == 0 {
		rngRefuse("no boot services\n")
		return
	}
	var iface uint64
	st := efiCall(bs+efiBSLocateProtocol,
		uint64(uintptr(unsafe.Pointer(&EFIRngProtocolGUID))), 0,
		uint64(uintptr(unsafe.Pointer(&iface))), 0, 0, 0)
	if st != efiSuccess || iface == 0 {
		rngRefuse("LocateProtocol failed\n")
		return
	}
	// Two successive GetRNG calls: equal outputs mean a stuck source.
	var a, b [rngSeedLen]byte
	// efiCall takes the ADDRESS of the function-pointer slot and loads
	// the pointer itself (see eficall_arm64.s).
	fn := iface + efiRNGGetRNGOffset
	for _, p := range [...]*[rngSeedLen]byte{&a, &b} {
		st = efiCall(fn, iface, 0, rngSeedLen,
			uint64(uintptr(unsafe.Pointer(&p[0]))), 0, 0)
		if st != efiSuccess {
			rngRefuse("GetRNG failed\n")
			return
		}
	}
	// Local counters are mixed in too (see deriveSeed): CNTPCT always, RNDR
	// when ID_AA64ISAR0_EL1.RNDR says FEAT_RNG is implemented and a read
	// succeeds.
	var rv uint64
	haveRNDR := false
	if rndrPresent() {
		rv, haveRNDR = rdrndr()
	}
	seed, err := deriveSeed(a, b, rdcntpct(), rv, haveRNDR)
	if err != nil {
		if err == errRNGRepeat {
			rngRefuse("GetRNG returned the same bytes twice\n")
		} else {
			rngRefuse("firmware returned an all-zero seed\n")
		}
		return
	}
	if bootDRBG.seed(seed[:]) != nil {
		rngRefuse("derived seed rejected\n")
		return
	}
	a, b, seed = [rngSeedLen]byte{}, [rngSeedLen]byte{}, [rngSeedLen]byte{}
}

// rndrPresent reports ID_AA64ISAR0_EL1.RNDR != 0; rdrndr reads RNDR.
// Defined in board_arm64.s.
func rndrPresent() bool
func rdrndr() (uint64, bool)

//go:linkname getRandomData runtime/goos.GetRandomData
func getRandomData(b []byte) {
	if !bootDRBG.read(b) {
		// Unreachable: initRNG never returns unseeded.
		rngRefuse("generator not seeded\n")
	}
}
