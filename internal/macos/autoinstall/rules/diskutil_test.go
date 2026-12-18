package rules

import "testing"

func TestParseBlankInternalPhysicalDisk(t *testing.T) {
	listing := `/dev/disk0 (internal, physical):
   #:                       TYPE NAME                    SIZE       IDENTIFIER
   0:      GUID_partition_scheme                        *64.0 GB   disk0
/dev/disk1 (disk image):
   #:                       TYPE NAME                    SIZE       IDENTIFIER
   0:      Apple_partition_scheme                        *2.0 GB    disk1`
	got, ok := ParseBlankInternalPhysicalDisk(listing)
	if !ok || got != "disk0" {
		t.Fatalf("ParseBlankInternalPhysicalDisk() = %q, %v; want disk0, true", got, ok)
	}
}

func TestParseBlankInternalPhysicalDiskRejectsUnsafeOrUncertainOutput(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{
			name: "has partition despite OCR mangled columns",
			text: "/dev/disk0 (internal, physical):\n0: GUID_partition_scheme *64.0 GB disk0\n1: unreadable OCR row",
		},
		{
			name: "multiple eligible disks",
			text: "/dev/disk0 (internal, physical):\n0: GUID_partition_scheme *64.0 GB disk0\n/dev/disk2 (internal, physical):\n0: GUID_partition_scheme *80.0 GB disk2",
		},
		{
			name: "undersized disk",
			text: "/dev/disk0 (internal, physical):\n0: GUID_partition_scheme *29.9 GB disk0",
		},
		{
			name: "non physical disk",
			text: "/dev/disk0 (disk image):\n0: GUID_partition_scheme *64.0 GB disk0",
		},
		{
			name: "non GUID scheme",
			text: "/dev/disk0 (internal, physical):\n0: FDisk_partition_scheme *64.0 GB disk0",
		},
		{
			name: "unreadable output",
			text: "/dev/disk0 (internal, physical):\n#: TYPE NAME SIZE IDENTIFIER",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := ParseBlankInternalPhysicalDisk(tt.text); ok {
				t.Fatalf("unsafe listing selected %q", got)
			}
		})
	}
}
