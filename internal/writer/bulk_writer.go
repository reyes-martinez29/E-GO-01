package writer

import (
	"bufio"
	"encoding/csv"
	"os"
	"strconv"

	"E-Go01/internal/domain"
)

type BulkWriter struct {
	filePath  string
	file      *os.File
	writer    *bufio.Writer
	csvWriter *csv.Writer
}

func NewBulkWriter(filePath string) (*BulkWriter, error) {
	file, err := os.Create(filePath)
	if err != nil {
		return nil, err
	}

	writer := bufio.NewWriterSize(file, 4*1024*1024)
	csvWriter := csv.NewWriter(writer)

	// Escribimos el encabezado usando el csvWriter
	header := []string{
		"transaction_id", "provider", "corridor", "amount_sent_usd",
		"fee_charged_usd", "fx_rate_applied", "timestamp", "status", "reason",
	}
	if err := csvWriter.Write(header); err != nil {
		file.Close()
		return nil, err
	}

	return &BulkWriter{
		filePath:  filePath,
		file:      file,
		writer:    writer,
		csvWriter: csvWriter,
	}, nil
}

func (bw *BulkWriter) WriteBatchResults(results []domain.ValidationResult) error {
	for i := range results {
		res := &results[i]
		if res.Status == domain.StatusOK {
			continue
		}

		record := []string{
			res.Transaction.ID,
			res.Transaction.Provider,
			res.Transaction.Corridor,
			strconv.FormatFloat(res.Transaction.AmountSentUSD, 'f', 2, 64),
			strconv.FormatFloat(res.Transaction.FeeChargedUSD, 'f', 2, 64),
			strconv.FormatFloat(res.Transaction.FXRateApplied, 'f', 4, 64),
			res.Transaction.Timestamp,
			string(res.Status),
			res.Reason,
		}

		if err := bw.csvWriter.Write(record); err != nil {
			return err
		}
	}
	return nil
}

func (bw *BulkWriter) Close() error {
	bw.csvWriter.Flush()
	if err := bw.csvWriter.Error(); err != nil {
		bw.file.Close()
		return err
	}
	if err := bw.writer.Flush(); err != nil {
		bw.file.Close()
		return err
	}
	return bw.file.Close()
}
