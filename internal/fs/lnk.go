package fs

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

const maxLnkReadBytes = 64 * 1024

// ResolveLnk parses a Windows Shell Link (.lnk) binary file in pure Go without
// invoking PowerShell or COM, returning the resolved target path, existence, and dir flag.
func ResolveLnk(lnkPath string) (target string, exists bool, isDir bool) {
	f, err := os.Open(lnkPath)
	if err != nil {
		return "", false, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxLnkReadBytes))
	if err != nil || len(data) < 0x4C {
		return "", false, false
	}

	// HeaderSize must be 0x4C and LinkCLSID starts with 01 14 02 00
	if binary.LittleEndian.Uint32(data[0:4]) != 0x0000004C {
		return "", false, false
	}
	flags := binary.LittleEndian.Uint32(data[0x14:0x18])
	const (
		hasLinkTargetIDList = 1 << 0
		hasLinkInfo         = 1 << 1
		hasName             = 1 << 2
		hasRelativePath     = 1 << 3
		isUnicode           = 1 << 7
	)

	offset := 0x4C

	// Skip LinkTargetIDList if present.
	if flags&hasLinkTargetIDList != 0 {
		if offset+2 > len(data) {
			return "", false, false
		}
		idListSize := int(binary.LittleEndian.Uint16(data[offset : offset+2]))
		offset += 2 + idListSize
	}

	// Parse LinkInfo structure for LocalBasePath + CommonPathSuffix.
	if flags&hasLinkInfo != 0 && offset+4 <= len(data) {
		linkInfoSize := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		if linkInfoSize >= 0x1C && offset+linkInfoSize <= len(data) {
			info := data[offset : offset+linkInfoSize]
			headerSize := int(binary.LittleEndian.Uint32(info[4:8]))
			infoFlags := binary.LittleEndian.Uint32(info[8:12])
			if infoFlags&1 != 0 { // VolumeIDAndLocalBasePath
				var basePath, suffix string
				if headerSize >= 0x24 && len(info) >= 0x24 {
					uBaseOff := int(binary.LittleEndian.Uint32(info[0x1C:0x20]))
					uSuffOff := int(binary.LittleEndian.Uint32(info[0x20:0x24]))
					basePath = readUTF16Z(info, uBaseOff)
					suffix = readUTF16Z(info, uSuffOff)
				}
				if basePath == "" {
					baseOff := int(binary.LittleEndian.Uint32(info[0x10:0x14]))
					suffOff := int(binary.LittleEndian.Uint32(info[0x18:0x1C]))
					basePath = readASCIIZ(info, baseOff)
					suffix = readASCIIZ(info, suffOff)
				}
				if basePath != "" {
					if suffix != "" {
						target = filepath.Join(basePath, suffix)
					} else {
						target = basePath
					}
				}
			}
		}
		offset += linkInfoSize
	}

	// Fallback to StringData RelativePath when LinkInfo didn't yield a local path.
	if target == "" {
		unicodeStr := flags&isUnicode != 0
		if flags&hasName != 0 {
			_, offset = readCountedString(data, offset, unicodeStr)
		}
		if flags&hasRelativePath != 0 {
			rel, _ := readCountedString(data, offset, unicodeStr)
			if rel != "" {
				target = filepath.Clean(filepath.Join(filepath.Dir(lnkPath), rel))
			}
		}
	}

	target = strings.TrimSpace(target)
	if target == "" {
		return "", false, false
	}
	st, err := os.Stat(target)
	if err != nil {
		return target, false, false
	}
	return target, true, st.IsDir()
}

func readASCIIZ(buf []byte, off int) string {
	if off <= 0 || off >= len(buf) {
		return ""
	}
	end := off
	for end < len(buf) && buf[end] != 0 {
		end++
	}
	return string(buf[off:end])
}

func readUTF16Z(buf []byte, off int) string {
	if off <= 0 || off+2 > len(buf) {
		return ""
	}
	var units []uint16
	for i := off; i+1 < len(buf); i += 2 {
		v := binary.LittleEndian.Uint16(buf[i : i+2])
		if v == 0 {
			break
		}
		units = append(units, v)
	}
	return string(utf16.Decode(units))
}

func readCountedString(buf []byte, off int, isUnicode bool) (string, int) {
	if off+2 > len(buf) {
		return "", len(buf)
	}
	count := int(binary.LittleEndian.Uint16(buf[off : off+2]))
	off += 2
	if isUnicode {
		byteLen := count * 2
		if off+byteLen > len(buf) {
			return "", len(buf)
		}
		units := make([]uint16, count)
		for i := 0; i < count; i++ {
			units[i] = binary.LittleEndian.Uint16(buf[off+i*2 : off+i*2+2])
		}
		return string(utf16.Decode(units)), off + byteLen
	}
	if off+count > len(buf) {
		return "", len(buf)
	}
	return string(buf[off : off+count]), off + count
}
