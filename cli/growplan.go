package main

// grow-plan: the planning half of "use the extra space for the Windows
// partition" in the bare-metal recovery ISO (clonezilla-patch/pbs-grow-restore).
//
// A Windows disk is laid out as EFI, MSR, C: and the Windows Recovery
// partition directly after C:. Restored onto a larger disk, the extra space
// comes after the Recovery partition, so C: cannot be extended into it without
// first moving the Recovery partition. This works out how: the Recovery
// partition(s) after C: go to the end of the disk, and C: takes the space they
// leave and the extra space. It only reads text and does the sums; the script
// copies the data, writes the table and resizes the file system.
//
//   salvanza-cli grow-plan -dump FILE -sectors N -fs ntfs [-script FILE]
//     FILE     the output of "sfdisk -d" for the disk (the backup's, or the new disk's)
//     N        the size of the new disk in 512-byte sectors
//     -fs      what the file system of the partition in front of the Recovery
//              partition is ("ntfs", "bitlocker" or anything else)
//     -script  where to write the new table, as "sfdisk" input
//
// It prints KEY=value lines: RESULT=ok with the partition numbers, sizes and
// moves, or RESULT=skip with REASON= and SILENT=1 when the layout is not a
// Windows one at all (so the wizard says nothing) or SILENT=0 when it looks
// like one but cannot be done (so the wizard says why). Nothing is ever
// planned unless the layout is recognised exactly: a GPT disk with 512 byte
// sectors in which the partition before the last (one to three) Windows
// Recovery partitions is an NTFS basic data partition, and the extra space is
// at least as large as what has to move.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	growBasicData   = "EBD0A0A2-B9E5-4433-87C0-68B6B72699C7"
	growRecovery    = "DE94BBA4-06D1-4D40-A16A-BFD50179D6AC"
	growAlign       = 2048    // 1 MiB, in 512-byte sectors
	growMinGain     = 2097152 // 1 GiB: a smaller gain is not worth moving anything
	growMaxTrailing = 3       // Recovery partitions after the Windows partition
)

// growPart is one partition line of the dump.
type growPart struct {
	line       int // index in growTable.lines
	num        int
	start      uint64
	size       uint64
	typ        string // upper case GUID
	newStart   uint64
	newSize    uint64
	isRecovery bool
}

// growTable is a parsed "sfdisk -d" dump.
type growTable struct {
	lines      []string
	label      string
	sectorSize uint64
	firstLBA   uint64
	lastLBA    int // index of the last-lba line, -1 when there is none
	firstIdx   int
	parts      []growPart
}

var (
	growPartLine = regexp.MustCompile(`^(/\S*?)(\d+)\s*:\s*(.*)$`)
	growHeader   = regexp.MustCompile(`^([a-z-]+):\s*(.*)$`)
)

// splitDumpFields splits "start= 2048, size= 100, name="a, b", type=X" at the
// commas outside quotes.
func splitDumpFields(s string) []string {
	var out []string
	var cur strings.Builder
	q := false
	for _, r := range s {
		switch {
		case r == '"':
			q = !q
			cur.WriteRune(r)
		case r == ',' && !q:
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, strings.TrimSpace(cur.String()))
	}
	return out
}

func parseGrowTable(dump string) (*growTable, error) {
	t := &growTable{sectorSize: 512, firstLBA: 34, lastLBA: -1, firstIdx: -1}
	t.lines = strings.Split(strings.ReplaceAll(dump, "\r\n", "\n"), "\n")
	for i, l := range t.lines {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if m := growPartLine.FindStringSubmatch(l); m != nil {
			p := growPart{line: i}
			p.num, _ = strconv.Atoi(m[2])
			var haveStart, haveSize bool
			for _, f := range splitDumpFields(m[3]) {
				k, v, ok := strings.Cut(f, "=")
				if !ok {
					continue
				}
				k, v = strings.TrimSpace(k), strings.TrimSpace(v)
				switch k {
				case "start":
					n, err := strconv.ParseUint(v, 10, 64)
					if err != nil {
						return nil, fmt.Errorf("partition %d: bad start %q", p.num, v)
					}
					p.start, haveStart = n, true
				case "size":
					n, err := strconv.ParseUint(v, 10, 64)
					if err != nil {
						return nil, fmt.Errorf("partition %d: bad size %q", p.num, v)
					}
					p.size, haveSize = n, true
				case "type":
					p.typ = strings.ToUpper(v)
				}
			}
			if !haveStart || !haveSize || p.num < 1 {
				return nil, fmt.Errorf("partition line %q is not understood", l)
			}
			p.isRecovery = p.typ == growRecovery
			t.parts = append(t.parts, p)
			continue
		}
		if m := growHeader.FindStringSubmatch(l); m != nil {
			v := strings.TrimSpace(m[2])
			switch m[1] {
			case "label":
				t.label = v
			case "sector-size":
				n, err := strconv.ParseUint(v, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("bad sector-size %q", v)
				}
				t.sectorSize = n
			case "first-lba":
				n, err := strconv.ParseUint(v, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("bad first-lba %q", v)
				}
				t.firstLBA = n
			case "last-lba":
				t.lastLBA = i
			}
		}
	}
	if t.label == "" {
		return nil, errors.New("no partition table type (label:) in the dump")
	}
	return t, nil
}

