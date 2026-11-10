package messaging

import (
	"fmt"
	"sync"

	"github.com/OJPARKINSON/IRacing-Display/ingest/go/internal/config"
	"github.com/klauspost/compress/zstd"
)

const EncodingZstd = "zstd"

var zstdEncoder = sync.OnceValue(func() *zstd.Encoder {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		panic("messaging: zstd encoder: " + err.Error())
	}
	return enc
})

func compressBatch(cfg *config.Config, data []byte) (payload []byte, encoding string, err error) {
	if cfg.Compression != EncodingZstd {
		return data, "", nil
	}

	// Pre-size to the measured ~3x ratio (learnings/wire-format.md): a nil dst regrows repeatedly on
	// multi-MB batches, and a bigger guess stays allocated while the payload waits in the queue.
	out := zstdEncoder().EncodeAll(data, make([]byte, 0, len(data)/3))
	if len(out) == 0 && len(data) > 0 {
		return nil, "", fmt.Errorf("zstd produced an empty frame for %d bytes", len(data))
	}
	return out, EncodingZstd, nil
}
