package atproto

import "time"

const (
	tidAlphabet     = "234567abcdefghijklmnopqrstuvwxyz"
	tidLength       = 13
	tidMaxClockID   = 0x3ff // 10-bit max (1023)
	tidCursorBuffer = 24 * time.Hour
)

// EncodeTID encodes a timestamp and 10-bit clock ID into a 13-char ATProto base32-sortable TID.
func EncodeTID(t time.Time, clockID uint16) string {
	us := uint64(t.UnixMicro()) & 0x001f_ffff_ffff_ffff // 53-bit microseconds
	val := (us << 10) | uint64(clockID&tidMaxClockID)

	var buf [tidLength]byte
	for i := tidLength - 1; i >= 0; i-- {
		buf[i] = tidAlphabet[val&0x1f]
		val >>= 5
	}
	return string(buf[:])
}

// SyntheticCursorForTime returns an upper-bound TID cursor for a Unix-second cutoff,
// padded forward by tidCursorBuffer to tolerate small delays between play time and record write.
// Returns "" if toUnix <= 0.
func SyntheticCursorForTime(toUnix int64) string {
	if toUnix <= 0 {
		return ""
	}
	return EncodeTID(time.Unix(toUnix, 0).Add(tidCursorBuffer), tidMaxClockID)
}