type growMove struct {
	Num      int
	OldStart uint64
	NewStart uint64
	Size     uint64
}

type growPlan struct {
	GrowNum    int
	GrowStart  uint64
	OldSectors uint64
	NewSectors uint64
	Gain       uint64 // sectors C: gains
	LastLBA    uint64
	Moves      []growMove
	Script     string // the new table, for sfdisk
}

type growSkip struct {
	Reason string
	Silent bool // not a Windows layout at all: say nothing
}

func alignDown(n, a uint64) uint64 { return n / a * a }

func gibText(sectors uint64) string {
	b := float64(sectors) * 512 / (1 << 30)
	if b >= 10 {
		return fmt.Sprintf("%.0f GiB", b)
	}
	return fmt.Sprintf("%.1f GiB", b)
}

// planGrow decides whether, and how, the Windows partition of a GPT disk can
// take the extra space of a disk of diskSectors sectors. fs is the file system
// of the partition before the Recovery partitions.
func planGrow(dump string, diskSectors uint64, fs string) (*growPlan, *growSkip) {
	t, err := parseGrowTable(dump)
	if err != nil {
		return nil, &growSkip{Reason: "the partition table could not be read (" + err.Error() + ")", Silent: true}
	}
	windowsLike := false
	for _, p := range t.parts {
		if p.isRecovery {
			windowsLike = true
		}
	}
	skip := func(reason string) (*growPlan, *growSkip) {
		return nil, &growSkip{Reason: reason, Silent: !windowsLike}
	}
	if t.label != "gpt" {
		return skip("only disks with a GPT partition table (UEFI) are handled; this one is " + t.label)
	}
	if !windowsLike {
		return skip("there is no Windows Recovery partition")
	}
	if t.sectorSize != 512 {
		return skip(fmt.Sprintf("only disks with 512 byte sectors are handled; this one has %d", t.sectorSize))
	}
	if t.firstLBA < 34 || t.firstLBA > 2048 {
		return skip("the partition table has an unusual size")
	}
	parts := append([]growPart(nil), t.parts...)
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].start < parts[j].start })
	var prevEnd uint64
	for i, p := range parts {
		if p.size == 0 || p.start < t.firstLBA || (i > 0 && p.start < prevEnd) {
			return skip("the partitions overlap or are out of order")
		}
		prevEnd = p.start + p.size
	}
	lastUsable := diskSectors - t.firstLBA
	if diskSectors <= t.firstLBA || prevEnd > lastUsable+1 {
		return skip("the new disk is not larger than the backed up disk")
	}
	k := len(parts)
	for k > 0 && parts[k-1].isRecovery {
		k--
	}
	if k == len(parts) {
		return skip("there is no Windows Recovery partition at the end of the disk")
	}
	if k == 0 {
		return skip("there is no partition in front of the Recovery partition")
	}
	trailing := parts[k:]
	if len(trailing) > growMaxTrailing {
		return skip(fmt.Sprintf("there are %d Recovery partitions at the end of the disk (up to %d are handled)", len(trailing), growMaxTrailing))
	}
	g := parts[k-1]
	if g.typ != growBasicData {
		return skip("the partition in front of the Recovery partition is not a Windows data partition")
	}
	switch fs {
	case "ntfs":
	case "bitlocker":
		return skip("the Windows partition is encrypted with BitLocker, which is not resized here")
	default:
		return skip("the Windows partition is not NTFS")
	}
	// Pack the Recovery partitions against the end of the disk, last first,
	// each on a 1 MiB boundary, in their order.
	end := alignDown(lastUsable+1, growAlign)
	for i := len(trailing) - 1; i >= 0; i-- {
		start := alignDown(end-trailing[i].size, growAlign)
		trailing[i].newStart = start
		end = start
	}
	atEnd := true
	for _, p := range trailing {
		if p.newStart != p.start {
			atEnd = false
		}
	}
	if atEnd {
		return nil, &growSkip{Reason: "the Recovery partition is at the end of the disk already", Silent: true}
	}
	firstNew := trailing[0].newStart
	oldEnd := trailing[len(trailing)-1].start + trailing[len(trailing)-1].size
	if firstNew < oldEnd {
		return skip(fmt.Sprintf("the extra space on the new disk (%s) is smaller than the Recovery partition(s) to move (%s)",
			gibText(lastUsable+1-prevEnd), gibText(oldEnd-trailing[0].start)))
	}
	gEnd := g.start + g.size
	if firstNew <= gEnd || firstNew-gEnd < growMinGain {
		return nil, &growSkip{Reason: "the extra space is under 1 GiB", Silent: true}
	}
	plan := &growPlan{
		GrowNum:    g.num,
		GrowStart:  g.start,
		OldSectors: g.size,
		NewSectors: firstNew - g.start,
		LastLBA:    lastUsable,
	}
	plan.Gain = plan.NewSectors - plan.OldSectors
	// The new table: the same lines, with the new start and size for the
	// partitions that change, and the last usable sector at the new disk's end.
	byLine := map[int]growPart{}
	for _, p := range trailing {
		byLine[p.line] = p
		plan.Moves = append(plan.Moves, growMove{Num: p.num, OldStart: p.start, NewStart: p.newStart, Size: p.size})
	}
	out := append([]string(nil), t.lines...)
	for i, l := range t.lines {
		switch {
		case i == t.lastLBA:
			out[i] = "last-lba: " + strconv.FormatUint(lastUsable, 10)
		case i == g.line:
			out[i] = rewriteGrowLine(l, g.start, plan.NewSectors)
		default:
			if p, ok := byLine[i]; ok {
				out[i] = rewriteGrowLine(l, p.newStart, p.size)
			}
		}
	}
	plan.Script = strings.Join(out, "\n")
	return plan, nil
}

