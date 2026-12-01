// elprobe — arm64 handoff probe for the keepmmu board.
//
// Built with `-tags linkcpuinit,linkramstart,keepmmu` for GOOS=tamago
// GOARCH=arm64 and booted under AAVMF, it prints, in order:
//
//  1. the exception level the firmware handed over at (CurrentEL);
//  2. whether installing the framework's exception vector table
//     (arm64.CPU.Init: vectors written at goos.RamStart, a page the board
//     allocates as EfiLoaderData, which edk2's NX policy may map
//     non-executable) lets a timer IRQ reach Go;
//  3. whether a synchronous exception (data abort on an unmapped address)
//     reaches the framework handler.
//
// Each step prints a marker BEFORE it runs, so a hang shows where it stopped.
// The board does not call CPU.Init itself; this probe is the only caller.

//go:build tamago && arm64 && keepmmu

package main

import (
	"hash/maphash"
	"math/rand/v2"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/usbarmory/tamago/arm64"
	"github.com/usbarmory/tamago/arm64/gic"

	"github.com/cloud-boot/tamago-uefi/uefiboard"
)

// QEMU `virt` GICv3 (hw/arm/virt.c base_memmap) and the non-secure EL1
// physical timer PPI.
const (
	gicdBase = 0x08000000
	gicrBase = 0x080a0000

	virtualTimerIRQ = 27
)

func main() {
	cpu := &arm64.CPU{TimerOffset: 1}

	println("elprobe: CurrentEL =", cpu.CurrentEL())
	// Runtime-seeded randomness: differs per boot only if the board's
	// GetRandomData was seeded from the firmware RNG.
	println("elprobe: runtime random", maphash.String(maphash.MakeSeed(), "x"), rand.Uint64())

	// Publishing fills the callback's pool from crypto/rand (Go context).
	h, perr := uefiboard.PublishRNG()
	println("elprobe: PublishRNG handle", h, "err", perr != nil)

	cpu.InitGenericTimers(0, 0)

	println("elprobe: installing vector table (CPU.Init) at RamStart")
	cpu.Init()
	println("elprobe: vector table installed")

	g := &gic.GIC{GICD: gicdBase, GICR: gicrBase, Group1: true}
	println("elprobe: GIC init")
	g.Init()

	// gic.Init clears the enables of the distributor-banked lines only;
	// the PPIs live in the redistributor, so the firmware's own tick (EDK2
	// ArmGenericTimerDxe, virtual timer PPI 27, level-triggered and never
	// re-armed once we replaced its vectors) stays enabled and, having a
	// lower INTID than the physical timer, would starve it. Mask it.
	g.DisableInterrupt(virtualTimerIRQ)
	g.EnableInterrupt(arm64.TIMER_IRQ)

	var fired atomic.Int32
	var last atomic.Int32
	var seen atomic.Uint64 // bit n set: INTID n was acknowledged (n < 64)

	go cpu.ServiceInterrupts(func() {
		id := g.GetInterrupt()
		last.Store(int32(id))
		if id < 64 {
			for {
				old := seen.Load()
				if seen.CompareAndSwap(old, old|1<<uint(id)) {
					break
				}
			}
		}
		if id == arm64.TIMER_IRQ {
			cpu.SetAlarm(0)
			fired.Add(1)
		}
	})

	println("elprobe: arming a 20 ms physical-timer alarm, IRQ unmasked")
	cpu.SetAlarm(cpu.GetTime() + 20_000_000)

	deadline := time.Now().Add(2 * time.Second)
	for fired.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	// Report separately what OUR physical timer did and what else arrived:
	// the firmware's own virtual timer (PPI 27) is not ours.
	if fired.Load() > 0 {
		println("elprobe: OUR physical timer IRQ (intid", int(arm64.TIMER_IRQ), ") delivered, fired", int(fired.Load()))
	} else {
		println("elprobe: OUR physical timer IRQ (intid", int(arm64.TIMER_IRQ), ") NOT delivered within 2 s")
	}
	println("elprobe: INTID bitmask seen", seen.Load(), "last", int(last.Load()))

	println("elprobe: provoking a data abort (unmapped address)")
	p := (*byte)(unsafe.Pointer(uintptr(1 << 45)))
	println("elprobe: unreachable if the handler works:", *p)

	println("DONE — halting")
	for {
	}
}
