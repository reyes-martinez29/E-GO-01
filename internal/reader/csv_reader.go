package reader

import (
	"bufio"
	"encoding/csv"
	"io"
	"os"

	"E-Go01/internal/domain"
)

type Reader struct {
	filePath  string
	batchSize int
}

func NewReader(filePath string, batchSize int) *Reader {
	return &Reader{
		filePath:  filePath,
		batchSize: batchSize,
	}
}

func (r *Reader) StreamBatches(jobsChan chan<- domain.BatchJob, recycleChan <-chan *[]domain.Transaction) error {
	file, err := os.Open(r.filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	bufferedReader := bufio.NewReaderSize(file, 4*1024*1024)
	csvReader := csv.NewReader(bufferedReader)
	csvReader.ReuseRecord = true

	// Ignorar el encabezado
	if _, err := csvReader.Read(); err != nil {
		return err
	}

	batchID := 0
	var currentBatchPtr *[]domain.Transaction

	// Inicializamos el primer batch (intentamos reciclar, si no, alocamos)
	select {
	case recycled := <-recycleChan:
		currentBatchPtr = recycled
		*currentBatchPtr = (*currentBatchPtr)[:0]
	default:
		slice := make([]domain.Transaction, 0, r.batchSize)
		currentBatchPtr = &slice
	}

	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue // La lectura a nivel archivo sigue (los errores de parseo se manejan en FastParseCSVRow)
		}

		var tx domain.Transaction
		domain.FastParseCSVRow(record, &tx)
		*currentBatchPtr = append(*currentBatchPtr, tx)

		if len(*currentBatchPtr) >= r.batchSize {
			jobsChan <- domain.BatchJob{
				BatchID: batchID,
				Items:   *currentBatchPtr,
			}
			batchID++

			// Pedimos un slice reciclado a los workers, si no hay, el GC nos obliga a alocar uno nuevo
			select {
			case recycled := <-recycleChan:
				currentBatchPtr = recycled
				*currentBatchPtr = (*currentBatchPtr)[:0]
			default:
				slice := make([]domain.Transaction, 0, r.batchSize)
				currentBatchPtr = &slice
			}
		}
	}

	// Enviar el último batch si quedó con elementos
	if len(*currentBatchPtr) > 0 {
		jobsChan <- domain.BatchJob{
			BatchID: batchID,
			Items:   *currentBatchPtr,
		}
	}

	return nil
}
