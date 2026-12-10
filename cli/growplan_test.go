package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// sfdisk -d of a 32 GiB Windows disk: EFI, MSR, C: and a Recovery partition.
const winDump32 = `label: gpt
label-id: 7B3F2A10-4C55-4E0B-9C27-0A1B2C3D4E5F
device: /dev/sda
unit: sectors
first-lba: 34
last-lba: 67108830
sector-size: 512

/dev/sda1 : start=        2048, size=      204800, type=C12A7328-F81F-11D2-BA4B-00A0C93EC93B, uuid=11111111-1111-1111-1111-111111111111, name="EFI system partition"
/dev/sda2 : start=      206848, size=       32768, type=E3C9E316-0B5C-4DB8-817D-F92DF00215AE, uuid=22222222-2222-2222-2222-222222222222, name="Microsoft reserved partition"
/dev/sda3 : start=      239616, size=    64684032, type=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, uuid=33333333-3333-3333-3333-333333333333, name="Basic data partition"
/dev/sda4 : start=    64923648, size=     2183168, type=DE94BBA4-06D1-4D40-A16A-BFD50179D6AC, uuid=44444444-4444-4444-4444-444444444444, name="Windows, RE tools", attrs="RequiredPartition GUID:63"
`

const totalSectors32 = 67108864  // 32 GiB
const totalSectors52 = 109051904 // 52 GiB

func mustPlan(t *testing.T, dump string, sectors uint64, fs string) *growPlan {
	t.Helper()
	p, s := planGrow(dump, sectors, fs)
	if s != nil {
		t.Fatalf("skipped: %q", s.Reason)
	}
	return p
}

func mustSkip(t *testing.T, dump string, sectors uint64, fs string, silent bool, want string) {
	t.Helper()
	p, s := planGrow(dump, sectors, fs)
	if s == nil {
		t.Fatalf("planned %+v, want a skip containing %q", p, want)
	}
	if s.Silent != silent {
		t.Errorf("silent = %v, want %v (reason %q)", s.Silent, silent, s.Reason)
	}
	if !strings.Contains(s.Reason, want) {
		t.Errorf("reason %q does not contain %q", s.Reason, want)
	}
}

func TestPlanGrowTypicalWindows(t *testing.T) {
	p := mustPlan(t, winDump32, totalSectors52, "ntfs")
	if p.GrowNum != 3 || p.GrowStart != 239616 || p.OldSectors != 64684032 {
		t.Fatalf("grows partition %d at %d (%d sectors)", p.GrowNum, p.GrowStart, p.OldSectors)
	}
	// 52 GiB disk: last usable sector is total-34; the end of the Recovery
	// partition is that rounded down to 1 MiB.
	end := uint64((totalSectors52-34+1)/2048) * 2048
	wantStart := end - 2183168
	wantStart = wantStart / 2048 * 2048
	if len(p.Moves) != 1 || p.Moves[0].Num != 4 || p.Moves[0].OldStart != 64923648 || p.Moves[0].NewStart != wantStart || p.Moves[0].Size != 2183168 {
		t.Fatalf("moves = %+v, want partition 4 to %d", p.Moves, wantStart)
	}
	if p.NewSectors != wantStart-239616 {
		t.Errorf("new size %d, want %d", p.NewSectors, wantStart-239616)
	}
	if p.Gain != p.NewSectors-p.OldSectors || p.LastLBA != totalSectors52-34 {
		t.Errorf("gain %d, last lba %d", p.Gain, p.LastLBA)
	}
	// The new table keeps the identities and names, and only the three
	// numbers (C: size, Recovery start, last-lba) change.
	for _, keep := range []string{
		"label-id: 7B3F2A10-4C55-4E0B-9C27-0A1B2C3D4E5F",
		`uuid=33333333-3333-3333-3333-333333333333, name="Basic data partition"`,
		`uuid=44444444-4444-4444-4444-444444444444, name="Windows, RE tools", attrs="RequiredPartition GUID:63"`,
		"type=DE94BBA4-06D1-4D40-A16A-BFD50179D6AC",
		"/dev/sda1 : start=        2048, size=      204800,",
	} {
		if !strings.Contains(p.Script, keep) {
			t.Errorf("new table lost %q:\n%s", keep, p.Script)
		}
	}
	if !strings.Contains(p.Script, "last-lba: "+strconv.FormatUint(totalSectors52-34, 10)) {
		t.Errorf("last-lba not moved:\n%s", p.Script)
	}
	// Planning the new table again finds nothing more to do.
	if q, s := planGrow(p.Script, totalSectors52, "ntfs"); s == nil || !s.Silent {
		t.Errorf("replanned the finished table: %+v %+v", q, s)
	}
}

