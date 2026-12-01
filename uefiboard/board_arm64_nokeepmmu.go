// cloud-boot UEFI board — arm64 build tag check.

//go:build tamago && arm64 && !keepmmu

package uefiboard

// Without Hwinit0 the runtime would not link, and the framework's own
// would rebuild the MMU: refuse early with a readable error.
var _ = the_arm64_build_needs_the_keepmmu_tag
