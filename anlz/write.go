package anlz

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
)

const headerSize = 28

var layout = []struct {
	ext  string
	tags []string
}{
	{ext: "DAT", tags: []string{"PQTZ", "PWAV", "PWV2"}},
	{ext: "EXT", tags: []string{"PQTZ", "PWV3", "PWV4", "PWV5", "PSSI", "PQT2"}},
	{ext: "2EX", tags: []string{"PWV6", "PWV7", "PWVC"}},
}

func Files(tags map[string][]byte) map[string][]byte {
	files := map[string][]byte{}
	for _, l := range layout {
		var body []byte
		for _, name := range l.tags {
			if t := tags[name]; len(t) >= 12 && string(t[:4]) == name {
				body = append(body, t...)
			}
		}
		if len(body) == 0 {
			continue
		}
		be := binary.BigEndian
		b := make([]byte, headerSize, headerSize+len(body))
		copy(b, "PMAI")
		be.PutUint32(b[4:], headerSize)
		be.PutUint32(b[8:], uint32(headerSize+len(body)))
		be.PutUint32(b[12:], 1)
		be.PutUint32(b[16:], 0x10000)
		be.PutUint32(b[20:], 0x10000)
		files[l.ext] = append(b, body...)
	}
	return files
}

func DevicePath(id, ext string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	sum := h.Sum64()
	return fmt.Sprintf("PIONEER/USBANLZ/P%03X/%08X/ANLZ0000.%s", sum>>32&0xfff, uint32(sum), ext)
}
