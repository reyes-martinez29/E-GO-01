#!/bin/bash
echo "Ejecutando Pase 1..."
./validator -input remesas_latam_50M.csv -output run1.csv -workers 8 -batch 10000

echo "Ejecutando Pase 2..."
./validator -input remesas_latam_50M.csv -output run2.csv -workers 8 -batch 10000

echo "Ordenando resultados para comparación determinista..."
(head -n 1 run1.csv && tail -n +2 run1.csv | sort -t, -k1,1) > sorted1.csv
(head -n 1 run2.csv && tail -n +2 run2.csv | sort -t, -k1,1) > sorted2.csv

echo "Comparando salidas byte a byte..."
if cmp -s sorted1.csv sorted2.csv; then
    echo "¡ÉXITO! Las salidas son 100% idénticas."
else
    echo "ERROR: Las salidas difieren. Posible problema de concurrencia."
fi
