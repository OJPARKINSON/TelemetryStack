package questdb

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ojparkinson/telemetryService/internal/config"
	qdb "github.com/questdb/go-questdb-client/v4"
)

type SenderPool struct {
	pool chan qdb.LineSender
	size int
	host string
	port int
}

// senderOpts picks the QuestDB write protocol from QUESTDB_PROTOCOL: qwp (default, binary columnar
// over WebSocket on :9000), v2 (ILP over TCP with binary doubles) or v1 (ILP text over TCP).
// QWP lands ~2x v1's rows/s; see learnings/upload-bottleneck.md and learnings/ingest-10x.md.
// QWP's default 1,000-row auto-flush is kept: disabling it measured slower (ingest-10x.md).
func senderOpts(host string) []qdb.LineSenderOption {
	switch p := os.Getenv("QUESTDB_PROTOCOL"); p {
	case "v1":
		return []qdb.LineSenderOption{qdb.WithTcp(), qdb.WithAddress(host + ":9009"),
			qdb.WithInitBufferSize(2 * 1024 * 1024)}
	case "v2":
		return []qdb.LineSenderOption{qdb.WithTcp(), qdb.WithAddress(host + ":9009"),
			qdb.WithInitBufferSize(2 * 1024 * 1024), qdb.WithProtocolVersion(qdb.ProtocolVersion2)}
	default:
		if p != "" && p != "qwp" {
			log.Printf("unknown QUESTDB_PROTOCOL %q, using qwp", p)
		}
		return []qdb.LineSenderOption{qdb.WithQwp(), qdb.WithAddress(host + ":9000")}
	}
}

func NewSenderPool(config *config.Config) (*SenderPool, error) {
	pool := &SenderPool{
		pool: make(chan qdb.LineSender, config.QuestPoolSize),
		size: config.QuestPoolSize,
		host: config.QuestDbHost,
		port: config.QuestDBPort,
	}

	if usePgwire {
		return pool, nil // pgwire writes go through the pgx pool; no ILP senders needed
	}

	maxRetries := 10
	baseDelay := 1 * time.Second

	for i := 0; i < config.QuestPoolSize; i++ {
		var sender qdb.LineSender
		var err error

		for attempt := 0; attempt < maxRetries; attempt++ {
			sender, err = qdb.NewLineSender(context.Background(), senderOpts(config.QuestDbHost)...)

			if err == nil {
				break
			}

			if attempt < maxRetries-1 {
				delay := baseDelay * time.Duration(1<<uint(attempt))
				fmt.Printf("QuestDB sender creation failed for pool #%d (attempt %d/%d), retrying in %v: %v\n", i, attempt+1, maxRetries, delay, err)
				time.Sleep(delay)
			} else {
				return nil, fmt.Errorf("failed to create sender %d after %d retries: %w", i, maxRetries, err)
			}
		}

		pool.pool <- sender
	}

	return pool, nil
}

func (p *SenderPool) Get() qdb.LineSender {
	return <-p.pool
}

func (p *SenderPool) Return(sender qdb.LineSender) {
	p.pool <- sender
}

func (p *SenderPool) Close() {
	close(p.pool)
	for sender := range p.pool {
		sender.Close(context.Background())
	}
}
