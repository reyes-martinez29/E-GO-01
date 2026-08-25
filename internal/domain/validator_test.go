package domain

import (
	"testing"
)

func TestCalculateExpectedFee(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		amount   float64
		expected float64
		wantErr  bool
	}{
		{"RapidGiro flat fee", "RapidGiro", 150.0, 4.99, false},
		{"AndesPay percent", "AndesPay", 100.0, 3.50, false},
		{"PuenteDirecto boundary 99.99", "PuenteDirecto", 99.99, 3.99, false},
		{"PuenteDirecto boundary 100.00", "PuenteDirecto", 100.00, 6.99, false},
		{"PuenteDirecto boundary 499.99", "PuenteDirecto", 499.99, 6.99, false},
		{"PuenteDirecto boundary 500.00", "PuenteDirecto", 500.00, 9.99, false},
		{"PuenteDirecto max boundary", "PuenteDirecto", 1000.00, 12.00, false}, // 1000 * 0.012 = 12.0
		{"EnvioSeguro base percent", "EnvioSeguro", 400.0, 10.00, false},
		{"EnvioSeguro min cap", "EnvioSeguro", 100.0, 5.00, false}, // 2.50 es menor al cap de 5.00
		{"NortePay flat fee", "NortePay", 999.0, 6.50, false},
		{"Proveedor Inválido", "GiroExpress", 100.0, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateExpectedFee(tt.provider, tt.amount)
			if (err != nil) != tt.wantErr {
				t.Errorf("CalculateExpectedFee() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.expected {
				t.Errorf("CalculateExpectedFee() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestValidateTransaction(t *testing.T) {
	tests := []struct {
		name       string
		tx         Transaction
		wantStatus Status
	}{
		{
			name: "Transacción OK",
			tx: Transaction{
				Provider: "AndesPay", Corridor: "CO", AmountSentUSD: 100.0,
				HasFee: true, FeeChargedUSD: 3.50,
			},
			wantStatus: StatusOK,
		},
		{
			name: "Mismatch de Tarifa (Flagged)",
			tx: Transaction{
				Provider: "AndesPay", Corridor: "CO", AmountSentUSD: 100.0,
				HasFee: true, FeeChargedUSD: 3.55, // Esperado 3.50
			},
			wantStatus: StatusFlagged,
		},
		{
			name: "Cuarentena por Fee Ausente",
			tx: Transaction{
				Provider: "AndesPay", Corridor: "CO", AmountSentUSD: 100.0,
				HasFee: false, // Dispara cuarentena
			},
			wantStatus: StatusQuarantine,
		},
		{
			name: "Cuarentena por Proveedor No Catalogado",
			tx: Transaction{
				Provider: "BadProvider,Inc", Corridor: "CO", AmountSentUSD: 100.0,
				HasFee: true, FeeChargedUSD: 3.50,
			},
			wantStatus: StatusQuarantine,
		},
		{
			name: "Cuarentena por Error de Parseo del CSV",
			tx: Transaction{
				HasParseError: true, ParseErrorMsg: "monto inválido o corrupto",
			},
			wantStatus: StatusQuarantine,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := ValidateTransaction(&tt.tx)
			if res.Status != tt.wantStatus {
				t.Errorf("ValidateTransaction() status = %v, want %v (Razón: %s)", res.Status, tt.wantStatus, res.Reason)
			}
		})
	}
}
