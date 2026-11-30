module github.com/cloud-boot/tamago-uefi

go 1.27.3

require (
	github.com/go-compressions/lz4 v0.7.0
	github.com/go-compressions/lzfse v0.6.0
	github.com/go-compressions/xz v0.3.1
	github.com/go-doom/engine v0.0.0-20261126174232-8800702df4a0
	github.com/go-filesystems/interface v0.6.0
	github.com/go-filesystems/ufs v0.5.0
	github.com/go-tpm2/attest v0.5.0
	github.com/go-tpm2/common v0.3.0
	github.com/go-tpm2/efitcg2 v0.4.0
	github.com/go-tpm2/tpm2 v0.12.0
	github.com/go-virtio/common v0.3.0
	github.com/go-virtio/console v0.3.0
	github.com/go-virtio/gpu v0.10.0
	github.com/go-virtio/input v0.1.0
	github.com/go-virtio/net v0.3.0
	github.com/go-virtio/sound v0.1.0
	github.com/hashicorp/hcl/v2 v2.25.0
	github.com/opencontainers/go-digest v1.0.0
	github.com/opencontainers/image-spec v1.1.1
	github.com/usbarmory/tamago v1.27.4
	oras.land/oras-go/v2 v2.7.0
)

require (
	github.com/agext/levenshtein v1.2.1 // indirect
	github.com/apparentlymart/go-textseg/v15 v15.0.0 // indirect
	github.com/apparentlymart/go-textseg/v17 v17.0.1 // indirect
	github.com/go-simd/matchlen v0.5.0 // indirect
	github.com/go-volumes/safeio v0.0.0-20261101001828-0e1734761f39 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/mitchellh/go-wordwrap v1.0.1 // indirect
	github.com/zclconf/go-cty v1.19.0 // indirect
	golang.org/x/mod v0.37.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.39.0 // indirect
	golang.org/x/tools v0.47.0 // indirect
)

replace github.com/usbarmory/tamago => github.com/tannevaled/tamago v1.26.5-0.20261130141500-e0ee3375af27
