package pbscommon

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// Solaris and illumos system attributes (fgetattr(3C), fsattr(5)): the
// read-only, hidden, immutable and other flags of a file on ZFS, recorded in
// FileMetaEntry.SolAttrs by name, and the creation time (crtime). The system
// hands them out and takes them as a packed name-value list (libnvpair's
// XDR encoding) read from and written to the file's system attribute
// SUNWattr_rw, which is what libc's getattrat(3C) and setattrat(3C) do. This
// file encodes and decodes that list, without system calls, so it is built
// and tested everywhere; filemeta_solattr_solaris.go reads and writes it.

// The boolean attributes a restore puts back: solUserAttrs as the file's
// owner, solRootAttrs only as root (PRIV_FILE_FLAG_SET). av_modified is
// recorded but never put back: it is the virus scanner's mark that the file
// changed since its last scan, which writing the restored file sets anyway.
var (
	solUserAttrs = []string{"archive", "hidden", "offline", "readonly", "sparse", "system"}
	solRootAttrs = []string{"appendonly", "av_quarantined", "immutable", "nodump", "nounlink"}
	// solProtectAttrs stop a file being replaced or removed.
	solProtectAttrs = []string{"appendonly", "immutable", "nounlink"}
)

// solProtectMask gives the protective attributes set in bools as bits, in
// the order of solProtectAttrs, the form unlockOS and relockOS pass them in.
func solProtectMask(bools map[string]bool) uint64 {
	var m uint64
	for i, n := range solProtectAttrs {
		if bools[n] {
			m |= 1 << i
		}
	}
	return m
}

// solProtectNames is the names of the protective attributes in mask
// (solProtectMask).
func solProtectNames(mask uint64) []string {
	var out []string
	for i, n := range solProtectAttrs {
		if mask&(1<<i) != 0 {
			out = append(out, n)
		}
	}
	return out
}

// solCrtime is the name of the creation time attribute (two uint64: seconds
// and nanoseconds).
const solCrtime = "crtime"

// FlagsOSSolaris is FileMetaEntry.FlagsOS of an entry whose system
// attributes were read on Solaris or illumos (SolAttrs, possibly none set).
const FlagsOSSolaris = "solaris"

func solIsIn(list []string, name string) bool {
	for _, n := range list {
		if n == name {
			return true
		}
	}
	return false
}

