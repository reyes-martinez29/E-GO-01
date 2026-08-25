package main

import (
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"runtime/pprof"
	"time"

	"E-Go01/internal/config"
	"E-Go01/internal/pool"
	"E-Go01/internal/reader"
	"E-Go01/internal/writer"
)

func main() {
	cfg := config.LoadConfig()

	go func() {
		log.Printf("Iniciando servidor pprof en %s...", cfg.PprofAddr)
		if err := http.ListenAndServe(cfg.PprofAddr, nil); err != nil {
			log.Printf("Error en servidor pprof: %v", err)
		}
	}()

	fmt.Printf("=== Iniciando Validador de Remesas a Escala ===\n")
	fmt.Printf("Archivo: %s | Workers: %d | BatchSize: %d\n", cfg.InputPath, cfg.NumWorkers, cfg.BatchSize)

	bw, err := writer.NewBulkWriter(cfg.OutputPath)
	if err != nil {
		log.Fatalf("Error al inicializar writer: %v", err)
	}
	defer bw.Close()

	dispatcher := pool.NewDispatcher(cfg.NumWorkers, cfg.NumWorkers*2, bw)
	workerWg, writerWg := dispatcher.Start()

	csvReader := reader.NewReader(cfg.InputPath, cfg.BatchSize)

	startTime := time.Now()

	err = csvReader.StreamBatches(dispatcher.JobsChan(), dispatcher.RecycleChan())
	if err != nil {
		log.Fatalf("Error durante el streaming de entrada: %v", err)
	}

	close(dispatcher.JobsChan())
	workerWg.Wait()

	dispatcher.CloseResultsChan()
	writerWg.Wait()

	duration := time.Since(startTime)

	ok, flagged, quarantine := dispatcher.Metrics()
	total := ok + flagged + quarantine
	throughput := float64(total) / duration.Seconds()

	fmt.Printf("\n=== Procesamiento Completado ===\n")
	fmt.Printf("Tiempo Total: %v\n", duration)
	fmt.Printf("Total Procesado: %d registros\n", total)
	fmt.Printf("Throughput: %.2f filas/segundo\n", throughput)
	fmt.Printf("Clasificación -> OK: %d | FLAGGED: %d | CUARENTENA: %d\n", ok, flagged, quarantine)
	fmt.Printf("Latencia p95 por Batch: %v\n", dispatcher.P95Latency())

	os.MkdirAll("profiles", 0755)
	profName := fmt.Sprintf("profiles/heap_w%d_b%d.pprof", cfg.NumWorkers, cfg.BatchSize)
	f, err := os.Create(profName)
	if err == nil {
		pprof.WriteHeapProfile(f)
		f.Close()
		fmt.Printf("Perfil de memoria guardado en: %s\n", profName)
	}
}
