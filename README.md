# Validador de Remesas a Escala - E-Go01

Pipeline de validación en batch de alto rendimiento (Go) sobre 50 millones de registros (~4.5 GB), implementado con Worker Pools y lecturas I/O por streaming.

## 1. Generación del Dataset

El dataset no está incluido en el repositorio. Debe generarse localmente utilizando el script provisto (versión de NumPy `2.4.4` obligatoria para coincidencia determinista):

```bash
# Instalar dependencia exacta
pip install numpy==2.4.4 --break-system-packages

# Generar archivo (~15-20 mins)
python3 generate_dataset_go01.py
```
> El script escribirá 50,000,000 de filas en chunks directamente a disco para evitar OOM, generando `remesas_latam_50M.csv`.

## 2. Ejecución del Validador

Para compilar y ejecutar el proyecto desde una carpeta limpia con la configuración óptima (8 workers, batches de 10,000 registros):

```bash
# Compilar binario
go build -o validator cmd/validator/main.go

# Ejecutar el pase completo (Con race detector activado para entorno dev)
./validator -input remesas_latam_50M.csv -output anomalies_output.csv -workers 8 -batch 10000
```
*Las filas `flagged` y `cuarentena` se escribirán concurrentemente a `anomalies_output.csv`. El perfil de memoria se guardará en `profiles/`.*

## 3. Scripts de Verificación

Se proveen scripts automatizados en la carpeta `scripts/` para validar los requerimientos. Asegúrate de darles permisos de ejecución: `chmod +x scripts/*.sh`

### A. Ejecutar Suite de Benchmarks (3 Configuraciones)
```bash
./scripts/benchmark.sh
```

### B. Validar Idempotencia
Este script corre el dataset completo dos veces y compara la salida determinísticamente.

```bash
./scripts/idempotence_test.sh
```