// checkTable reads the new table and checks what must hold for any plan: the
// partitions are in order, aligned where moved, inside the disk, never
// overlapping, and the data of every moved partition fits where it goes
// without touching its old place.
func checkTable(t *testing.T, p *growPlan, total uint64) {
	t.Helper()
	tab, err := parseGrowTable(p.Script)
	if err != nil {
		t.Fatalf("new table does not parse: %v", err)
	}
	var prev uint64
	for i, q := range tab.parts {
		if q.start < 34 || q.size == 0 || (i > 0 && q.start < prev) {
			t.Fatalf("partition %d bad in %+v", q.num, tab.parts)
		}
		prev = q.start + q.size
	}
	if prev > total-34+1 {
		t.Fatalf("last partition ends at %d, past the last usable sector %d", prev, total-34)
	}
	for _, m := range p.Moves {
		if m.NewStart%growAlign != 0 {
			t.Errorf("partition %d moved to unaligned %d", m.Num, m.NewStart)
		}
		if m.NewStart < m.OldStart+m.Size {
			t.Errorf("partition %d would be copied over its own old place", m.Num)
		}
	}
}

func TestPlanGrowKeepsTableValidAcrossSizes(t *testing.T) {
	for gib := uint64(34); gib <= 2048; gib += 17 {
		total := gib * 2097152
		p, s := planGrow(winDump32, total, "ntfs")
		if s != nil {
			t.Fatalf("%d GiB: skipped: %s", gib, s.Reason)
		}
		checkTable(t, p, total)
	}
	// Odd disk sizes, not a whole number of MiB.
	for _, extra := range []uint64{4194305, 4194311, 4196353, 5000001} {
		total := totalSectors32 + extra
		if p, s := planGrow(winDump32, total, "ntfs"); s != nil {
			t.Fatalf("+%d sectors: skipped: %s", extra, s.Reason)
		} else {
			checkTable(t, p, total)
		}
	}
}

func TestPlanGrowTwoRecoveryPartitions(t *testing.T) {
	dump := winDump32 + `/dev/sda5 : start=    67106816, size=        2000, type=DE94BBA4-06D1-4D40-A16A-BFD50179D6AC, uuid=55555555-5555-5555-5555-555555555555, name="OEM recovery"
`
	dump = strings.Replace(dump, "last-lba: 67108830", "last-lba: 67108830", 1)
	p := mustPlan(t, dump, totalSectors52, "ntfs")
	if len(p.Moves) != 2 || p.Moves[0].Num != 4 || p.Moves[1].Num != 5 {
		t.Fatalf("moves = %+v", p.Moves)
	}
	if p.Moves[0].NewStart+p.Moves[0].Size > p.Moves[1].NewStart {
		t.Errorf("moved partitions overlap: %+v", p.Moves)
	}
	checkTable(t, p, totalSectors52)
}

