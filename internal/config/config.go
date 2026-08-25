package config

import (
	"flag"
	"runtime"
)

type Config struct {
	InputPath  string
	OutputPath string
	NumWorkers int
	BatchSize  int
	PprofAddr  string
}

func LoadConfig() *Config {
	input := flag.String("input", "remesas_latam_50M.csv", "Ruta al CSV de entrada")
	output := flag.String("output", "anomalies_output.csv", "Ruta al CSV de salida para anomalías")
	workers := flag.Int("workers", runtime.NumCPU(), "Número de goroutines workers")
	batchSize := flag.Int("batch", 10000, "Número de registros por batch")
	pprofAddr := flag.String("pprof", "localhost:6060", "Dirección para el servidor pprof HTTP")

	flag.Parse()

	return &Config{
		InputPath:  *input,
		OutputPath: *output,
		NumWorkers: *workers,
		BatchSize:  *batchSize,
		PprofAddr:  *pprofAddr,
	}
}