// solRestorableNames is the part of recorded attribute names any restore on
// Solaris may put back (root's included), sorted.
func solRestorableNames(recorded []string) []string {
	var out []string
	for _, n := range recorded {
		if solIsIn(solUserAttrs, n) || solIsIn(solRootAttrs, n) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// SolAttrChanges compares the recorded attributes with those a file has now
// (cur, name to value) and returns what a restore sets: set, each attribute
// to change and its new value; left, the names that differ but need root
// when root is false. Only attributes the file system lists (present in cur)
// are considered.
func SolAttrChanges(recorded []string, cur map[string]bool, root bool) (set map[string]bool, left []string) {
	want := map[string]bool{}
	for _, n := range recorded {
		want[n] = true
	}
	consider := func(names []string, allowed bool) {
		for _, n := range names {
			have, listed := cur[n]
			if !listed || have == want[n] {
				continue
			}
			if !allowed {
				left = append(left, n)
				continue
			}
			if set == nil {
				set = map[string]bool{}
			}
			set[n] = want[n]
		}
	}
	consider(solUserAttrs, true)
	consider(solRootAttrs, root)
	sort.Strings(left)
	return set, left
}

// libnvpair constants (sys/nvpair.h).
const (
	nvEncodeNative     = 0
	nvEncodeXDR        = 1
	nvVersion          = 0
	nvUniqueName       = 1
	nvTypeUint64Array  = 16
	nvTypeNvlist       = 19
	nvTypeNvlistArray  = 20
	nvTypeBooleanValue = 21
	nvPairHeader       = 16 // nvpair_t before its name
	nvMaxDepth         = 8  // embedded lists followed (the system's own limit is 20)
)

func nvAlign(n int) int { return (n + 7) &^ 7 }

// SolSysAttrs is a decoded SUNWattr_rw list: its boolean attributes and,
// when it has one, the creation time.
type SolSysAttrs struct {
	Bools  map[string]bool
	Crtime []uint64 // seconds, nanoseconds; nil when not listed
}

// Set lists the attributes that are true, sorted.
func (a SolSysAttrs) Set() []string {
	var out []string
	for n, v := range a.Bools {
		if v {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// DecodeSolSysAttrs reads a packed list. Its 4-byte header gives the
// encoding (and the byte order of a native one): the system hands the
// attributes out in XDR (Solaris 11.4, checked in the restore matrix);
// libnvpair's native encoding is read as well. Pairs of types other than
// booleans and crtime are passed over.
func DecodeSolSysAttrs(b []byte) (SolSysAttrs, error) {
	out := SolSysAttrs{Bools: map[string]bool{}}
	if len(b) < 16 {
		return out, fmt.Errorf("attribute list of %d bytes is too short", len(b))
	}
	switch b[0] {
	case nvEncodeXDR:
		return out, xdrDecodeList(b, &out)
	case nvEncodeNative:
	default:
		return out, fmt.Errorf("attribute list in unknown encoding %d", b[0])
	}
	// Native: after the header, the list's version and flags (4 bytes each),
	// then each pair (nvpair_t: size, name length, reserved, number of
	// values, type; the name with its NUL, then the value, each padded to 8
	// bytes), and 4 zero bytes at the end of each list. An embedded list's
	// pairs follow its pair, with their own end.
	var bo binary.ByteOrder = binary.BigEndian
	if b[1] == 1 {
		bo = binary.LittleEndian
	}
	if v := int32(bo.Uint32(b[4:])); v != nvVersion {
		return out, fmt.Errorf("attribute list version %d", v)
	}
	_, err := nvDecodeList(b, 12, bo, 0, &out)
	return out, err
}

var errNvShort = errors.New("attribute list ends inside a pair")

// nvDecodeList reads the pairs from off up to the list's end and returns the
// offset after it. Only the top list's (depth 0) values are kept.
func nvDecodeList(b []byte, off int, bo binary.ByteOrder, depth int, out *SolSysAttrs) (int, error) {
	if depth > nvMaxDepth {
		return 0, errors.New("attribute list nested too deep")
	}
	for {
		if off+4 > len(b) {
			return 0, errNvShort
		}
		size := int(int32(bo.Uint32(b[off:])))
		if size == 0 {
			return off + 4, nil
		}
		if size < nvPairHeader || off+size > len(b) {
			return 0, fmt.Errorf("attribute pair of %d bytes at %d does not fit", size, off)
		}
		nameSz := int(int16(bo.Uint16(b[off+4:])))
		nelem := int(int32(bo.Uint32(b[off+8:])))
		typ := int32(bo.Uint32(b[off+12:]))
		valOff := off + nvAlign(nvPairHeader+nameSz)
		if nameSz < 1 || valOff > off+size || b[off+nvPairHeader+nameSz-1] != 0 {
			return 0, fmt.Errorf("attribute pair at %d has a bad name", off)
		}
		name := string(b[off+nvPairHeader : off+nvPairHeader+nameSz-1])
		val := b[valOff : off+size]
		switch {
		case depth > 0:
		case typ == nvTypeBooleanValue && len(val) >= 4:
			out.Bools[name] = bo.Uint32(val) != 0
		case typ == nvTypeUint64Array && name == solCrtime && nelem == 2 && len(val) >= 16:
			out.Crtime = []uint64{bo.Uint64(val), bo.Uint64(val[8:])}
		}
		off += size
		var err error
		switch typ {
		case nvTypeNvlist:
			off, err = nvDecodeList(b, off, bo, depth+1, out)
		case nvTypeNvlistArray:
			if nelem < 0 || nelem > 1024 {
				return 0, fmt.Errorf("attribute pair %s with %d lists", name, nelem)
			}
			for i := 0; i < nelem && err == nil; i++ {
				off, err = nvDecodeList(b, off, bo, depth+1, out)
			}
		}
		if err != nil {
			return 0, err
		}
	}
}

// xdrDecodeList reads an XDR packed list, every number big endian: after
// the header, the list's version and flags, then each pair: its size here
// and its size unpacked (native), the name (length, then the bytes padded to
// 4), the type, the number of values and the values (a boolean as a 4-byte
// int; an array as its count, then each value). The list ends with a pair of
// size 0, 8 zero bytes. A pair's size covers everything in it, an embedded
// list too, so any pair can be passed over.
func xdrDecodeList(b []byte, out *SolSysAttrs) error {
	be := binary.BigEndian
	if v := int32(be.Uint32(b[4:])); v != nvVersion {
		return fmt.Errorf("attribute list version %d", v)
	}
	for off := 12; ; {
		if off+8 > len(b) {
			return errNvShort
		}
		size := int(be.Uint32(b[off:]))
		if size == 0 {
			return nil
		}
		if size < 24 || size > len(b)-off {
			return fmt.Errorf("attribute pair of %d bytes at %d does not fit", size, off)
		}
		p, end := off+8, off+size
		nameLen := int(be.Uint32(b[p:]))
		p += 4
		if nameLen <= 0 || nameLen > end-p-8 {
			return fmt.Errorf("attribute pair at %d has a bad name", off)
		}
		name := string(b[p : p+nameLen])
		p += (nameLen + 3) &^ 3
		if p+8 > end {
			return fmt.Errorf("attribute pair %s is too short", name)
		}
		typ, nelem := be.Uint32(b[p:]), be.Uint32(b[p+4:])
		val := b[p+8 : end]
		switch {
		case typ == nvTypeBooleanValue && len(val) >= 4:
			out.Bools[name] = be.Uint32(val) != 0
		case typ == nvTypeUint64Array && name == solCrtime && nelem == 2 && len(val) >= 20 && be.Uint32(val) == 2:
			out.Crtime = []uint64{be.Uint64(val[4:]), be.Uint64(val[12:])}
		}
		off = end
	}
}

// EncodeSolSysAttrs packs boolean attributes, and crtime when given (seconds
// and nanoseconds), names in sorted order, for a write to SUNWattr_rw: in
// XDR, as the system hands the list out (see xdrDecodeList). Each pair also
// carries its unpacked size, which the system allocates by.
func EncodeSolSysAttrs(bools map[string]bool, crtime []uint64) []byte {
	be := binary.BigEndian
	b := []byte{nvEncodeXDR, 1, 0, 0}
	b = be.AppendUint32(b, nvVersion)
	b = be.AppendUint32(b, nvUniqueName)
	// val is the XDR value; nativeLen the value's size unpacked.
	pair := func(name string, typ uint32, nelem int, val []byte, nativeLen int) {
		var body []byte
		body = be.AppendUint32(body, uint32(len(name)))
		body = append(body, name...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
		body = be.AppendUint32(body, typ)
		body = be.AppendUint32(body, uint32(nelem))
		body = append(body, val...)
		b = be.AppendUint32(b, uint32(8+len(body)))
		b = be.AppendUint32(b, uint32(nvAlign(nvPairHeader+len(name)+1)+nvAlign(nativeLen)))
		b = append(b, body...)
	}
	names := make([]string, 0, len(bools))
	for n := range bools {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		v := uint32(0)
		if bools[n] {
			v = 1
		}
		pair(n, nvTypeBooleanValue, 1, be.AppendUint32(nil, v), 4)
	}
	if len(crtime) == 2 {
		pair(solCrtime, nvTypeUint64Array, 2, be.AppendUint64(be.AppendUint64(be.AppendUint32(nil, 2), crtime[0]), crtime[1]), 16)
	}
	return append(b, 0, 0, 0, 0, 0, 0, 0, 0)
}
