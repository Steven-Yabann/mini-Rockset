package worker

import (
	"context"
	"fmt"
	"sync"
)

type Pool struct {
	tasks			chan *record.RecordBatch
	workerCount		int
	wg				sync.WaitGroup
}

func NewPool (count int, queueSize int) *Pool {
	return &Pool{
		tasks: 			make(chan *record.RecordBatch, queueSize),
		workerCount: 	count,
	}
}

func (p *Pool) Start (ctx context.Context) {
	for i := 0; i < p.workerCount; i++ {
		p.wg.Add(1)
		// Anonymous go func
		go func (workerID int)  {
			defer p.wg.Done()
			fmt.Printf("Worker %d started \n", workerID)
			// loop infinitely
			for {
				// select lets goroutine wait on multiple communication operations
				select {
				case batch := <-p.tasks:
					// TODO
					_ = batch
				case <- ctx.Done():
					return
				}
			}
		}(i)
	}
}

func (p *Pool) Enqueue (batch *record.RecordBatch) bool {
	select {
	case p.tasks <- batch:
		return true
	default:
		// Channel is full
		return false
	}
}