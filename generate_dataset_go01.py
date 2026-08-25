"""
E-Go01 — Generador del dataset (50M filas)
============================================

Genera el dataset de remesas a escala (mismo esquema que E-Go00, 5 proveedores,
5 corredores) pero con 50,000,000 de transacciones en lugar de 900,000.

IMPORTANTE — corre este script tú mismo, no se te entrega el CSV directamente.
Con semilla fija y esta version exacta de numpy, tu archivo va a ser
BIT-IDENTICO al de tus companeros sin que nadie tenga que subir/bajar ~4.5GB.

Requisito: numpy==2.4.4 (pip install numpy==2.4.4 --break-system-packages)
Si tu version de numpy es distinta, el archivo generado NO va a ser idéntico
al de tus companeros -- instala la version exacta antes de correr esto.

Uso: python3 generate_dataset_go01.py
Salida: remesas_latam_50M.csv (~4.5 GB en disco)

Diseño: escribe en chunks de 500K filas y descarta cada chunk de memoria
apenas se escribe a disco -- generar las 50M filas en un solo DataFrame
en memoria consumiria ~14GB de RAM y probablemente cuelga tu maquina.
Esa restriccion no es accidental: es la misma que vas a enfrentar en Go
al procesar el archivo completo.
"""

import numpy as np
import csv
import uuid
from datetime import datetime, timedelta

NUMPY_VERSION_REQUIRED = "2.4.4"
assert np.__version__ == NUMPY_VERSION_REQUIRED, (
    f"numpy {np.__version__} detectado, se requiere {NUMPY_VERSION_REQUIRED} "
    "para que el dataset sea identico al de tus companeros."
)

SEED = 20260818
rng = np.random.default_rng(seed=SEED)

N_TOTAL = 50_000_000
CHUNK_SIZE = 500_000
N_CHUNKS = N_TOTAL // CHUNK_SIZE

PROVIDER_CORRIDORS = [
    ("RapidGiro", "MX"), ("RapidGiro", "GT"),
    ("AndesPay", "CO"),
    ("PuenteDirecto", "SV"), ("PuenteDirecto", "HN"),
    ("EnvioSeguro", "MX"), ("EnvioSeguro", "CO"), ("EnvioSeguro", "GT"),
    ("EnvioSeguro", "SV"), ("EnvioSeguro", "HN"),
    ("NortePay", "MX"), ("NortePay", "HN"),
]
FX_RATE = {"MX": 18.5, "CO": 4100.0, "GT": 7.75, "SV": 1.0, "HN": 24.7}

MISMATCH_RATE = 0.04
QUARANTINE_RATE = 0.01
BOUNDARY_RATE_ON_PUENTE = 0.004  # ~calibrado para ~33K filas boundary-exact en el total

def expected_fee(provider, amount):
    if provider == "RapidGiro":
        return 4.99
    if provider == "AndesPay":
        return round(amount * 0.035, 2)
    if provider == "PuenteDirecto":
        if amount < 100:
            return 3.99
        elif amount < 500:
            return 6.99
        elif amount < 1000:
            return 9.99
        else:
            return round(amount * 0.012, 2)
    if provider == "EnvioSeguro":
        return round(max(amount * 0.025, 5.00), 2)
    if provider == "NortePay":
        return 6.50
    raise ValueError(provider)

start = datetime(2026, 5, 28)
out_path = "remesas_latam_50M.csv"

boundary_cycle = [100.00, 500.00, 1000.00]
boundary_counter = 0
total_mismatch = 0
total_quarantine = 0
total_boundary = 0

with open(out_path, "w", newline="") as f:
    writer = csv.writer(f)
    writer.writerow([
        "transaction_id", "provider", "corridor", "amount_sent_usd",
        "fee_charged_usd", "fx_rate_applied", "timestamp",
    ])

    for chunk_i in range(N_CHUNKS):
        n = CHUNK_SIZE
        combo_idx = rng.integers(0, len(PROVIDER_CORRIDORS), size=n)
        amounts = np.clip(rng.lognormal(mean=4.6, sigma=0.9, size=n), 15, 4000).round(2)
        fx_noise = rng.normal(0, 0.01, size=n)
        offsets = rng.integers(0, 60 * 24 * 3600, size=n)
        is_mismatch = rng.random(n) < MISMATCH_RATE
        is_quarantine_roll = rng.random(n) < QUARANTINE_RATE
        # quarantine solo aplica si no es ya mismatch (prioridad: mismatch primero)
        is_quarantine = is_quarantine_roll & (~is_mismatch)
        quarantine_variant = rng.random(n)  # <0.5 -> fee faltante, >=0.5 -> provider invalido
        mismatch_multiplier = rng.choice([0.3, 0.5, 1.6, 2.0, 2.5], size=n)
        boundary_roll = rng.random(n)

        rows = []
        for j in range(n):
            provider, corridor = PROVIDER_CORRIDORS[combo_idx[j]]
            amount = float(amounts[j])

            if provider == "PuenteDirecto" and boundary_roll[j] < BOUNDARY_RATE_ON_PUENTE:
                amount = boundary_cycle[boundary_counter % 3]
                boundary_counter += 1
                total_boundary += 1

            fx = round(FX_RATE[corridor] * (1 + fx_noise[j]), 4)
            ts = (start + timedelta(seconds=int(offsets[j]))).strftime("%Y-%m-%d %H:%M:%S")

            if is_quarantine[j]:
                total_quarantine += 1
                if quarantine_variant[j] < 0.5:
                    fee = ""
                else:
                    provider = "GiroExpress"  # proveedor no listado en el esquema publicado
                    fee = round(amount * 0.03, 2)
            elif is_mismatch[j]:
                total_mismatch += 1
                correct = expected_fee(provider, amount)
                fee = round(correct * mismatch_multiplier[j], 2)
            else:
                fee = expected_fee(provider, amount)

            rows.append((str(uuid.uuid4()), provider, corridor, amount, fee, fx, ts))

        writer.writerows(rows)

        if chunk_i % 10 == 0:
            print(f"chunk {chunk_i}/{N_CHUNKS} -- {(chunk_i + 1) * CHUNK_SIZE:,} filas escritas")

print(f"\nListo: {out_path}")
print(f"Total filas: {N_TOTAL:,}")
print(f"Mismatch inyectados: {total_mismatch:,} ({total_mismatch / N_TOTAL:.2%})")
print(f"Cuarentena inyectados: {total_quarantine:,} ({total_quarantine / N_TOTAL:.2%})")
print(f"Boundary-exact (PuenteDirecto): {total_boundary:,}")