// rewriteGrowLine puts a new start and size in a partition line and leaves
// everything else (type, uuid, name, attributes) as it was.
func rewriteGrowLine(line string, start, size uint64) string {
	m := growPartLine.FindStringSubmatch(strings.TrimSpace(line))
	fields := splitDumpFields(m[3])
	for i, f := range fields {
		k, _, _ := strings.Cut(f, "=")
		switch strings.TrimSpace(k) {
		case "start":
			fields[i] = "start=" + strconv.FormatUint(start, 10)
		case "size":
			fields[i] = "size=" + strconv.FormatUint(size, 10)
		}
	}
	return m[1] + m[2] + " : " + strings.Join(fields, ", ")
}

func growPlanMain() {
	os.Exit(runGrowPlan(os.Args[1:], os.Stdout, os.Stderr))
}

// runGrowPlan is the subcommand, with its output passed in so the tests can
// run it. Exit 0 whenever it could work the question out (ok or skip), 2 for
// wrong use.
func runGrowPlan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("grow-plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dump := fs.String("dump", "", "the output of sfdisk -d for the disk")
	sectors := fs.Uint64("sectors", 0, "the new disk's size in 512-byte sectors")
	fsType := fs.String("fs", "", "the file system in front of the Recovery partition: ntfs, bitlocker or other")
	script := fs.String("script", "", "write the new table (sfdisk input) here")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || *dump == "" || *sectors == 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: salvanza-cli grow-plan -dump FILE -sectors N -fs ntfs|bitlocker|other [-script FILE]")
		return 2
	}
	b, err := os.ReadFile(*dump)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "grow-plan:", err)
		return 2
	}
	plan, skip := planGrow(string(b), *sectors, *fsType)
	if skip != nil {
		silent := 0
		if skip.Silent {
			silent = 1
		}
		_, _ = fmt.Fprintf(stdout, "RESULT=skip\nSILENT=%d\nREASON=%s\n", silent, skip.Reason)
		return 0
	}
	if *script != "" {
		if err := os.WriteFile(*script, []byte(plan.Script), 0o600); err != nil {
			_, _ = fmt.Fprintln(stderr, "grow-plan:", err)
			return 2
		}
	}
	_, _ = fmt.Fprintf(stdout, "RESULT=ok\nGROW_NUM=%d\nGROW_START=%d\nOLD_SECTORS=%d\nNEW_SECTORS=%d\nGAIN_SECTORS=%d\nLAST_LBA=%d\nMOVE_COUNT=%d\n",
		plan.GrowNum, plan.GrowStart, plan.OldSectors, plan.NewSectors, plan.Gain, plan.LastLBA, len(plan.Moves))
	for i, m := range plan.Moves {
		_, _ = fmt.Fprintf(stdout, "MOVE_%d=%d %d %d %d\n", i+1, m.Num, m.OldStart, m.NewStart, m.Size)
	}
	return 0
}
