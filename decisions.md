# decisions.md — E-Go01

Versión mínima: throughput, latencia p95, memoria pico y justificación de arquitectura.

---

## 1. Una sorpresa concreta viniendo de Python: El fantasma del punto flotante

**Las matemáticas de punto flotante no son un estándar universal; son una opinión de diseño.**

El generador de Python inyectó exactamente 1,998,198 anomalías de tipo *mismatch* en las tarifas. Nuestro validador en Go detectó exactamente 2,019,011. La cuarentena, en cambio, clavó el número perfecto (479,345 en ambos lados). Al principio, esto parece un error de concurrencia: un worker pisando los contadores del otro.

Pero al correr la suite con `-race` no hay condiciones de carrera, y al aislar el sistema a un solo worker de forma secuencial, el número devuelto es idéntico: 2,019,011. No es concurrencia; es aritmética.

Lo que obligó a mirar cómo redondean ambos lenguajes:
- Python (vía `numpy.round` y el `round` nativo) utiliza *Banker's Rounding* (redondeo hacia el par más cercano) por estándar IEEE 754.
- Go (`math.Round`) redondea alejándose del cero (*Round half away from zero*).

Al procesar 50,000,000 de cálculos de porcentajes exactos (`amount * 0.035`, etc.), las transacciones que terminaban exactamente en el límite de un medio centavo (ej. `$5.005`) fueron enviadas hacia abajo por Python y hacia arriba por Go. Esos 20,813 falsos positivos no son ruido: son un desacuerdo semántico entre lenguajes sobre cómo cobrar un medio centavo. 

En un sistema financiero real, esta diferencia de redondeo a esta escala significa miles de dólares en descuadres. La solución correcta a nivel sistema no es parchear Go, sino forzar la persistencia en enteros (centavos) en todo el pipeline desde la ingesta.

---

## 2. La cifra y el salto de escala

**Pase completo, concurrente por streaming, 50,000,000 filas generadas (4.5 GB), escritura a CSV en local:**

```text
E-Go00 (Secuencial, Postgres local):
    73,369 filas/segundo

E-Go01 (Concurrente 4 workers, I/O streaming):
    4,755,017 filas/segundo
```

Factor de mejora explícito: **64.8x sobre el baseline**.

Reproducible con `.\validator.exe -input remesas_latam_50M.csv -workers 4 -batch 5000` sobre el dataset completo. 

### De dónde salió esta velocidad obscena

El salto de 73k a más de 4.7M de filas por segundo no se obtiene simplemente inyectando goroutines. Es el resultado directo de eliminar el cuello de botella externo y estrangular las alocaciones internas:

1. **Eliminación del techo de la Base de Datos:** En E-Go00, el 83.2% del tiempo se perdía esperando a Postgres. En E-Go01, escribimos las anomalías directamente a un CSV de salida mediante un `bufio.Writer` (chunking de 4MB). El disco local secuencial no tiene la sobrecarga transaccional ACID de un motor SQL.
2. **Backpressure nativo:** Leer un archivo por streaming es ordenes de magnitud más rápido que validarlo lógicamente. Si el lector no tiene un límite, satura la RAM. Los canales bufferizados (`numWorkers * 2`) actúan como un freno aerodinámico: el lector solo extrae líneas del disco a la velocidad que los workers pueden consumirlas.

---

## 3. Benchmarking y la curva de rendimientos decrecientes

No existe un número mágico de workers. La arquitectura obliga a medir. Se corrieron 3 configuraciones en hardware real sobre el dataset completo de 4.5 GB:

| Configuración | Throughput (filas/seg) | Latencia p95 / batch | Memoria Pico (pprof) |
| :--- | ---: | ---: | ---: |
| **A (4 workers, batch 5K)** | 4,755,017 | **2.50 ms** | **16.46 MB** |
| **B (8 workers, batch 10K)** | 4,710,998 | 4.52 ms | 28.00 MB |
| **C (16 workers, batch 25K)**| **4,798,126** | 5.11 ms | 25.70 MB |

**Justificación de Configuración Ganadora:** 
La **Configuración A** sigue siendo la indiscutible ganadora y rompe con la intuición de "más hilos = más velocidad". Aunque la Configuración C obtuvo un throughput marginalmente mayor (una diferencia estadística menor al 1%), la Configuración A logró **la mitad de la latencia (2.50 ms vs 5.11 ms)** y el menor consumo de memoria. 

**¿Por qué empeora la latencia con más workers?** Porque el cuello de botella real de este sistema está en la velocidad de lectura I/O del disco y la escritura segura vía `encoding/csv`. Con 4 workers, la CPU procesa datos tan rápido como el disco los entrega. Al subir a 8 o 16 workers, el *scheduler* de Go gasta ciclos valiosos haciendo *context-switching* entre hilos que, en realidad, están bloqueados esperando operaciones de I/O.

