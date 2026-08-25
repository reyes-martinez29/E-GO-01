package domain

import (
	"fmt"
	"math"
)

var ValidProviders = map[string]bool{
	"RapidGiro":     true,
	"AndesPay":      true,
	"PuenteDirecto": true,
	"EnvioSeguro":   true,
	"NortePay":      true,
}

var ValidCorridors = map[string]bool{
	"MX": true,
	"GT": true,
	"CO": true,
	"SV": true,
	"HN": true,
}

func CalculateExpectedFee(provider string, amount float64) (float64, error) {
	switch provider {
	case "RapidGiro":
		return 4.99, nil
	case "AndesPay":
		return math.Round((amount*0.035)*100) / 100, nil
	case "PuenteDirecto":
		if amount < 100.00 {
			return 3.99, nil
		} else if amount < 500.00 {
			return 6.99, nil
		} else if amount < 1000.00 {
			return 9.99, nil
		} else {
			return math.Round((amount*0.012)*100) / 100, nil
		}
	case "EnvioSeguro":
		base := amount * 0.025
		if base < 5.00 {
			base = 5.00
		}
		return math.Round(base*100) / 100, nil
	case "NortePay":
		return 6.50, nil
	default:
		return 0, fmt.Errorf("proveedor desconocido: %s", provider)
	}
}

func ValidateTransaction(tx *Transaction) ValidationResult {
	// NUEVO: Defensa de auditoría. Todo error de parseo se captura.
	if tx.HasParseError {
		return ValidationResult{
			Transaction: *tx,
			Status:      StatusQuarantine,
			Reason:      "error de parseo: " + tx.ParseErrorMsg,
		}
	}

	if !tx.HasFee {
		return ValidationResult{
			Transaction: *tx,
			Status:      StatusQuarantine,
			Reason:      "fee faltante o vacío",
		}
	}

	if !ValidProviders[tx.Provider] {
		return ValidationResult{
			Transaction: *tx,
			Status:      StatusQuarantine,
			Reason:      fmt.Sprintf("proveedor no catalogado: %s", tx.Provider),
		}
	}

	if !ValidCorridors[tx.Corridor] {
		return ValidationResult{
			Transaction: *tx,
			Status:      StatusQuarantine,
			Reason:      fmt.Sprintf("corredor no catalogado: %s", tx.Corridor),
		}
	}

	expectedFee, err := CalculateExpectedFee(tx.Provider, tx.AmountSentUSD)
	if err != nil {
		return ValidationResult{
			Transaction: *tx,
			Status:      StatusQuarantine,
			Reason:      err.Error(),
		}
	}

	if math.Abs(tx.FeeChargedUSD-expectedFee) > 0.001 {
		return ValidationResult{
			Transaction: *tx,
			Status:      StatusFlagged,
			Reason:      fmt.Sprintf("mismatch tarifa: cobrado %.2f, esperado %.2f", tx.FeeChargedUSD, expectedFee),
		}
	}

	return ValidationResult{
		Transaction: *tx,
		Status:      StatusOK,
		Reason:      "validación exitosa",
	}
}
