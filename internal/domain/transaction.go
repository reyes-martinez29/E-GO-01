package domain

import (
	"strconv"
	"strings"
	"time"
)

type Status string

const (
	StatusOK         Status = "OK"
	StatusFlagged    Status = "FLAGGED"
	StatusQuarantine Status = "CUARENTENA"
)

type Transaction struct {
	ID            string
	Provider      string
	Corridor      string
	AmountSentUSD float64
	FeeChargedUSD float64
	FXRateApplied float64
	Timestamp     string
	HasFee        bool
	HasParseError bool   // NUEVO: Indica si la fila estaba corrupta o malformada
	ParseErrorMsg string // NUEVO: Motivo del fallo de parseo
}

type ValidationResult struct {
	Transaction Transaction
	Status      Status
	Reason      string
}

type BatchJob struct {
	BatchID int
	Items   []Transaction
}

type BatchResult struct {
	BatchID         int
	Results         []ValidationResult
	CountOK         int64
	CountFlagged    int64
	CountQuarantine int64
	Duration        time.Duration
}

func (t *Transaction) Reset() {
	t.ID = ""
	t.Provider = ""
	t.Corridor = ""
	t.AmountSentUSD = 0.0
	t.FeeChargedUSD = 0.0
	t.FXRateApplied = 0.0
	t.Timestamp = ""
	t.HasFee = false
	t.HasParseError = false
	t.ParseErrorMsg = ""
}

// FastParseCSVRow ahora absorbe la falla y marca la transacción en lugar de descartarla.
func FastParseCSVRow(record []string, tx *Transaction) {
	if len(record) < 7 {
		tx.ID = "DESCONOCIDO"
		if len(record) > 0 {
			tx.ID = record[0]
		}
		tx.HasParseError = true
		tx.ParseErrorMsg = "número incorrecto de columnas"
		return
	}

	// Rescatamos los strings siempre, incluso si los números fallan más adelante
	tx.ID = record[0]
	tx.Provider = record[1]
	tx.Corridor = record[2]
	tx.Timestamp = record[6]

	amt, err := strconv.ParseFloat(record[3], 64)
	if err != nil {
		tx.HasParseError = true
		tx.ParseErrorMsg = "monto inválido o corrupto: " + record[3]
		return
	}
	tx.AmountSentUSD = amt

	feeStr := strings.TrimSpace(record[4])
	if feeStr == "" {
		tx.HasFee = false
		tx.FeeChargedUSD = 0
	} else {
		fee, err := strconv.ParseFloat(feeStr, 64)
		if err != nil {
			tx.HasParseError = true
			tx.ParseErrorMsg = "comisión inválida o corrupta: " + record[4]
			return
		}
		tx.HasFee = true
		tx.FeeChargedUSD = fee
	}

	fx, err := strconv.ParseFloat(record[5], 64)
	if err != nil {
		tx.HasParseError = true
		tx.ParseErrorMsg = "tipo de cambio inválido o corrupto: " + record[5]
		return
	}
	tx.FXRateApplied = fx
}
