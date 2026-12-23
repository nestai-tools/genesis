# Keep the pgvector base and the data directory used by existing PG17 volumes.
FROM paradedb/paradedb:0.28.3-pg17 AS parade

FROM pgvector/pgvector:pg17
RUN apt-get update && apt-get install -y --no-install-recommends libopenblas0-pthread \
    && rm -rf /var/lib/apt/lists/*
COPY --from=parade /usr/lib/postgresql/17/lib/pg_search.so /usr/lib/postgresql/17/lib/
COPY --from=parade /usr/share/postgresql/17/extension/pg_search* /usr/share/postgresql/17/extension/
COPY --from=parade /usr/share/doc/*pg-search*/ /usr/share/doc/pg-search/
ENV OPENBLAS_NUM_THREADS=1