func TestPlanGrowSkips(t *testing.T) {
	// Not larger, or the extra space is too small.
	mustSkip(t, winDump32, totalSectors32, "ntfs", true, "at the end of the disk already")
	mustSkip(t, winDump32, totalSectors32-4096, "ntfs", false, "not larger")
	mustSkip(t, winDump32, totalSectors32+100000, "ntfs", false, "smaller than the Recovery")
	// A small Recovery partition and C: would gain 0.8 GiB: not worth moving anything.
	small := strings.Replace(winDump32, "size=     2183168", "size=     1000000", 1)
	mustSkip(t, small, totalSectors32+500000, "ntfs", true, "under 1 GiB")
	// BitLocker, or not NTFS.
	mustSkip(t, winDump32, totalSectors52, "bitlocker", false, "BitLocker")
	mustSkip(t, winDump32, totalSectors52, "other", false, "not NTFS")
	// MBR disk with a Recovery type is not recognised: silent, no Recovery GUID there.
	mbr := "label: dos\nlabel-id: 0x1234abcd\ndevice: /dev/sda\nunit: sectors\n\n/dev/sda1 : start=2048, size=1000000, type=7\n/dev/sda2 : start=1002048, size=500000, type=27\n"
	mustSkip(t, mbr, totalSectors52, "ntfs", true, "GPT")
	// A Linux GPT disk: nothing to say.
	lin := strings.NewReplacer("EBD0A0A2-B9E5-4433-87C0-68B6B72699C7", "0FC63DAF-8483-4772-8E79-3D69D8477DE4",
		"DE94BBA4-06D1-4D40-A16A-BFD50179D6AC", "0657FD6D-A4AB-43C4-84E5-0933C84B4F4F").Replace(winDump32)
	mustSkip(t, lin, totalSectors52, "ext4", true, "no Windows Recovery")
	// 4096 byte sectors.
	mustSkip(t, strings.Replace(winDump32, "sector-size: 512", "sector-size: 4096", 1), totalSectors52, "ntfs", false, "512 byte")
	// Something other than Recovery after C: (a data partition at the end).
	data := winDump32 + `/dev/sda5 : start=    67106816, size=        2000, type=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, uuid=55555555-5555-5555-5555-555555555555, name="Data"
`
	mustSkip(t, data, totalSectors52, "ntfs", false, "no Windows Recovery partition at the end")
	// Recovery in front of C:, nothing behind it.
	front := `label: gpt
first-lba: 34
last-lba: 67108830
sector-size: 512

/dev/sda1 : start=2048, size=2000000, type=DE94BBA4-06D1-4D40-A16A-BFD50179D6AC, uuid=1, name="Recovery"
/dev/sda2 : start=2002048, size=60000000, type=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, uuid=2, name="C"
`
	mustSkip(t, front, totalSectors52, "ntfs", false, "no Windows Recovery partition at the end")
	// Four Recovery partitions at the end are too many to move.
	many := winDump32
	for i := 5; i <= 7; i++ {
		many += "/dev/sda" + strconv.Itoa(i) + " : start=" + strconv.Itoa(67106816+(i-4)*1000) + ", size=64, type=DE94BBA4-06D1-4D40-A16A-BFD50179D6AC, uuid=9, name=\"R\"\n"
	}
	mustSkip(t, many, totalSectors52, "ntfs", false, "Recovery partitions at the end")
	// Overlapping partitions.
	over := strings.Replace(winDump32, "start=    64923648", "start=    64000000", 1)
	mustSkip(t, over, totalSectors52, "ntfs", false, "overlap")
	// Rubbish.
	mustSkip(t, "hello", totalSectors52, "ntfs", true, "could not be read")
}

func TestRunGrowPlan(t *testing.T) {
	dir := t.TempDir()
	dumpFile := filepath.Join(dir, "d.txt")
	if err := os.WriteFile(dumpFile, []byte(winDump32), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "s.txt")
	var out, errb bytes.Buffer
	if rc := runGrowPlan([]string{"-dump", dumpFile, "-sectors", strconv.Itoa(totalSectors52), "-fs", "ntfs", "-script", script}, &out, &errb); rc != 0 {
		t.Fatalf("rc %d: %s", rc, errb.String())
	}
	for _, want := range []string{"RESULT=ok\n", "GROW_NUM=3\n", "MOVE_COUNT=1\n", "MOVE_1=4 64923648 "} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if b, err := os.ReadFile(script); err != nil || !strings.Contains(string(b), "label: gpt") {
		t.Errorf("script not written: %v", err)
	}
	out.Reset()
	if rc := runGrowPlan([]string{"-dump", dumpFile, "-sectors", strconv.Itoa(totalSectors52), "-fs", "bitlocker"}, &out, &errb); rc != 0 ||
		!strings.Contains(out.String(), "RESULT=skip\nSILENT=0\nREASON=") {
		t.Errorf("bitlocker: rc %d, %q", rc, out.String())
	}
	if rc := runGrowPlan([]string{"-dump", dumpFile}, &out, &errb); rc != 2 {
		t.Errorf("missing -sectors: rc %d", rc)
	}
}
