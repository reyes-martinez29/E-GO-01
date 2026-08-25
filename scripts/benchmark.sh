#!/bin/bash
go build -o validator cmd/validator/main.go

echo "--- Config A: 4 Workers, Batch 5000 ---"
./validator -input remesas_latam_50M.csv -output out_A.csv -workers 4 -batch 5000

echo "--- Config B: 8 Workers, Batch 10000 ---"
./validator -input remesas_latam_50M.csv -output out_B.csv -workers 8 -batch 10000

echo "--- Config C: 16 Workers, Batch 25000 ---"
./validator -input remesas_latam_50M.csv -output out_C.csv -workers 16 -batch 25000
