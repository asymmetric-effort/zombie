package logs

import (
	"sync"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// PipelineConfig controls batching behaviour for the pipeline.
type PipelineConfig struct {
	// BatchSize is the maximum number of records per batch before a
	// flush is triggered.
	BatchSize int

	// FlushInterval is the maximum time a partial batch is held before
	// it is flushed.
	FlushInterval time.Duration

	// DataDir is the directory where Parquet files are written.
	DataDir []byte
}

// Pipeline collects log records from multiple sockets, batches them per
// logger name, and writes Parquet files. Each logger gets its own
// goroutine so logs are never merged across loggers.
type Pipeline struct {
	cfg     PipelineConfig
	metrics *Metrics

	mu      sync.Mutex
	loggers map[string]*loggerWorker
	done    chan struct{}
	wg      sync.WaitGroup
}

// NewPipeline creates a Pipeline with the given configuration.
func NewPipeline(cfg PipelineConfig, metrics *Metrics) *Pipeline {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 1000
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 5 * time.Second
	}
	return &Pipeline{
		cfg:     cfg,
		metrics: metrics,
		loggers: make(map[string]*loggerWorker),
		done:    make(chan struct{}),
	}
}

// Send enqueues records for a given logger. If no worker exists for
// loggerName yet, one is started.
func (p *Pipeline) Send(loggerName []byte, records []*logpb.LogRecord) {
	key := string(loggerName)

	p.mu.Lock()
	w, ok := p.loggers[key]
	if !ok {
		w = newLoggerWorker(append([]byte(nil), loggerName...), p.cfg, p.metrics, p.done)
		p.loggers[key] = w
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			w.run()
		}()
	}
	p.mu.Unlock()

	w.send(records)
}

// Stop signals all logger workers to flush and exit, then waits for
// them to finish.
func (p *Pipeline) Stop() {
	close(p.done)
	p.wg.Wait()
}

// loggerWorker is a per-logger goroutine that batches records and
// writes Parquet files.
type loggerWorker struct {
	loggerName []byte
	cfg        PipelineConfig
	metrics    *Metrics
	ch         chan []*logpb.LogRecord
	done       <-chan struct{}
}

func newLoggerWorker(loggerName []byte, cfg PipelineConfig, metrics *Metrics, done <-chan struct{}) *loggerWorker {
	return &loggerWorker{
		loggerName: loggerName,
		cfg:        cfg,
		metrics:    metrics,
		ch:         make(chan []*logpb.LogRecord, 256),
		done:       done,
	}
}

func (w *loggerWorker) send(records []*logpb.LogRecord) {
	select {
	case w.ch <- records:
	case <-w.done:
	}
}

func (w *loggerWorker) run() {
	ticker := time.NewTicker(w.cfg.FlushInterval)
	defer ticker.Stop()

	var batch []*logpb.LogRecord

	flush := func() {
		if len(batch) == 0 {
			return
		}
		n, _, err := writeParquetFile(string(w.cfg.DataDir), w.loggerName, batch)
		if err == nil {
			w.metrics.ParquetFilesWritten.Add(1)
			w.metrics.BytesWritten.Add(n)
		}
		batch = batch[:0]
	}

	for {
		select {
		case records := <-w.ch:
			batch = append(batch, records...)
			if len(batch) >= w.cfg.BatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-w.done:
			// Drain remaining records.
			for {
				select {
				case records := <-w.ch:
					batch = append(batch, records...)
				default:
					flush()
					return
				}
			}
		}
	}
}
