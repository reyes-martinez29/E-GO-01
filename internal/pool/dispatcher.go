package pool

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"E-Go01/internal/domain"
	"E-Go01/internal/writer"
)

type Dispatcher struct {
	numWorkers      int
	jobsChan        chan domain.BatchJob
	resultsChan     chan domain.BatchResult
	recycleChan     chan *[]domain.Transaction
	writer          *writer.BulkWriter
	totalOK         int64
	totalFlagged    int64
	totalQuarantine int64
	latencies       []time.Duration
}

func NewDispatcher(numWorkers int, jobsBuffer int, bw *writer.BulkWriter) *Dispatcher {
	return &Dispatcher{
		numWorkers:  numWorkers,
		jobsChan:    make(chan domain.BatchJob, jobsBuffer),
		resultsChan: make(chan domain.BatchResult, jobsBuffer),
		recycleChan: make(chan *[]domain.Transaction, jobsBuffer*2),
		writer:      bw,
		latencies:   make([]time.Duration, 0),
	}
}

func (d *Dispatcher) JobsChan() chan<- domain.BatchJob {
	return d.jobsChan
}

func (d *Dispatcher) RecycleChan() <-chan *[]domain.Transaction {
	return d.recycleChan
}

func (d *Dispatcher) Start() (*sync.WaitGroup, *sync.WaitGroup) {
	var workerWg sync.WaitGroup
	var writerWg sync.WaitGroup

	for i := 0; i < d.numWorkers; i++ {
		workerWg.Add(1)
		go d.worker(&workerWg)
	}

	writerWg.Add(1)
	go d.aggregator(&writerWg)

	return &workerWg, &writerWg
}

func (d *Dispatcher) worker(wg *sync.WaitGroup) {
	defer wg.Done()

	for job := range d.jobsChan {
		start := time.Now()
		results := make([]domain.ValidationResult, len(job.Items))
		var okCount, flaggedCount, quarantineCount int64

		for i := range job.Items {
			res := domain.ValidateTransaction(&job.Items[i])
			results[i] = res
			switch res.Status {
			case domain.StatusOK:
				okCount++
			case domain.StatusFlagged:
				flaggedCount++
			case domain.StatusQuarantine:
				quarantineCount++
			}
		}
		duration := time.Since(start)

		d.resultsChan <- domain.BatchResult{
			BatchID:         job.BatchID,
			Results:         results,
			CountOK:         okCount,
			CountFlagged:    flaggedCount,
			CountQuarantine: quarantineCount,
			Duration:        duration,
		}

		itemsSlice := job.Items
		select {
		case d.recycleChan <- &itemsSlice:
		default:
		}
	}
}

func (d *Dispatcher) aggregator(wg *sync.WaitGroup) {
	defer wg.Done()

	for res := range d.resultsChan {
		atomic.AddInt64(&d.totalOK, res.CountOK)
		atomic.AddInt64(&d.totalFlagged, res.CountFlagged)
		atomic.AddInt64(&d.totalQuarantine, res.CountQuarantine)

		d.latencies = append(d.latencies, res.Duration)

		_ = d.writer.WriteBatchResults(res.Results)
	}
}

func (d *Dispatcher) Metrics() (int64, int64, int64) {
	return atomic.LoadInt64(&d.totalOK),
		atomic.LoadInt64(&d.totalFlagged),
		atomic.LoadInt64(&d.totalQuarantine)
}

func (d *Dispatcher) CloseResultsChan() {
	close(d.resultsChan)
}

func (d *Dispatcher) P95Latency() time.Duration {
	if len(d.latencies) == 0 {
		return 0
	}
	sort.Slice(d.latencies, func(i, j int) bool {
		return d.latencies[i] < d.latencies[j]
	})
	idx := int(float64(len(d.latencies)) * 0.95)
	return d.latencies[idx]
}