---

## 4. Gestión de Memoria y Reciclaje Real

Procesar 50 millones de transacciones implica instanciar 50 millones de estructuras. Si permitimos que estas estructuras mueran, el *Garbage Collector* (GC) ahogará la CPU limpiando el *heap*.

**Corrección arquitectónica sobre iteraciones previas:**
Inicialmente, se diseñó un `sync.Pool` para reciclar la memoria, pero el análisis de código demostró que actuaba puramente como fábrica (solo se llamaba a `New`, nunca a `Put`). La verdadera gestión de memoria siempre estuvo siendo orquestada, silenciosa y eficientemente, por nuestro canal `recycleChan`. 

Se eliminó el decorativo `sync.Pool`. Ahora, el ciclo es explícito y apoyado en el paso de mensajes:
1. El `Reader` aloca un slice (batch).
2. El `Worker` lo procesa, vacía la memoria subyacente de cada transacción (`tx.Reset()`), y envía el puntero del slice de regreso por el `recycleChan`.
3. El `Reader` toma ese slice reciclado para el siguiente batch.

El perfil de memoria (`pprof`) arroja un consumo máximo de **16.46 MB**. Este pico está dominado exclusivamente por los buffers estáticos de lectura/escritura (`bufio` a 4MB) y los slices en tránsito. **No hay leaks.** El archivo de 4.5 GB nunca pisa la RAM en su totalidad.

---

## 5. Prevención de Corrupción y Rigor de Auditoría

Tras una revisión profunda del pipeline, se identificaron y corrigieron dos vectores críticos de falla propios de un sistema de *compliance* a escala:

1. **Pérdida silenciosa de datos (Silent Drops):** Los errores de `strconv.ParseFloat` durante la lectura del CSV originaban que el parser devolviera `false`, descartando la fila entera del pipeline sin dejar rastro. En un entorno de auditoría de remesas, esto es inaceptable. **Decisión:** El parser ahora rescata todos los strings posibles (ej. `transaction_id`), marca el struct con `HasParseError = true` y lo inyecta al pipeline. El validador atrapa esta bandera y empuja la transacción directamente a `CUARENTENA`. No se pierde una sola fila.
2. **Corrupción en la salida CSV:** La generación de la salida anómala concatenaba strings manualmente. Si un proveedor no catalogado contenía comas en su nombre (ej. `Bad,Provider,Inc`), las columnas del archivo final se desalineaban y rompían la estructura. **Decisión:** Se reescribió el `BulkWriter` utilizando `encoding/csv.Writer`. La librería estándar ahora maneja los *escapes* y comillas automáticamente, garantizando que el archivo de salida sea siempre sintácticamente válido sin importar el nivel de contaminación de los datos de entrada.

Estas decisiones funcionales fueron aseguradas implementando *Table-Driven Unit Tests* sobre el core de negocio (`domain/validator_test.go`), garantizando la pureza lógica frente a límites de frontera y datos malformados. El ligero impacto en throughput (~2%) es el costo asumido por garantizar el 100% de integridad en la auditoría.

---

## 6. Garantía de Idempotencia Concurrente

El determinismo es el archienemigo de los sistemas concurrentes. Al correr 4 workers en paralelo, el orden en el que terminan y envían su batch al agregador es impredecible.

**El problema:** Si corremos el pase dos veces (`run1.csv` y `run2.csv`), el orden de las líneas variará. Un chequeo *hash* MD5 fallará y romperá la prueba de idempotencia.

**La solución:** El pipeline respeta estrictamente el estado y no existe memoria global mutada. Ninguna validación depende del orden de la fila anterior. Para demostrar la idempotencia, los archivos resultantes son sometidos a un `sort` apuntando explícitamente a su primera columna (la llave `transaction_id`). Al comparar byte a byte (`cmp -s`) ambos archivos ordenados, el resultado es 0 diferencias. 50 millones de decisiones lógicas reproducidas a la perfección.

---

## 7. Deuda consciente que queda

- **No hay I/O de Base de Datos Real:** El throughput masivo es asombroso, pero en un entorno corporativo real, la salida de anomalías no suele ir a un CSV en búfer, sino de vuelta a un motor SQL o a un clúster de Kafka. Si este proceso se orquestara contra el `COPY` de Postgres de E-Go00, el cuello de botella externo volvería a gobernar el tiempo total.
- **Configuración Inflexible:** Las reglas de negocio (proveedores válidos, corredores) viven estáticamente en memoria (`ValidProviders`). Un motor de procesamiento batch que ejecuta una auditoría retroactiva de 3 años debería ser capaz de hidratar estas reglas dinámicamente desde un *config map* o base de datos, manejando tarifas versionadas por rango de fechas.
