package appcaps

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"errors"
)

const (
	lcCodeSignature   = 0x1d
	magicSuperBlob    = 0xfade0cc0
	magicEntitlements = 0xfade7171
	slotEntitlements  = 5
)

// errUnsigned means the Mach-O has no code signature at all.
var errUnsigned = errors.New("未签名")

// signedEntitlements returns the XML entitlements embedded in a Mach-O's code
// signature, or nil when the signature has none. For a universal binary the
// first architecture is read.
func signedEntitlements(data []byte) ([]byte, error) {
	r := bytes.NewReader(data)
	base := int64(0)
	f, err := macho.NewFile(r)
	if err != nil {
		fat, ferr := macho.NewFatFile(r)
		if ferr != nil {
			return nil, err
		}
		if len(fat.Arches) == 0 {
			return nil, errors.New("空的 universal binary")
		}
		f = fat.Arches[0].File
		base = int64(fat.Arches[0].Offset)
	}
	for _, l := range f.Loads {
		raw := l.Raw()
		if len(raw) < 16 || f.ByteOrder.Uint32(raw) != lcCodeSignature {
			continue
		}
		off := base + int64(f.ByteOrder.Uint32(raw[8:]))
		size := int64(f.ByteOrder.Uint32(raw[12:]))
		if off+size > int64(len(data)) {
			return nil, errors.New("签名超出文件范围")
		}
		return entitlementsFromSuperBlob(data[off : off+size])
	}
	return nil, errUnsigned
}

func entitlementsFromSuperBlob(sb []byte) ([]byte, error) {
	be := binary.BigEndian
	if len(sb) < 12 || be.Uint32(sb) != magicSuperBlob {
		return nil, errors.New("签名格式不认识")
	}
	count := be.Uint32(sb[8:])
	for i := range count {
		idx := 12 + int(i)*8
		if idx+8 > len(sb) {
			break
		}
		if be.Uint32(sb[idx:]) != slotEntitlements {
			continue
		}
		off := int(be.Uint32(sb[idx+4:]))
		if off+8 > len(sb) || be.Uint32(sb[off:]) != magicEntitlements {
			return nil, errors.New("entitlements 段格式不认识")
		}
		n := int(be.Uint32(sb[off+4:]))
		if off+n > len(sb) || n < 8 {
			return nil, errors.New("entitlements 段长度不对")
		}
		return sb[off+8 : off+n], nil
	}
	return nil, nil
}

// profilePlist pulls the XML plist out of a CMS-wrapped .mobileprovision.
func profilePlist(data []byte) []byte {
	start := bytes.Index(data, []byte("<?xml"))
	end := bytes.LastIndex(data, []byte("</plist>"))
	if start < 0 || end < start {
		return nil
	}
	return data[start : end+len("</plist>")]
}
